package main

import (
	"context"
	"fmt"
	"os"

	"ofam.dev/oden"
)

func main() {
	app := newCLI(os.Args[1:])
	if err := app.Run(context.Background()); err != nil {
		if err.Error() != "" {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(oden.ExitCode(err))
	}
}
