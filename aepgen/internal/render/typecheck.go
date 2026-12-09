package render

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	controlStructures "github.com/nikolalohinski/gonja/v2/builtins/control_structures"
	"github.com/nikolalohinski/gonja/v2/nodes"
)

var (
	anyType         = reflect.TypeOf((*any)(nil)).Elem()
	stringType      = reflect.TypeOf("")
	stringSliceType = reflect.TypeOf([]string{})
	boolType        = reflect.TypeOf(false)
	intType         = reflect.TypeOf(0)
	floatType       = reflect.TypeOf(float64(0))
)

// loopInfoType models the Jinja2 `loop` helper object available inside {% for %}.
type loopInfoModel struct {
	Index     int
	Index0    int
	Revindex  int
	Revindex0 int
	First     bool
	Last      bool
	Length    int
	Depth     int
	Depth0    int
}

var loopInfoType = reflect.TypeOf(loopInfoModel{})

// jinjaLoopAttrs lists lowercase Jinja2 loop.* attributes supported by gonja.
var jinjaLoopAttrs = map[string]reflect.Type{
	"index":     intType,
	"index0":    intType,
	"revindex":  intType,
	"revindex0": intType,
	"first":     boolType,
	"last":      boolType,
	"length":    intType,
	"depth":     intType,
	"depth0":    intType,
	"previtem":  anyType,
	"nextitem":  anyType,
	"cycle":     anyType,
}

// jinjaBuiltinGlobals lists standard Jinja2 global identifiers available in gonja.
var jinjaBuiltinGlobals = map[string]reflect.Type{
	"true":      boolType,
	"True":      boolType,
	"false":     boolType,
	"False":     boolType,
	"none":      anyType,
	"None":      anyType,
	"range":     anyType,
	"dict":      anyType,
	"lipsum":    anyType,
	"cycler":    anyType,
	"joiner":    anyType,
	"namespace": anyType,
}

type macroCallKey struct {
	macro    *nodes.Macro
	argTypes string
}

// Validate statically walks the parsed gonja AST of every bound template and
// verifies that all variables, attribute accesses, loop element types, filters,
// tests, and local/imported macro invocations are valid for the bound Go
// view-model structs.
func (e *Engine) Validate(bindings map[string]any) error {
	// Ensure every loaded .j2 template file is explicitly registered in bindings.
	for _, name := range e.TemplateNames() {
		if _, ok := bindings[name]; !ok {
			return fmt.Errorf("unbound template %q: register its Go view-model type in bindings (or nil for macro-only partials)", name)
		}
	}

	names := make([]string, 0, len(bindings))
	for name := range bindings {
		names = append(names, name)
	}
	sort.Strings(names)

	macroOwners := make(map[*nodes.Macro]map[string]*nodes.Macro)
	for _, tmpl := range e.templates {
		macros := tmpl.Macros()
		for _, m := range macros {
			macroOwners[m] = macros
		}
	}

	c := &typeChecker{
		engine:        e,
		visitedMacros: make(map[macroCallKey]bool),
		macroOwners:   macroOwners,
	}

	for _, name := range names {
		tmpl, ok := e.templates[name]
		if !ok {
			return fmt.Errorf("template %q in bindings was not found in template directory", name)
		}
		sample := bindings[name]
		if sample == nil {
			// Macro-only partial: macros are type-checked when imported & called.
			continue
		}
		sc, err := newRootScope(name, reflect.TypeOf(sample))
		if err != nil {
			return err
		}
		root := tmpl.Root()
		if root == nil {
			continue
		}
		// Pre-register top-level macros defined in this template so forward/recursive calls resolve.
		for mName, m := range root.Macros {
			sc.macros[mName] = m
		}
		if err := c.checkNodes(root.Nodes, &sc); err != nil {
			return err
		}
	}
	return nil
}

type typeChecker struct {
	engine        *Engine
	visitedMacros map[macroCallKey]bool
	macroOwners   map[*nodes.Macro]map[string]*nodes.Macro
}

type scope struct {
	tmplName string
	vars     map[string]reflect.Type
	macros   map[string]*nodes.Macro
}

func newRootScope(tmplName string, rootType reflect.Type) (scope, error) {
	sc := scope{
		tmplName: tmplName,
		vars:     make(map[string]reflect.Type),
		macros:   make(map[string]*nodes.Macro),
	}
	for k, v := range jinjaBuiltinGlobals {
		sc.vars[k] = v
	}

	t := rootType
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.IsExported() {
				sc.vars[f.Name] = f.Type
			}
		}
		addMethods := func(mt reflect.Type) {
			for i := 0; i < mt.NumMethod(); i++ {
				m := mt.Method(i)
				if m.IsExported() {
					if _, exists := sc.vars[m.Name]; !exists {
						sc.vars[m.Name] = m.Type
					}
				}
			}
		}
		addMethods(rootType)
		if rootType.Kind() != reflect.Pointer {
			addMethods(reflect.PointerTo(rootType))
		}
	case reflect.Map:
		// Map-backed dynamic context cannot be narrowed further.
	default:
		return scope{}, fmt.Errorf("template %q binding must be a struct (or nil for partials), got %s", tmplName, rootType)
	}
	return sc, nil
}

func (s scope) clone() scope {
	varsCopy := make(map[string]reflect.Type, len(s.vars))
	for k, v := range s.vars {
		varsCopy[k] = v
	}
	macrosCopy := make(map[string]*nodes.Macro, len(s.macros))
	for k, v := range s.macros {
		macrosCopy[k] = v
	}
	return scope{
		tmplName: s.tmplName,
		vars:     varsCopy,
		macros:   macrosCopy,
	}
}

func (c *typeChecker) checkNodes(list []nodes.Node, sc *scope) error {
	for _, n := range list {
		if err := c.checkNode(n, sc); err != nil {
			return err
		}
	}
	return nil
}

func (c *typeChecker) checkNode(node nodes.Node, sc *scope) error {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *nodes.Data, *nodes.Comment:
		return nil

	case *nodes.Wrapper:
		return c.checkNodes(n.Nodes, sc)

	case *nodes.Output:
		if _, err := c.evalExpr(n.Expression, sc); err != nil {
			return err
		}
		if n.Condition != nil {
			if _, err := c.evalExpr(n.Condition, sc); err != nil {
				return err
			}
		}
		if n.Alternative != nil {
			if _, err := c.evalExpr(n.Alternative, sc); err != nil {
				return err
			}
		}
		return nil

	case *nodes.ControlStructureBlock:
		return c.checkControlStructure(n.ControlStructure, sc)

	case nodes.ControlStructureBlock:
		return c.checkControlStructure(n.ControlStructure, sc)

	default:
		if expr, ok := node.(nodes.Expression); ok {
			_, err := c.evalExpr(expr, sc)
			return err
		}
		return nil
	}
}

func (c *typeChecker) checkControlStructure(cs nodes.ControlStructure, sc *scope) error {
	if cs == nil {
		return nil
	}
	switch s := cs.(type) {
	case *controlStructures.IfControlStructure:
		for _, cond := range s.Conditions {
			if _, err := c.evalExpr(cond, sc); err != nil {
				return err
			}
		}
		for _, w := range s.Wrappers {
			branchScope := sc.clone()
			if err := c.checkNodes(w.Nodes, &branchScope); err != nil {
				return err
			}
		}
		return nil

	case *controlStructures.ForControlStructure:
		collType, err := c.evalExpr(s.ObjectEvaluator, sc)
		if err != nil {
			return err
		}
		keyType, elemType, err := rangeElemTypes(collType, sc.tmplName, s.ObjectEvaluator.String())
		if err != nil {
			return err
		}
		bodyScope := sc.clone()
		bodyScope.vars["loop"] = loopInfoType
		if s.Value != "" {
			bodyScope.vars[s.Key] = keyType
			bodyScope.vars[s.Value] = elemType
		} else {
			bodyScope.vars[s.Key] = elemType
		}
		if s.IfCondition != nil {
			if _, err := c.evalExpr(s.IfCondition, &bodyScope); err != nil {
				return err
			}
		}
		if s.BodyWrapper != nil {
			if err := c.checkNodes(s.BodyWrapper.Nodes, &bodyScope); err != nil {
				return err
			}
		}
		if s.EmptyWrapper != nil {
			emptyScope := sc.clone()
			if err := c.checkNodes(s.EmptyWrapper.Nodes, &emptyScope); err != nil {
				return err
			}
		}
		return nil

	case *controlStructures.MacroControlStructure:
		if s.Macro != nil {
			sc.macros[s.Macro.Name] = s.Macro
		}
		return nil

	case *controlStructures.FromImportControlStructure:
		if strNode, ok := s.FilenameExpression.(*nodes.String); ok {
			importedTmpl, found := c.engine.templates[strNode.Val]
			if !found {
				return fmt.Errorf("template %q: imported template %q not found", sc.tmplName, strNode.Val)
			}
			importedMacros := importedTmpl.Macros()
			for alias, origName := range s.As {
				macro, ok := importedMacros[origName]
				if !ok {
					return fmt.Errorf("template %q: macro %q not found in %q", sc.tmplName, origName, strNode.Val)
				}
				sc.macros[alias] = macro
			}
			return nil
		}
		for alias, macro := range s.Macros {
			sc.macros[alias] = macro
		}
		return nil

	case *controlStructures.RawControlStructure,
		*controlStructures.BreakControlStructure,
		*controlStructures.ContinueControlStructure:
		return nil

	default:
		return nil
	}
}

func (c *typeChecker) evalExpr(expr nodes.Expression, sc *scope) (reflect.Type, error) {
	if expr == nil {
		return anyType, nil
	}
	switch e := expr.(type) {
	case *nodes.String:
		return stringType, nil
	case *nodes.Integer:
		return intType, nil
	case *nodes.Float:
		return floatType, nil
	case *nodes.Bool:
		return boolType, nil
	case *nodes.None:
		return anyType, nil

	case *nodes.Name:
		name := e.Name.Val
		if t, ok := sc.vars[name]; ok {
			return t, nil
		}
		if _, ok := sc.macros[name]; ok {
			return anyType, nil
		}
		return nil, fmt.Errorf("template %q: undefined variable %q", sc.tmplName, name)

	case *nodes.GetAttribute:
		baseType, err := c.evalNode(e.Node, sc)
		if err != nil {
			return nil, err
		}
		return resolveMember(baseType, e.Attribute, sc.tmplName)

	case *nodes.GetItem:
		baseType, err := c.evalNode(e.Node, sc)
		if err != nil {
			return nil, err
		}
		if _, err := c.evalNode(e.Arg, sc); err != nil {
			return nil, err
		}
		return indexElemType(baseType), nil

	case *nodes.GetSlice:
		baseType, err := c.evalNode(e.Node, sc)
		if err != nil {
			return nil, err
		}
		if e.Start != nil {
			if _, err := c.evalExpr(e.Start, sc); err != nil {
				return nil, err
			}
		}
		if e.End != nil {
			if _, err := c.evalExpr(e.End, sc); err != nil {
				return nil, err
			}
		}
		return baseType, nil

	case *nodes.Call:
		return c.evalCall(e, sc)

	case *nodes.FilteredExpression:
		curType, err := c.evalExpr(e.Expression, sc)
		if err != nil {
			return nil, err
		}
		for _, fc := range e.Filters {
			if !c.engine.env.Filters.Exists(fc.Name) {
				return nil, fmt.Errorf("template %q: undefined filter %q", sc.tmplName, fc.Name)
			}
			for _, arg := range fc.Args {
				if _, err := c.evalExpr(arg, sc); err != nil {
					return nil, err
				}
			}
			for _, kwarg := range fc.Kwargs {
				if _, err := c.evalExpr(kwarg, sc); err != nil {
					return nil, err
				}
			}
			curType = inferFilterResultType(fc.Name, curType)
		}
		return curType, nil

	case *nodes.TestExpression:
		if _, err := c.evalExpr(e.Expression, sc); err != nil {
			return nil, err
		}
		if e.Test != nil {
			if !c.engine.env.Tests.Exists(e.Test.Name) {
				return nil, fmt.Errorf("template %q: undefined test %q", sc.tmplName, e.Test.Name)
			}
			for _, arg := range e.Test.Args {
				if _, err := c.evalExpr(arg, sc); err != nil {
					return nil, err
				}
			}
			for _, kwarg := range e.Test.Kwargs {
				if _, err := c.evalExpr(kwarg, sc); err != nil {
					return nil, err
				}
			}
		}
		return boolType, nil

	case *nodes.BinaryExpression:
		if _, err := c.evalExpr(e.Left, sc); err != nil {
			return nil, err
		}
		if _, err := c.evalExpr(e.Right, sc); err != nil {
			return nil, err
		}
		return anyType, nil

	case *nodes.UnaryExpression:
		return c.evalExpr(e.Term, sc)

	case *nodes.Negation:
		if _, err := c.evalExpr(e.Term, sc); err != nil {
			return nil, err
		}
		return boolType, nil

	case *nodes.ConditionalExpression:
		if _, err := c.evalExpr(e.Condition, sc); err != nil {
			return nil, err
		}
		t1, err := c.evalExpr(e.Expression, sc)
		if err != nil {
			return nil, err
		}
		if e.Alternative != nil {
			if _, err := c.evalExpr(e.Alternative, sc); err != nil {
				return nil, err
			}
		}
		return t1, nil

	case *nodes.List:
		for _, item := range e.Val {
			if _, err := c.evalExpr(item, sc); err != nil {
				return nil, err
			}
		}
		return reflect.TypeOf([]any{}), nil

	case *nodes.Tuple:
		for _, item := range e.Val {
			if _, err := c.evalExpr(item, sc); err != nil {
				return nil, err
			}
		}
		return reflect.TypeOf([]any{}), nil

	case *nodes.Dict:
		for _, pair := range e.Pairs {
			if _, err := c.evalExpr(pair.Key, sc); err != nil {
				return nil, err
			}
			if _, err := c.evalExpr(pair.Value, sc); err != nil {
				return nil, err
			}
		}
		return reflect.TypeOf(map[string]any{}), nil

	default:
		return anyType, nil
	}
}

func (c *typeChecker) evalNode(node nodes.Node, sc *scope) (reflect.Type, error) {
	if expr, ok := node.(nodes.Expression); ok {
		return c.evalExpr(expr, sc)
	}
	return anyType, nil
}

func (c *typeChecker) evalCall(call *nodes.Call, sc *scope) (reflect.Type, error) {
	argTypes := make([]reflect.Type, 0, len(call.Args))
	for _, arg := range call.Args {
		t, err := c.evalExpr(arg, sc)
		if err != nil {
			return nil, err
		}
		argTypes = append(argTypes, t)
	}
	kwTypes := make(map[string]reflect.Type, len(call.Kwargs))
	for k, kwarg := range call.Kwargs {
		t, err := c.evalExpr(kwarg, sc)
		if err != nil {
			return nil, err
		}
		kwTypes[k] = t
	}

	// Direct call to a local or imported Jinja macro: statically type-check macro body!
	if nameNode, ok := call.Func.(*nodes.Name); ok {
		if macro, isMacro := sc.macros[nameNode.Name.Val]; isMacro {
			if err := c.checkMacroCall(macro, argTypes, kwTypes, sc); err != nil {
				return nil, err
			}
			return stringType, nil
		}
	}

	fnType, err := c.evalNode(call.Func, sc)
	if err != nil {
		return nil, err
	}
	if fnType == nil || fnType == anyType || fnType.Kind() != reflect.Func {
		return anyType, nil
	}
	// If fnType came from a struct method via Type.MethodByName, the receiver is
	// included in NumIn() only for method expressions, not bound values; handle both.
	if fnType.NumOut() == 0 {
		return anyType, nil
	}
	return fnType.Out(0), nil
}

func (c *typeChecker) checkMacroCall(macro *nodes.Macro, argTypes []reflect.Type, kwTypes map[string]reflect.Type, caller *scope) error {
	var sigParts []string
	macroScope := scope{
		tmplName: caller.tmplName + " -> macro " + macro.Name,
		vars:     make(map[string]reflect.Type),
		macros:   make(map[string]*nodes.Macro),
	}
	for k, v := range jinjaBuiltinGlobals {
		macroScope.vars[k] = v
	}
	// Macros can call themselves, sibling macros from their defining template,
	// and any macros visible in caller scope.
	if siblings, ok := c.macroOwners[macro]; ok {
		for k, m := range siblings {
			macroScope.macros[k] = m
		}
	}
	for k, m := range caller.macros {
		macroScope.macros[k] = m
	}
	macroScope.macros[macro.Name] = macro

	for i, pair := range macro.Kwargs {
		paramName := ""
		switch kn := pair.Key.(type) {
		case *nodes.String:
			paramName = kn.Val
		case *nodes.Name:
			paramName = kn.Name.Val
		}
		if paramName == "" {
			continue
		}
		paramType := anyType
		if i < len(argTypes) {
			paramType = argTypes[i]
		} else if kt, ok := kwTypes[paramName]; ok {
			paramType = kt
		} else if pair.Value != nil {
			if dt, err := c.evalExpr(pair.Value, &macroScope); err == nil {
				paramType = dt
			}
		}
		macroScope.vars[paramName] = paramType
		sigParts = append(sigParts, paramName+"="+fmt.Sprint(paramType))
	}
	if macro.VarArgsName != "" {
		macroScope.vars[macro.VarArgsName] = reflect.TypeOf([]any{})
	}
	if macro.KwArgsName != "" {
		macroScope.vars[macro.KwArgsName] = reflect.TypeOf(map[string]any{})
	}

	key := macroCallKey{
		macro:    macro,
		argTypes: strings.Join(sigParts, ","),
	}
	if c.visitedMacros[key] {
		return nil
	}
	c.visitedMacros[key] = true

	if macro.Wrapper == nil {
		return nil
	}
	return c.checkNodes(macro.Wrapper.Nodes, &macroScope)
}

func inferFilterResultType(name string, inType reflect.Type) reflect.Type {
	switch name {
	case "quote", "lower", "upper", "trim", "join", "string", "replace", "title", "capitalize":
		return stringType
	case "doc_lines":
		return stringSliceType
	case "length", "int":
		return intType
	case "float":
		return floatType
	case "list":
		return inType
	default:
		return anyType
	}
}

func rangeElemTypes(t reflect.Type, tmplName, expr string) (keyType, elemType reflect.Type, err error) {
	if t == nil || t == anyType || t.Kind() == reflect.Interface {
		return anyType, anyType, nil
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return intType, t.Elem(), nil
	case reflect.Map:
		return t.Key(), t.Elem(), nil
	default:
		return nil, nil, fmt.Errorf("template %q: cannot iterate over %s of non-iterable type %s", tmplName, expr, t)
	}
}

func indexElemType(t reflect.Type) reflect.Type {
	if t == nil || t == anyType {
		return anyType
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return t.Elem()
	case reflect.String:
		return stringType
	default:
		return anyType
	}
}

func resolveMember(t reflect.Type, name string, tmplName string) (reflect.Type, error) {
	if t == nil || t == anyType || t.Kind() == reflect.Interface {
		return anyType, nil
	}
	if t == loopInfoType {
		if lt, ok := jinjaLoopAttrs[name]; ok {
			return lt, nil
		}
		return nil, fmt.Errorf("template %q: unknown loop attribute %q", tmplName, name)
	}

	if m, ok := lookupMethod(t, name); ok {
		return m.Type, nil
	}
	deref := t
	for deref.Kind() == reflect.Pointer {
		deref = deref.Elem()
		if m, ok := lookupMethod(deref, name); ok {
			return m.Type, nil
		}
	}

	switch deref.Kind() {
	case reflect.Struct:
		f, ok := deref.FieldByName(name)
		if !ok {
			return nil, fmt.Errorf("template %q: field or method %q not found on type %s", tmplName, name, t)
		}
		if !f.IsExported() {
			return nil, fmt.Errorf("template %q: field %q on type %s is unexported", tmplName, name, t)
		}
		return f.Type, nil
	case reflect.Map:
		return deref.Elem(), nil
	case reflect.Interface:
		return anyType, nil
	default:
		return nil, fmt.Errorf("template %q: cannot access attribute %q on type %s", tmplName, name, t)
	}
}

func lookupMethod(t reflect.Type, name string) (reflect.Method, bool) {
	if m, ok := t.MethodByName(name); ok && m.IsExported() {
		return m, true
	}
	if t.Kind() != reflect.Pointer {
		if m, ok := reflect.PointerTo(t).MethodByName(name); ok && m.IsExported() {
			return m, true
		}
	}
	return reflect.Method{}, false
}
