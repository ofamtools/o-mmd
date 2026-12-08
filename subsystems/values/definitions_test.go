package values_test

import (
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestDeliveryWithByteCount(t *testing.T) {
	location := values.NewLocation("file", "/output.mmd", "./output.mmd")
	format := values.NewFormat("mermaid", values.Definition{})
	diagnostic := values.NewDiagnostic("warning", values.Span{}, "check")
	original := values.NewDelivery(location, format, []values.Diagnostic{diagnostic})

	const count int64 = 1<<32 + 3
	counted := original.WithByteCount(count)
	if got := counted.ByteCount(); got != count {
		t.Errorf("updated byte count = %d, want %d", got, count)
	}
	if got := original.ByteCount(); got != 0 {
		t.Errorf("original byte count = %d, want 0", got)
	}
	if counted.Location() != location || counted.Format().Key() != format.Key() {
		t.Error("updated delivery lost its location or format")
	}
	if got := counted.Diagnostics(); len(got) != 1 || got[0] != diagnostic {
		t.Errorf("updated diagnostics = %v, want %v", got, diagnostic)
	}
}
