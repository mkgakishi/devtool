package devtool

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

// Config holds all the user-defined settings for the dev tool.
type Config struct {
	// AppRunCmd specifies the command to build and run the main Go application.
	// Example: "go"
	AppRunCmd string
	// AppRunArgs are the arguments for AppRunCmd.
	// Example: []string{"run", "."}
	AppRunArgs []string
	// AppPort is the port your Go application listens on.
	// Example: "8080"
	AppPort string
	// AppWorkingDirectory is the directory from which to run the AppCmd.
	// Example: "./cmd/myapp"
	AppWorkingDirectory string

	// TailwindCmd specifies the command to run Tailwind.
	// Example: "npx"
	TailwindCmd  string
	TailwindArgs []string

	// TemplCmd specifies the command to run Templ.
	// Example: "templ"
	TemplCmd  string
	TemplArgs []string

	// WatchDirs specifies the directories to watch for Go file changes.
	// Example: []string{"./ui", "./cmd/myapp"}
	WatchDirs []string
	// WatchExtensions specifies the file extensions that trigger a Go app restart.
	// Example: []string{".go"}
	WatchExtensions []string

	// TemplWatchDir specifies the directory to watch for .templ file changes.
	// Example: "./ui"
	TemplWatchDir string

	// CSSWatchDirs specifies the directories to watch for CSS changes.
	// Example: []string{"./ui", "./styles/input.css"}
	CSSWatchDirs []string
}

// sseBroker handles broadcasting messages to all connected clients.
type sseBroker struct {
	clients   map[chan string]bool
	newClient chan chan string
	delClient chan chan string
	messages  chan string
	mu        sync.Mutex
}

func (b *sseBroker) run() {
	for {
		select {
		case c := <-b.newClient:
			b.mu.Lock()
			b.clients[c] = true
			b.mu.Unlock()
			log.Println("[DevTool] Client connected to SSE.")
		case c := <-b.delClient:
			b.mu.Lock()
			delete(b.clients, c)
			b.mu.Unlock()
			log.Println("[DevTool] Client disconnected from SSE.")
		case msg := <-b.messages:
			b.mu.Lock()
			for c := range b.clients {
				// Non-blocking send
				select {
				case c <- msg:
				default:
					log.Println("[DevTool] SSE client buffer full, skipping message.")
				}
			}
			b.mu.Unlock()
		}
	}
}

func (b *sseBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	c := make(chan string, 10) // Buffer for 10 messages
	b.newClient <- c
	defer func() {
		b.delClient <- c
	}()

	// Read from context done channel
	ctx := r.Context()
	for {
		select {
		case msg := <-c:
			_, err := fmt.Fprintf(w, "data: %s\n\n", msg)
			if err != nil {
				// Client disconnected
				return
			}
			flusher.Flush()
		case <-ctx.Done():
			// Client disconnected
			return
		}
	}
}

// broadcast sends a message to all connected SSE clients.
func (b *sseBroker) broadcast(msg string) {
	b.messages <- msg
}

// managedProcess represents a long-running child process.
type managedProcess struct {
	name    string
	cmd     string
	args    []string
	dir     string
	mu      sync.Mutex
	command *exec.Cmd
	pid     int
	broker  *sseBroker
}

func newManagedProcess(name, cmd string, args []string, dir string, broker *sseBroker) *managedProcess {
	return &managedProcess{
		name:   name,
		cmd:    cmd,
		args:   args,
		dir:    dir,
		broker: broker,
	}
}

// start attempts to start the process.
func (p *managedProcess) start() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.command = exec.Command(p.cmd, p.args...)
	p.command.Dir = p.dir
	// Process group setup is platform-specific
	p.setupProcessGroup()

	// Pipe stdout and stderr
	stdout, _ := p.command.StdoutPipe()
	stderr, _ := p.command.StderrPipe()

	go p.pipeOutput(stdout)
	go p.pipeOutput(stderr)

	if err := p.command.Start(); err != nil {
		log.Printf("[DevTool] Error starting %s: %v", p.name, err)
		p.broker.broadcast("status:error")
		return
	}

	p.pid = p.command.Process.Pid
	log.Printf("[DevTool] Started %s (PID: %d)", p.name, p.pid)
	if p.name == "Go App" {
		p.broker.broadcast("status:building") // Set to building, will be 'ok' when ready
	}

	// Start monitoring this process
	go p.monitorResources()

	// Wait for the process to exit in a goroutine
	go func() {
		err := p.command.Wait()
		if err != nil {
			// Check if the error is "signal: killed" which is expected on restart
			if !strings.Contains(err.Error(), "killed") {
				log.Printf("[DevTool] %s exited with error: %v", p.name, err)
				if p.name == "Go App" {
					p.broker.broadcast("status:error")
				}
			}
		}
		log.Printf("[DevTool] %s (PID: %d) has exited.", p.name, p.pid)
		p.pid = 0 // Clear PID
	}()
}

// stop attempts to stop the process gracefully, then kills it.
func (p *managedProcess) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.command == nil || p.command.Process == nil || p.pid == 0 {
		log.Printf("[DevTool] %s is not running, nothing to stop.", p.name)
		return
	}

	log.Printf("[DevTool] Stopping %s (PID: %d)...", p.name, p.pid)
	// Kill the process (on Windows, this kills child processes too)
	if err := p.command.Process.Kill(); err != nil {
		log.Printf("[DevTool] Failed to kill process %s: %v", p.name, err)
	}

	p.command = nil
	p.pid = 0
}

// restart stops and then starts the process.
func (p *managedProcess) restart() {
	p.stop()
	// Give a slight delay for ports to free up
	time.Sleep(250 * time.Millisecond)
	p.start()
}

// pipeOutput prefixes and logs output from the child process.
func (p *managedProcess) pipeOutput(pipe io.ReadCloser) {
	scanner := bufio.NewScanner(pipe)
	for scanner.Scan() {
		log.Printf("[%s] %s", p.name, scanner.Text())
	}
}

// monitorResources periodically checks and broadcasts the process's resource usage.
func (p *managedProcess) monitorResources() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		p.mu.Lock()
		pid := p.pid
		p.mu.Unlock()

		if pid == 0 {
			return // Process is not running
		}

		exists, err := process.PidExists(int32(pid))
		if err != nil || !exists {
			// log.Printf("[DevTool] Process %s (PID: %d) no longer exists.", p.name, pid)
			return // Process has died
		}

		proc, err := process.NewProcess(int32(pid))
		if err != nil {
			// log.Printf("[DevTool] Failed to get process %s (PID: %d): %v", p.name, pid, err)
			continue
		}

		cpuPercent, err := proc.CPUPercent()
		if err != nil {
			// log.Printf("[DevTool] Failed to get CPU for %s: %v", p.name, err)
			cpuPercent = 0
		}

		memInfo, err := proc.MemoryInfo()
		if err != nil {
			// log.Printf("[DevTool] Failed to get Mem for %s: %v", p.name, err)
			continue
		}

		stats := map[string]interface{}{
			"name":    p.name,
			"pid":     pid,
			"cpu":     cpuPercent / float64(runtime.NumCPU()),
			"mem_mb":  float64(memInfo.RSS) / 1024 / 1024,
			"mem_rss": memInfo.RSS,
		}

		jsonStats, err := json.Marshal(stats)
		if err != nil {
			log.Printf("[DevTool] Failed to marshal stats: %v", err)
			continue
		}

		p.broker.broadcast("stats:" + string(jsonStats))
	}
}

// monitorSystem broadcasts global system resource usage.
func monitorSystem(broker *sseBroker) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		cpuPercents, err := cpu.Percent(0, false)
		if err != nil || len(cpuPercents) == 0 {
			log.Printf("[DevTool] Failed to get system CPU: %v", err)
			continue
		}

		vm, err := mem.VirtualMemory()
		if err != nil {
			log.Printf("[DevTool] Failed to get system Mem: %v", err)
			continue
		}

		stats := map[string]interface{}{
			"name":      "SYSTEM",
			"pid":       0,
			"cpu":       cpuPercents[0],
			"mem_perc":  vm.UsedPercent,
			"mem_used":  vm.Used,
			"mem_total": vm.Total,
		}

		jsonStats, err := json.Marshal(stats)
		if err != nil {
			log.Printf("[DevTool] Failed to marshal system stats: %v", err)
			continue
		}

		broker.broadcast("stats:" + string(jsonStats))
	}
}

// waitForAppReady pings the app's port until it's responsive.
func waitForAppReady(appPort string, broker *sseBroker) {
	log.Printf("[DevTool] Waiting for app on :%s to be ready...", appPort)
	timeout := time.After(10 * time.Second)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			log.Println("[DevTool] App ready check timed out.")
			broker.broadcast("status:error")
			return
		case <-ticker.C:
			conn, err := net.DialTimeout("tcp", "localhost:"+appPort, 200*time.Millisecond)
			if err == nil {
				conn.Close()
				log.Println("[DevTool] App is ready!")
				broker.broadcast("status:ok")
				broker.broadcast("reload-page") // Tell client to reload
				return
			}
		}
	}
}

// runWatcher initializes and runs the fsnotify watcher.
func runWatcher(config Config, broker *sseBroker, app *managedProcess) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Fatalf("[DevTool] Failed to create file watcher: %v", err)
	}
	defer watcher.Close()

	// Add all watch directories
	watchMap := make(map[string]bool)
	for _, dir := range config.WatchDirs {
		if err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if err := watcher.Add(path); err != nil {
					log.Printf("[DevTool] Failed to watch %s: %v", path, err)
				} else {
					watchMap[path] = true
				}
			}
			return nil
		}); err != nil {
			log.Printf("[DevTool] Failed to walk directory %s: %v", dir, err)
		}
	}
	log.Printf("[DevTool] Watching %d directories for Go changes.", len(watchMap))

	// Add CSS watch directories
	cssWatchMap := make(map[string]bool)
	for _, dir := range config.CSSWatchDirs {
		if err := watcher.Add(dir); err != nil {
			log.Printf("[DevTool] Failed to watch %s for CSS changes: %v", dir, err)
		} else {
			cssWatchMap[dir] = true
		}
	}
	log.Printf("[DevTool] Watching %d paths for CSS changes.", len(cssWatchMap))

	// Add templ watch directory
	templWatchMap := make(map[string]bool)
	if config.TemplWatchDir != "" {
		if err := filepath.Walk(config.TemplWatchDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if err := watcher.Add(path); err != nil {
					log.Printf("[DevTool] Failed to watch %s: %v", path, err)
				} else {
					templWatchMap[path] = true
				}
			}
			return nil
		}); err != nil {
			log.Printf("[DevTool] Failed to walk directory %s: %v", config.TemplWatchDir, err)
		}
		log.Printf("[DevTool] Watching %d directories for .templ changes.", len(templWatchMap))
	}

	// Debounce timers
	var (
		goDebounceTimer    *time.Timer
		cssDebounceTimer   *time.Timer
		templDebounceTimer *time.Timer
	)

	const debounceDuration = 200 * time.Millisecond

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			// log.Printf("[DevTool] FS Event: %s", event) // Verbose logging

			// Check for .templ changes
			if strings.HasSuffix(event.Name, ".templ") {
				if templDebounceTimer != nil {
					templDebounceTimer.Stop()
				}
				templDebounceTimer = time.AfterFunc(debounceDuration, func() {
					log.Println("[DevTool] .templ change detected, running templ generate...")
					broker.broadcast("status:building")
					// We run templ generate as a one-off command, not a long-running process
					cmd := exec.Command(config.TemplCmd, config.TemplArgs...)
					cmd.Stdout = os.Stdout
					cmd.Stderr = os.Stderr
					if err := cmd.Run(); err != nil {
						log.Printf("[DevTool] 'templ generate' failed: %v", err)
						broker.broadcast("status:error")
					}
					// 'templ generate' will create/update .go files,
					// which will be caught by the Go watcher below.
				})
				continue // Handled
			}

			// Check for CSS changes (Tailwind)
			isCSSChange := false
			for dir := range cssWatchMap {
				if strings.HasPrefix(event.Name, dir) || event.Name == dir {
					isCSSChange = true
					break
				}
			}
			if isCSSChange {
				if cssDebounceTimer != nil {
					cssDebounceTimer.Stop()
				}
				cssDebounceTimer = time.AfterFunc(debounceDuration, func() {
					log.Println("[DevTool] CSS change detected, broadcasting CSS reload.")
					// Tailwind process handles this, we just notify client
					broker.broadcast("reload-css")
				})
				continue // Handled
			}

			// Check for Go changes
			isGoChange := false
			for _, ext := range config.WatchExtensions {
				if strings.HasSuffix(event.Name, ext) {
					isGoChange = true
					break
				}
			}
			if isGoChange && (event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Remove)) {
				if goDebounceTimer != nil {
					goDebounceTimer.Stop()
				}
				goDebounceTimer = time.AfterFunc(debounceDuration, func() {
					log.Println("[DevTool] Go change detected, restarting app...")
					broker.broadcast("status:building")
					app.restart()
					go waitForAppReady(config.AppPort, broker)
				})
			}

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Println("[DevTool] Watcher error:", err)
		}
	}
}

// Run is the main entrypoint for the dev tool.
func Run(config Config) {
	log.Println("[DevTool] Starting up...")

	broker := &sseBroker{
		clients:   make(map[chan string]bool),
		newClient: make(chan chan string),
		delClient: make(chan chan string),
		messages:  make(chan string, 100), // Larger buffer
	}
	go broker.run()

	// Start system monitoring
	go monitorSystem(broker)

	// --- Initialize Managed Processes ---
	app := newManagedProcess(
		"Go App",
		config.AppRunCmd,
		config.AppRunArgs,
		config.AppWorkingDirectory,
		broker,
	)

	tailwind := newManagedProcess(
		"Tailwind",
		config.TailwindCmd,
		config.TailwindArgs,
		".", // Run from root
		broker,
	)

	// --- Start HTTP Server for SSE and Actions ---
	mux := http.NewServeMux()
	mux.Handle("/events", broker)
	mux.HandleFunc("/actions/restart-app", func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers for all responses on this endpoint
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		log.Println("[DevTool] Received request to restart app.")
		broker.broadcast("status:building")
		go func() {
			app.restart()
			waitForAppReady(config.AppPort, broker)
		}()
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "Restarting app...")
	})

	go func() {
		log.Println("[DevTool] Starting SSE/Action server on :7331")
		if err := http.ListenAndServe(":7331", mux); err != nil {
			log.Fatalf("[DevTool] SSE server failed: %v", err)
		}
	}()

	// --- Initial 'templ generate' ---
	// We run this as a blocking command *before* starting the watchers or app
	log.Println("[DevTool] Performing initial run of 'templ generate'...")
	cmd := exec.Command(config.TemplCmd, config.TemplArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Printf("[DevTool] Initial 'templ generate' failed: %v", err)
		// We can continue, but the app might not build
		broker.broadcast("status:error")
	} else {
		log.Println("[DevTool] Initial 'templ generate' complete.")
	}

	// --- Start File Watcher ---
	// We pass nil for templ process as it's no longer long-running
	go runWatcher(config, broker, app)

	// --- Start Long-Running Processes ---
	log.Println("[DevTool] Starting Tailwind process...")
	tailwind.start()

	log.Println("[DevTool] Starting Go App process...")
	app.start()
	go waitForAppReady(config.AppPort, broker)

	log.Println("[DevTool] Ready and watching for changes.")

	// Block main goroutine
	select {}
}