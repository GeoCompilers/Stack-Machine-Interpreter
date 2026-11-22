package interpreter

import (
	"errors"
	"fmt"
	"stack-machine-interpreter/internal/runtime"
)

// exec propagates a return through every enclosing statement to its call.
func (m *machine) exec(s *statement) (bool, error) {
	for {
		switch s.kind {
		case "skip":
			return false, nil
		case "assn":
			v, err := m.eval(s.value)
			if err != nil {
				return false, err
			}
			return false, m.env.assign(s.name, v)
		case "read":
			if m.inputIndex == len(m.input) {
				return false, errors.New("ERROR: input exhausted")
			}
			err := m.env.assign(s.name, m.input[m.inputIndex])
			if err == nil {
				m.inputIndex++
			}
			return false, err
		case "write":
			v, err := m.eval(s.value)
			if err != nil {
				return false, err
			}
			m.output = append(m.output, v)
			return false, nil
		case "seq":
			if returned, err := m.exec(s.first); returned || err != nil {
				return returned, err
			}
			s = s.second
		case "if":
			yes, err := m.condition(s.condition)
			if err != nil {
				return false, err
			}
			if yes {
				s = s.first
			} else {
				s = s.otherwise
			}
		case "while", "do":
			first := s.kind == "do"
			for {
				if !first {
					yes, err := m.condition(s.condition)
					if err != nil {
						return false, err
					}
					if !yes {
						return false, nil
					}
				}
				first = false
				if returned, err := m.exec(s.first); returned || err != nil {
					return returned, err
				}
			}
		case "set":
			return false, m.set(s)
		case "scope":
			scope := newEnvironment(m.env)
			for _, decl := range s.decls {
				var value runtime.Value = int32(0)
				if decl.function != nil {
					value = decl.function
				}
				scope.declare(decl.name, value)
			}
			return m.withScope(scope, s.first)
		case "call":
			_, err := m.invoke(s.call)
			return false, err
		case "return":
			if m.frame == nil {
				return false, errors.New("ERROR: return outside function")
			}
			var value runtime.Value = int32(0)
			if s.value != nil {
				var err error
				value, err = m.eval(s.value)
				if err != nil {
					return false, err
				}
			}
			m.frame.declare("_", value)
			return true, nil
		case "switch":
			return m.switchStatement(s)
		default:
			return false, fmt.Errorf("AST: unknown statement %q", s.kind)
		}
	}
}

func (m *machine) switchStatement(s *statement) (bool, error) {
	value, err := m.eval(s.value)
	if err != nil {
		return false, err
	}
	for _, branch := range s.branches {
		bindings, ok := runtime.Match(branch.pattern, value)
		if ok {
			return m.withBindings(bindings, branch.body)
		}
	}
	return false, runtime.MatchFailure(value)
}

func (m *machine) withBindings(bindings map[string]runtime.Value, body *statement) (bool, error) {
	scope := newEnvironment(m.env)
	for name, value := range bindings {
		scope.declare(name, value)
	}
	return m.withScope(scope, body)
}

func (m *machine) withScope(scope *environment, body *statement) (bool, error) {
	parent := m.env
	m.env = scope
	defer func() { m.env = parent }()
	return m.exec(body)
}

func (m *machine) condition(e *expression) (bool, error) {
	v, err := m.eval(e)
	if err != nil {
		return false, err
	}
	n, err := runtime.Integer(v)
	return n != 0, err
}

func (m *machine) set(s *statement) error {
	object, err := m.eval(s.object)
	if err != nil {
		return err
	}
	index, err := m.eval(s.index)
	if err != nil {
		return err
	}
	v, err := m.eval(s.value)
	if err != nil {
		return err
	}
	return runtime.Set(object, index, v)
}
