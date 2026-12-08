package catalog

import (
	"fmt"
	"slices"

	"ofam.dev/oden"
)

type cliCommand struct {
	key    string
	parent string
	native oden.Command
}

func newCLICommand(key, parent string, native oden.Command) cliCommand {
	return cliCommand{key: key, parent: parent, native: native}
}

func (c cliCommand) id() string       { return c.key }
func (c cliCommand) parentID() string { return c.parent }

func (n *nativeConfig) prepareCLI(d Definitions) error {
	for _, entry := range d.ByKind("cli-command") {
		var command oden.Command
		if err := decode(entry, &command); err != nil {
			return err
		}
		parent, _ := propertyMap(entry)["parent"].(string)
		n.cli = append(n.cli, newCLICommand(entry.Ref().ID(), parent, command))
	}
	return n.checkCLI()
}

func (n nativeConfig) checkCLI() error {
	bases := make(map[string]string, len(n.cli))
	names := make(map[[2]string]bool)
	for _, entry := range n.cli {
		command := entry.command(nil)
		name := [2]string{entry.parentID(), command.Name}
		if command.Name == "" || names[name] {
			return fmt.Errorf("cli command %q has an empty or duplicate name", entry.id())
		}
		names[name] = true
		bases[entry.id()] = entry.parentID()
		flags := make(map[string]bool)
		for _, param := range command.Parameters {
			if param.Name == "" || flags[param.Name] {
				return fmt.Errorf("cli command %q has an empty or duplicate parameter", entry.id())
			}
			flags[param.Name] = true
		}
	}
	for _, entry := range n.cli {
		if err := checkModeChain(entry.id(), bases); err != nil {
			return fmt.Errorf("cli command hierarchy: %w", err)
		}
	}
	return nil
}

func (c cliCommand) command(handlers map[string]oden.Handler) oden.Command {
	command := c.native
	command.Aliases = slices.Clone(command.Aliases)
	command.Parameters = cloneParameters(command.Parameters)
	command.Handle = handlers[c.key]
	return command
}

func cloneParameters(params []oden.Parameter) []oden.Parameter {
	out := slices.Clone(params)
	for i := range out {
		out[i].Enum = slices.Clone(out[i].Enum)
		out[i].Choices = slices.Clone(out[i].Choices)
	}
	return out
}

// CLICommands returns Oden's command tree, optionally binding the host's
// handlers by catalog ID (for example, "node.set").
func (d Definitions) CLICommands(handlers ...map[string]oden.Handler) []oden.Command {
	var functions map[string]oden.Handler
	if len(handlers) > 0 {
		functions = handlers[0]
	}
	return d.native.cliChildren("", functions)
}

func (n nativeConfig) cliChildren(parent string, handlers map[string]oden.Handler) []oden.Command {
	var out []oden.Command
	for _, entry := range n.cli {
		if entry.parentID() != parent {
			continue
		}
		command := entry.command(handlers)
		command.Children = n.cliChildren(entry.id(), handlers)
		out = append(out, command)
	}
	return out
}

// CLIParameters provides the exact flags declared on a command or positional
// default invocation.
func (d Definitions) CLIParameters(key string) []oden.Parameter {
	if parameters, found := d.native.cliParameters(key); found {
		return parameters
	}
	entry, ok := d.Lookup(rootRef("cli-default", key))
	if !ok {
		return nil
	}
	var parameters []oden.Parameter
	if raw, ok := findProperty(entry, "parameters"); ok {
		_ = decodeValue(entry.Ref(), raw.Value(), &parameters)
	}
	return parameters
}

func (n nativeConfig) cliParameters(key string) ([]oden.Parameter, bool) {
	for _, entry := range n.cli {
		if entry.id() == key {
			return entry.command(nil).Parameters, true
		}
	}
	return nil, false
}

// CLIParseParameters applies declared differences between the help synopsis
// and invocation, such as allowing an empty value for an editable property.
func (d Definitions) CLIParseParameters(key string) []oden.Parameter {
	parameters := d.CLIParameters(key)
	entry, ok := d.Lookup(rootRef("cli-command", key))
	if !ok {
		return parameters
	}
	var optional []string
	if raw, ok := findProperty(entry, "parseOptional"); ok {
		_ = decodeValue(entry.Ref(), raw.Value(), &optional)
	}
	for i := range parameters {
		if slices.Contains(optional, parameters[i].Name) {
			parameters[i].Required = false
		}
	}
	return parameters
}
