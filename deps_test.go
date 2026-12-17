package ommd_test

import (
	"go/ast"
	"go/token"
	"iter"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "ofam.dev/o-mmd"
const ochazuke = "ofam.dev/ochazuke"
const oden = "ofam.dev/oden"
const bubbletea = "charm.land/bubbletea/v2"
const hostPath = "cmd/o-mmd"

type peerContract struct {
	name, entry    string
	dependencies   []string
	named, engine  bool
	mirrorsInEntry bool
}

// Stage 2 Architecture & boundaries and the Tier 1 symbol cards.
var peerContracts = []peerContract{
	{name: "canvas", entry: "Canvas", mirrorsInEntry: true},
	{name: "catalog", entry: "Catalog", named: true, engine: true},
	{name: "diagrams", entry: "Diagrams", mirrorsInEntry: true},
	{name: "documents", entry: "Documents", dependencies: []string{"diagrams", "formats"}, named: true, engine: true},
	{name: "formats", entry: "Formats", dependencies: []string{"diagrams"}, engine: true, mirrorsInEntry: true},
	{name: "presentation", entry: "Presentation", dependencies: []string{"canvas", "catalog", "diagrams"}},
	{name: "workspace", entry: "Workspace", dependencies: []string{"canvas", "catalog", "diagrams", "documents", "presentation"}, named: true, engine: true},
}

type adapterContract struct {
	dir, ownerFile     string
	effects, framework []string
}

var adapterContracts = []adapterContract{
	{"ext/config", "subsystems/catalog/engine.go", []string{"os"}, nil},
	{"ext/exec", "subsystems/documents/engine.go", []string{"os/exec"}, nil},
	{"ext/fs", "subsystems/documents/engine.go", []string{"os"}, nil},
	{"ext/jsonc", "subsystems/formats/engine.go", nil, []string{ochazuke + "/config"}},
	{"ext/terminal", "subsystems/workspace/engine.go", nil, []string{bubbletea, ochazuke + "/tea", ochazuke + "/core", ochazuke + "/ui"}},
}

func peerDirectory(name string) string { return "subsystems/" + name }

func localDirectory(importPath string) (string, bool) {
	if importPath == modulePath {
		return ".", true
	}
	return strings.CutPrefix(importPath, modulePath+"/")
}

func inDirectory(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, root+"/")
}

func declaredOwner(dir string) bool {
	for _, peer := range peerContracts {
		if dir == peerDirectory(peer.name) {
			return true
		}
	}
	for _, adapter := range adapterContracts {
		if dir == adapter.dir {
			return true
		}
	}
	return dir == peerDirectory("values") || dir == hostPath
}

func allowedPeerImports(dir string) []string {
	if dir == hostPath {
		return []string{"catalog", "documents", "workspace"}
	}
	for _, peer := range peerContracts {
		if dir == peerDirectory(peer.name) {
			return peer.dependencies
		}
	}
	return nil
}

func isPeer(dir string) bool {
	for _, peer := range peerContracts {
		if dir == peerDirectory(peer.name) {
			return true
		}
	}
	return false
}

func effectPackage(importPath string) bool {
	for _, root := range []string{
		"C", "crypto/rand", "database", "expvar", "io/ioutil", "log", "net",
		"os", "plugin", "runtime", "syscall", "testing", "unsafe",
	} {
		if inDirectory(importPath, root) {
			return true
		}
	}
	return false
}

func allowedFrameworkImport(file, importPath string) bool {
	dir := path.Dir(file)
	for _, adapter := range adapterContracts {
		if dir == adapter.dir {
			return slices.Contains(adapter.framework, importPath)
		}
	}
	switch dir {
	case hostPath:
		return importPath == oden
	case "subsystems/catalog":
		switch importPath {
		case ochazuke + "/config", ochazuke + "/core", ochazuke + "/expr", ochazuke + "/ui", oden:
			return true // Package-level effect and projection symbols are checked with go/types.
		}
	case "subsystems/presentation":
		switch importPath {
		case ochazuke + "/ui", ochazuke + "/core", ochazuke + "/layout", ochazuke + "/buffer",
			ochazuke + "/traits", ochazuke + "/traits/filter", ochazuke + "/traits/motion",
			ochazuke + "/traits/scroll", ochazuke + "/traits/spill", ochazuke + "/traits/viewport":
			return true
		}
	case "subsystems/workspace":
		switch importPath {
		case ochazuke + "/ui", ochazuke + "/core", ochazuke + "/expr", ochazuke + "/layout", ochazuke + "/buffer",
			ochazuke + "/traits", ochazuke + "/traits/filter", ochazuke + "/traits/motion",
			ochazuke + "/traits/scroll", ochazuke + "/traits/spill", ochazuke + "/traits/viewport",
			ochazuke + "/widgets/bindings", ochazuke + "/widgets/form", ochazuke + "/widgets/input",
			ochazuke + "/widgets/palette", ochazuke + "/widgets/picker", ochazuke + "/widgets/tree":
			return true
		}
	}
	return false
}

// The old packages are scanned for constitutional and file hygiene. The cutover
// gate separately requires their removal and forbids all edges back into them.
func importViolation(file, importPath string, standard map[string]bool) string {
	dir := path.Dir(file)
	if imported, local := localDirectory(importPath); local {
		for _, adapter := range adapterContracts {
			if inDirectory(imported, adapter.dir) {
				if file == adapter.ownerFile && imported == adapter.dir {
					return ""
				}
				return "adapter " + adapter.dir + " belongs only to " + adapter.ownerFile
			}
		}
		if imported == peerDirectory("values") && (declaredOwner(dir) && dir != imported) {
			return ""
		}
		if peer, ok := strings.CutPrefix(imported, "subsystems/"); ok &&
			slices.Contains(allowedPeerImports(dir), peer) {
			return ""
		}
		return "outside the Stage 2 local dependency DAG"
	}
	if effectPackage(importPath) {
		if file == hostPath+"/main.go" && importPath == "os" {
			return "" // Specific argv, stream and exit symbols are checked with go/types.
		}
		for _, adapter := range adapterContracts {
			if dir == adapter.dir && slices.Contains(adapter.effects, importPath) {
				return ""
			}
		}
		return "effectful package outside its configured adapter"
	}
	if standard[importPath] || allowedFrameworkImport(file, importPath) {
		return ""
	}
	return "package outside the standard library and sanctioned framework seams"
}

func TestDependencyBoundaries(t *testing.T) {
	sources := readGateSources(t)
	standard := standardPackages(t)
	seen := map[string]map[string]bool{}
	for _, file := range sources.files {
		dir := path.Dir(file.path)
		if !declaredOwner(dir) {
			continue
		}
		if seen[dir] == nil {
			seen[dir] = map[string]bool{}
		}
		for _, spec := range file.syntax.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if reason := importViolation(file.path, importPath, standard); reason != "" {
				t.Errorf("%s: %q: %s", sources.fset.Position(spec.Pos()), importPath, reason)
				continue
			}
			if imported, local := localDirectory(importPath); local {
				seen[dir][imported] = true
			}
		}
	}
	dirs := []string{hostPath}
	for _, peer := range peerContracts {
		dirs = append(dirs, peerDirectory(peer.name))
	}
	for _, dir := range dirs {
		for _, peer := range allowedPeerImports(dir) {
			if !seen[dir][peerDirectory(peer)] {
				t.Errorf("%s: missing required peer edge to %s", dir, peerDirectory(peer))
			}
		}
	}
}

func TestExtBoundary(t *testing.T) {
	sources := readGateSources(t)
	refs := map[string]int{}
	for _, file := range sources.files {
		for _, spec := range file.syntax.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			imported, local := localDirectory(importPath)
			if !local || !inDirectory(imported, "ext") {
				continue
			}
			refs[imported]++
			if reason := importViolation(file.path, importPath, nil); reason != "" {
				t.Errorf("%s: %q: %s", sources.fset.Position(spec.Pos()), importPath, reason)
			}
		}
	}
	for _, adapter := range adapterContracts {
		if refs[adapter.dir] != 1 {
			t.Errorf("%s: expected exactly one production import in %s, found %d", adapter.dir, adapter.ownerFile, refs[adapter.dir])
		}
	}
	for _, pkg := range gateTypes(t) {
		forbidden := func(id typeID) bool {
			return driverType(id) && !(inDirectory(pkg.dir, "ext") && id.pkg == pkg.pkg.Path())
		}
		// An adapter may accept an injected driver for its one private caller.
		// Neither adapters nor peers may return the underlying driver.
		for eachPosition, leak := range pkg.exposedTypes(inDirectory(pkg.dir, "ext"), forbidden) {
			t.Errorf("%s: public API exposes driver %s", eachPosition, leak)
		}
		for eachPosition, leak := range pkg.erasedReturns(forbidden) {
			t.Errorf("%s: public API returns driver %s", eachPosition, leak)
		}
		for eachPosition, leak := range pkg.driverUses() {
			t.Errorf("%s: driver %s outside its private engine or adapter", eachPosition, leak)
		}
		for eachPosition, effect := range pkg.directEffects() {
			t.Errorf("%s: direct effect %s outside its configured seam", eachPosition, effect)
		}
	}
}

func TestValuesPure(t *testing.T) {
	sources := readGateSources(t)
	standard := standardPackages(t)
	const dir = "subsystems/values"
	if len(sources.byDir[dir]) == 0 {
		t.Errorf("%s: missing Tier 3 production package", dir)
	}
	for _, file := range sources.byDir[dir] {
		for _, spec := range file.syntax.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if !standard[importPath] || effectPackage(importPath) {
				t.Errorf("%s: Tier 3 import %q is not pure stdlib", sources.fset.Position(spec.Pos()), importPath)
			}
		}
	}
	for _, pkg := range gateTypes(t) {
		if pkg.dir != dir {
			continue
		}
		for eachPosition, effect := range pkg.directEffects() {
			t.Errorf("%s: Tier 3 direct effect %s", eachPosition, effect)
		}
	}
}

func driverType(id typeID) bool {
	if dir, local := localDirectory(id.pkg); local && inDirectory(dir, "ext") {
		return true
	}
	if id.pkg == ochazuke+"/tea" {
		return true
	}
	if id.pkg == bubbletea {
		return slices.Contains([]string{"Program", "Model", "Cmd", "ExecCommand"}, id.name)
	}
	if effectPackage(id.pkg) {
		return true
	}
	return id.pkg == ochazuke+"/core" && slices.Contains([]string{"Engine", "Runtime", "EffectHandler"}, id.name) ||
		id.pkg == oden && id.name == "App"
}

func driverAllowed(file string, id typeID) bool {
	dir := path.Dir(file)
	for _, adapter := range adapterContracts {
		if id.pkg == modulePath+"/"+adapter.dir {
			return file == adapter.ownerFile || dir == adapter.dir
		}
		if dir == adapter.dir &&
			(slices.Contains(adapter.effects, id.pkg) || slices.Contains(adapter.framework, id.pkg)) {
			return true
		}
	}
	if id == (typeID{ochazuke + "/core", "Engine"}) && file == "subsystems/workspace/engine.go" {
		return true
	}
	if id.pkg == oden {
		return dir == hostPath || file == "subsystems/catalog/engine.go"
	}
	return file == hostPath+"/main.go" && id == (typeID{"os", "File"})
}

func (pkg checkedPackage) driverUses() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			keepGoing := true
			ast.Inspect(file, func(node ast.Node) bool {
				if !keepGoing {
					return false
				}
				expression, ok := node.(ast.Expr)
				if !ok {
					return true
				}
				id, leak := findNamedType(pkg.info.TypeOf(expression), func(id typeID) bool {
					return driverType(id) && !driverAllowed(pkg.filename(expression.Pos()), id)
				}, false, false)
				if leak {
					keepGoing = yield(pkg.position(expression.Pos()), id.String())
				}
				return keepGoing
			})
			if !keepGoing {
				return
			}
		}
	}
}

func (pkg checkedPackage) directEffects() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			keepGoing := true
			ast.Inspect(file, func(node ast.Node) bool {
				if !keepGoing {
					return false
				}
				ident, ok := node.(*ast.Ident)
				if !ok {
					return true
				}
				object := pkg.info.Uses[ident]
				if object == nil || object.Pkg() == nil || object.Parent() != object.Pkg().Scope() {
					return true
				}
				source := pkg.filename(ident.Pos())
				importPath, name := object.Pkg().Path(), object.Name()
				if effectSymbol(importPath, name) && !effectAllowed(source, importPath, name) ||
					!sanctionedFrameworkSymbol(source, importPath, name) {
					keepGoing = yield(pkg.position(ident.Pos()), importPath+"."+name)
				}
				return keepGoing
			})
			if !keepGoing {
				return
			}
		}
	}
}

func effectSymbol(importPath, name string) bool {
	if effectPackage(importPath) {
		return true
	}
	switch importPath {
	case "fmt":
		return strings.HasPrefix(name, "Print") || strings.HasPrefix(name, "Scan")
	case "context":
		return slices.Contains([]string{"AfterFunc", "WithDeadline", "WithDeadlineCause", "WithTimeout", "WithTimeoutCause"}, name)
	case "io/fs":
		return slices.Contains([]string{"Glob", "ReadDir", "ReadFile", "ReadLink", "Stat", "WalkDir"}, name)
	case "path/filepath":
		return slices.Contains([]string{"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"}, name)
	case "time":
		return slices.Contains([]string{"After", "AfterFunc", "LoadLocation", "NewTicker", "NewTimer", "Now", "Since", "Sleep", "Tick", "Until"}, name)
	case "math/rand", "math/rand/v2":
		return name != "New" && name != "NewSource" && name != "NewPCG" && name != "NewChaCha8"
	case ochazuke + "/core":
		return name == "NewEngine" || name == "NewRuntime"
	}
	return false
}

func effectAllowed(file, importPath, name string) bool {
	dir := path.Dir(file)
	for _, adapter := range adapterContracts {
		if dir == adapter.dir && slices.Contains(adapter.effects, importPath) {
			return true
		}
	}
	if (file == "subsystems/workspace/engine.go" || dir == "ext/terminal") && importPath == ochazuke+"/core" {
		return name == "NewEngine"
	}
	if dir == "ext/config" && importPath == "io/fs" {
		return name == "ReadDir" || name == "ReadFile"
	}
	if dir == "ext/exec" && importPath == "context" {
		return name == "WithTimeout"
	}
	if dir == "ext/fs" && importPath == "path/filepath" {
		return name == "Abs" || name == "EvalSymlinks"
	}
	if file == "ext/terminal/transport.go" && importPath == "time" {
		return name == "Now" // Timestamp native key events within the terminal adapter.
	}
	return file == hostPath+"/main.go" && importPath == "os" &&
		slices.Contains([]string{"Args", "Exit", "Getenv", "Stderr", "Stdin", "Stdout", "UserHomeDir"}, name)
}

// The native catalog compiles already loaded data into upstream descriptors.
// This grant is intentionally by symbol because the packages also contain
// framework defaults and runtime entry points.
func sanctionedFrameworkSymbol(file, importPath, name string) bool {
	dir := path.Dir(file)
	if importPath == ochazuke+"/config" {
		if dir == "ext/jsonc" {
			return name == "StripJSONC"
		}
		return dir == "subsystems/catalog" && slices.Contains([]string{
			"BindingDiagnostic", "CheckBindings", "DefaultAliases", "LoadBindings", "LoadSettings", "LoadTheme",
			"LoadView", "Settings", "SevError", "SevWarning", "StripJSONC",
		}, name)
	}
	if dir == "subsystems/catalog" && importPath == oden && file != dir+"/engine.go" {
		return slices.Contains([]string{"Command", "Parameter", "Handler"}, name)
	}
	return true
}
