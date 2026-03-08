package hotreload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Config contains runtime configuration for the hot reloader.
type Config struct {
	Root          string
	BuildCommand  string
	ExecCommand   string
	DebounceDelay time.Duration
	Logger        *slog.Logger
}

// Run starts the hot reload loop and blocks until the context is cancelled or a fatal error occurs.
func Run(ctx context.Context, cfg Config) error {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}

	if cfg.Root == "" {
		return errors.New("root must not be empty")
	}

	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}

	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("stat root: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("root must be a directory: %s", root)
	}

	if cfg.DebounceDelay <= 0 {
		cfg.DebounceDelay = 300 * time.Millisecond
	}

	logger := cfg.Logger.With("root", root)
	logger.Info("[HOTRELOAD] starting", "root", root)

	changeCh := make(chan struct{}, 1024)

	watcher, err := newRecursiveWatcher(ctx, root, logger, changeCh)
	if err != nil {
		return err
	}
	defer watcher.Close()

	orchestrator := &orchestrator{
		cfg:       cfg,
		logger:    logger,
		changeCh:  changeCh,
		debounced: make(chan struct{}, 1),
	}

	return orchestrator.run(ctx)
}

type orchestrator struct {
	cfg    Config
	logger *slog.Logger

	changeCh  <-chan struct{}
	debounced chan struct{}

	mu      sync.Mutex
	server  *serverProcess
	running bool
}

func (o *orchestrator) run(ctx context.Context) error {
	// Debounce goroutine: coalesce rapid events into a single debounced signal.
	go func() {
		var timer *time.Timer
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-o.changeCh:
				if !ok {
					return
				}
				if timer != nil {
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
				}
				timer = time.AfterFunc(o.cfg.DebounceDelay, func() {
					select {
					case o.debounced <- struct{}{}:
					default:
					}
				})
			}
		}
	}()

	// Initial build and run without waiting for a file change.
	o.logger.Info("[HOTRELOAD] performing initial build and run")
	if err := o.buildAndRun(ctx); err != nil {
		o.logger.Error("[BUILD] initial build failed", "err", err)
	}

	for {
		select {
		case <-ctx.Done():
			o.stopServer()
			return ctx.Err()
		case <-o.debounced:
			// Drain any queued debounced events.
		drain:
			for {
				select {
				case <-o.debounced:
					continue
				default:
					break drain
				}
			}

			o.logger.Info("[HOTRELOAD] change detected, rebuilding and restarting server")
			if err := o.buildAndRun(ctx); err != nil {
				o.logger.Error("[BUILD] rebuild failed", "err", err)
			}
		}
	}
}

func (o *orchestrator) buildAndRun(ctx context.Context) error {
	o.stopServer()

	if err := o.runBuild(ctx); err != nil {
		return err
	}

	return o.startServer(ctx)
}

func (o *orchestrator) runBuild(ctx context.Context) error {
	o.logger.Info("[BUILD] running build command", "cmd", o.cfg.BuildCommand)

	cmd := exec.CommandContext(ctx, "sh", "-c", o.cfg.BuildCommand)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build command failed: %w", err)
	}

	o.logger.Info("[SUCCESS] build succeeded")
	return nil
}

func (o *orchestrator) startServer(ctx context.Context) error {
	o.logger.Info("[SERVER] starting server", "cmd", o.cfg.ExecCommand)

	cmd := exec.CommandContext(ctx, "sh", "-c", o.cfg.ExecCommand)
	setProcessGroup(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	sp := newServerProcess(cmd, o.logger)

	o.mu.Lock()
	o.server = sp
	o.running = true
	o.mu.Unlock()

	return nil
}

func (o *orchestrator) stopServer() {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.server == nil {
		return
	}

	if err := o.server.Stop(); err != nil {
		o.logger.Warn("[SERVER] error stopping server", "err", err)
	}

	o.server = nil
	o.running = false
}

// newRecursiveWatcher sets up an fsnotify watcher for the root directory and all subdirectories.
func newRecursiveWatcher(ctx context.Context, root string, logger *slog.Logger, changeCh chan<- struct{}) (*fsnotify.Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create watcher: %w", err)
	}

	addDir := func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if shouldIgnoreDir(path) {
			return filepath.SkipDir
		}

		if err := w.Add(path); err != nil {
			logger.Warn("[WATCH] failed to watch directory", "path", path, "err", err)
		} else {
			logger.Debug("[WATCH] watching directory", "path", path)
		}
		return nil
	}

	if err := filepath.WalkDir(root, addDir); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("walk root: %w", err)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-w.Events:
				if !ok {
					return
				}

				// Handle newly created directories so we continue watching recursively.
				if event.Op&fsnotify.Create != 0 {
					info, err := os.Stat(event.Name)
					if err == nil && info.IsDir() && !shouldIgnoreDir(event.Name) {
						_ = filepath.WalkDir(event.Name, addDir)
						continue
					}
				}

				if isInterestingFileEvent(event) {
					select {
					case changeCh <- struct{}{}:
					default:
					}
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				logger.Warn("[WATCH] watcher error", "err", err)
			}
		}
	}()

	return w, nil
}

