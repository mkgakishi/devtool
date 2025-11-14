# DevTool - Go Development Widget

A powerful development tool for Go web applications that provides live reloading, resource monitoring, and an interactive development widget. Built specifically for projects using Go, Templ templates, and Tailwind CSS.

**🌐 Cross-Platform Support**: Works on Windows, macOS, Linux, and all major operating systems.

## Features

✨ **Live Development Widget** - Beautiful, floating widget that shows:
- Real-time build status (Running, Building, Error)
- System CPU and memory usage
- Per-process resource monitoring (CPU %, Memory MB)
- Quick restart and reload buttons

🔄 **Smart Hot Reloading**:
- **Full page reload** on `.go` file changes
- **CSS-only reload** on stylesheet changes (no page refresh!)
- **Automatic Templ compilation** on `.templ` file changes

📊 **Resource Monitoring**:
- System-wide CPU and memory statistics
- Per-process monitoring for your Go app, Tailwind, and Templ processes
- Real-time updates via Server-Sent Events (SSE)

🎯 **File Watching**:
- Intelligent file watching with configurable directories and extensions
- Debounced rebuilds to avoid excessive restarts
- Support for multiple watch directories

## Prerequisites

- **Go 1.20+** - [Download Go](https://golang.org/dl/)
- **Templ** - Template engine for Go (optional, if using `.templ` files)
  ```bash
  go install github.com/a-h/templ/cmd/templ@latest
  ```
- **Tailwind CSS** - (optional, if using Tailwind)
  ```bash
  npm install -D tailwindcss
  ```

## Installation

### As a Go Module

Add to your project:

```bash
go get github.com/mkgakishi/devtool
```

### Dependencies

The tool uses these dependencies (automatically installed with `go get`):

- `github.com/fsnotify/fsnotify` - File system notifications (cross-platform)
- `github.com/shirou/gopsutil/v3` - System and process monitoring (cross-platform)

### Platform Support

DevTool is fully cross-platform and tested on:
- ✅ **Windows** (10, 11, Server)
- ✅ **macOS** (Intel and Apple Silicon)
- ✅ **Linux** (Ubuntu, Debian, Fedora, Arch, etc.)
- ✅ **FreeBSD** and other Unix-like systems

Platform-specific optimizations:
- **Unix/Linux/macOS**: Uses process groups for reliable child process management
- **Windows**: Native process termination with automatic child cleanup
- **All platforms**: Cross-platform file watching and system monitoring

## Quick Start

### 1. Create a Dev-Only Entry Point

Create a file `cmd/dev/main.go` (or similar) with the `dev` build tag:

```go
//go:build dev

package main

import (
	"log"
	"net/http"
	
	"github.com/mkgakishi/devtool"
	"yourapp/ui" // Your app's UI package
)

func main() {
	// Configure the dev tool
	config := devtool.Config{
		// Your main app settings
		AppRunCmd:           "go",
		AppRunArgs:          []string{"run", "-tags", "dev", "."},
		AppPort:             "8080",
		AppWorkingDirectory: ".", // Or "./cmd/yourapp"

		// Tailwind CSS settings (optional)
		TailwindCmd:  "npx",
		TailwindArgs: []string{"tailwindcss", "-i", "./ui/styles/input.css", "-o", "./ui/static/output.css", "--watch"},

		// Templ settings (optional)
		TemplCmd:  "templ",
		TemplArgs: []string{"generate", "--watch"},

		// File watching configuration
		WatchDirs:       []string{".", "./ui", "./cmd"},
		WatchExtensions: []string{".go"},
		TemplWatchDir:   "./ui",
		CSSWatchDirs:    []string{"./ui/styles", "./ui/static"},
	}

	// Start the dev tool
	devtool.Start(config)
}
```

### 2. Add the Widget to Your HTML

In your main layout/template, add the dev widget (only in dev builds):

**Using Templ:**

```go
//go:build dev

package ui

import "github.com/mkgakishi/devtool"

templ Layout(title string) {
	<!DOCTYPE html>
	<html>
		<head>
			<title>{ title }</title>
			<link rel="stylesheet" href="/static/output.css"/>
		</head>
		<body>
			{ children... }
			
			<!-- Dev Widget (only in dev builds) -->
			@devtool.Widget()
		</body>
	</html>
}
```

**Using HTML Templates:**

```html
{{if .DevMode}}
	<!-- Include the widget via SSI or template -->
{{end}}
```

### 3. Run Your Dev Server

**All Platforms:**
```bash
# Build and run with the dev tag
go run -tags dev cmd/dev/main.go
```

**Windows (PowerShell):**
```powershell
go run -tags dev cmd/dev/main.go
```

**Linux/macOS (Bash/Zsh):**
```bash
go run -tags dev cmd/dev/main.go
```

The dev tool will:
1. Start your Go application on the configured port (e.g., `8080`)
2. Start Tailwind CSS in watch mode (if configured)
3. Start Templ generation in watch mode (if configured)
4. Start the SSE server on port `7331` for the widget
5. Watch for file changes and trigger appropriate reloads

### 4. Open Your Browser

Navigate to `http://localhost:8080` (or your configured port). You should see:
- Your application running
- A floating widget in the bottom-right corner showing dev status

## Configuration Reference

### Config Struct

```go
type Config struct {
	// App Configuration
	AppRunCmd           string   // Command to run your app (e.g., "go")
	AppRunArgs          []string // Arguments (e.g., []string{"run", "-tags", "dev", "."})
	AppPort             string   // Port your app listens on (e.g., "8080")
	AppWorkingDirectory string   // Working directory for the app command

	// Tailwind CSS Configuration
	TailwindCmd  string   // Command for Tailwind (e.g., "npx")
	TailwindArgs []string // Arguments for Tailwind

	// Templ Configuration
	TemplCmd  string   // Command for Templ (e.g., "templ")
	TemplArgs []string // Arguments for Templ

	// File Watching Configuration
	WatchDirs       []string // Directories to watch for Go file changes
	WatchExtensions []string // File extensions that trigger app restart (e.g., [".go"])
	TemplWatchDir   string   // Directory to watch for .templ changes
	CSSWatchDirs    []string // Directories to watch for CSS changes
}
```

### Example Configurations

#### Minimal Setup (Go only)

```go
config := devtool.Config{
	AppRunCmd:           "go",
	AppRunArgs:          []string{"run", "."},
	AppPort:             "8080",
	AppWorkingDirectory: ".",
	WatchDirs:           []string{"."},
	WatchExtensions:     []string{".go"},
}
```

#### Full Stack (Go + Templ + Tailwind)

```go
config := devtool.Config{
	AppRunCmd:           "go",
	AppRunArgs:          []string{"run", "-tags", "dev", "./cmd/web"},
	AppPort:             "3000",
	AppWorkingDirectory: "./cmd/web",

	TailwindCmd:  "npx",
	TailwindArgs: []string{
		"tailwindcss",
		"-i", "./ui/styles/input.css",
		"-o", "./ui/static/output.css",
		"--watch",
	},

	TemplCmd:  "templ",
	TemplArgs: []string{"generate", "--watch"},

	WatchDirs:       []string{"./internal", "./cmd", "./ui"},
	WatchExtensions: []string{".go"},
	TemplWatchDir:   "./ui",
	CSSWatchDirs:    []string{"./ui/styles", "./ui/static"},
}
```

## How It Works

### Architecture

```
┌─────────────────┐
│   Your Go App   │ ← Restarted on .go changes
│   (port 8080)   │
└────────┬────────┘
         │
         ├─→ Serves your web pages
         │
         └─→ Includes DevTool Widget (in dev builds)
                  │
                  ├─→ Connects to SSE Server (port 7331)
                  │
                  └─→ Receives events:
                       • status:ok / building / error
                       • stats:{...} (CPU, Memory)
                       • reload-page
                       • reload-css

┌──────────────────┐
│  DevTool Server  │
│   (port 7331)    │
└────────┬─────────┘
         │
         ├─→ /events (SSE endpoint)
         ├─→ /actions/restart-app (POST)
         │
         └─→ Manages child processes:
              • Your Go app
              • Tailwind CSS watcher
              • Templ generator
```

### File Watching & Reload Logic

1. **Go file changes** (`.go`):
   - Kills the running Go app
   - Broadcasts `status:building`
   - Restarts the app with your configured command
   - Waits for app to be ready (port listening)
   - Broadcasts `status:ok` and `reload-page`

2. **CSS file changes**:
   - Broadcasts `reload-css`
   - Widget injects cache-busting query params into stylesheet links
   - No full page reload needed!

3. **Templ file changes** (`.templ`):
   - Templ watcher automatically regenerates `*_templ.go` files
   - These generate Go files, which trigger the Go file watcher
   - Results in app restart and page reload

### SSE Events

The widget receives these SSE messages:

- `status:ok` - App is running normally
- `status:building` - App is being rebuilt
- `status:error` - Build/runtime error occurred
- `stats:{JSON}` - Resource statistics update
  ```json
  {
    "name": "Go App",
    "pid": 12345,
    "cpu": 2.5,
    "mem_mb": 45.2,
    "mem_perc": 0.3
  }
  ```
- `reload-page` - Trigger full page reload
- `reload-css` - Trigger CSS-only reload

## Build Tags

The dev tool uses Go build tags to ensure it's **only included in development builds**:

```go
//go:build dev
```

This means:

✅ **Development**: `go run -tags dev .` → Widget included
❌ **Production**: `go build .` → Widget excluded (zero overhead)

## Widget Features

### Status Indicator
- 🟢 **Green** - App running normally
- 🟡 **Yellow** - Building/restarting
- 🔴 **Red** - Build error or connection lost

### Stats Panel
Click the status indicator to open the stats panel showing:
- System-wide CPU and memory usage
- Per-process statistics for:
  - Your Go application
  - Tailwind CSS watcher
  - Templ generator

### Action Buttons
- **Restart App** - Manually trigger app rebuild and restart
- **Reload Page** - Force browser page refresh

## Troubleshooting

### Widget shows "Connecting..." forever

**Cause**: SSE server isn't running or can't be reached.

**Solutions**:
1. Check that DevTool started successfully (check console logs)
2. Verify port `7331` isn't blocked by a firewall
3. Make sure you're using the `-tags dev` flag

### Widget shows "Build Error"

**Cause**: Your Go app failed to compile or crashed on startup.

**Solutions**:
1. Check the terminal for compilation errors
2. Check your app logs for runtime panics
3. Verify your `AppRunCmd` and `AppRunArgs` are correct

### CSS changes trigger full page reload

**Cause**: CSS files might not be in the `CSSWatchDirs`.

**Solutions**:
1. Ensure your CSS directory is listed in `CSSWatchDirs`
2. Check that Tailwind is outputting to the correct file

### Changes not detected

**Cause**: Files/directories might not be in watch configuration.

**Solutions**:
1. Add the directory to `WatchDirs` (for Go files)
2. Add the directory to `CSSWatchDirs` (for CSS)
3. Check `WatchExtensions` includes your file extension

### Port already in use

**Cause**: Previous instance still running or another app using the port.

**Solutions**:

**Windows (PowerShell):**
```powershell
# Find process using port 7331
netstat -ano | findstr :7331
# Kill the process (replace <PID> with the actual process ID)
taskkill /PID <PID> /F
```

**Linux:**
```bash
# Find and kill process using port 7331
lsof -ti:7331 | xargs kill -9
# Or
sudo fuser -k 7331/tcp
```

**macOS:**
```bash
# Find and kill process using port 7331
lsof -ti:7331 | xargs kill -9
```

### File watcher issues on Linux

**Cause**: Linux has limits on the number of file watches.

**Solutions**:
```bash
# Check current limit
cat /proc/sys/fs/inotify/max_user_watches

# Increase limit temporarily
sudo sysctl fs.inotify.max_user_watches=524288

# Make permanent (add to /etc/sysctl.conf)
echo "fs.inotify.max_user_watches=524288" | sudo tee -a /etc/sysctl.conf
sudo sysctl -p
```

## Production Builds

When building for production, simply omit the `dev` build tag:

```bash
# Production build (no dev widget)
go build -o myapp .

# Or with optimizations
go build -ldflags="-s -w" -o myapp .
```

The widget code will be completely excluded from your binary.

## Advanced Usage

### Custom SSE Port

The widget connects to port `7331` by default. To change this, you'll need to:

1. Modify the `ssePort` in `widget.templ`:
   ```javascript
   const ssePort = "9999"; // Your custom port
   ```

2. Update the SSE server port in your `devtool.go` (if you fork/modify the package)

### Multiple Apps

You can run multiple apps with DevTool on different ports:

```go
// App 1
config1 := devtool.Config{
	AppPort: "8080",
	// ... other config
}

// App 2 (would need SSE port customization)
config2 := devtool.Config{
	AppPort: "8081",
	// ... other config
}
```

### Custom Styling

The widget uses Tailwind classes. You can customize it by modifying `widget.templ` in your own fork.

## License

MIT License - feel free to use in your projects!

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## Support

If you encounter issues or have questions:
1. Check the [Troubleshooting](#troubleshooting) section
2. Open an issue on GitHub
3. Make sure you're using Go 1.20+

## Credits

Built with:
- [fsnotify](https://github.com/fsnotify/fsnotify) - File watching
- [gopsutil](https://github.com/shirou/gopsutil) - System monitoring
- [Templ](https://github.com/a-h/templ) - Go templating
- [Tailwind CSS](https://tailwindcss.com/) - Styling

---

Made with ❤️ for Go developers who love fast feedback loops!
