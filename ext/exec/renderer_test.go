package exec

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestRendererInvocation(t *testing.T) {
	t.Run("fixed process and literal argument vector", func(t *testing.T) {
		const output = "a ; $(literal).svg"
		lookup := func(name string) (string, error) {
			if name != "o-mermaid" {
				t.Fatalf("unexpected executable lookup: %q", name)
			}
			return "/usr/bin/o-mermaid", nil
		}
		runner := func(ctx context.Context, binary string, args []string, content []byte) ([]byte, error) {
			want := []string{"svg", "--input", "-", "--output", output, "--theme", "night", "--force"}
			if binary != "/usr/bin/o-mermaid" || !slices.Equal(args, want) || string(content) != "flowchart TD\n" {
				t.Fatalf("renderer got %q %q with stdin %q", binary, args, content)
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("renderer must run with a deadline")
			}
			return []byte("diagnostic\n"), errors.New("failed")
		}
		renderer := New(lookup, runner, time.Second)
		err := renderer.Run(context.Background(), imageTarget(output), []byte("flowchart TD\n"))
		if err == nil || err.Error() != "o-mermaid svg failed: failed: diagnostic" {
			t.Fatalf("unexpected command diagnostic: %v", err)
		}
	})

	t.Run("bounded execution", func(t *testing.T) {
		renderer := New(
			func(string) (string, error) { return "/usr/bin/o-mermaid", nil },
			func(ctx context.Context, _ string, _ []string, _ []byte) ([]byte, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
			5*time.Millisecond,
		)
		err := renderer.Run(context.Background(), imageTarget("diagram.svg"), nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline error, got %v", err)
		}
	})
}

func TestRendererDiagnosticCap(t *testing.T) {
	var output processOutput
	input := strings.Repeat("x", diagnosticCap*2)
	if n, err := output.Write([]byte(input)); err != nil || n != len(input) || len(output.Bytes()) != diagnosticCap {
		t.Fatalf("bounded diagnostic write: accepted %d, retained %d, error %v", n, len(output.Bytes()), err)
	}
}

func imageTarget(path string) values.Export {
	definition := values.NewDefinition(values.NewRef("delivery", "svg", values.Path{}),
		[]values.Property{values.NewProperty("theme", " night ", "")})
	return values.NewExport("o-mermaid", values.Path{}, values.NewLocation("file", path, ""), definition)
}
