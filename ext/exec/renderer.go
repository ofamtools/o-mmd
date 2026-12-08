// Package exec adapts the external o-mermaid renderer.
package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	osExec "os/exec"
	"strings"
	"time"

	"ofam.dev/o-mmd/subsystems/values"
)

const (
	defaultTimeout = 30 * time.Second
	processWait    = time.Second
	diagnosticCap  = 64 << 10
)

type Runner func(context.Context, string, []string, []byte) ([]byte, error)

type Renderer struct {
	lookup  func(string) (string, error)
	run     Runner
	timeout time.Duration
}

func New(lookup func(string) (string, error), run Runner, timeout time.Duration) Renderer {
	return Renderer{lookup: lookup, run: run, timeout: timeout}
}

func (r Renderer) Run(ctx context.Context, target values.Export, content []byte) error {
	format := strings.ToLower(strings.TrimSpace(target.Definition().Ref().ID()))
	switch format {
	case "svg", "png", "html":
	default:
		return fmt.Errorf("unsupported export format %q (expected svg, png, or html)", format)
	}
	path := target.Destination().Key()
	if strings.TrimSpace(path) == "" || path == "-" {
		return errors.New("export output path is required")
	}
	return r.execute(ctx, format, path, exportTheme(target.Definition()), content)
}

func (r Renderer) execute(ctx context.Context, format, path, theme string, content []byte) error {
	lookup := r.lookup
	if lookup == nil {
		lookup = osExec.LookPath
	}
	binary, err := lookup("o-mermaid")
	if err != nil {
		return fmt.Errorf("o-mermaid not found on PATH: %w", err)
	}
	run := r.run
	if run == nil {
		run = runCommand
	}
	timeout := r.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	output, err := run(ctx, binary, arguments(format, path, theme), content)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		err = errors.Join(ctx.Err(), err)
	}
	if message := strings.TrimSpace(string(output)); message != "" {
		return fmt.Errorf("o-mermaid %s failed: %w: %s", format, err, message)
	}
	return fmt.Errorf("o-mermaid %s failed: %w", format, err)
}

func exportTheme(definition values.Definition) string {
	for _, prop := range definition.Properties() {
		if prop.Key() == "theme" {
			theme, _ := prop.Value().(string)
			return strings.TrimSpace(theme)
		}
	}
	return ""
}

func arguments(format, path, theme string) []string {
	args := []string{format, "--input", "-", "--output", path}
	if theme != "" {
		args = append(args, "--theme", theme)
	}
	return append(args, "--force")
}

func runCommand(ctx context.Context, binary string, args []string, content []byte) ([]byte, error) {
	command := osExec.CommandContext(ctx, binary, args...)
	command.Stdin = bytes.NewReader(content)
	command.WaitDelay = processWait
	var output processOutput
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.Bytes(), err
}

// processOutput captures the first diagnosticCap bytes while draining all output.
type processOutput struct{ buffer bytes.Buffer }

func (o *processOutput) Write(data []byte) (int, error) {
	count := min(len(data), diagnosticCap-o.buffer.Len())
	_, _ = o.buffer.Write(data[:count])
	return len(data), nil
}

func (o *processOutput) Bytes() []byte { return o.buffer.Bytes() }
