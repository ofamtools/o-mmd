package main

import (
	"bytes"
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/oden"
)

func (h cliHost) export(i invocation) error {
	doc := h.documents(i)
	buffer, err := h.open(doc, i, false)
	if err != nil {
		return err
	}

	args := i.parsed()
	kind := strings.ToLower(strings.TrimSpace(args.String("kind")))
	output := strings.TrimSpace(args.String("output"))
	destination := values.NewLocation("file", output, "")
	if output == "" || output == "-" {
		destination = values.NewLocation("stdout", "", "")
	}
	target, err := h.definitions.Export(kind, i.path(), destination,
		values.NewProperty("depth", args.Int("depth"), ""),
		values.NewProperty("theme", args.String("theme"), ""),
	)
	if err != nil {
		return err
	}
	delivery, err := doc.Export(buffer, target)
	if err != nil || destination.Kind() == "stdout" {
		return err
	}
	return i.reportDelivery(output, delivery)
}

func (i invocation) reportDelivery(output string, delivery values.Delivery) error {
	format := delivery.Format()
	for _, property := range format.Definition().Properties() {
		if property.Key() == "cliResponse" && property.Value() == "asset" {
			return i.ctx.WriteJSON(newAssetResult(output, format.Key(), delivery.ByteCount()))
		}
	}
	return i.ctx.WriteJSON(map[string]any{
		"ok": true, "kind": format.Key(), "path": output, "bytes": delivery.ByteCount(),
	})
}

type assetResult struct {
	path   string
	format string
	bytes  int64
}

func newAssetResult(path, format string, bytes int64) assetResult {
	return assetResult{path: path, format: format, bytes: bytes}
}

func (r assetResult) MarshalJSON() ([]byte, error) {
	var output bytes.Buffer
	output.WriteString(`{"Path":`)
	if err := oden.WriteJSON(&output, r.path); err != nil {
		return nil, err
	}
	output.WriteString(`,"Format":`)
	if err := oden.WriteJSON(&output, r.format); err != nil {
		return nil, err
	}
	fmt.Fprintf(&output, `,"Bytes":%d}`, r.bytes)
	return output.Bytes(), nil
}
