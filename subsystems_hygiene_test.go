package ommd_test

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"iter"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSubsystemLayout(t *testing.T) {
	sources := readGateSources(t)
	for _, file := range sources.files {
		dir := path.Dir(file.path)
		if !inDirectory(dir, "subsystems") {
			continue
		}
		if !declaredOwner(dir) || dir == hostPath {
			t.Errorf("%s: expected one flat package per peer or Tier 3 values", file.path)
		}
		if file.syntax.Name.Name != path.Base(dir) {
			t.Errorf("%s: package %s does not match directory %s", file.path, file.syntax.Name, dir)
		}
		if strings.Contains(strings.ToLower(path.Base(file.path)), "facade") {
			t.Errorf("%s: the peer package is the entry namespace", file.path)
		}
		for _, object := range declarations(file.syntax) {
			if strings.HasSuffix(strings.ToLower(object.Name), "facade") {
				t.Errorf("%s: %s has a facade suffix", sources.fset.Position(object.Pos()), object.Name)
			}
		}
	}
	for _, peer := range peerContracts {
		dir := peerDirectory(peer.name)
		requireSourceFile(t, sources, dir+"/"+peer.name+".go")
		if !peer.mirrorsInEntry {
			requireSourceFile(t, sources, peer.mirrorFile())
			continue
		}
		for _, source := range sources.byDir[dir] {
			if path.Base(source.path) == "named.go" {
				t.Errorf("%s: this peer's stateless mirrors belong in %s", source.path, peer.mirrorFile())
			}
		}
	}
	requireSourceFile(t, sources, "subsystems/values/named.go")
	for _, adapter := range adapterContracts {
		if len(sources.byDir[adapter.dir]) == 0 {
			t.Errorf("%s: missing adapter package (owner %s)", adapter.dir, adapter.ownerFile)
		}
	}
	for _, pkg := range gateTypes(t) {
		for _, peer := range peerContracts {
			if pkg.dir == peerDirectory(peer.name) {
				checkNamedEntry(t, pkg, peer)
			}
		}
	}
}

// The canvas, diagrams and formats build briefs put their stateless mirrors in
// the entry file. Presentation keeps the separate pure mirror file from Stage 2.
func (peer peerContract) mirrorFile() string {
	if peer.mirrorsInEntry {
		return peerDirectory(peer.name) + "/" + peer.name + ".go"
	}
	return peerDirectory(peer.name) + "/named.go"
}

func requireSourceFile(t *testing.T, sources sourceInventory, filename string) {
	t.Helper()
	for _, source := range sources.byDir[path.Dir(filename)] {
		if source.path == filename {
			return
		}
	}
	t.Errorf("%s: missing required source file", filename)
}

func declarations(file *ast.File) []*ast.Ident {
	var names []*ast.Ident
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			names = append(names, decl.Name)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, spec.Name)
				case *ast.ValueSpec:
					names = append(names, spec.Names...)
				}
			}
		}
	}
	return names
}

func TestEntryPointPurity(t *testing.T) {
	sources := readGateSources(t)
	for _, peer := range peerContracts {
		requireSourceFile(t, sources, peerDirectory(peer.name)+"/"+peer.name+".go")
	}
	for _, pkg := range gateTypes(t) {
		for _, peer := range peerContracts {
			if pkg.dir != peerDirectory(peer.name) {
				continue
			}
			checkEntry(t, pkg, peer)
		}
	}
}

func checkEntry(t *testing.T, pkg checkedPackage, peer peerContract) {
	t.Helper()
	scope := pkg.pkg.Scope()
	filename := pkg.dir + "/" + peer.name + ".go"
	entry, ok := scope.Lookup(peer.entry).(*types.TypeName)
	if !ok {
		t.Errorf("%s: declare entry struct %s", filename, peer.entry)
		return
	}
	entryID, structure := baseStructType(entry.Type())
	if entry.IsAlias() || structure == nil || pkg.filename(entry.Pos()) != filename {
		t.Errorf("%s: %s must be a defined struct in %s", pkg.position(entry.Pos()), peer.entry, filename)
		return
	}
	checkEntryFields(t, pkg, peer, entry, structure)
	constructor := pkg.functionDecl(scope.Lookup("New"))
	if constructor == nil || pkg.filename(constructor.Pos()) != filename || !entryConstructor(pkg, constructor, entryID, peer.named) {
		t.Errorf("%s: New must construct %s in at most three delegation lines", filename, peer.entry)
	}
	methods := types.NewMethodSet(types.NewPointer(entry.Type()))
	count := 0
	for selection := range methods.Methods() {
		method := selection.Obj().(*types.Func)
		if !method.Exported() {
			continue
		}
		count++
		decl := pkg.functionDecl(method)
		if len(selection.Index()) != 1 || decl == nil || pkg.filename(decl.Pos()) != filename ||
			!thinDelegation(pkg, decl.Body, 3) || !entryCallsStayLocal(pkg, decl.Body) {
			t.Errorf("%s: %s.%s must delegate locally with no effects or policy in at most three nonblank body lines", pkg.position(entry.Pos()), peer.entry, method.Name())
		}
		if reason := mirrorViolation(pkg, peer, method); reason != "" {
			t.Errorf("%s: %s: %s", peer.mirrorFile(), method.Name(), reason)
		}
	}
	if count < 1 || count > 3 {
		t.Errorf("%s: %s has %d exported lifecycle methods, want 1–3", pkg.position(entry.Pos()), peer.entry, count)
	}
}

func checkEntryFields(t *testing.T, pkg checkedPackage, peer peerContract, entry *types.TypeName, structure *types.Struct) {
	t.Helper()
	if !peer.named {
		if structure.NumFields() != 0 {
			t.Errorf("%s: pure entry %s must have zero fields", pkg.position(entry.Pos()), peer.entry)
		}
		return
	}
	want := typeID{pkg.pkg.Path(), "engine"}
	if structure.NumFields() != 1 {
		t.Errorf("%s: %s must hold exactly one private engine field", pkg.position(entry.Pos()), peer.entry)
		return
	}
	field := structure.Field(0)
	id, _ := baseStructType(field.Type())
	if field.Exported() || field.Embedded() || id != want {
		t.Errorf("%s: %s must be a private, nonembedded engine field", pkg.position(field.Pos()), field.Name())
	}
}

func (pkg checkedPackage) functionDecl(object types.Object) *ast.FuncDecl {
	if object == nil {
		return nil
	}
	for _, file := range pkg.files {
		if pkg.filename(object.Pos()) != pkg.filename(file.Pos()) {
			continue
		}
		for _, node := range file.Decls {
			if decl, ok := node.(*ast.FuncDecl); ok && pkg.info.Defs[decl.Name] == object {
				return decl
			}
		}
	}
	return nil
}

func entryConstructor(pkg checkedPackage, declaration *ast.FuncDecl, want typeID, named bool) bool {
	signature := pkg.info.Defs[declaration.Name].Type().(*types.Signature)
	if signature.Results().Len() != 1 || !thinBody(pkg, declaration.Body, 3) {
		return false
	}
	id, _ := baseStructType(signature.Results().At(0).Type())
	if id != want {
		return false
	}
	if !named && (signature.Params().Len() != 0 || len(declaration.Body.List) != 1) {
		return false
	}
	ret, ok := declaration.Body.List[len(declaration.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	result := ast.Unparen(ret.Results[0])
	if !named {
		literal, ok := result.(*ast.CompositeLit)
		return ok && len(literal.Elts) == 0
	}
	if !entryCallsStayLocal(pkg, declaration.Body) {
		return false
	}
	if call, ok := result.(*ast.CallExpr); ok {
		ctor := callTarget(pkg.info, call.Fun)
		return ctor != nil && ctor.Name() != declaration.Name.Name && constructsType(ctor, want)
	}
	if pointer, ok := result.(*ast.UnaryExpr); ok && pointer.Op == token.AND {
		result = ast.Unparen(pointer.X)
	}
	literal, ok := result.(*ast.CompositeLit)
	return ok && len(literal.Elts) == 1
}

func callTarget(info *types.Info, expression ast.Expr) *types.Func {
	switch expression := ast.Unparen(expression).(type) {
	case *ast.Ident:
		fn, _ := info.Uses[expression].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[expression.Sel].(*types.Func)
		return fn
	case *ast.IndexExpr:
		return callTarget(info, expression.X)
	case *ast.IndexListExpr:
		return callTarget(info, expression.X)
	}
	return nil
}

func entryCallsStayLocal(pkg checkedPackage, body *ast.BlockStmt) bool {
	valid := true
	ast.Inspect(body, func(node ast.Node) bool {
		if !valid {
			return false
		}
		switch node := node.(type) {
		case *ast.CallExpr:
			fn := callTarget(pkg.info, node.Fun)
			valid = fn != nil && fn.Pkg() == pkg.pkg && fn.Name() != "init"
		case *ast.Ident:
			if variable, ok := pkg.info.Uses[node].(*types.Var); ok && !variable.IsField() &&
				variable.Pkg() != nil && variable.Parent() == variable.Pkg().Scope() {
				valid = false
			}
		}
		return valid
	})
	return valid
}

func thinBody(pkg checkedPackage, body *ast.BlockStmt, maxLines int) bool {
	if body == nil || len(body.List) == 0 {
		return false
	}
	// Count physical nonblank body lines using the AST's token spans. Comments
	// and empty lines add no behavior. Continuation lines still count.
	lines := map[int]bool{}
	valid := true
	for _, stmt := range body.List {
		for _, line := range statementLines(pkg, stmt) {
			lines[line] = true
		}
		ast.Inspect(stmt, func(node ast.Node) bool {
			if !valid {
				return false
			}
			switch node := node.(type) {
			case *ast.AssignStmt:
				valid = node.Tok == token.DEFINE
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt,
				*ast.SelectStmt, *ast.GoStmt, *ast.SendStmt, *ast.DeferStmt, *ast.FuncLit,
				*ast.IncDecStmt, *ast.BinaryExpr, *ast.BranchStmt, *ast.IndexExpr, *ast.SliceExpr:
				valid = false
			case *ast.UnaryExpr:
				valid = node.Op == token.AND
			}
			return valid
		})
		if !valid || len(lines) > maxLines {
			return false
		}
	}
	return true
}

func statementLines(pkg checkedPackage, stmt ast.Stmt) []int {
	start, end := pkg.position(stmt.Pos()), pkg.position(stmt.End())
	source, err := os.ReadFile(start.Filename)
	if err != nil {
		return []int{0, 1, 2, 3}
	}
	text := source[start.Offset:end.Offset]
	fset := token.NewFileSet()
	file := fset.AddFile(start.Filename, -1, len(text))
	var scan scanner.Scanner
	scan.Init(file, text, nil, 0)
	lines := map[int]bool{}
	for {
		pos, kind, literal := scan.Scan()
		if kind == token.EOF {
			return slices.Sorted(maps.Keys(lines))
		}
		line := file.Line(pos) + start.Line - 1
		lines[line] = true
		if kind == token.STRING {
			for i, segment := range strings.Split(literal, "\n") {
				if strings.TrimSpace(segment) != "" {
					lines[line+i] = true
				}
			}
		}
	}
}

func thinDelegation(pkg checkedPackage, body *ast.BlockStmt, maxLines int) bool {
	if !thinBody(pkg, body, maxLines) {
		return false
	}
	// A branch-free sequence of assignments alone is not a delegation.
	return delegatedCall(body.List[len(body.List)-1]) != nil
}

func delegatedCall(stmt ast.Stmt) *ast.CallExpr {
	switch stmt := stmt.(type) {
	case *ast.ReturnStmt:
		if len(stmt.Results) == 1 {
			call, _ := ast.Unparen(stmt.Results[0]).(*ast.CallExpr)
			return call
		}
	case *ast.ExprStmt:
		call, _ := ast.Unparen(stmt.X).(*ast.CallExpr)
		return call
	}
	return nil
}

func mirrorViolation(pkg checkedPackage, peer peerContract, method *types.Func) string {
	object := pkg.pkg.Scope().Lookup(method.Name())
	mirror := pkg.functionDecl(object)
	if mirror == nil || pkg.filename(mirror.Pos()) != peer.mirrorFile() {
		return "missing package mirror in the configured entry file"
	}
	if !types.Identical(object.Type(), method.Type()) {
		return "package mirror parameters and results must match the lifecycle method"
	}
	if !thinDelegation(pkg, mirror.Body, 1) || len(mirror.Body.List) != 1 || !entryCallsStayLocal(pkg, mirror.Body) {
		return "package mirror must consist of one local delegation expression"
	}
	call := delegatedCall(mirror.Body.List[0])
	if !peer.named {
		entry := pkg.functionDecl(method)
		if entry == nil || entry.Body == nil || len(entry.Body.List) == 0 {
			return "missing lifecycle delegate"
		}
		expected := delegatedCall(entry.Body.List[len(entry.Body.List)-1])
		if expected == nil || callTarget(pkg.info, expected.Fun) != callTarget(pkg.info, call.Fun) {
			return "pure mirror must call the same Tier 2 operation as the entry method"
		}
		return ""
	}
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || callTarget(pkg.info, selector) != method {
		return "named mirror must call the corresponding entry method"
	}
	lookup, ok := ast.Unparen(selector.X).(*ast.CallExpr)
	if !ok || !usesDefaultInstance(pkg, lookup) {
		return "named mirror must resolve the explicitly registered default instance"
	}
	return ""
}

func usesDefaultInstance(pkg checkedPackage, call *ast.CallExpr) bool {
	lookup := pkg.functionDecl(callTarget(pkg.info, call.Fun))
	if lookup == nil || lookup.Body == nil || pkg.filename(lookup.Pos()) != pkg.dir+"/named.go" {
		return false
	}
	defaultFound := false
	ast.Inspect(lookup.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		fn := callTarget(pkg.info, call.Fun)
		literal, ok := ast.Unparen(call.Args[0]).(*ast.BasicLit)
		if !ok || fn == nil || fn != pkg.pkg.Scope().Lookup("Get") || literal.Kind != token.STRING {
			return true
		}
		key, _ := strconv.Unquote(literal.Value)
		defaultFound = defaultFound || key == "default"
		return true
	})
	return defaultFound
}

func checkNamedEntry(t *testing.T, pkg checkedPackage, peer peerContract) {
	t.Helper()
	scope := pkg.pkg.Scope()
	namedID := typeID{modulePath + "/subsystems/values", "Named"}
	registryCount := 0
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		if _, variable := object.(*types.Var); variable && !peer.named &&
			(pkg.filename(object.Pos()) == pkg.dir+"/named.go" || pkg.filename(object.Pos()) == pkg.dir+"/"+peer.name+".go") {
			t.Errorf("%s: stateless entry files must not retain package state", pkg.position(object.Pos()))
		}
		if _, found := findNamedType(object.Type(), func(id typeID) bool { return id == namedID }, false, false); found {
			registry, ok := object.(*types.Var)
			if !peer.named || !ok || object.Exported() || pkg.filename(object.Pos()) != pkg.dir+"/named.go" ||
				!instanceRegistry(registry.Type(), pkg.pkg.Path(), peer.entry) {
				t.Errorf("%s: Named may appear only as the private registry of a stateful entry", pkg.position(object.Pos()))
				continue
			}
			registryCount++
		}
	}
	for _, name := range []string{"Register", "Get", "Remove", "Keys"} {
		object := scope.Lookup(name)
		if !peer.named && object != nil {
			t.Errorf("%s: pure peer must not expose instance registry function %s", pkg.position(object.Pos()), name)
		}
		if !peer.named {
			continue
		}
		decl := pkg.functionDecl(object)
		if decl == nil || pkg.filename(decl.Pos()) != pkg.dir+"/named.go" ||
			!thinDelegation(pkg, decl.Body, 3) || !delegatesToNamed(pkg, decl, namedID) {
			t.Errorf("%s/named.go: %s must delegate to the thread-safe Named registry", pkg.dir, name)
		}
	}
	if peer.named && registryCount != 1 {
		t.Errorf("%s/named.go: found %d private values.Named registries for %s, want one", pkg.dir, registryCount, peer.entry)
	}
}

func instanceRegistry(typ types.Type, packagePath, entry string) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok || named.Obj().Pkg().Path() != modulePath+"/subsystems/values" ||
		named.Obj().Name() != "Named" || named.TypeArgs().Len() != 1 {
		return false
	}
	id, _ := baseStructType(named.TypeArgs().At(0))
	return id == (typeID{packagePath, entry})
}

func delegatesToNamed(pkg checkedPackage, decl *ast.FuncDecl, want typeID) bool {
	call := delegatedCall(decl.Body.List[len(decl.Body.List)-1])
	fn := callTarget(pkg.info, call.Fun)
	if fn == nil || fn.Name() != decl.Name.Name {
		return false
	}
	signature := fn.Type().(*types.Signature)
	if signature.Recv() == nil {
		return false
	}
	id, _ := baseStructType(signature.Recv().Type())
	return id == want
}

func TestEnginesSealed(t *testing.T) {
	sources := readGateSources(t)
	for _, peer := range peerContracts {
		if peer.engine {
			requireSourceFile(t, sources, peerDirectory(peer.name)+"/engine.go")
		}
	}
	for _, pkg := range gateTypes(t) {
		checkPrivateEngine(t, pkg)
		for source, leak := range pkg.erasedReturns(privateEngine) {
			t.Errorf("%s: public API returns a private engine %s", source, leak)
		}
		for source, leak := range pkg.exposedTypes(false, privateEngine) {
			t.Errorf("%s: %s; engines are private implementation state", source, leak)
		}
	}
}

func privateEngine(id typeID) bool {
	dir, local := localDirectory(id.pkg)
	return local && isPeer(dir) && strings.EqualFold(id.name, "engine")
}

func checkPrivateEngine(t *testing.T, pkg checkedPackage) {
	t.Helper()
	scope := pkg.pkg.Scope()
	for _, peer := range peerContracts {
		if pkg.dir != peerDirectory(peer.name) {
			continue
		}
		object := scope.Lookup("engine")
		if !peer.engine {
			if object != nil {
				t.Errorf("%s: %s has no adapter engine in the ownership manifest", pkg.position(object.Pos()), pkg.dir)
			}
			return
		}
		name, ok := object.(*types.TypeName)
		if !ok {
			t.Errorf("%s/engine.go: missing private engine type", pkg.dir)
			return
		}
		_, structure := baseStructType(name.Type())
		if structure == nil || name.IsAlias() || pkg.filename(name.Pos()) != pkg.dir+"/engine.go" {
			t.Errorf("%s: engine must be a private defined struct in engine.go", pkg.position(name.Pos()))
			return
		}
		for field := range structure.Fields() {
			if field.Exported() {
				t.Errorf("%s: engine field %s must be private", pkg.position(field.Pos()), field.Name())
			}
		}
	}
}

// These are inputs to geometry calculations. They contain detached integer
// coordinates/dimensions, have no ownership or model behavior, and are also
// safe to return by value. No other local type gets a field or literal waiver.
var localDescriptors = map[typeID][]string{
	{modulePath + "/subsystems/values", "Point"}: {"X", "Y"},
	{modulePath + "/subsystems/values", "Size"}:  {"Width", "Height"},
}

// Only directly used framework data protocols are listed here. A package
// import grant alone does not allow access to any of its struct fields.
var frameworkDescriptors = map[typeID]string{
	{ochazuke + "/ui", "ViewNode"}:              "projection node passed by value to the native renderer",
	{ochazuke + "/ui", "Crumb"}:                 "native trail element with label, command and arguments",
	{ochazuke + "/ui", "TrailOptions"}:          "declarative trail placement options passed to the native renderer",
	{ochazuke + "/ui", "ToneSpan"}:              "styled text span passed by value to native status/header widgets",
	{ochazuke + "/ui", "Theme"}:                 "palette and role data from the shared theme schema",
	{ochazuke + "/ui", "Badge"}:                 "label and style attached to a projected node",
	{ochazuke + "/ui", "ActionHint"}:            "caption and native action name",
	{ochazuke + "/ui", "TreeNode"}:              "detached tree value consumed by the native widget",
	{ochazuke + "/layout", "Constraints"}:       "value assigned to one layout node",
	{ochazuke + "/layout", "Solved"}:            "solved layout rectangles projected from the native shell",
	{ochazuke + "/layout", "Rect"}:              "detached layout rectangle coordinates",
	{ochazuke + "/core", "Binding"}:             "loaded key and action metadata at the framework boundary",
	{ochazuke + "/core", "Layer"}:               "detached binding layer scope metadata",
	{ochazuke + "/core", "Mode"}:                "loaded keymap mode data at the framework boundary",
	{ochazuke + "/core", "Command"}:             "native action descriptor carrying name and arguments",
	{ochazuke + "/core", "Pair"}:                "key/value pair value emitted by ParamPair form controls",
	{ochazuke + "/core", "Frame"}:               "detached focus/mode frame in the native state stack",
	{ochazuke + "/core", "State"}:               "detached native keymap state value",
	{ochazuke + "/core", "StepResult"}:          "detached state and effect list returned by keymap steps",
	{ochazuke + "/traits", "ItemSpan"}:          "item extent descriptor for native scroll trait calculations",
	{ochazuke + "/traits", "ScrollState"}:       "viewport scroll offset descriptor for native scroll trait calculations",
	{ochazuke + "/widgets/form", "FormResult"}:  "detached form command result value",
	{ochazuke + "/widgets/tree", "Node"}:        "detached tree node descriptor consumed by the native tree widget",
	{ochazuke + "/widgets/tree", "VisibleRow"}:  "detached visible row projection returned by the native tree widget",
	{ochazuke + "/widgets/picker", "Item"}:      "detached picker item descriptor consumed by the native picker widget",
	{oden, "Command"}:                           "resolved Oden command descriptor for host/catalog composition",
	{ochazuke + "/config", "BindingDiagnostic"}: "detached keymap validation diagnostic",
	{ochazuke + "/core", "CommandSpec"}:         "declarative signature of a native command",
	{ochazuke + "/core", "ParamSpec"}:           "declarative argument metadata",
	{ochazuke + "/core", "Ref"}:                 "native widget scope identity data",
	{ochazuke + "/core", "ContextFrame"}:        "the native context descriptor projected into the binding lookup",
	{ochazuke + "/core", "CommandEvent"}:        "a command payload admitted to the native event loop",
	{ochazuke + "/core", "KeyEvent"}:            "a translated keystroke admitted to the native event loop",
	{ochazuke + "/core", "CustomEffect"}:        "the native shell's custom-effect payload",
	{ochazuke + "/core", "PassToWidgetEffect"}:  "the native shell's widget input payload",
	{bubbletea, "KeyPressMsg"}:                  "keystroke payload used by scripted native input",
	{bubbletea, "Key"}:                          "detached native key code, modifier bits, and repeat state",
	{bubbletea, "KeyboardEnhancements"}:         "detached request flags sent to the terminal",
	{bubbletea, "WindowSizeMsg"}:                "resize payload used by scripted native input",
	{bubbletea, "View"}:                         "detached terminal content and presentation metadata",
	{oden, "ExitError"}:                         "error result with a process exit status and underlying error",
	{oden, "Parameter"}:                         "CLI positional argument or option descriptor",

	{ochazuke + "/core", "KeyQuery"}:               "detached mode, scope, and input context for native binding lookup",
	{ochazuke + "/widgets/bindings", "HelpSource"}: "detached context descriptor for the native bindings outline",

	{ochazuke + "/widgets/bindings", "HelpEntry"}:   "detached binding row returned by the native bindings outline",
	{ochazuke + "/widgets/bindings", "HelpOptions"}: "declarative grouping and order options for the native bindings outline",
	{ochazuke + "/widgets/palette", "Entry"}:        "detached command row consumed by the native palette",
	{ochazuke + "/widgets/palette", "Result"}:       "detached palette command result value",
}

// The catalog alone owns these private wire types. The enumerated shapes are
// serialized data used to admit/emit the universal record format. They cannot
// grow runtime fields or appear in the public Go API.
var catalogWireFields = map[string]map[string]string{
	// A typed reference and its ordered ancestry.
	"refData": {"Kind": "string", "ID": "string", "Path": "[]catalog.refData"},
	// One input/output record fed into the universal Property conversion.
	"rowData": {"Ref": "catalog.refData", "Properties": "map[string]any", "Editors": "map[string]string"},
	// One named source envelope, including precedence and detached rows.
	"layerData": {"Name": "string", "Priority": "int", "Entries": "[]catalog.rowData"},
	// Field schema metadata used by the same editor and validation pipeline.
	"fieldData": {
		"Key": "string", "Label": "string", "Editor": "string", "Type": "string", "Required": "bool",
		"Default": "any", "Choices": "[]string", "ChoiceKind": "string", "RefKind": "string",
	},
}

func isCatalogWire(id typeID) bool {
	return id.pkg == modulePath+"/subsystems/catalog" && catalogWireFields[id.name] != nil
}

func catalogWireShape(id typeID, structure *types.Struct) bool {
	fields := catalogWireFields[id.name]
	if structure == nil || structure.NumFields() != len(fields) {
		return false
	}
	for i := range structure.NumFields() {
		field := structure.Field(i)
		if !field.Exported() || field.Embedded() || !strings.Contains(structure.Tag(i), `json:"`) ||
			fields[field.Name()] != types.TypeString(field.Type(), (*types.Package).Name) {
			return false
		}
	}
	return true
}

func descriptorFields(id typeID, structure *types.Struct) bool {
	if _, ok := frameworkDescriptors[id]; ok {
		return true
	}
	if isCatalogWire(id) {
		return catalogWireShape(id, structure)
	}
	fields, ok := localDescriptors[id]
	if !ok || structure == nil || structure.NumFields() != len(fields) {
		return false
	}
	for field := range structure.Fields() {
		if !slices.Contains(fields, field.Name()) || !types.Identical(field.Type(), types.Typ[types.Int]) ||
			field.Embedded() || !field.Exported() {
			return false
		}
	}
	return true
}

func TestStatefulAggregatesEncapsulated(t *testing.T) {
	for _, pkg := range gateTypes(t) {
		for source, violation := range pkg.aggregateFields() {
			t.Errorf("%s: %s", source, violation)
		}
		for source, violation := range pkg.exposedTypes(false, isCatalogWire) {
			t.Errorf("%s: %s; catalog wire shapes are private I/O data", source, violation)
		}
		for source, violation := range pkg.unsealedForeignResults() {
			t.Errorf("%s: %s", source, violation)
		}
	}
}

func (pkg checkedPackage) aggregateFields() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			active := true
			declarations := pkg.structDeclarations(file)
			ast.Inspect(file, func(node ast.Node) bool {
				structure, ok := node.(*ast.StructType)
				if !active || !ok {
					return active
				}
				value, resolved := pkg.info.TypeOf(structure).(*types.Struct)
				if !resolved {
					active = yield(pkg.position(structure.Pos()), "unresolved struct field types")
					return active
				}
				id := declarations[structure]
				if descriptorFields(id, value) {
					return true
				}
				for field := range value.Fields() {
					if field.Exported() && !yield(pkg.position(field.Pos()), "stateful struct exposes field "+field.Name()) {
						active = false
						break
					}
				}
				return active
			})
			if !active {
				return
			}
		}
	}
}

func (pkg checkedPackage) structDeclarations(file *ast.File) map[*ast.StructType]typeID {
	declarations := map[*ast.StructType]typeID{}
	for node := range ast.Preorder(file) {
		spec, ok := node.(*ast.TypeSpec)
		if !ok {
			continue
		}
		if structure, ok := ast.Unparen(spec.Type).(*ast.StructType); ok {
			name := pkg.info.Defs[spec.Name].(*types.TypeName)
			declarations[structure] = namedID(name)
		}
	}
	return declarations
}

func TestNoCrossTypeFieldAccess(t *testing.T) {
	for _, pkg := range gateTypes(t) {
		for source, violation := range pkg.crossTypeFields() {
			t.Errorf("%s: %s", source, violation)
		}
	}
}

func (pkg checkedPackage) crossTypeFields() iter.Seq2[token.Position, string] {
	return func(yield func(token.Position, string) bool) {
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				var owner *types.Func
				if fn, ok := decl.(*ast.FuncDecl); ok {
					owner, _ = pkg.info.Defs[fn.Name].(*types.Func)
				}
				for node := range ast.Preorder(decl) {
					switch node := node.(type) {
					case *ast.SelectorExpr:
						if message := pkg.fieldSelectionViolation(node, owner); message != "" &&
							!yield(pkg.position(node.Sel.Pos()), message) {
							return
						}
					case *ast.CompositeLit:
						if message := pkg.literalViolation(node, owner); message != "" &&
							!yield(pkg.position(node.Pos()), message) {
							return
						}
					case *ast.CallExpr:
						if message := pkg.stateConversion(node); message != "" && !yield(pkg.position(node.Pos()), message) {
							return
						}
					}
				}
			}
		}
	}
}

func (pkg checkedPackage) fieldSelectionViolation(expression *ast.SelectorExpr, owner *types.Func) string {
	selection := pkg.info.Selections[expression]
	if selection == nil || selection.Kind() != types.FieldVal {
		return ""
	}
	receiver := selection.Recv()
	for _, index := range selection.Index() {
		id, structure := baseStructType(receiver)
		if structure == nil || index >= structure.NumFields() {
			return "unresolved embedded field path for " + expression.Sel.Name
		}
		field := structure.Field(index)
		ownType := nonanonymousOwner(id, receiverOf(owner))
		if !ownType && !descriptorFields(id, structure) && !adapterField(pkg.filename(expression.Pos()), id, field.Name()) {
			return "cross-type field access to " + fieldLabel(id, field.Name()) + "; use the declaring type's method"
		}
		receiver = field.Type()
	}
	return ""
}

func (pkg checkedPackage) stateConversion(call *ast.CallExpr) string {
	if len(call.Args) != 1 || !pkg.info.Types[call.Fun].IsType() {
		return ""
	}
	from, source := baseStructType(pkg.info.TypeOf(call.Args[0]))
	to, target := baseStructType(pkg.info.TypeOf(call))
	if source == nil || target == nil || source.NumFields() == 0 || from == to ||
		descriptorFields(from, source) && descriptorFields(to, target) {
		return ""
	}
	return "converts struct state across owners: " + from.String() + " to " + to.String()
}

func adapterField(file string, id typeID, field string) bool {
	switch file {
	case hostPath + "/cli.go":
		if id == (typeID{oden, "Ctx"}) {
			// WithDefault provides context/argv. Oden v1.1's descriptor has
			// the remaining explicit fields needed to forward that invocation.
			return slices.Contains([]string{"App", "Args", "Context", "Name", "Stdin", "Stdout", "Stderr"}, field)
		}
		if id == (typeID{oden, "App"}) {
			// The host sets catalog-provided help notes and forwards the
			// specific streams already configured via Oden.WithStdio.
			return slices.Contains([]string{"HelpText", "Stdin", "Stdout", "Stderr"}, field)
		}
	case "subsystems/formats/ommd.go":
		// encoding/json supplies byte provenance as ordinary error data.
		return id.pkg == "encoding/json" && field == "Offset" &&
			slices.Contains([]string{"SyntaxError", "UnmarshalTypeError"}, id.name)
	case "ext/terminal/transport.go":
		// The native Shell exposes these callbacks and frame values through
		// fields. The terminal adapter alone connects that driver protocol.
		if id == (typeID{ochazuke + "/tea", "Shell"}) {
			return slices.Contains([]string{"AppFacts", "Engine", "OnPassThrough", "OnCustom", "Theme", "State", "LastEffects", "Renderer"}, field)
		}
		if id == (typeID{ochazuke + "/ui", "Renderer"}) {
			return field == "Trail"
		}
	case "subsystems/workspace/draft.go":
		return id == (typeID{ochazuke + "/widgets/form", "Model"}) &&
			slices.Contains([]string{"SubmitLabel", "SubmitRow", "Editing", "Specs"}, field)
	case "subsystems/workspace/outline.go":
		return id == (typeID{ochazuke + "/widgets/tree", "Model"}) && field == "Offset"
	case "subsystems/workspace/bindings.go":
		// The native bindings outline exposes its shared navigator as Tree.
		return id == (typeID{ochazuke + "/widgets/bindings", "Help"}) && field == "Tree" ||
			id == (typeID{ochazuke + "/widgets/tree", "Model"}) && field == "MatchMode" ||
			id == (typeID{ochazuke + "/widgets/input", "Line"}) && field == "Cursor"
	case "subsystems/workspace/palette.go":
		// The native palette exposes its list, argument form and settings as fields.
		return id == (typeID{ochazuke + "/widgets/palette", "Model"}) &&
			slices.Contains([]string{"ActiveEntry", "ActiveForm", "ChoiceResolver", "FocusForm", "Picker", "Placeholder"}, field) ||
			id == (typeID{ochazuke + "/widgets/picker", "Model"}) && field == "Filtering" ||
			id == (typeID{ochazuke + "/widgets/form", "Model"}) && slices.Contains([]string{"ChoiceResolver", "SubmitRow"}, field)
	}
	// exec.Cmd has no stream setters. Its command-local I/O wiring belongs
	// only to the exec adapter; no state elsewhere can read these fields.
	return path.Dir(file) == "ext/exec" && id == (typeID{"os/exec", "Cmd"}) &&
		slices.Contains([]string{"Stdin", "Stdout", "Stderr", "Dir", "WaitDelay"}, field)
}

func nonanonymousOwner(id, owner typeID) bool {
	return id.name != "" && id == owner
}

func receiverOf(fn *types.Func) typeID {
	if fn != nil {
		if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
			id, _ := baseStructType(recv.Type())
			return id
		}
	}
	return typeID{}
}

func fieldLabel(id typeID, name string) string {
	if id.name == "" {
		return "anonymous struct." + name
	}
	return id.String() + "." + name
}

func (pkg checkedPackage) literalViolation(literal *ast.CompositeLit, owner *types.Func) string {
	id, structure := baseStructType(pkg.info.TypeOf(literal))
	if structure == nil || len(literal.Elts) == 0 || descriptorFields(id, structure) {
		return ""
	}
	if adapterLiteral(pkg.filename(literal.Pos()), id, literal) {
		return ""
	}
	if nonanonymousOwner(id, receiverOf(owner)) || constructsType(owner, id) {
		for _, elt := range literal.Elts {
			if _, ok := elt.(*ast.KeyValueExpr); !ok {
				return "use keyed fields to initialize " + fieldLabel(id, "state")
			}
		}
		return ""
	}
	return "initializes " + fieldLabel(id, "state") + " outside its own method or constructor"
}

func adapterLiteral(file string, id typeID, literal *ast.CompositeLit) bool {
	if file != hostPath+"/cli.go" || id != (typeID{oden, "Ctx"}) {
		return false
	}
	for _, initializer := range literal.Elts {
		keyed, ok := initializer.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		field, ok := keyed.Key.(*ast.Ident)
		if !ok || !adapterField(file, id, field.Name) {
			return false
		}
	}
	return true
}

func constructsType(fn *types.Func, id typeID) bool {
	if fn == nil || id.name == "" || fn.Pkg() == nil || fn.Pkg().Path() != id.pkg {
		return false
	}
	signature := fn.Type().(*types.Signature)
	if signature.Recv() != nil {
		return false
	}
	for i := range signature.Results().Len() {
		if result, _ := baseStructType(signature.Results().At(i).Type()); result == id {
			return true
		}
	}
	return false
}

func TestSubsystemsMaxComplexity(t *testing.T) {
	const limit = 12
	sources := readGateSources(t)
	for _, file := range sources.files {
		for _, decl := range file.syntax.Decls {
			switch node := decl.(type) {
			case *ast.FuncDecl:
				if complexity := cyclomaticComplexity(node.Body); complexity > limit {
					t.Errorf("%s: %s has cyclomatic complexity %d, limit %d", sources.fset.PositionFor(node.Pos(), false), node.Name, complexity, limit)
				}
			case *ast.GenDecl:
				ast.Inspect(node, func(child ast.Node) bool {
					literal, ok := child.(*ast.FuncLit)
					if !ok {
						return true
					}
					if complexity := cyclomaticComplexity(literal.Body); complexity > limit {
						t.Errorf("%s: package initializer function has cyclomatic complexity %d, limit %d", sources.fset.PositionFor(literal.Pos(), false), complexity, limit)
					}
					return false
				})
			}
		}
	}
}

func cyclomaticComplexity(body *ast.BlockStmt) int {
	complexity := 1
	if body == nil {
		return complexity
	}
	ast.Inspect(body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			complexity++
		case *ast.CaseClause:
			if node.List != nil {
				complexity++
			}
		case *ast.CommClause:
			if node.Comm != nil {
				complexity++
			}
		case *ast.BinaryExpr:
			if node.Op == token.LAND || node.Op == token.LOR {
				complexity++
			}
		}
		return true
	})
	return complexity
}

func TestSubsystemsCleanRoom(t *testing.T) {
	sources := readGateSources(t)
	standard := standardPackages(t)
	for _, file := range sources.files {
		if !declaredOwner(path.Dir(file.path)) {
			t.Errorf("%s: production package is outside the Stage 2 ownership manifest; retire the legacy runtime at cutover", file.path)
			continue
		}
		for _, spec := range file.syntax.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if reason := importViolation(file.path, importPath, standard); reason != "" {
				t.Errorf("%s: %q: %s", sources.fset.Position(spec.Pos()), importPath, reason)
			}
		}
	}
	for _, pkg := range gateTypes(t) {
		for source, violation := range pkg.compiledInstances() {
			t.Errorf("%s: %s", source, violation)
		}
	}
}

// The registered owner fixtures run as normal Go tests in the final ./... gate.
// This test checks migration coverage without launching that suite a second
// time from the root package.
func TestBehavioralInvariants(t *testing.T) {
	fixtures, err := behavioralFixtures(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, invariant := range requiredBehavior {
		if !fixtures[invariant.dir][invariant.test] {
			t.Errorf("%s: missing %s for %s", invariant.dir, invariant.test, invariant.name)
		}
	}
}

var requiredBehavior = []struct{ name, dir, test string }{
	{"exclusive focus and pure frame", "subsystems/workspace", "TestExclusiveFocusAndRenderPurity"},
	{"bidirectional reveal", "subsystems/workspace", "TestPairedLocationReveal"},
	{"native overlay", "subsystems/workspace", "TestNativeOverlayFocusAndIsolation"},
	{"generic property mutation", "subsystems/workspace", "TestGenericPropertyMutation"},
	{"complete editable properties", "subsystems/presentation", "TestUniversalPropertyParity"},
	{"document lifecycle", "subsystems/documents", "TestDocumentLifecycle"},
	{"linked and exported outputs", "subsystems/documents", "TestLinkedAndExportedOutputs"},
	{"TUI and CLI output parity", "cmd/o-mmd", "TestCLIOutputParity"},
	{"registry parity", "subsystems/catalog", "TestRegistryParity"},
	{"native trails and opt-outs", "subsystems/presentation", "TestNativeTrailsAndOptOuts"},
}

func behavioralFixtures(root string) (map[string]map[string]bool, error) {
	fixtures := map[string]map[string]bool{}
	err := walkRepository(root, func(file string) error {
		if !strings.HasSuffix(file, "_test.go") || !declaredOwner(path.Dir(file)) {
			return nil
		}
		matches, err := build.Default.MatchFile(path.Join(root, path.Dir(file)), path.Base(file))
		if err != nil || !matches {
			return err
		}
		fset := token.NewFileSet()
		syntax, err := parser.ParseFile(fset, path.Join(root, file), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := path.Dir(file)
		if fixtures[dir] == nil {
			fixtures[dir] = map[string]bool{}
		}
		maps.Copy(fixtures[dir], runnableTests(syntax))
		return nil
	})
	return fixtures, err
}

func runnableTests(file *ast.File) map[string]bool {
	tests := map[string]bool{}
	testingName := ""
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		if importPath == "testing" {
			testingName = "testing"
			if spec.Name != nil {
				testingName = spec.Name.Name
			}
		}
	}
	for _, node := range file.Decls {
		decl, ok := node.(*ast.FuncDecl)
		if ok && decl.Recv == nil && decl.Body != nil && len(decl.Body.List) > 0 &&
			strings.HasPrefix(decl.Name.Name, "Test") && decl.Type.Params.NumFields() == 1 &&
			decl.Type.Results.NumFields() == 0 && testParameter(decl.Type.Params.List[0], testingName) {
			tests[decl.Name.Name] = true
		}
	}
	return tests
}

func testParameter(parameter *ast.Field, testingName string) bool {
	pointer, ok := parameter.Type.(*ast.StarExpr)
	if !ok || testingName == "" {
		return false
	}
	if testingName == "." {
		name, ok := pointer.X.(*ast.Ident)
		return ok && name.Name == "T"
	}
	selector, ok := pointer.X.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "T" {
		return false
	}
	importName, ok := selector.X.(*ast.Ident)
	return ok && importName.Name == testingName
}
