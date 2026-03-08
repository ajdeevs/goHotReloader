package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Generate a default .hotreload.toml in the current directory.",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := filepath.Join(".", ".hotreload.toml")

			if _, err := os.Stat(path); err == nil {
				return fmt.Errorf(".hotreload.toml already exists in the current directory")
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("check .hotreload.toml: %w", err)
			}

			content := `root = "./"
build = "go build -o ./bin/server ./cmd/server"
exec = "./bin/server"
debounce = "300ms"
`
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				return fmt.Errorf("write .hotreload.toml: %w", err)
			}

			fmt.Println("Created .hotreload.toml")
			return nil
		},
	}
}

func init() {
	rootCmd.AddCommand(newInitCmd())
}

