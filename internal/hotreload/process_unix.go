//go:build unix

package hotreload

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// serverProcess wraps a running server command and allows for coordinated shutdown.
type serverProcess struct {
	cmd   *exec.Cmd
	log   *slog.Logger
	done  chan struct{}
	once  bool
}

func newServerProcess(cmd *exec.Cmd, logger *slog.Logger) *serverProcess {
	sp := &serverProcess{
		cmd:  cmd,
		log:  logger,
		done: make(chan struct{}),
	}

	go func() {
		err := cmd.Wait()
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			logger.Warn("server process exited with error", "err", err)
		} else {
			logger.Info("server process exited")
		}
		close(sp.done)
	}()

	return sp
}

// setProcessGroup ensures the command runs in its own process group so we can
// terminate the server and all of its children.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

// Stop attempts a graceful shutdown first, then escalates if needed.
func (s *serverProcess) Stop() error {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return nil
	}

	select {
	case <-s.done:
		// Already exited.
		return nil
	default:
	}

	pgid, err := syscall.Getpgid(s.cmd.Process.Pid)
	if err != nil {
		return fmt.Errorf("get pgid: %w", err)
	}

	s.log.Info("[SERVER] stopping server process group", "pgid", pgid)

	// Try graceful shutdown first.
	if err := syscall.Kill(-pgid, syscall.SIGINT); err != nil && !errors.Is(err, os.ErrProcessDone) {
		s.log.Warn("[SERVER] failed to send SIGINT to server", "err", err)
	}

	select {
	case <-s.done:
		return nil
	case <-time.After(5 * time.Second):
	}

	s.log.Warn("[SERVER] server did not exit gracefully, sending SIGKILL")
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill server: %w", err)
	}

	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		s.log.Warn("[SERVER] server process did not report exit after SIGKILL")
	}

	return nil
}

