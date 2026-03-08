//go:build !unix

package hotreload

import (
	"log/slog"
	"os/exec"
)

// serverProcess is a minimal wrapper for non-Unix platforms.
type serverProcess struct {
	cmd  *exec.Cmd
	log  *slog.Logger
}

func newServerProcess(cmd *exec.Cmd, logger *slog.Logger) *serverProcess {
	// On non-Unix platforms, we do not attempt process-group management.
	return &serverProcess{
		cmd: cmd,
		log: logger,
	}
}

func setProcessGroup(cmd *exec.Cmd) {
	// No-op on non-Unix platforms.
}

func (s *serverProcess) Stop() error {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	s.log.Info("stopping server process")
	return s.cmd.Process.Kill()
}

