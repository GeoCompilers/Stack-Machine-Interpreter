package compiler

import (
	"maps"
	"sort"
	"strings"

	"stack-machine-interpreter/internal/runtime"
)

func (g *generator) compileSwitch(node switchStatement) error {
	if err := g.compileExpression(node.value); err != nil {
		return err
	}
	end := g.label("endMatch")
	failure := g.label("matchFailure")
	for i, branch := range node.branches {
		next := g.label("nextCase")
		if i == len(node.branches)-1 {
			next = failure
		}
		failures := map[int]string{0: next}
		g.emit("DUP")
		g.compilePattern(branch.pattern, 1, failures)
		names, locals := g.names, g.locals
		g.names = maps.Clone(g.names)
		var declare func(*runtime.Pattern)
		declare = func(p *runtime.Pattern) {
			if p.Kind == "bind" {
				g.names[p.Text] = binding{location: g.allocate()}
				declare(p.Inner)
			}
			for _, child := range p.Elements {
				declare(child)
			}
		}
		declare(branch.pattern)
		g.compileBindings(branch.pattern, nil)
		g.emit("DROP")

		leave := g.label("leaveCase")
		used, err := g.compileStatement(branch.body, leave)
		if err != nil {
			return err
		}
		if used {
			g.emitString("LABEL", leave)
		}
		g.names, g.locals = names, locals
		g.emitString("JMP", end)

		depths := make([]int, 0, len(failures))
		for depth := range failures {
			if depth != 0 {
				depths = append(depths, depth)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(depths)))
		for i, depth := range depths {
			g.emitString("LABEL", failures[depth])
			nextDepth := 0
			if i+1 < len(depths) {
				nextDepth = depths[i+1]
			}
			for range depth - nextDepth {
				g.emit("DROP")
			}
		}
		g.emitString("LABEL", next)
	}
	g.emit("MF")
	g.emitString("LABEL", end)
	return nil
}

func (g *generator) patternFailure(depth int, failures map[int]string) string {
	if label, ok := failures[depth]; ok {
		return label
	}
	label := g.label("failDrops")
	failures[depth] = label
	return label
}

func (g *generator) emitPattern(kind, name string, length int) {
	var operand any = kind
	if kind == "tag" {
		operand = map[string]any{"tag": map[string]any{"name": name, "length": length}}
	}
	g.instructions = append(g.instructions, map[string]any{"PATT": operand})
}

func (g *generator) compilePattern(p *runtime.Pattern, depth int, failures map[int]string) {
	fail := func(remaining int) {
		g.emitString("JZ", g.patternFailure(remaining, failures))
	}
	switch p.Kind {
	case "bind":
		g.compilePattern(p.Inner, depth, failures)
	case "wildcard":
		g.emit("DROP")
	case "#int", "#string", "#array", "#sexp":
		g.emitPattern(strings.TrimPrefix(p.Kind, "#"), "", 0)
		fail(depth - 1)
	case "const", "string":
		g.emit("DUP")
		kind := "int"
		if p.Kind == "string" {
			kind = "string"
		}
		g.emitPattern(kind, "", 0)
		fail(depth)
		if p.Kind == "const" {
			g.emitConst(p.Number)
		} else {
			g.emitString("STRING", p.Text)
		}
		g.emitString("BINOP", "==")
		fail(depth - 1)
	case "array", "sexp":
		g.emit("DUP")
		if p.Kind == "array" {
			g.emitPattern("array", "", 0)
		} else {
			g.emitPattern("tag", p.Text, len(p.Elements))
		}
		fail(depth)
		if p.Kind == "array" {
			g.emit("DUP")
			g.emit("LENGTH")
			g.emitConst(int32(len(p.Elements)))
			g.emitString("BINOP", "==")
			fail(depth)
		}
		for i, child := range p.Elements {
			g.emit("DUP")
			g.emitConst(int32(i))
			g.emit("ELEM")
			g.compilePattern(child, depth+1, failures)
		}
		g.emit("DROP")
	}
}

func (g *generator) compileBindings(p *runtime.Pattern, path []int) {
	if p.Kind == "bind" {
		g.compileBindings(p.Inner, path)
		g.emit("DUP")
		for _, index := range path {
			g.emitConst(int32(index))
			g.emit("ELEM")
		}
		g.emitLocation("ST", g.names[p.Text].location)
		return
	}
	for i, child := range p.Elements {
		g.compileBindings(child, append(path, i))
	}
}
