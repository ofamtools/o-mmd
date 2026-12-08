package ommd_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"iter"
	"os"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

type gateSource struct {
	path   string
	syntax *ast.File
}

type sourceInventory struct {
	fset  *token.FileSet
	files []gateSource
	byDir map[string][]gateSource
}

var loadGateSources = sync.OnceValues(func() (sourceInventory, error) {
	sources := sourceInventory{fset: token.NewFileSet(), byDir: map[string][]gateSource{}}
	err := walkRepository(".", func(file string) error {
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		syntax, err := parser.ParseFile(sources.fset, file, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		source := gateSource{file, syntax}
		dir := path.Dir(file)
		sources.files = append(sources.files, source)
		sources.byDir[dir] = append(sources.byDir[dir], source)
		return nil
	})
	return sources, err
})

func readGateSources(t *testing.T) sourceInventory {
	t.Helper()
	sources, err := loadGateSources()
	if err != nil {
		t.Fatalf("read production source: %v", err)
	}
	return sources
}

// heavy's HEAVY_HELD is inherited from the root test. Calling heavy again is
// reentrant for the same lock, and also serializes these subprocesses when a
// developer invokes the root tests without the wrapper.
var goToolLock sync.Mutex

func gateGo(target buildTarget, args ...string) ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	argv := append([]string{"env", "GOWORK=off", "GOFLAGS=-trimpath -p=2", "go"}, args...)
	command := exec.Command(home+"/bin/heavy", argv...)
	if target.os != "" {
		command.Env = append(os.Environ(), "GOOS="+target.os, "GOARCH="+target.arch, "CGO_ENABLED=0")
	}
	goToolLock.Lock()
	defer goToolLock.Unlock()
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("heavy go %s: %w\n%s", strings.Join(args, " "), err, stderr.Bytes())
	}
	return out, nil
}

var loadStandardPackages = sync.OnceValues(func() (map[string]bool, error) {
	out, err := gateGo(buildTarget{}, "list", "-mod=readonly", "std")
	if err != nil {
		return nil, err
	}
	standard := map[string]bool{}
	for _, name := range strings.Fields(string(out)) {
		standard[name] = true
	}
	return standard, nil
})

func standardPackages(t *testing.T) map[string]bool {
	t.Helper()
	standard, err := loadStandardPackages()
	if err != nil {
		t.Fatal(err)
	}
	return standard
}

type buildTarget struct{ os, arch string }

func (target buildTarget) String() string { return target.os + "/" + target.arch }

type packageArchive struct {
	ImportPath string
	Export     string
	GoFiles    []string
	CgoFiles   []string
	Error      *struct{ Err string }
}

type checkedPackage struct {
	dir    string
	fset   *token.FileSet
	files  []*ast.File
	info   *types.Info
	pkg    *types.Package
	target buildTarget
}

func (pkg checkedPackage) position(pos token.Pos) token.Position {
	return pkg.fset.PositionFor(pos, false)
}
func (pkg checkedPackage) filename(pos token.Pos) string { return pkg.position(pos).Filename }

func checkSourcePackage(dir string, target buildTarget, fset *token.FileSet, files []*ast.File, imports types.Importer) (checkedPackage, error) {
	pkg := checkedPackage{dir: dir, target: target, fset: fset, files: files, info: &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}}
	config := types.Config{Importer: imports, Sizes: types.SizesFor("gc", target.arch)}
	var err error
	pkg.pkg, err = config.Check(modulePath+"/"+dir, fset, files, pkg.info)
	return pkg, err
}

func targetArchives(target buildTarget, dirs []string) (map[string]packageArchive, error) {
	args := []string{"list", "-e", "-export", "-deps", "-json", "-mod=readonly"}
	for _, dir := range dirs {
		args = append(args, "./"+dir)
	}
	out, err := gateGo(target, args...)
	if err != nil {
		return nil, err
	}
	archives := map[string]packageArchive{}
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var archive packageArchive
		err = decoder.Decode(&archive)
		if err == io.EOF {
			return archives, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read Go export archive inventory for %s: %w", target, err)
		}
		archives[archive.ImportPath] = archive
	}
}

func checkBuildTarget(target buildTarget, native bool, dirs []string, sources sourceInventory, covered map[string]bool) ([]checkedPackage, error) {
	buildEnvironment := target
	if native {
		buildEnvironment = buildTarget{}
	}
	archives, err := targetArchives(buildEnvironment, dirs)
	if err != nil {
		return nil, err
	}
	lookup := func(importPath string) (io.ReadCloser, error) {
		archive := archives[importPath]
		if archive.Error != nil {
			return nil, fmt.Errorf("%s: %s", importPath, archive.Error.Err)
		}
		if archive.Export == "" {
			return nil, fmt.Errorf("%s: no Go export archive for %s", importPath, target)
		}
		return os.Open(archive.Export)
	}
	imports := importer.ForCompiler(sources.fset, "gc", lookup)
	var checked []checkedPackage
	for _, dir := range dirs {
		archive := archives[modulePath+"/"+dir]
		if archive.Error != nil {
			return nil, fmt.Errorf("%s [%s]: %s", dir, target, archive.Error.Err)
		}
		if len(archive.CgoFiles) != 0 {
			return nil, fmt.Errorf("%s [%s]: cgo source cannot pass the effect firewall: %s", dir, target, strings.Join(archive.CgoFiles, ", "))
		}
		var files []*ast.File
		for _, source := range sources.byDir[dir] {
			if slices.Contains(archive.GoFiles, path.Base(source.path)) {
				files = append(files, source.syntax)
				covered[source.path] = true
			}
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("%s [%s]: no resolved production source", dir, target)
		}
		pkg, err := checkSourcePackage(dir, target, sources.fset, files, imports)
		if err != nil {
			return nil, fmt.Errorf("%s [%s]: unresolved Go types: %w", dir, target, err)
		}
		checked = append(checked, pkg)
	}
	return checked, nil
}

func sourceBuildContexts(target buildTarget, dir string, files []gateSource, covered map[string]bool, native bool) (bool, bool, error) {
	context := build.Default
	context.GOOS, context.GOARCH = target.os, target.arch
	context.CgoEnabled = native && context.CgoEnabled
	var matches, uncovered bool
	for _, file := range files {
		match, err := context.MatchFile(dir, path.Base(file.path))
		if err != nil {
			return false, false, err
		}
		matches = matches || match
		uncovered = uncovered || match && !covered[file.path]
	}
	return matches, uncovered, nil
}

func checkTargets(sources sourceInventory, dirs []string, targets []buildTarget, covered map[string]bool) ([]checkedPackage, error) {
	var checked []checkedPackage
	for _, target := range targets {
		native := target == (buildTarget{runtime.GOOS, runtime.GOARCH})
		var candidates []string
		for _, dir := range dirs {
			buildable, uncovered, err := sourceBuildContexts(target, dir, sources.byDir[dir], covered, native)
			if err != nil {
				return nil, err
			}
			if buildable && (native || uncovered) {
				candidates = append(candidates, dir)
			}
		}
		if len(candidates) > 0 {
			packages, err := checkBuildTarget(target, native, candidates, sources, covered)
			if err != nil {
				return nil, err
			}
			checked = append(checked, packages...)
		}
	}
	return checked, nil
}

func uncoveredSource(sources sourceInventory, dirs []string, covered map[string]bool) string {
	for _, dir := range dirs {
		for _, file := range sources.byDir[dir] {
			if !covered[file.path] {
				return file.path
			}
		}
	}
	return ""
}

var loadGateTypes = sync.OnceValues(func() ([]checkedPackage, error) {
	sources, err := loadGateSources()
	if err != nil {
		return nil, err
	}
	var dirs []string
	for dir := range sources.byDir {
		if declaredOwner(dir) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	native := buildTarget{runtime.GOOS, runtime.GOARCH}
	covered := map[string]bool{}
	checked, err := checkTargets(sources, dirs, []buildTarget{native}, covered)
	if err != nil || uncoveredSource(sources, dirs, covered) == "" {
		return checked, err
	}
	out, err := gateGo(buildTarget{}, "tool", "dist", "list")
	if err != nil {
		return nil, err
	}
	var targets []buildTarget
	for _, line := range strings.Fields(string(out)) {
		osName, arch, _ := strings.Cut(line, "/")
		target := buildTarget{osName, arch}
		if target != native {
			targets = append(targets, target)
		}
	}
	additional, err := checkTargets(sources, dirs, targets, covered)
	if err != nil {
		return nil, err
	}
	if missing := uncoveredSource(sources, dirs, covered); missing != "" {
		return nil, fmt.Errorf("%s: no resolved Go types on any Go target with default build tags", missing)
	}
	return append(checked, additional...), nil
})

func gateTypes(t *testing.T) []checkedPackage {
	t.Helper()
	packages, err := loadGateTypes()
	if err != nil {
		t.Fatalf("type-resolved firewall: %v", err)
	}
	return packages
}

type typeID struct{ pkg, name string }

func (id typeID) String() string { return id.pkg + "." + id.name }

func namedID(object *types.TypeName) typeID {
	if object.Pkg() == nil {
		return typeID{name: object.Name()}
	}
	return typeID{object.Pkg().Path(), object.Name()}
}

func baseStructType(typ types.Type) (typeID, *types.Struct) {
	for typ != nil {
		switch current := types.Unalias(typ).(type) {
		case *types.Pointer:
			typ = current.Elem()
		case *types.Named:
			structure, _ := current.Underlying().(*types.Struct)
			return namedID(current.Origin().Obj()), structure
		case *types.Struct:
			return typeID{}, current
		default:
			return typeID{}, nil
		}
	}
	return typeID{}, nil
}

type typeWalk struct {
	match         func(typeID) bool
	shape         func(typeID, *types.Struct) bool
	privateFields bool
	methods       bool
	seen          map[types.Type]bool
}

func findNamedType(root types.Type, match func(typeID) bool, privateFields, methods bool) (typeID, bool) {
	walk := typeWalk{match: match, privateFields: privateFields, methods: methods, seen: map[types.Type]bool{}}
	return walk.find(root)
}

func (walk typeWalk) find(typ types.Type) (typeID, bool) {
	if typ == nil || walk.seen[typ] {
		return typeID{}, false
	}
	walk.seen[typ] = true
	var children []types.Type
	switch current := typ.(type) {
	case *types.Alias:
		children = append(typeArguments(current.TypeArgs()), current.Rhs())
	case *types.Named:
		id := namedID(current.Origin().Obj())
		if walk.match != nil && walk.match(id) {
			return id, true
		}
		if structure, ok := current.Underlying().(*types.Struct); ok && walk.shape != nil && walk.shape(id, structure) {
			return id, true
		}
		children = typeArguments(current.TypeArgs())
		if parameters := current.TypeParams(); parameters != nil {
			for i := range parameters.Len() {
				children = append(children, parameters.At(i).Constraint())
			}
		}
		if _, local := localDirectory(id.pkg); local {
			children = append(children, current.Underlying())
			if walk.methods {
				for i := range current.NumMethods() {
					method := current.Method(i)
					if method.Exported() {
						children = append(children, method.Type())
					}
				}
			}
		}
	case *types.Pointer:
		children = []types.Type{current.Elem()}
	case *types.Slice:
		children = []types.Type{current.Elem()}
	case *types.Array:
		children = []types.Type{current.Elem()}
	case *types.Map:
		children = []types.Type{current.Key(), current.Elem()}
	case *types.Chan:
		children = []types.Type{current.Elem()}
	case *types.Tuple:
		for i := range current.Len() {
			children = append(children, current.At(i).Type())
		}
	case *types.Signature:
		children = []types.Type{current.Params(), current.Results()}
		if parameters := current.TypeParams(); parameters != nil {
			for i := range parameters.Len() {
				children = append(children, parameters.At(i).Constraint())
			}
		}
	case *types.Struct:
		for field := range current.Fields() {
			if walk.privateFields || field.Exported() {
				children = append(children, field.Type())
			}
		}
	case *types.Interface:
		for i := range current.NumMethods() {
			children = append(children, current.Method(i).Type())
		}
		for i := range current.NumEmbeddeds() {
			children = append(children, current.EmbeddedType(i))
		}
	case *types.TypeParam:
		children = []types.Type{current.Constraint()}
	case *types.Union:
		for i := range current.Len() {
			children = append(children, current.Term(i).Type())
		}
	}
	for _, child := range children {
		if id, ok := walk.find(child); ok {
			return id, true
		}
	}
	return typeID{}, false
}

func typeArguments(arguments *types.TypeList) []types.Type {
	var result []types.Type
	for i := range arguments.Len() {
		result = append(result, arguments.At(i))
	}
	return result
}

func (pkg checkedPackage) exposedTypes(resultsOnly bool, match func(typeID) bool) iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, object := range pkg.publicDeclarations() {
			typ := object.Type()
			if sig, ok := typ.(*types.Signature); ok && resultsOnly {
				typ = sig.Results()
			}
			if id, found := findNamedType(typ, match, false, true); found {
				if !yield(pkg.position(object.Pos()), object.Name()+" exposes "+id.String()) {
					return
				}
			}
		}
	}
}

// A sanctioned import does not give its public struct results a field waiver.
func (pkg checkedPackage) unsealedForeignResults() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, object := range pkg.publicDeclarations() {
			typ := object.Type()
			if fn, ok := typ.(*types.Signature); ok {
				typ = fn.Results()
			}
			walk := typeWalk{shape: foreignStructHasExposedState, methods: true, seen: map[types.Type]bool{}}
			if id, found := walk.find(typ); found {
				if !yield(pkg.position(object.Pos()), object.Name()+" exposes unsealed foreign result "+id.String()) {
					return
				}
			}
		}
	}
}

func foreignStructHasExposedState(id typeID, structure *types.Struct) bool {
	if _, local := localDirectory(id.pkg); local || descriptorFields(id, structure) {
		return false
	}
	for field := range structure.Fields() {
		if field.Exported() {
			return true
		}
	}
	return false
}

func (pkg checkedPackage) publicDeclarations() []types.Object {
	var declarations []types.Object
	scope := pkg.pkg.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		if !object.Exported() {
			continue
		}
		declarations = append(declarations, object)
		if _, ok := object.(*types.TypeName); !ok {
			continue
		}
		if named, ok := types.Unalias(object.Type()).(*types.Named); ok && named.Obj().Pkg() == pkg.pkg {
			for method := range named.Methods() {
				if method.Exported() {
					declarations = append(declarations, method)
				}
			}
		}
	}
	slices.SortFunc(declarations, func(a, b types.Object) int {
		return int(a.Pos()) - int(b.Pos())
	})
	return declarations
}

// A public function can erase a driver's type by returning it as any or
// packaging it in a container. Inspect the returned values before erasure.
func (pkg checkedPackage) erasedReturns(match func(typeID) bool) iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			for _, node := range file.Decls {
				decl, ok := node.(*ast.FuncDecl)
				if !ok || decl.Body == nil || !decl.Name.IsExported() {
					continue
				}
				fn := pkg.info.Defs[decl.Name].(*types.Func)
				if receiver := receiverOf(fn); receiver.name != "" && !ast.IsExported(receiver.name) {
					continue
				}
				active := true
				ast.Inspect(decl.Body, func(node ast.Node) bool {
					if !active {
						return false
					}
					if ret, ok := node.(*ast.ReturnStmt); ok {
						for _, value := range ret.Results {
							if id, found := pkg.returnedType(value, match); found {
								active = yield(pkg.position(value.Pos()), id.String())
								if !active {
									return false
								}
							}
						}
					}
					_, nested := node.(*ast.FuncLit)
					return !nested
				})
				if !active {
					return
				}
			}
		}
	}
}

func (pkg checkedPackage) returnedType(value ast.Expr, match func(typeID) bool) (typeID, bool) {
	if id, found := findNamedType(pkg.info.TypeOf(value), match, false, false); found {
		return id, true
	}
	switch expression := ast.Unparen(value).(type) {
	case *ast.CallExpr:
		if pkg.info.Types[expression.Fun].IsType() && len(expression.Args) == 1 {
			return pkg.returnedType(expression.Args[0], match)
		}
	case *ast.CompositeLit:
		for _, item := range expression.Elts {
			if id, found := pkg.returnedType(item, match); found {
				return id, true
			}
		}
	case *ast.KeyValueExpr:
		return pkg.returnedType(expression.Value, match)
	}
	return typeID{}, false
}

func checkedFixture(t *testing.T, dir, source string) checkedPackage {
	t.Helper()
	file := t.TempDir() + "/fixture.go"
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	syntax, err := parser.ParseFile(fset, file, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := checkSourcePackage(dir, buildTarget{runtime.GOOS, runtime.GOARCH}, fset, []*ast.File{syntax}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func checkViolations(t *testing.T, violations iter.Seq2[token.Position, string], want ...string) {
	t.Helper()
	var got []string
	for position, message := range violations {
		if position.Filename == "" || position.Line < 1 || position.Column < 1 {
			t.Errorf("missing source position for %q: %v", message, position)
		}
		got = append(got, message)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d violations, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("violation %d got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFirewallFixtures(t *testing.T) {
	t.Run("Imports", func(t *testing.T) {
		standard := map[string]bool{"strings": true, "net/http": true, "os": true, "database/sql": true}
		for _, example := range []struct {
			file, importPath string
			allow            bool
		}{
			{"subsystems/documents/engine.go", modulePath + "/ext/fs", true},
			{"subsystems/documents/buffer.go", modulePath + "/ext/fs", false},
			{"subsystems/documents/engine.go", modulePath + "/ext/fs/private", false},
			{"subsystems/workspace/engine.go", modulePath + "/ext/fs", false},
			{"cmd/o-mmd/main.go", modulePath + "/ext/terminal", false},
			{"subsystems/workspace/session.go", modulePath + "/subsystems/canvas", true},
			{"subsystems/canvas/scene.go", modulePath + "/subsystems/workspace", false},
			{"subsystems/workspace/session.go", modulePath + "/app", false},
			{"subsystems/values/selection.go", modulePath + "/subsystems/diagrams", false},
			{"subsystems/values/sources.go", "strings", true},
			{"subsystems/values/sources.go", "net/http", false},
			{"subsystems/values/sources.go", "database/sql", false},
			{"subsystems/values/sources.go", "unregistered", false},
			{"subsystems/presentation/page.go", ochazuke + "/ui", true},
			{"subsystems/presentation/page.go", ochazuke + "/tea", false},
			{"subsystems/workspace/session.go", bubbletea, false},
			{"ext/terminal/transport.go", bubbletea, true},
			{"cmd/o-mmd/main.go", "os", true},
			{"cmd/o-mmd/cli.go", "os", false},
		} {
			reason := importViolation(example.file, example.importPath, standard)
			if (reason == "") != example.allow {
				t.Errorf("%s imports %s, allow=%t, got %q", example.file, example.importPath, example.allow, reason)
			}
		}
		if !effectSymbol("fmt", "Printf") || !effectSymbol("path/filepath", "WalkDir") ||
			!effectSymbol("time", "Now") || effectSymbol("fmt", "Sprintf") ||
			effectSymbol("path/filepath", "Join") || effectAllowed(hostPath+"/main.go", "os", "ReadFile") {
			t.Error("effect symbol classification accepted I/O or rejected pure computation")
		}
	})
	t.Run("ResolvedFieldOwnership", func(t *testing.T) {
		pkg := checkedFixture(t, "subsystems/diagrams", `package diagrams
type Level struct { depth int }
type Alias = Level
type wrapper struct { Level }
type Box[T any] struct { value T }

func NewLevel() Level { return Level{depth: 1} }
func (l Level) Depth() int { return l.depth }
func (l Level) Copy(other Alias) Level { return Level{depth: other.depth} }
func (b Box[T]) Use(other Box[T]) T { return other.value }
func (w wrapper) ReadEmbedded() int { return w.depth }
func badRead(l Alias) int { return l.depth }
func badWrite(b *Box[int]) { b.value = 5 }
func badLiteral() wrapper { return wrapper{Level: Level{depth: 2}} }
type Shadow Level
func badConversion(level Level) Shadow { return Shadow(level) }
`)
		checkViolations(t, pkg.crossTypeFields(), ".Level.depth", ".Level.depth", ".Box.value", "initializes", "converts struct state")
	})
	t.Run("SealingAndDescriptorShape", func(t *testing.T) {
		pkg := checkedFixture(t, "subsystems/values", `package values
type Point struct { X, Y int }
type Size struct { Width, Height int; Live []int }
type state struct { Leaked int }
type WithNested struct { config struct { Open string } }
func input(p Point) int { return p.X }
`)
		checkViolations(t, pkg.aggregateFields(), "Width", "Height", "Live", "Leaked", "Open")
		checkViolations(t, pkg.crossTypeFields())
		pkg = checkedFixture(t, "subsystems/documents", `package documents
type engine struct {}
type Alias = engine
type Bucket[T any] struct { items []T }
func Leak() map[string]Bucket[*Alias] { return nil }
func Erased() any { return any([]any{&engine{}}) }
func hidden() any { return &engine{} }
type Documents struct { core *engine }
func New() *Documents { return &Documents{} }
`)
		checkViolations(t, pkg.exposedTypes(false, privateEngine), "Alias exposes", "Leak exposes")
		checkViolations(t, pkg.erasedReturns(privateEngine), ".engine")
	})
	t.Run("ThinDelegationAndComplexity", func(t *testing.T) {
		pkg := checkedFixture(t, "subsystems/diagrams", `package diagrams
type Diagrams struct {}
func leaf(a bool) bool { return a }
func (Diagrams) Good(a bool) bool {
	// Comments and whitespace are not delegation lines.
	return leaf(a)
}
func (Diagrams) Bad(a bool) bool { if a { return false }; return leaf(a) }
func (Diagrams) Long(a bool) bool {
	first := leaf(a)
	second := leaf(first)
	third := leaf(second)
	return leaf(third)
}
func (Diagrams) Constant(a bool) bool { return true }
func Complexity(a,b bool, in <-chan int) {
	if a && b || a { }
	for range in {}
	switch { case a: default: }
	select { case <-in: default: }
	_ = func() { if b {} }
}
`)
		for _, node := range pkg.files[0].Decls {
			fn, ok := node.(*ast.FuncDecl)
			if !ok {
				continue
			}
			switch fn.Name.Name {
			case "Good", "Bad", "Long", "Constant":
				if got := thinDelegation(pkg, fn.Body, 3); got != (fn.Name.Name == "Good") {
					t.Errorf("%s thin delegation = %t", fn.Name.Name, got)
				}
			case "Complexity":
				if got := cyclomaticComplexity(fn.Body); got != 8 {
					t.Errorf("complexity = %d, want 8", got)
				}
			}
		}
		if physicalLines([]byte("one\n\nthree\n")) != 3 || physicalLines([]byte("one\n\nthree")) != 3 ||
			physicalLines(nil) != 0 || physicalLines(bytes.Repeat([]byte("\n"), 1000)) != 1000 {
			t.Error("physical line counting changed at an EOF or limit boundary")
		}
	})
	t.Run("ConstitutionalJSON", func(t *testing.T) {
		const source = `{
			"definitions": [
				{"kind":"mode","id":"normal"},
				{"kind":"mode","id":"inspector","base":"shared"},
				{"kind":"mode","id":"shared","base":"normal"},
				{"kind":"overlay","mode":"inspector"},
				{"kind":"property","key":"id","type":"text","editable":false},
				{"when":"(! facts [\"readOnly\"] || facts.atTop)", "keys":["g   ["], "command":"zoom.exit"},
				{"when":"facts.atTop", "keys":["]"], "command":"page.next"},
				{"label":"describes a hidden property", "internal-only":false},
				{"key":"visible","value":false}
			]
		}`
		var value any
		if err := json.Unmarshal([]byte(source), &value); err != nil {
			t.Fatal(err)
		}
		violations := inspectConfig(slices.Collect(configObjects(value, "definitions.json:$", "definitions")))
		want := []string{"inherits normal bindings", "preserve visibility and editability", "category guard", "reserved", "property flag"}
		if len(violations) != len(want) {
			t.Fatalf("got %d violations, want %d: %v", len(violations), len(want), violations)
		}
		for i := range want {
			if !strings.Contains(violations[i].reason, want[i]) || !strings.HasPrefix(violations[i].location, "definitions.json:$.definitions[") {
				t.Errorf("violation %d = %+v, want %q and JSON location", i, violations[i], want[i])
			}
		}
	})
	t.Run("PlatformSpecificSources", func(t *testing.T) {
		dir := t.TempDir()
		source := []byte("//go:build windows\n\npackage diagrams\n")
		if err := os.WriteFile(dir+"/owner_windows.go", source, 0600); err != nil {
			t.Fatal(err)
		}
		sources := []gateSource{{path: "owner_windows.go"}}
		for _, platform := range []buildTarget{{"linux", "amd64"}, {"windows", "amd64"}} {
			buildable, uncovered, err := sourceBuildContexts(platform, dir, sources, nil, false)
			want := platform.os == "windows"
			if err != nil || buildable != want || uncovered != want {
				t.Errorf("%s: buildable=%t uncovered=%t error=%v", platform, buildable, uncovered, err)
			}
		}
	})
	t.Run("ConstitutionalGoAndOwnerFixtures", func(t *testing.T) {
		const source = `package diagrams
import tt "testing"
type Property struct { Inspection bool ` + "`json:\"read_only\"`" + ` }
func TestFixture(t *tt.T) { t.Fatal("fixture assertion") }
func TestWrongType(t *int) { _ = t }
func TestEmpty(t *tt.T) {}
func policy() { _ = "! ( facts . column )" }
`
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "property_test.go", source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		fixtures := runnableTests(file)
		if len(fixtures) != 1 || !fixtures["TestFixture"] {
			t.Errorf("runnable fixtures = %v", fixtures)
		}
		var found []string
		for node := range ast.Preorder(file) {
			if reason := goExclusionViolation(node); reason != "" {
				found = append(found, reason)
			}
		}
		if len(found) != 2 || !strings.Contains(found[0], "read_only") || !strings.Contains(found[1], "facts . column") {
			t.Errorf("exclusions = %q", found)
		}
	})
	t.Run("ForeignDescriptors", func(t *testing.T) {
		if !descriptorFields(typeID{ochazuke + "/ui", "ViewNode"}, nil) ||
			descriptorFields(typeID{ochazuke + "/core", "Engine"}, nil) ||
			descriptorFields(typeID{ochazuke + "/tea", "Program"}, nil) ||
			descriptorFields(typeID{modulePath + "/subsystems/canvas", "Point"}, nil) {
			t.Error("a foreign runtime or unlisted local type obtained the descriptor waiver")
		}
	})
}
