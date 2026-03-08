package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/ajdeevs/goHotReloader/internal/hotreload"
	"github.com/spf13/cobra"
)

var (
	rootFlag     string
	buildFlag    string
	execFlag     string
	debounceFlag time.Duration
)

var rootCmd = &cobra.Command{
	Use:   "hotreload",
	Short: "Watch a Go project and hot-reload the server on changes.",
	RunE: func(cmd *cobra.Command, args []string) error {
		logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}))

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory: %w", err)
		}

		// Load optional ignore file from the current working directory.
		ignorePath := filepath.Join(wd, ".hotreloadignore")
		if err := hotreload.LoadIgnoreFile(ignorePath, logger); err != nil {
			logger.Warn("[HOTRELOAD] failed to load .hotreloadignore", "err", err)
		}

		// Load optional config file from the current working directory.
		configPath := filepath.Join(wd, ".hotreload.toml")
		fileCfg, err := hotreload.LoadFileConfig(configPath, logger)
		if err != nil {
			return err
		}

		cfg := hotreload.Config{
			Root:          rootFlag,
			BuildCommand:  buildFlag,
			ExecCommand:   execFlag,
			DebounceDelay: debounceFlag,
			Logger:        logger,
		}

		// Apply config file values only for flags the user did not set explicitly.
		if fileCfg != nil {
			if !cmd.Flags().Changed("root") && fileCfg.Root != "" {
				cfg.Root = fileCfg.Root
			}
			if !cmd.Flags().Changed("build") && fileCfg.Build != "" {
				cfg.BuildCommand = fileCfg.Build
			}
			if !cmd.Flags().Changed("exec") && fileCfg.Exec != "" {
				cfg.ExecCommand = fileCfg.Exec
			}
			if !cmd.Flags().Changed("debounce") && fileCfg.Debounce != "" {
				d, err := time.ParseDuration(fileCfg.Debounce)
				if err != nil {
					return fmt.Errorf("invalid debounce duration in .hotreload.toml: %w", err)
				}
				cfg.DebounceDelay = d
			}
		}

		if cfg.BuildCommand == "" || cfg.ExecCommand == "" {
			return errors.New("build and exec must be provided via flags or .hotreload.toml")
		}

		if err := hotreload.Run(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("[HOTRELOAD] terminated with error", "err", err)
			return err
		}

		return nil
	},
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&rootFlag, "root", ".", "project root directory to watch for changes")
	rootCmd.PersistentFlags().StringVar(&buildFlag, "build", "", "build command to run on changes")
	rootCmd.PersistentFlags().StringVar(&execFlag, "exec", "", "command to run the built server")
	rootCmd.PersistentFlags().DurationVar(&debounceFlag, "debounce", 300*time.Millisecond, "debounce interval for file change events")
}

