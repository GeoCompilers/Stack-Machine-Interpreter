package compiler

import (
	"fmt"
	"maps"
	"stack-machine-interpreter/internal/stackmachine"
)

type binding struct {
	location stackmachine.Location
	function *functionDeclaration
}
type pendingFunction struct {
	function *functionDeclaration
	names    map[string]binding
}

func (g *generator) allocate() stackmachine.Location {
	loc := stackmachine.Location{Kind: "Loc", Index: g.locals}
	g.locals++
	if g.locals > g.maxLocals {
		g.maxLocals = g.locals
	}
	return loc
}
func (g *generator) variable(name string) (stackmachine.Location, error) {
	b, ok := g.names[name]
	if !ok && !g.strict {
		return stackmachine.Location{Kind: "Glob", Name: name}, nil
	}
	if !ok {
		return stackmachine.Location{}, fmt.Errorf("compile: undefined variable %q", name)
	}
	if b.function != nil {
		return stackmachine.Location{}, fmt.Errorf("compile: function %q cannot be used as a variable", name)
	}
	return b.location, nil
}
func (g *generator) emitLocation(op string, loc stackmachine.Location) {
	if !g.strict && loc.Kind == "Glob" {
		g.emitString(op, loc.Name)
		return
	}
	g.instructions = append(g.instructions, map[string]any{op: loc})
}
func (g *generator) compileScope(s scopeStatement, exit string, global bool) (bool, error) {
	names, locals := g.names, g.locals
	g.names = maps.Clone(g.names)
	defer func() { g.names, g.locals = names, locals }()
	for _, d := range s.decls {
		if d.function != nil {
			d.function.label = g.label("fun_" + d.name)
			g.names[d.name] = binding{function: d.function}
		} else {
			loc := stackmachine.Location{Kind: "Glob", Name: d.name}
			if !global {
				loc = g.allocate()
			}
			g.names[d.name] = binding{location: loc}
		}
	}
	if global {
		g.globals = maps.Clone(g.names)
	}
	for _, d := range s.decls {
		if d.function != nil {
			visible := maps.Clone(g.globals)
			for name, b := range g.names {
				if b.function != nil {
					visible[name] = b
				}
			}
			g.functions = append(g.functions, pendingFunction{d.function, visible})
		} else {
			b := g.names[d.name]
			if b.function == nil {
				g.emitConst(0)
				g.emitLocation("ST", b.location)
			}
		}
	}
	return g.compileStatement(s.body, exit)
}
func (g *generator) compileCall(c callExpression) error {
	b, ok := g.names[c.name]
	if !ok || b.function == nil {
		return fmt.Errorf("compile: undefined function %q", c.name)
	}
	if len(c.args) != len(b.function.args) {
		return fmt.Errorf("compile: function %q expects %d arguments, got %d", c.name, len(b.function.args), len(c.args))
	}
	if len(c.args) == 1 {
		if err := g.compileExpression(c.args[0]); err != nil {
			return err
		}
		g.emitString("CALL", b.function.label)
		return nil
	}
	base := g.locals
	defer func() { g.locals = base }()
	slots := make([]stackmachine.Location, len(c.args))
	for i, arg := range c.args {
		slots[i] = g.allocate()
		if err := g.compileExpression(arg); err != nil {
			return err
		}
		g.emitLocation("ST", slots[i])
	}
	for i := len(slots) - 1; i >= 0; i-- {
		g.emitLocation("LD", slots[i])
	}
	g.emitString("CALL", b.function.label)
	return nil
}
func (g *generator) compileFunction(p pendingFunction) error {
	g.names = p.names
	g.locals, g.maxLocals = 0, 0
	g.returnLabel = g.label("return")
	g.emitString("LABEL", p.function.label)
	begin := len(g.instructions)
	g.emit("BEGIN")
	for i, name := range p.function.args {
		g.names[name] = binding{location: stackmachine.Location{Kind: "Arg", Index: i}}
	}
	exit := g.label("body_end")
	used, err := g.compileStatement(p.function.body, exit)
	if err != nil {
		return err
	}
	if used {
		g.emitString("LABEL", exit)
	}
	g.emitConst(0)
	g.emitString("LABEL", g.returnLabel)
	g.emit("END")
	g.instructions[begin] = map[string]any{"BEGIN": []int{len(p.function.args), g.maxLocals}}
	return nil
}

// Legacy ASTs have no declaration scopes and retain implicit global variables.
func hasScopes(node statement) bool {
	switch s := node.(type) {
	case scopeStatement:
		return true
	case blockStatement:
		for _, child := range s.statements {
			if hasScopes(child) {
				return true
			}
		}
	case ifStatement:
		return hasScopes(s.then) || hasScopes(s.otherwise)
	case whileStatement:
		return hasScopes(s.body)
	case doStatement:
		return hasScopes(s.body)
	case switchStatement:
		for _, branch := range s.branches {
			if hasScopes(branch.body) {
				return true
			}
		}
	}
	return false
}
