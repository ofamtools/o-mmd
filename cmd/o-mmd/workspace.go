package main

import (
	"errors"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/o-mmd/subsystems/workspace"
	"ofam.dev/oden"
)

func (h cliHost) live(i invocation) error {
	args := i.parsed()
	if args.Bool("smoke") {
		return h.smoke(i)
	}
	launch := i.launch().WithView(args.String("theme"), args.Bool("split"), args.Bool("outline"))
	return h.runWorkspace(i, launch, true)
}

func (h cliHost) smoke(i invocation) error {
	args := i.parsed()
	size := values.Size{Width: args.Int("width"), Height: args.Int("height")}
	return h.runWorkspace(i, i.launch().WithSmoke(size, args.Bool("dump")), true)
}

func (h cliHost) headless(i invocation) error {
	event := values.NewEvent(i.route().text("action"), values.Ref{}, i.arguments())
	launch := i.launch().WithCommand(event).WithCommandWriter(i.command())
	err := h.runWorkspace(i, launch, false)
	if errors.Is(err, workspace.ErrInvalidDocument) {
		return &oden.ExitError{Code: 1}
	}
	return err
}

func (h cliHost) runWorkspace(i invocation, launch workspace.Launch, interactive bool) error {
	buffer, err := h.open(h.documents(i), i, interactive)
	if err != nil {
		return err
	}
	session := workspace.NewSession(buffer, h.definitions).WithLaunch(launch).WithCatalog(h.catalog)
	return workspace.New(h.origin).Open(i.context(), session)
}

func (i invocation) launch() workspace.Launch {
	return workspace.NewLaunch(i.stdin(), i.stdout()).WithErrorOutput(i.stderr())
}

func (i invocation) arguments() []values.Property {
	format := "json"
	if i.args.Has("format") || i.args.Has("json") {
		format = i.args.Format()
	}
	arguments := []values.Property{
		values.NewProperty("file", i.file(), ""),
		values.NewProperty("format", format, ""),
	}
	for _, param := range i.params {
		arguments = append(arguments, values.NewProperty(param.Name, i.argument(param), ""))
	}
	return arguments
}

func (i invocation) argument(param oden.Parameter) any {
	if param.Repeatable || param.Type == "list" {
		return i.args.Strings(param.Name)
	}
	if param.Name == "path" {
		return i.path()
	}
	switch param.Type {
	case "int":
		return i.args.Int(param.Name)
	case "bool":
		return i.args.Bool(param.Name)
	case "float":
		return i.args.Float(param.Name)
	default:
		return i.args.String(param.Name)
	}
}
