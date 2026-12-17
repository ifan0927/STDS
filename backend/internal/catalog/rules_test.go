package catalog_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// The rules in this file keep every operation behind the use case
// framework (docs/adr/0011):
//
//   - An application package exposes operations only as usecase.UseCase or
//     usecase.Exempt values held in struct fields. Nothing else it exports
//     can run code: no exported function except New* constructors, no
//     exported method, and no exported variable, field, or constructor
//     result that holds a function or an interface.
//   - A New* constructor only builds: it returns one struct of its own
//     package, takes no context, and calls no port.
//   - Application code leaves transactions and audit entries to the
//     framework: it never names the framework's ports or builds Deps.
//   - An api package never names a port (an interface declared in the
//     application layer) or calls one, so it can reach the database only
//     through operations.
//   - Use cases are built only in application packages, exempt operations
//     only in the platform module's application package.

const (
	modulePath     = "stds/backend"
	frameworkPath  = modulePath + "/internal/platform/application/usecase"
	platformApp    = modulePath + "/internal/platform/application"
	platformDomain = modulePath + "/internal/platform/domain"
)

// layerOf returns the layer of a module package: the directory below
// internal/<module>, for that package and everything under it.
func layerOf(importPath string) string {
	rest, ok := strings.CutPrefix(importPath, modulePath+"/internal/")
	if !ok {
		return ""
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// isFramework is true only for the use case framework package itself, not
// for packages whose path merely starts the same way.
func isFramework(importPath string) bool { return importPath == frameworkPath }

func isApplicationLayer(importPath string) bool { return layerOf(importPath) == "application" }

// findings applies every rule that concerns p's layer.
func findings(p *checkedPackage) []string {
	c := &checker{p: p}
	switch {
	case isFramework(p.path):
		// The framework is what the rules protect; its own tests cover it.
	case isApplicationLayer(p.path):
		c.applicationPackage()
	case layerOf(p.path) == "api":
		c.apiPackage()
		c.apiUsesOnlyErrorModel()
	case layerOf(p.path) == "domain":
		c.domainIsPure()
	}
	c.errorCodes()
	sites := operationSites(p)
	c.out = append(c.out, sites.misplaced...)
	slices.Sort(c.out)
	return c.out
}

type checker struct {
	p   *checkedPackage
	out []string
}

func (c *checker) report(pos token.Pos, format string, args ...any) {
	c.out = append(c.out, fmt.Sprintf("%s: %s", c.p.fset.Position(pos), fmt.Sprintf(format, args...)))
}

func (c *checker) applicationPackage() {
	scope := c.p.pkg.Scope()
	for _, name := range scope.Names() {
		switch obj := scope.Lookup(name).(type) {
		case *types.Func:
			if obj.Exported() {
				c.constructor(obj)
			}
		case *types.Var:
			if why := carried(obj.Type()); obj.Exported() && why != "" {
				c.report(obj.Pos(), "exported variable %s holds %s; expose operations as usecase.UseCase fields", name, why)
			}
		case *types.TypeName:
			c.typeDecl(obj)
		}
	}
	for id, obj := range c.p.info.Uses {
		if obj.Pkg() == nil || !isFramework(obj.Pkg().Path()) {
			continue
		}
		switch obj := obj.(type) {
		case *types.TypeName:
			if types.IsInterface(obj.Type()) {
				c.report(id.Pos(), "application code must not use usecase.%s: only the framework runs transactions and writes audit entries", obj.Name())
			}
		case *types.Func:
			if obj.Name() == "NewDeps" {
				c.report(id.Pos(), "application code must not call usecase.NewDeps: only the composition root builds Deps")
			}
		}
	}
}

// constructor checks an exported function of an application package.
func (c *checker) constructor(fn *types.Func) {
	if !strings.HasPrefix(fn.Name(), "New") {
		c.report(fn.Pos(), "exported function %s; only New* constructors may be exported", fn.Name())
		return
	}
	sig := fn.Signature()
	if !c.returnsOwnStruct(sig) {
		c.report(fn.Pos(), "constructor %s must return exactly one value, a struct declared in this package (no error, interface, or function): it builds operations and must not be usable as one", fn.Name())
	}
	for i := range sig.Params().Len() {
		if t := sig.Params().At(i).Type(); types.TypeString(t, nil) == "context.Context" {
			c.report(fn.Pos(), "constructor %s takes a context.Context: constructors build operations, they do not run them", fn.Name())
		}
	}
	for _, file := range c.p.files {
		for _, decl := range file.Decls {
			if d, ok := decl.(*ast.FuncDecl); ok && d.Body != nil && c.p.info.Defs[d.Name] == fn {
				c.constructorBody(fn, d.Body)
			}
		}
	}
}

func (c *checker) returnsOwnStruct(sig *types.Signature) bool {
	if sig.Results().Len() != 1 {
		return false
	}
	t := types.Unalias(sig.Results().At(0).Type())
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() != c.p.pkg {
		return false
	}
	_, isStruct := named.Underlying().(*types.Struct)
	return isStruct
}

// constructorBody reports port calls made while building. Calls inside
// function literals are the operation bodies and run later, in Execute.
func (c *checker) constructorBody(fn *types.Func, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if s := c.p.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && types.IsInterface(s.Recv()) {
				c.report(n.Pos(), "constructor %s calls %s on an interface while building; do the work in an operation body", fn.Name(), sel.Sel.Name)
			}
		}
		return true
	})
}

// typeDecl checks a type declared in an application package, exported or
// not: an unexported type still reaches callers through a constructor
// result or an exported field.
func (c *checker) typeDecl(obj *types.TypeName) {
	named, ok := obj.Type().(*types.Named)
	if !ok || obj.IsAlias() || types.IsInterface(named) {
		// Interfaces are ports: they may be declared, but never exposed
		// (checked wherever a type is exposed) nor named by api code.
		return
	}
	for m := range named.Methods() {
		if m.Exported() {
			c.report(m.Pos(), "exported method %s.%s; expose operations as usecase.UseCase fields", obj.Name(), m.Name())
		}
	}
	methods := types.NewMethodSet(types.NewPointer(named))
	for sel := range methods.Methods() {
		m, ok := sel.Obj().(*types.Func)
		if !ok || !m.Exported() || len(sel.Index()) == 1 || !runsApplicationCode(m) {
			continue
		}
		c.report(obj.Pos(), "type %s promotes method %s from an embedded field; expose operations as usecase.UseCase fields", obj.Name(), m.Name())
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for f := range st.Fields() {
		if why := carried(f.Type()); f.Exported() && why != "" {
			c.report(f.Pos(), "exported field %s.%s holds %s; expose operations as usecase.UseCase fields", obj.Name(), f.Name(), why)
		}
	}
}

// runsApplicationCode reports whether calling m runs application-layer code
// other than the framework's own Execute methods: a method of an
// application type, or of any port.
func runsApplicationCode(m *types.Func) bool {
	if m.Pkg() == nil || !isApplicationLayer(m.Pkg().Path()) {
		return false
	}
	recv := m.Signature().Recv()
	return !isFramework(m.Pkg().Path()) || (recv != nil && types.IsInterface(recv.Type()))
}

// carried says what in a value of type t a caller outside the package
// could use to run code: a function or an interface, at any depth. It
// returns "" for plain data and for the framework's operation types.
func carried(t types.Type) string { return carriedIn(t, map[types.Type]bool{}) }

func carriedIn(t types.Type, seen map[types.Type]bool) string {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		obj := t.Obj()
		if obj.Pkg() == nil {
			if obj.Name() == "error" {
				return ""
			}
			return "the interface " + obj.Name()
		}
		if isFramework(obj.Pkg().Path()) && !types.IsInterface(t) {
			// usecase.UseCase and usecase.Exempt run only through Execute;
			// the framework's other types are plain data or opaque.
			return ""
		}
		if seen[t] {
			return ""
		}
		seen[t] = true
		if why := carriedIn(t.Underlying(), seen); why != "" {
			return fmt.Sprintf("%s (%s)", why, types.TypeString(t, nil))
		}
		return ""
	case *types.Signature:
		return "a function"
	case *types.Interface:
		return "an interface"
	case *types.TypeParam:
		return "a type parameter, which may be a function or an interface"
	case *types.Pointer:
		return carriedIn(t.Elem(), seen)
	case *types.Slice:
		return carriedIn(t.Elem(), seen)
	case *types.Array:
		return carriedIn(t.Elem(), seen)
	case *types.Chan:
		return carriedIn(t.Elem(), seen)
	case *types.Map:
		if why := carriedIn(t.Key(), seen); why != "" {
			return why
		}
		return carriedIn(t.Elem(), seen)
	case *types.Struct:
		for f := range t.Fields() {
			if !f.Exported() {
				continue // not reachable from outside the declaring package
			}
			if why := carriedIn(f.Type(), seen); why != "" {
				return why
			}
		}
	}
	return ""
}

func (c *checker) apiPackage() {
	for id, obj := range c.p.info.Uses {
		if obj.Pkg() == nil || !isApplicationLayer(obj.Pkg().Path()) {
			continue
		}
		from := obj.Pkg().Name()
		switch obj := obj.(type) {
		case *types.TypeName:
			switch {
			case types.IsInterface(obj.Type()):
				c.report(id.Pos(), "api code names the port %s.%s; reach it through an operation's Execute", from, obj.Name())
			case isFramework(obj.Pkg().Path()) && obj.Name() == "Deps":
				c.report(id.Pos(), "api code names usecase.Deps; only the composition root and application constructors handle it")
			}
		case *types.Func:
			recv := obj.Signature().Recv()
			switch {
			case recv != nil && types.IsInterface(recv.Type()):
				c.report(id.Pos(), "api code calls the port method %s.%s; reach it through an operation's Execute", from, obj.Name())
			case recv == nil && isFramework(obj.Pkg().Path()) && obj.Name() == "NewDeps":
				c.report(id.Pos(), "api code calls usecase.NewDeps; only the composition root builds Deps")
			}
		}
	}
}

// sites lists where a package builds operations.
type sites struct {
	useCases  int      // references to usecase.New
	exempt    int      // references to usecase.NewExempt
	misplaced []string // references in packages that may not build them
}

// operationSites finds every reference to the framework's constructors.
func operationSites(p *checkedPackage) sites {
	var s sites
	if isFramework(p.path) {
		return s
	}
	for id, obj := range p.info.Uses {
		fn, ok := obj.(*types.Func)
		if !ok || fn.Pkg() == nil || !isFramework(fn.Pkg().Path()) || fn.Signature().Recv() != nil {
			continue
		}
		switch fn.Name() {
		case "New":
			s.useCases++
			if !isApplicationLayer(p.path) {
				s.misplaced = append(s.misplaced, fmt.Sprintf("%s: usecase.New outside an application package; use cases are built only there", p.fset.Position(id.Pos())))
			}
		case "NewExempt":
			s.exempt++
			if p.path != platformApp {
				s.misplaced = append(s.misplaced, fmt.Sprintf("%s: usecase.NewExempt outside %s; only the platform module builds exempt operations", p.fset.Position(id.Pos()), platformApp))
			}
		}
	}
	return s
}

// errorCodes keeps every error code registered (docs/adr/0007). Code has
// only unexported fields, so outside the domain package the only Code
// literal is the zero value; inside it, only Define may build one. Define
// may only initialize a package-level variable of a domain-layer package,
// so every code exists at start-up, where the catalog lists them.
func (c *checker) errorCodes() {
	for _, file := range c.p.files {
		atPackageLevel := map[*ast.CallExpr]bool{}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				for _, v := range spec.(*ast.ValueSpec).Values {
					if call, ok := ast.Unparen(v).(*ast.CallExpr); ok {
						atPackageLevel[call] = true
					}
				}
			}
		}
		for _, decl := range file.Decls {
			inDefine := false
			if fd, ok := decl.(*ast.FuncDecl); ok && c.p.path == platformDomain && fd.Recv == nil && fd.Name.Name == "Define" {
				inDefine = true
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if isCodeType(c.p.info.TypeOf(n)) && !inDefine {
						c.report(n.Pos(), "composite literal of domain.Code: codes come only from domain.Define")
					}
				case *ast.CallExpr:
					if c.isDefine(n.Fun) && (!atPackageLevel[n] || layerOf(c.p.path) != "domain") {
						c.report(n.Pos(), "domain.Define outside a package-level variable of a domain package: codes must be registered at start-up")
					}
				}
				return true
			})
		}
	}
}

func isCodeType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == platformDomain && named.Obj().Name() == "Code"
}

func (c *checker) isDefine(fun ast.Expr) bool {
	var id *ast.Ident
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return false
	}
	fn, ok := c.p.info.Uses[id].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == platformDomain && fn.Name() == "Define" && fn.Signature().Recv() == nil
}

// domainStdlib is the standard library a domain package may import
// (docs/adr/0013). A nil list admits every member; otherwise only the
// listed members, plus all constants and every method except those in
// timeMethodsDenied. The package list must equal depguard's domain-pure
// list in .golangci.yml (TestDomainAllowlistMatchesLint).
var domainStdlib = map[string][]string{
	"cmp": nil, "errors": nil, "iter": nil, "maps": nil, "math": nil, "regexp": nil,
	"slices": nil, "sort": nil, "strconv": nil, "strings": nil, "unicode": nil, "unicode/utf8": nil,
	// Values and arithmetic only: nothing that reads the clock, waits, or
	// reads the local time zone (Now, Since, Until, Sleep, After, Tick,
	// timers, LoadLocation, Local).
	"time": {
		"Time", "Duration", "Month", "Weekday", "Location", "ParseError",
		"Date", "Unix", "UnixMilli", "UnixMicro", "Parse", "ParseDuration", "FixedZone", "UTC",
	},
}

// timeMethodsDenied are methods of time's types that read the environment.
var timeMethodsDenied = []string{"Local"}

// domainIsPure checks the imports and the use of package time in a domain
// package: domain code takes the current time as a parameter and touches
// no files, network, process, or global state.
func (c *checker) domainIsPure() {
	for _, file := range c.p.files {
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if cat, _ := classify(path); cat == catDomain {
				continue // direction between modules: dependencies_test.go
			}
			if _, ok := domainStdlib[path]; !ok {
				c.report(spec.Pos(), "domain imports %s, which is not on the domain allowlist (domainStdlib)", path)
			}
		}
	}
	for id, obj := range c.p.info.Uses {
		if obj.Pkg() == nil {
			continue
		}
		members, listed := domainStdlib[obj.Pkg().Path()]
		if !listed || members == nil {
			continue
		}
		switch o := obj.(type) {
		case *types.Const:
			continue
		case *types.Func:
			if o.Signature().Recv() != nil {
				if slices.Contains(timeMethodsDenied, o.Name()) {
					c.report(id.Pos(), "domain calls %s.%s: it reads the local time zone", obj.Pkg().Name(), o.Name())
				}
				continue
			}
		case *types.Var:
			if o.IsField() {
				continue
			}
		}
		if !slices.Contains(members, obj.Name()) {
			c.report(id.Pos(), "domain uses %s.%s, which is not on the domain allowlist: the current time is a parameter", obj.Pkg().Name(), obj.Name())
		}
	}
}

// errorModel is what api code may use from a domain package: the error
// model every layer shares (docs/adr/0014). Business rules, constants
// included, reach api code only through the application layer
// (docs/adr/0001: api -> application -> domain).
var errorModel = []string{"Code", "Kind", "Error", "Errors", "New", "AtField", "AsErrors", "Kinds"}

func (c *checker) apiUsesOnlyErrorModel() {
	selected := map[*ast.Ident]bool{}
	for sel, s := range c.p.info.Selections {
		if s.Obj().Pkg() == nil || layerOf(s.Obj().Pkg().Path()) != "domain" {
			continue
		}
		selected[sel.Sel] = true
		recv := s.Recv()
		if p, ok := recv.(*types.Pointer); ok {
			recv = p.Elem()
		}
		if named, ok := types.Unalias(recv).(*types.Named); !ok || !slices.Contains(errorModel, named.Obj().Name()) {
			c.report(sel.Sel.Pos(), "api code uses %s of a domain type outside the error model; business rules run in the application layer", sel.Sel.Name)
		}
	}
	for id, obj := range c.p.info.Uses {
		if selected[id] || obj.Pkg() == nil || layerOf(obj.Pkg().Path()) != "domain" {
			continue
		}
		switch o := obj.(type) {
		case *types.TypeName, *types.Func:
			if slices.Contains(errorModel, obj.Name()) {
				continue
			}
		case *types.Const:
			if types.TypeString(o.Type(), nil) == platformDomain+".Kind" {
				continue
			}
		case *types.Var:
			if isCodeType(o.Type()) {
				continue // a registered error code
			}
		}
		c.report(id.Pos(), "api code uses domain.%s; only the error model (%s and error codes) is shared with api, business rules run in the application layer", obj.Name(), strings.Join(errorModel, ", "))
	}
}
