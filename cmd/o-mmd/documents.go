package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/oden"
)

func (h cliHost) documents(i invocation) *documents.Documents {
	return documents.NewWithStreams(h.origin, i.stdin(), i.stdout())
}

func (h cliHost) open(doc *documents.Documents, i invocation, interactive bool) (*documents.Buffer, error) {
	file := i.file()
	location := values.NewLocation("file", file, "")
	if file == "" || (!interactive && !i.route().enabled("literalFile") && strings.TrimSpace(file) == "") {
		location = values.NewLocation("scratch", "default", "")
	}
	buffer, err := doc.Open(location, h.grammar)
	if interactive && location.Kind() == "file" && errors.Is(err, fs.ErrNotExist) {
		// Qualify relative names to request a prospective file location.
		if !filepath.IsAbs(file) {
			file = "." + string(filepath.Separator) + file
		}
		return doc.Open(values.NewLocation("scratch", file, ""), h.grammar)
	}
	if err != nil || i.route().enabled("acceptDiagnostics") {
		return buffer, err
	}
	if err := parseError(i.file(), buffer.Snapshot().Diagnostics()); err != nil {
		return nil, err
	}
	return buffer, nil
}

func parseError(file string, diagnostics []values.Diagnostic) error {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity() == "error" {
			position := diagnostic.Span().Start()
			return fmt.Errorf("parse %s L%d:%d: %s", file, position.Y, position.X, diagnostic.Message())
		}
	}
	return nil
}

func (h cliHost) change(i invocation) error {
	route := i.route().object("change")
	doc := h.documents(i)
	buffer, err := h.open(doc, i, false)
	if err != nil {
		return err
	}

	target := values.NewRef(route.text("kind"), i.parsed().String(route.text("target")), i.path())
	op := route.text("op")
	payload := map[string]any{"ok": true, "op": op, "file": i.file()}
	properties, err := changeProperties(route, i.parsed(), payload)
	if err != nil {
		return err
	}
	revision, err := buffer.Apply(values.NewChange(route.text("verb"), target, properties))
	if err != nil {
		return err
	}
	if err := doc.Save(buffer, values.NewLocation("file", i.file(), "")); err != nil {
		return err
	}

	if route.enabled("resolvedTarget") {
		target = revision.Transfer().Ref(target)
	}
	payload["target"] = target.ID()
	if route.enabled("summary") {
		payload["summary"] = strings.ReplaceAll(op, "-", " ") + " " + target.ID()
	}
	echo := route.object("echo")
	for key := range echo {
		payload[key] = i.parsed().String(echo.text(key))
	}
	return i.command().WriteJSON(payload)
}

func changeProperties(route commandRoute, args oden.Parsed, payload map[string]any) ([]values.Property, error) {
	fields, _ := route["fields"].([]any)
	properties := make([]values.Property, 0, len(fields))
	for _, raw := range fields {
		data, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("CLI change %q has an invalid field mapping", route.text("op"))
		}
		field := commandRoute(data)
		key := field.text("key")
		if keyArg := field.text("keyArg"); keyArg != "" {
			key = args.String(keyArg)
		}
		value := fieldValue(field, args)
		properties = append(properties, values.NewProperty(key, value, ""))
		if name := field.text("echo"); name != "" {
			payload[name] = value
		}
	}
	return properties, nil
}

func fieldValue(field commandRoute, args oden.Parsed) any {
	value := args.String(field.text("arg"))
	if value == "" {
		value = args.String(field.text("fallback"))
	}
	if !field.enabled("commaSeparated") {
		return value
	}
	var items []string
	for _, part := range strings.Split(value, ",") {
		if item := strings.TrimSpace(part); item != "" {
			items = append(items, item)
		}
	}
	return items
}
