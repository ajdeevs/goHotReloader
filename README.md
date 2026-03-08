## hotreload

`hotreload` is a small CLI tool that watches a Go project directory, rebuilds on changes, and restarts your server automatically.

### Installation

Install directly with `go install` (replace the module path with your fork if needed):

```bash
go install github.com/ajdeevs/goHotReloader/cmd/hotreload@latest
```

Or, from the project root for local development:

```bash
make build
```

This will build the `hotreload` binary at `./bin/hotreload`.

### Quick start (recommended)

In your project directory:

```bash
hotreload init
hotreload
```

`hotreload init` creates a `.hotreload.toml` in the current directory with sensible defaults. After that, running `hotreload` with no flags uses the config file.

### Basic usage with the demo server

In one terminal, from the project root, run:

```bash
make demo
```

This will:

- Build the `hotreload` CLI.
- Build the sample `testserver`.
- Start `hotreload` watching the `./testserver` directory:

```bash
./bin/hotreload \
  --root ./testserver \
  --build "go build -o ./bin/server ./testserver" \
  --exec "./bin/server"
```

Then open another terminal and hit the sample server:

```bash
curl http://localhost:8080/
```

Edit `testserver/main.go`, save, and within a couple of seconds the server will be rebuilt and restarted automatically. Logs from the server stream directly to your terminal.

### Command-line flags

- **`--root <project-folder>`**: Directory to watch for file changes (recursively). Defaults to `"."`.
- **`--build "<build-command>"`**: Command used to build the project when a change is detected (runs via `sh -c`). Required unless provided in `.hotreload.toml`.
- **`--exec "<run-command>"`**: Command used to run the built server after a successful build (runs via `sh -c`). Required unless provided in `.hotreload.toml`.
- **`--debounce <duration>`**: Optional debounce interval for file changes (default `300ms`).

Flags always override values loaded from `.hotreload.toml`.

### Configuration file: `.hotreload.toml`

If a `.hotreload.toml` file exists in the current working directory, `hotreload` will load it automatically.

Example:

```toml
root = "./"
build = "go build -o ./bin/server ./cmd/server"
exec = "./bin/server"
debounce = "300ms"
```

- `root`: project root to watch (relative or absolute).
- `build`: build command executed on each change.
- `exec`: command to run the built server.
- `debounce`: duration string parsed with `time.ParseDuration` (e.g. `"300ms"`, `"1s"`).

You can still override any of these via CLI flags.

### Ignore file: `.hotreloadignore`

You can configure additional directories to ignore using a `.hotreloadignore` file in the project root.

Example:

```text
# ignore VCS and dependencies
.git
node_modules
vendor

# build artifacts
bin
dist
tmp
```

Rules:

- Each non-empty, non-comment line is treated as a directory name to ignore.
- Matching is done by directory base name (e.g. `node_modules` matches any `node_modules` folder).
- These entries are merged with built-in ignores like `.git`, `node_modules`, `vendor`, `bin`, `dist`, and hidden directories.

### How it works (architecture)

High-level flow:

```text
Filesystem
  → fsnotify watcher (recursive)
  → event filter (.go, templates, configs; ignores temp files)
  → debounce (coalesce rapid events)
  → orchestrator
       → build command (sh -c)
       → server process manager
```

- **Filesystem / watcher**:
  - Recursively watches subdirectories and dynamically adds new folders.
  - Skips ignored directories (.git, node_modules, vendor, bin, dist, hidden directories, plus anything in `.hotreloadignore`).
- **Event filter**:
  - Listens to `Write`, `Create`, `Rename`, and `Remove` events.
  - Ignores temporary editor files (`*.swp`, `*~`, `#file#`, dotfiles, etc.).
  - Focuses on `.go`, `.tmpl`, `.tpl`, `.html`, `.json`, `.yaml`, `.yml`, etc.
- **Debounce**:
  - Coalesces bursts of events into a single logical change using a timer (default `300ms`).
  - Avoids unnecessary rebuilds when editors emit multiple events per save.
- **Orchestrator**:
  - Triggers an initial build and server start on launch.
  - On each debounced change:
    - Stops the current server.
    - Runs the build command.
    - If the build succeeds, restarts the server.
  - Ensures only the latest change is built, even if changes come in during a build.
- **Server process manager**:
  - On Unix:
    - Starts the server in its own process group.
    - Sends `SIGINT` to the process group for graceful shutdown.
    - Escalates to `SIGKILL` if the server does not exit in time.
    - Cleans up child processes and frees resources.
  - Streams server `stdout` / `stderr` directly for real-time logging.


