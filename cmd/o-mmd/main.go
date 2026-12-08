package main

import (
	"context"
	"fmt"
	"os"

	"ofam.dev/oden"
)

func main() {
	app, err := newCLI(os.Args[1:], oden.WithStdio(os.Stdin, os.Stdout, os.Stderr))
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
