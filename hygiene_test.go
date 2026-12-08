package ommd_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"iter"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ofam.dev/ochazuke/config"
)

var bannedFilenamePattern = regexp.MustCompile(`^(wave|phase|sprint|milestone)[0-9_.-]`)

func walkRepository(root string, visit func(string) error) error {
	return filepath.WalkDir(root, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if filename != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		return visit(filepath.ToSlash(rel))
	})
}

func TestDomainFilenames(t *testing.T) {
	err := walkRepository(".", func(file string) error {
		if strings.HasSuffix(file, ".go") && bannedFilenamePattern.MatchString(strings.ToLower(path.Base(file))) {
			t.Errorf("non-domain filename %q: name files after their domain responsibility", file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func physicalLines(source []byte) int {
	lines := bytes.Count(source, []byte{'\n'})
	if len(source) > 0 && source[len(source)-1] != '\n' {
		lines++
	}
	return lines
}

func TestNoGodFiles(t *testing.T) {
	for _, file := range readGateSources(t).files {
		source, err := os.ReadFile(file.path)
		if err != nil {
			t.Fatal(err)
		}
		if lines := physicalLines(source); lines >= 1000 {
			t.Errorf("%s: %d physical lines, limit < 1000", file.path, lines)
		}
	}
}

func TestCanvasDomainPurity(t *testing.T) {
	banned := []string{"mermaid", "mmd", "subgraph", "classdef", "flowchart", "c4"}
	sources := readGateSources(t)
	for _, file := range sources.files {
		dir := path.Dir(file.path)
		if dir != "canvas" && dir != peerDirectory("canvas") {
			continue
		}
		ast.Inspect(file.syntax, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || !id.IsExported() {
				return true
			}
			for _, word := range banned {
				if strings.Contains(strings.ToLower(id.Name), word) {
					t.Errorf("%s: canvas identifier %q leaks domain term %q", sources.fset.Position(id.Pos()), id.Name, word)
				}
			}
			return true
		})
	}
}

var forbiddenPropertyGuard = regexp.MustCompile(`\bfacts\s*(?:\.\s*(?:column|read_?only|immutable|system)\b|\[\s*["'](?:column|read_?only|immutable|system)["']\s*\])`)
var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

func exclusionKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
	switch normalized {
	case "hidden", "formhidden", "internalonly", "readonly", "immutable":
		return true
	}
	for _, prefix := range []string{"formhidden", "hidden", "omitfrom", "hidein", "skipin", "internalonly"} {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}

func TestNoHidingOrExclusionProps(t *testing.T) {
	sources := readGateSources(t)
	for _, file := range sources.files {
		ast.Inspect(file.syntax, func(node ast.Node) bool {
			if message := goExclusionViolation(node); message != "" {
				t.Errorf("%s: %s", sources.fset.PositionFor(node.Pos(), false), message)
			}
			return true
		})
	}
}

func goExclusionViolation(node ast.Node) string {
	switch node := node.(type) {
	case *ast.Field:
		for _, field := range node.Names {
			if exclusionKey(field.Name) {
				return "forbidden hiding or read-only field " + field.Name
			}
		}
		if node.Tag != nil {
			// Struct tags can rename a policy field even when its Go name is benign.
			tag, _ := strconv.Unquote(node.Tag.Value)
			if matches := jsonTag.FindStringSubmatch(tag); len(matches) == 2 && exclusionKey(matches[1]) {
				return "forbidden hiding or read-only JSON field " + matches[1]
			}
		}
	case *ast.KeyValueExpr:
		var key string
		switch expr := node.Key.(type) {
		case *ast.BasicLit:
			key, _ = strconv.Unquote(expr.Value)
		case *ast.Ident:
			key = expr.Name
		}
		if exclusionKey(key) {
			return "forbidden hiding or read-only setting " + key
		}
	case *ast.SelectorExpr:
		if exclusionKey(node.Sel.Name) {
			return "forbidden hiding or read-only selector " + node.Sel.Name
		}
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			return ""
		}
		value, _ := strconv.Unquote(node.Value)
		if propertyCategoryGuard(value) {
			return "property category exclusion " + value
		}
	}
	return ""
}

var jsonTag = regexp.MustCompile(`(?:^|\s)json:"([^",]+)`)

func propertyCategoryGuard(value string) bool {
	return forbiddenPropertyGuard.MatchString(strings.ToLower(value))
}

func TestNoCustomModals(t *testing.T) {
	sources := readGateSources(t)
	for _, file := range sources.files {
		for _, spec := range file.syntax.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if inDirectory(importPath, ochazuke+"/widgets/modal") {
				t.Errorf("%s: custom modal runtime %q; use the native overlay", sources.fset.Position(spec.Pos()), importPath)
			}
		}
		if declaredOwner(path.Dir(file.path)) && strings.HasSuffix(path.Base(file.path), "_modal.go") {
			t.Errorf("%s: modal wrapper file; compose ordinary ViewNodes in the native overlay", file.path)
		}
	}
	for _, pkg := range gateTypes(t) {
		for source, reason := range pkg.modalWrappers() {
			t.Errorf("%s: %s", source, reason)
		}
	}
}

func (pkg checkedPackage) modalWrappers() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, name := range pkg.pkg.Scope().Names() {
			object, ok := pkg.pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			_, structure := baseStructType(object.Type())
			if structure == nil {
				continue
			}
			// Structural transport of a native overlay by the general Page is
			// valid. A separate modal struct/alias is the prohibited wrapper.
			typeName := strings.ToLower(name)
			if strings.Contains(typeName, "modal") || strings.HasSuffix(typeName, "overlay") {
				if !yield(pkg.position(object.Pos()), "custom modal or overlay struct "+name) {
					return
				}
			}
		}
	}
}

type configObject struct {
	location string
	key      string
	value    map[string]any
	refKind  string
	refID    string
}

func configObjects(value any, location, key string) iter.Seq[configObject] {
	return nestedConfigObjects(value, configObject{location: location, key: key})
}

func nestedConfigObjects(value any, context configObject) iter.Seq[configObject] {
	return func(yield func(configObject) bool) {
		switch value := value.(type) {
		case []any:
			for i, child := range value {
				entry := context
				entry.location = fmt.Sprintf("%s[%d]", context.location, i)
				for object := range nestedConfigObjects(child, entry) {
					if !yield(object) {
						return
					}
				}
			}
		case map[string]any:
			object := context
			object.value = value
			if !yield(object) {
				return
			}
			for _, childKey := range slices.Sorted(maps.Keys(value)) {
				child := configObject{location: context.location + "." + childKey, key: childKey}
				if reference, ok := value["ref"].(map[string]any); ok && childKey == "properties" {
					child.refKind, _ = reference["kind"].(string)
					child.refID, _ = reference["id"].(string)
				}
				for object := range nestedConfigObjects(value[childKey], child) {
					if !yield(object) {
						return
					}
				}
			}
		}
	}
}

type configViolation struct{ location, reason string }

func TestConfigInvariants(t *testing.T) {
	var objects []configObject
	err := walkRepository(".", func(file string) error {
		extension := path.Ext(file)
		if extension != ".json" && extension != ".jsonc" {
			return nil
		}
		source, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var value any
		if err := json.Unmarshal(config.StripJSONC(source), &value); err != nil {
			return fmt.Errorf("%s: invalid instance JSON: %w", file, err)
		}
		objects = append(objects, slices.Collect(configObjects(value, file+":$", strings.TrimSuffix(path.Base(file), extension)))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range inspectConfig(objects) {
		t.Errorf("%s: %s", violation.location, violation.reason)
	}
}

func inspectConfig(objects []configObject) []configViolation {
	var violations []configViolation
	modalModes, bases := modeInheritance(objects)
	for _, object := range objects {
		for _, key := range slices.Sorted(maps.Keys(object.value)) {
			if exclusionKey(key) {
				violations = append(violations, configViolation{object.location + "." + key, "forbidden hiding or read-only property flag"})
			}
			if guard, ok := object.value[key].(string); ok && isGuardKey(key) && propertyCategoryGuard(guard) {
				violations = append(violations, configViolation{object.location + "." + key, "forbidden property category guard " + guard})
			}
		}
		if flag := disabledPropertyFlag(object); flag != "" {
			violations = append(violations, configViolation{object.location + "." + flag, "property descriptors must preserve visibility and editability"})
		}
		if violation := reservedBinding(object.value); violation != "" {
			violations = append(violations, configViolation{object.location, violation})
		}
		name, base, mode := modeRow(object)
		if mode && modalModes[name] && inheritsNormal(base, bases, map[string]bool{}) {
			violations = append(violations, configViolation{object.location, fmt.Sprintf("modal mode %q inherits normal bindings", name)})
		}
	}
	return violations
}

func disabledPropertyFlag(object configObject) string {
	kind, _ := object.value["kind"].(string)
	if kind == "" {
		kind = object.refKind
	}
	if kind != "property" && kind != "field" && object.key != "properties" && object.key != "fields" {
		return ""
	}
	if _, typed := object.value["type"]; !typed && kind != "property" && kind != "field" {
		return ""
	}
	for _, key := range []string{"editable", "visible"} {
		if flag, ok := object.value[key].(bool); ok && !flag {
			return key
		}
	}
	return ""
}

func isGuardKey(key string) bool {
	switch strings.ToLower(key) {
	case "when", "if", "guard", "condition", "visiblewhen", "editablewhen":
		return true
	}
	return false
}

func modeRow(object configObject) (name, base string, mode bool) {
	name, _ = object.value["name"].(string)
	if name == "" {
		name, _ = object.value["id"].(string)
	}
	if name == "" {
		name = object.refID
	}
	base, _ = object.value["base"].(string)
	kind, _ := object.value["kind"].(string)
	return name, base, name != "" && (object.key == "modes" || kind == "mode" || object.refKind == "mode")
}

func modeInheritance(objects []configObject) (map[string]bool, map[string][]string) {
	modals := map[string]bool{}
	bases := map[string][]string{}
	for _, object := range objects {
		if name, base, mode := modeRow(object); mode {
			bases[name] = append(bases[name], base)
			modals[name] = modals[name] || strings.Contains(strings.ToLower(name), "modal")
		}
		kind, _ := object.value["kind"].(string)
		traits, _ := object.value["traits"].([]any)
		if kind == "overlay" || slices.Contains(traits, any("trait.overlay")) {
			if mode, ok := object.value["mode"].(string); ok {
				modals[mode] = true
			}
		}
		if mode, ok := object.value["modalMode"].(string); ok {
			modals[mode] = true
		}
		if object.refKind == "binding-policy" {
			isolated, _ := object.value["isolatedModes"].([]any)
			for _, value := range isolated {
				if name, ok := value.(string); ok {
					modals[name] = true
				}
			}
		}
	}
	return modals, bases
}

func inheritsNormal(base string, bases map[string][]string, seen map[string]bool) bool {
	if base == "normal" {
		return true
	}
	if base == "" || seen[base] {
		return false
	}
	seen[base] = true
	for _, ancestor := range bases[base] {
		if inheritsNormal(ancestor, bases, seen) {
			return true
		}
	}
	return false
}

func reservedBinding(row map[string]any) string {
	keys, ok := row["keys"].([]any)
	if !ok {
		if key, ok := row["key"].(string); ok {
			keys = []any{key}
		} else {
			return ""
		}
	}
	command, ok := row["command"].(string)
	if !ok {
		command, ok = row["verb"].(string)
	}
	if !ok {
		return ""
	}
	for _, key := range keys {
		text, _ := key.(string)
		if slices.Contains([]string{"[", "]", "g [", "g ]"}, strings.Join(strings.Fields(text), " ")) &&
			command != "page.prev" && command != "page.next" {
			return fmt.Sprintf("key %q is reserved for page.prev/page.next; got %q", text, command)
		}
	}
	return ""
}

// Projectors consume snapshot values and can use native descriptors. Driver
// access and effectful stdlib symbols are independently checked in deps_test.go.
func TestViewLayerPurity(t *testing.T) {
	for _, pkg := range gateTypes(t) {
		if pkg.dir != peerDirectory("presentation") {
			continue
		}
		for source, reason := range pkg.presentationEffects() {
			t.Errorf("%s: %s", source, reason)
		}
	}
}

func (pkg checkedPackage) presentationEffects() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			for node := range ast.Preorder(file) {
				switch node := node.(type) {
				case *ast.GoStmt, *ast.SendStmt, *ast.SelectStmt:
					if !yield(pkg.position(node.Pos()), "presentation must project snapshots without concurrency effects") {
						return
					}
				case *ast.UnaryExpr:
					if node.Op == token.ARROW && !yield(pkg.position(node.Pos()), "presentation must not receive from channels") {
						return
					}
				}
			}
		}
	}
}

func (pkg checkedPackage) compiledInstances() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			for node := range ast.Preorder(file) {
				switch node := node.(type) {
				case *ast.BasicLit:
					value, _ := strconv.Unquote(node.Value)
					if node.Kind == token.STRING && hexColor.MatchString(value) &&
						!yield(pkg.position(node.Pos()), "compiled color "+value+"; resolve a data-defined theme role") {
						return
					}
				case *ast.CompositeLit:
					if reason := pkg.compiledDescriptor(node); reason != "" && !yield(pkg.position(node.Pos()), reason) {
						return
					}
				case *ast.SwitchStmt:
					if reason := pkg.formatDispatch(node); reason != "" && !yield(pkg.position(node.Pos()), reason) {
						return
					}
				}
			}
		}
	}
}

func (pkg checkedPackage) compiledDescriptor(literal *ast.CompositeLit) string {
	id, _ := baseStructType(pkg.info.TypeOf(literal))
	if id.pkg == ochazuke+"/core" &&
		(id.name == "Binding" || id.name == "Mode") && len(literal.Elts) > 0 {
		return "compiled " + id.name + " instance; the catalog loads definitions from data"
	}
	if id == (typeID{ochazuke + "/ui", "Theme"}) && hasConstantField(pkg, literal, "Name", "Tokens", "Tones") {
		return "compiled theme instance; resolve a data-defined theme"
	}
	if id == (typeID{oden, "Command"}) && hasConstantField(pkg, literal, "Name", "Aliases", "Usage", "Summary", "Category") {
		return "compiled command metadata; load it from the catalog and inject the atomic handler"
	}
	return ""
}

func hasConstantField(pkg checkedPackage, literal *ast.CompositeLit, names ...string) bool {
	for _, initializer := range literal.Elts {
		field, ok := initializer.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := field.Key.(*ast.Ident)
		if !ok || !slices.Contains(names, key.Name) {
			continue
		}
		if pkg.info.Types[field.Value].Value != nil {
			return true
		}
		if values, ok := field.Value.(*ast.CompositeLit); ok && len(values.Elts) > 0 {
			return true
		}
	}
	return false
}

func (pkg checkedPackage) formatDispatch(stmt *ast.SwitchStmt) string {
	if pkg.dir != hostPath && pkg.dir != peerDirectory("documents") {
		return ""
	}
	// The format peer owns codec dispatch and a private effect engine may
	// resolve one registered delivery capability. Other layers must not
	// select format implementations through parallel format-name switches.
	if pkg.filename(stmt.Pos()) == peerDirectory("documents")+"/engine.go" {
		return ""
	}
	for _, statement := range stmt.Body.List {
		clause := statement.(*ast.CaseClause)
		for _, caseValue := range clause.List {
			tv := pkg.info.Types[caseValue]
			if tv.Value != nil && slices.Contains([]string{`"mermaid"`, `"ommd"`, `"mmd"`}, tv.Value.ExactString()) {
				return "format-name dispatch outside the format registry"
			}
		}
	}
	return ""
}
