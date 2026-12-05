package render

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"text/template/parse"
)

var (
	anyType    = reflect.TypeOf((*any)(nil)).Elem()
	stringType = reflect.TypeOf("")
	boolType   = reflect.TypeOf(false)
	intType    = reflect.TypeOf(0)
	floatType  = reflect.TypeOf(float64(0))
)

// builtinFuncs lists standard text/template built-in functions that do not appear
// in the user's FuncMap.
var builtinFuncs = map[string]bool{
	"and":      true,
	"call":     true,
	"html":     true,
	"index":    true,
	"slice":    true,
	"js":       true,
	"len":      true,
	"not":      true,
	"or":       true,
	"print":    true,
	"printf":   true,
	"println":  true,
	"urlquery": true,
	"eq":       true,
	"ne":       true,
	"lt":       true,
	"le":       true,
	"gt":       true,
	"ge":       true,
}

type visitKey struct {
	tmplName string
	dotType  reflect.Type
}

// Validate statically walks the parsed AST of every template in bindings and
// verifies that all field accesses, method calls, range/with scopes, template
// invocations, and function calls are valid for the bound Go view-model types.
func (e *Engine) Validate(bindings map[string]any) error {
	if len(bindings) == 0 {
		return nil
	}

	// Ensure every top-level parsed .tmpl file is explicitly bound to a view model.
	for _, t := range e.tmpl.Templates() {
		name := t.Name()
		if name == "" || !strings.HasSuffix(name, ".tmpl") {
			continue
		}
		if _, ok := bindings[name]; !ok {
			return fmt.Errorf("unbound template %q: register its Go view-model type in bindings", name)
		}
	}

	names := make([]string, 0, len(bindings))
	for name := range bindings {
		names = append(names, name)
	}
	sort.Strings(names)

	c := &typeChecker{
		engine:  e,
		visited: make(map[visitKey]bool),
	}

	for _, name := range names {
		sample := bindings[name]
		var rootType reflect.Type
		if sample == nil {
			rootType = anyType
		} else {
			rootType = reflect.TypeOf(sample)
		}
		if err := c.checkTemplate(name, rootType); err != nil {
			return err
		}
	}
	return nil
}

type typeChecker struct {
	engine  *Engine
	visited map[visitKey]bool
}

type scope struct {
	tmplName string
	root     reflect.Type
	dot      reflect.Type
	vars     map[string]reflect.Type
}

func (s scope) clone(newDot reflect.Type) scope {
	varsCopy := make(map[string]reflect.Type, len(s.vars))
	for k, v := range s.vars {
		varsCopy[k] = v
	}
	return scope{
		tmplName: s.tmplName,
		root:     s.root,
		dot:      newDot,
		vars:     varsCopy,
	}
}

func (c *typeChecker) checkTemplate(name string, dotType reflect.Type) error {
	t := c.engine.tmpl.Lookup(name)
	if t == nil || t.Tree == nil || t.Tree.Root == nil {
		return fmt.Errorf("template %q is not defined", name)
	}
	key := visitKey{tmplName: name, dotType: dotType}
	if c.visited[key] {
		return nil
	}
	c.visited[key] = true

	sc := scope{
		tmplName: name,
		root:     dotType,
		dot:      dotType,
		vars:     map[string]reflect.Type{"$": dotType},
	}
	return c.checkList(t.Tree.Root, sc)
}

func (c *typeChecker) checkList(list *parse.ListNode, sc scope) error {
	if list == nil {
		return nil
	}
	for _, node := range list.Nodes {
		if err := c.checkNode(node, &sc); err != nil {
			return err
		}
	}
	return nil
}

func (c *typeChecker) checkNode(node parse.Node, sc *scope) error {
	switch n := node.(type) {
	case *parse.TextNode, *parse.CommentNode, *parse.BreakNode, *parse.ContinueNode:
		return nil

	case *parse.ActionNode:
		_, err := c.evalPipe(n.Pipe, sc)
		return err

	case *parse.IfNode:
		if _, err := c.evalPipe(n.Pipe, sc); err != nil {
			return err
		}
		if err := c.checkList(n.List, sc.clone(sc.dot)); err != nil {
			return err
		}
		return c.checkList(n.ElseList, sc.clone(sc.dot))

	case *parse.WithNode:
		withSc := sc.clone(sc.dot)
		pipeType, err := c.evalPipe(n.Pipe, &withSc)
		if err != nil {
			return err
		}
		withSc.dot = pipeType
		if err := c.checkList(n.List, withSc); err != nil {
			return err
		}
		return c.checkList(n.ElseList, sc.clone(sc.dot))

	case *parse.RangeNode:
		rangeSc := sc.clone(sc.dot)
		collType, err := c.evalPipe(n.Pipe, &rangeSc)
		if err != nil {
			return err
		}
		keyType, elemType, err := rangeElemTypes(collType, sc.tmplName, n.String())
		if err != nil {
			return err
		}
		rangeSc.dot = elemType
		// Handle `range $v := .Slice` or `range $k, $v := .Map`.
		if len(n.Pipe.Decl) == 1 {
			rangeSc.vars[n.Pipe.Decl[0].Ident[0]] = elemType
		} else if len(n.Pipe.Decl) == 2 {
			rangeSc.vars[n.Pipe.Decl[0].Ident[0]] = keyType
			rangeSc.vars[n.Pipe.Decl[1].Ident[0]] = elemType
		}
		if err := c.checkList(n.List, rangeSc); err != nil {
			return err
		}
		return c.checkList(n.ElseList, sc.clone(sc.dot))

	case *parse.TemplateNode:
		argType := anyType
		if n.Pipe != nil {
			var err error
			argType, err = c.evalPipe(n.Pipe, sc)
			if err != nil {
				return err
			}
		} else {
			argType = nil
		}
		if argType == nil {
			argType = anyType
		}
		return c.checkTemplate(n.Name, argType)

	default:
		return nil
	}
}

func (c *typeChecker) evalPipe(pipe *parse.PipeNode, sc *scope) (reflect.Type, error) {
	if pipe == nil {
		return anyType, nil
	}
	var cur reflect.Type
	for i, cmd := range pipe.Cmds {
		var pipedIn reflect.Type
		if i > 0 {
			pipedIn = cur
		}
		t, err := c.evalCommand(cmd, sc, pipedIn)
		if err != nil {
			return nil, err
		}
		cur = t
	}
	if len(pipe.Decl) == 1 && !pipe.IsAssign {
		sc.vars[pipe.Decl[0].Ident[0]] = cur
	} else if len(pipe.Decl) == 1 && pipe.IsAssign {
		sc.vars[pipe.Decl[0].Ident[0]] = cur
	}
	return cur, nil
}

func (c *typeChecker) evalCommand(cmd *parse.CommandNode, sc *scope, pipedIn reflect.Type) (reflect.Type, error) {
	if len(cmd.Args) == 0 {
		return anyType, nil
	}
	first := cmd.Args[0]
	rest := cmd.Args[1:]

	// Evaluate all argument expressions first so nested expressions are always checked.
	argTypes := make([]reflect.Type, 0, len(rest)+1)
	for _, arg := range rest {
		t, err := c.evalArg(arg, sc)
		if err != nil {
			return nil, err
		}
		argTypes = append(argTypes, t)
	}
	if pipedIn != nil {
		argTypes = append(argTypes, pipedIn)
	}

	switch n := first.(type) {
	case *parse.IdentifierNode:
		return c.evalFuncCall(n.Ident, len(argTypes), sc.tmplName)
	case *parse.FieldNode:
		return resolveIdentChain(sc.dot, n.Ident, len(argTypes), sc.tmplName)
	case *parse.VariableNode:
		base, ok := sc.vars[n.Ident[0]]
		if !ok {
			return nil, fmt.Errorf("template %q: undefined variable %s", sc.tmplName, n.Ident[0])
		}
		if len(n.Ident) == 1 {
			return base, nil
		}
		return resolveIdentChain(base, n.Ident[1:], len(argTypes), sc.tmplName)
	case *parse.ChainNode:
		base, err := c.evalArg(n.Node, sc)
		if err != nil {
			return nil, err
		}
		return resolveIdentChain(base, n.Field, len(argTypes), sc.tmplName)
	default:
		return c.evalArg(first, sc)
	}
}

func (c *typeChecker) evalArg(arg parse.Node, sc *scope) (reflect.Type, error) {
	switch n := arg.(type) {
	case *parse.DotNode:
		return sc.dot, nil
	case *parse.NilNode:
		return anyType, nil
	case *parse.BoolNode:
		return boolType, nil
	case *parse.StringNode:
		return stringType, nil
	case *parse.NumberNode:
		if n.IsInt {
			return intType, nil
		}
		return floatType, nil
	case *parse.FieldNode:
		return resolveIdentChain(sc.dot, n.Ident, 0, sc.tmplName)
	case *parse.VariableNode:
		base, ok := sc.vars[n.Ident[0]]
		if !ok {
			return nil, fmt.Errorf("template %q: undefined variable %s", sc.tmplName, n.Ident[0])
		}
		if len(n.Ident) == 1 {
			return base, nil
		}
		return resolveIdentChain(base, n.Ident[1:], 0, sc.tmplName)
	case *parse.ChainNode:
		base, err := c.evalArg(n.Node, sc)
		if err != nil {
			return nil, err
		}
		return resolveIdentChain(base, n.Field, 0, sc.tmplName)
	case *parse.IdentifierNode:
		return c.evalFuncCall(n.Ident, 0, sc.tmplName)
	case *parse.PipeNode:
		return c.evalPipe(n, sc)
	default:
		return anyType, nil
	}
}

func (c *typeChecker) evalFuncCall(name string, numArgs int, tmplName string) (reflect.Type, error) {
	if builtinFuncs[name] {
		switch name {
		case "eq", "ne", "lt", "le", "gt", "ge", "not":
			return boolType, nil
		case "len":
			return intType, nil
		case "print", "printf", "println", "html", "js", "urlquery":
			return stringType, nil
		default:
			return anyType, nil
		}
	}
	fn, ok := c.engine.funcs[name]
	if !ok {
		return nil, fmt.Errorf("template %q: undefined function %q", tmplName, name)
	}
	ft := reflect.TypeOf(fn)
	if ft == nil || ft.Kind() != reflect.Func {
		return nil, fmt.Errorf("template %q: %q in FuncMap is not a function", tmplName, name)
	}
	if ft.IsVariadic() {
		if numArgs < ft.NumIn()-1 {
			return nil, fmt.Errorf("template %q: function %q expects at least %d args, got %d", tmplName, name, ft.NumIn()-1, numArgs)
		}
	} else if numArgs != ft.NumIn() {
		return nil, fmt.Errorf("template %q: function %q expects %d args, got %d", tmplName, name, ft.NumIn(), numArgs)
	}
	if ft.NumOut() == 0 {
		return anyType, nil
	}
	return ft.Out(0), nil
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
	case reflect.Chan:
		return intType, t.Elem(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return intType, t, nil
	default:
		return nil, nil, fmt.Errorf("template %q: cannot range over %s of non-iterable type %s", tmplName, expr, t)
	}
}

func resolveIdentChain(base reflect.Type, idents []string, finalArgs int, tmplName string) (reflect.Type, error) {
	cur := base
	for i, ident := range idents {
		argsForStep := 0
		if i == len(idents)-1 {
			argsForStep = finalArgs
		}
		next, err := resolveMember(cur, ident, argsForStep, tmplName)
		if err != nil {
			return nil, err
		}
		cur = next
	}
	return cur, nil
}

func resolveMember(t reflect.Type, name string, numArgs int, tmplName string) (reflect.Type, error) {
	if t == nil || t == anyType || t.Kind() == reflect.Interface {
		return anyType, nil
	}

	// Check methods on both t and *t (text/template auto-takes address for pointer receivers).
	if m, ok := lookupMethod(t, name); ok {
		return checkMethodSignature(m, name, numArgs, tmplName)
	}

	deref := t
	for deref.Kind() == reflect.Pointer {
		deref = deref.Elem()
		if m, ok := lookupMethod(deref, name); ok {
			return checkMethodSignature(m, name, numArgs, tmplName)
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
		if numArgs > 0 {
			return nil, fmt.Errorf("template %q: field %q on type %s is not a method (got %d args)", tmplName, name, t, numArgs)
		}
		return f.Type, nil
	case reflect.Map:
		if numArgs > 0 {
			return nil, fmt.Errorf("template %q: map key %q on type %s is not a method", tmplName, name, t)
		}
		return deref.Elem(), nil
	case reflect.Interface:
		return anyType, nil
	default:
		return nil, fmt.Errorf("template %q: cannot access field or method %q on type %s", tmplName, name, t)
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

func checkMethodSignature(m reflect.Method, name string, numArgs int, tmplName string) (reflect.Type, error) {
	mt := m.Type
	// Subtract 1 for receiver.
	expectedArgs := mt.NumIn() - 1
	if mt.IsVariadic() {
		if numArgs < expectedArgs-1 {
			return nil, fmt.Errorf("template %q: method %q expects at least %d args, got %d", tmplName, name, expectedArgs-1, numArgs)
		}
	} else if numArgs != expectedArgs {
		return nil, fmt.Errorf("template %q: method %q expects %d args, got %d", tmplName, name, expectedArgs, numArgs)
	}
	if mt.NumOut() == 0 {
		return anyType, nil
	}
	return mt.Out(0), nil
}
