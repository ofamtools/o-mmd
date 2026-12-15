package main

import (
	"context"
	"fmt"
	"os"

	"ofam.dev/oden"
)

func main() {
	home, err := os.UserHomeDir()
	override, xdg := os.Getenv("OMMD_CONFIG_DIR"), os.Getenv("XDG_CONFIG_HOME")
	if err != nil && override == "" && xdg == "" {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	configDir := configDirectory(override, xdg, home)
	app, err := newCLI(configDir, os.Args[1:], oden.WithStdio(os.Stdin, os.Stdout, os.Stderr))
	if err == nil {
		err = app.Run(context.Background())
	}
	if err != nil {
		if err.Error() != "" {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(oden.ExitCode(err))
	}
}
