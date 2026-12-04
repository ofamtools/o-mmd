package ommd_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ofam.dev/ochazuke/config"
)

var bannedFilenamePattern = regexp.MustCompile(`^(wave|phase|sprint|milestone)[0-9_.-]`)

func walkGoFiles(t *testing.T, root string, fn func(rel string, info fs.FileInfo)) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		rel, _ := filepath.Rel(root, path)
		fn(filepath.ToSlash(rel), info)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}

func TestDomainFilenames(t *testing.T) {
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		base := strings.ToLower(filepath.Base(rel))
		if bannedFilenamePattern.MatchString(base) {
			t.Errorf("non-domain filename %q: name files after their domain module", rel)
		}
	})
}

func TestNoGodFiles(t *testing.T) {
	const maxLines = 1000
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		if strings.HasSuffix(rel, "_test.go") {
			return
		}
		b, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		lines := strings.Count(string(b), "\n") + 1
		if lines >= maxLines {
			t.Errorf("%s has %d lines (limit < %d)", rel, lines, maxLines)
		}
	})
}

func TestDependencyBoundaries(t *testing.T) {
	allowed := map[string][]string{
		"domain": {}, // stdlib only
		"canvas": {"ofam.dev/ochazuke/buffer", "ofam.dev/ochazuke/ui"},
		"codec":  {"ofam.dev/o-mmd/domain", "ofam.dev/ochazuke/config"},
	}
	fset := token.NewFileSet()
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		if strings.HasSuffix(rel, "_test.go") {
			return
		}
		parts := strings.Split(rel, "/")
		if len(parts) < 2 {
			return
		}
		layer := parts[0]
		allowList, checked := allowed[layer]
		if !checked {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if !strings.Contains(path, ".") {
				continue // Go standard library
			}
			ok := false
			for _, prefix := range allowList {
				if path == prefix || strings.HasPrefix(path, prefix+"/") {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("%s (%s layer) imports forbidden package %q", rel, layer, path)
			}
		}
	})
}

func TestCanvasDomainPurity(t *testing.T) {
	banned := []string{"mermaid", "mmd", "subgraph", "classdef", "flowchart", "c4"}
	fset := token.NewFileSet()
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		if !strings.HasPrefix(rel, "canvas/") || strings.HasSuffix(rel, "_test.go") {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || !id.IsExported() {
				return true
			}
			lower := strings.ToLower(id.Name)
			for _, word := range banned {
				if strings.Contains(lower, word) {
					t.Errorf("canvas exported identifier %q in %s leaks domain term %q", id.Name, rel, word)
				}
			}
			return true
		})
	})
}

func TestNoHidingOrExclusionProps(t *testing.T) {
	bannedPrefixes := []string{"FormHidden", "Hidden", "OmitFrom", "HideIn", "SkipIn", "InternalOnly"}
	fset := token.NewFileSet()
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		if strings.HasSuffix(rel, "_test.go") {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				for _, name := range field.Names {
					for _, prefix := range bannedPrefixes {
						if strings.HasPrefix(name.Name, prefix) {
							t.Errorf("%s defines hiding/exclusion struct field %q", rel, name.Name)
						}
					}
				}
			}
			return true
		})
	})
}

func TestNoCustomModals(t *testing.T) {
	fset := token.NewFileSet()
	walkGoFiles(t, ".", func(rel string, _ fs.FileInfo) {
		if strings.HasSuffix(rel, "_test.go") {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range f.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "ofam.dev/ochazuke/widgets/modal" {
				t.Errorf("%s imports widgets/modal: use Ochazuke's single reusable ui.KindOverlay instead", rel)
			}
		}
	})
}

func TestConfigInvariants(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return err
		}
		base := filepath.Base(path)
		if base == "modes.json" {
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			var modes []struct {
				Name string `json:"name"`
				Base string `json:"base"`
			}
			if uerr := json.Unmarshal(config.StripJSONC(b), &modes); uerr != nil {
				t.Errorf("parse %s: %v", path, uerr)
				return nil
			}
			for _, m := range modes {
				if strings.Contains(strings.ToLower(m.Name), "modal") && m.Base == "normal" {
					t.Errorf("%s: modal mode %q must not inherit base \"normal\"", path, m.Name)
				}
			}
		}
		if base == "bindings.json" {
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			var rows []struct {
				Keys    []string `json:"keys"`
				Command string   `json:"command"`
				When    string   `json:"when"`
			}
			if uerr := json.Unmarshal(config.StripJSONC(b), &rows); uerr != nil {
				t.Errorf("parse %s: %v", path, uerr)
				return nil
			}
			for _, row := range rows {
				for _, k := range row.Keys {
					norm := strings.TrimSpace(k)
					if norm == "[" || norm == "]" || norm == "g [" || norm == "g ]" {
						if row.Command != "page.prev" && row.Command != "page.next" {
							t.Errorf("%s: key %q is reserved for page.prev/page.next, got %q", path, k, row.Command)
						}
					}
				}
				for _, bad := range []string{"!facts.column", "!facts.readOnly", "!facts.immutable", "!facts.system"} {
					if strings.Contains(row.When, bad) {
						t.Errorf("%s: forbidden category exclusion guard %q", path, bad)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk configs: %v", err)
	}
}
