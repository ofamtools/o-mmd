package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/oden"
)

//go:embed commands.json
var commandRoutes []byte

const binaryName = "o-mmd"

// commandRoute carries the host routing properties of an admitted catalog row.
type commandRoute map[string]any

func (r commandRoute) text(key string) string {
	value, _ := r[key].(string)
	return value
}

func (r commandRoute) enabled(key string) bool {
	value, _ := r[key].(bool)
	return value
}

func (r commandRoute) object(key string) commandRoute {
	value, _ := r[key].(map[string]any)
	return value
}

type cliHost struct {
	catalog     *catalog.Catalog
	definitions catalog.Definitions
	grammar     values.Definitions
	origin      values.Location
}

func configDirectory(override, xdg, home string) string {
	if override != "" {
		return override
	}
	if xdg != "" {
		return filepath.Join(xdg, binaryName)
	}
	return filepath.Join(home, ".config", binaryName)
}

func newCLI(configDir string, args []string, opts ...oden.Option) (*oden.App, error) {
	source := catalog.NewConfigured(values.NewLocation("dir", configDir, ""), catalog.Adapters{}, commandRoutes)
	definitions, err := source.Load()
	if err != nil {
		return nil, err
	}
	host := newCLIHost(source, definitions)
	root := values.NewRef("cli-default", "default", values.Path{})
	var rootRoute commandRoute
	if err := definitions.Decode(root, &rootRoute); err != nil {
		return nil, err
	}
	var help commandRoute
	if err := definitions.Decode(values.NewRef("help", "cli", values.Path{}), &help); err != nil {
		return nil, err
	}
	runDefault, err := host.bind(root.ID(), rootRoute)
	if err != nil {
		return nil, err
	}

	var cli *oden.App
	base := []oden.Option{
		oden.WithBuiltins(),
		oden.WithDefault(func(ctx context.Context, rest []string) error {
			return runDefault(&oden.Ctx{
				Context: ctx, App: cli, Name: binaryName, Args: rest,
				Stdin: cli.Stdin, Stdout: cli.Stdout, Stderr: cli.Stderr,
			})
		}),
	}
	cli = oden.New(binaryName, args, append(base, opts...)...)
	cli.HelpText = help.text("text")
	handlers, err := host.handlers()
	if err != nil {
		return nil, err
	}
	cli.Add(definitions.CLICommands(handlers)...)
	return cli, nil
}

func newCLIHost(source *catalog.Catalog, definitions catalog.Definitions) cliHost {
	return cliHost{catalog: source, definitions: definitions, grammar: definitions.Values()}
}

func (h cliHost) handlers() (map[string]oden.Handler, error) {
	handlers := map[string]oden.Handler{}
	for _, entry := range h.definitions.ByKind("cli-command") {
		ref := entry.Ref()
		var descriptor commandRoute
		if err := h.definitions.Decode(ref, &descriptor); err != nil {
			return nil, err
		}
		if descriptor.text("route") == "" {
			// Oden dispatches children before calling a group's handler.
			handlers[ref.ID()] = func(*oden.Ctx) error {
				return fmt.Errorf("CLI command %q has no route", ref.ID())
			}
			continue
		}
		handler, err := h.bind(ref.ID(), descriptor)
		if err != nil {
			return nil, err
		}
		handlers[ref.ID()] = handler
	}
	return handlers, nil
}

func (h cliHost) bind(key string, descriptor commandRoute) (oden.Handler, error) {
	route := descriptor.text("route")
	if route == "version" {
		return printVersion, nil
	}
	if route == "change" && descriptor.object("change") == nil {
		return nil, fmt.Errorf("CLI command %q has no change descriptor", key)
	}
	routes := map[string]func(invocation) error{
		"live":      h.live,
		"smoke":     h.smoke,
		"workspace": h.headless,
		"change":    h.change,
		"export":    h.export,
	}
	run, ok := routes[route]
	if !ok {
		return nil, fmt.Errorf("CLI command %q has unknown route %q", key, route)
	}
	params := h.definitions.CLIParseParameters(key)
	return func(c *oden.Ctx) error {
		args, err := oden.ParseFlags(c.Args, params)
		if err != nil {
			return &oden.ExitError{Code: 2, Err: err}
		}
		if descriptor.enabled("requireFile") && args.Arg(0, "") == "" {
			return c.Usage(descriptor.text("usage"))
		}
		return run(newInvocation(c, args, params, descriptor))
	}, nil
}

type invocation struct {
	ctx        *oden.Ctx
	args       oden.Parsed
	params     []oden.Parameter
	descriptor commandRoute
}

func newInvocation(ctx *oden.Ctx, args oden.Parsed, params []oden.Parameter, descriptor commandRoute) invocation {
	return invocation{ctx: ctx, args: args, params: params, descriptor: descriptor}
}

func (i invocation) command() *oden.Ctx       { return i.ctx }
func (i invocation) context() context.Context { return i.ctx.Context }
func (i invocation) stdin() io.Reader         { return i.ctx.Stdin }
func (i invocation) stdout() io.Writer        { return i.ctx.Stdout }
func (i invocation) stderr() io.Writer        { return i.ctx.Stderr }
func (i invocation) parsed() oden.Parsed      { return i.args }
func (i invocation) route() commandRoute      { return i.descriptor }
func (i invocation) file() string             { return i.args.Arg(0, "") }

func (i invocation) path() values.Path {
	var path values.Path
	raw := strings.Trim(strings.TrimSpace(i.args.String("path")), "/")
	if raw == "__root__" {
		return path
	}
	for _, part := range strings.Split(raw, "/") {
		if id := strings.TrimSpace(part); id != "" {
			path = path.Child(values.NewSegment(values.NewRef("node", id, path)))
		}
	}
	return path
}

func printVersion(c *oden.Ctx) error {
	return c.Printf("o-mmd %s (commit %s, built %s)\n", Version, Commit, Date)
}
