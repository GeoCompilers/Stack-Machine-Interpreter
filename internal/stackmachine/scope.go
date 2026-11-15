package stackmachine

import (
	"errors"

	"stack-machine-interpreter/internal/runtime"
)

type namespace []map[string]runtime.Value

func (m *StackMachine) scope(opcode string) error {
	switch opcode {
	case "SCOPE":
		m.scopes = append(m.scopes, m.memory)
		m.memory = namespace{make(map[string]runtime.Value)}
	case "ENTER":
		if len(m.scopes) == 0 || len(m.memory) != 1 {
			return errors.New("ERROR: no prepared scope")
		}
		i := len(m.scopes) - 1
		parent := m.scopes[i]
		m.scopes[i] = nil
		m.scopes = m.scopes[:i]
		m.memory = append(parent, m.memory[0])
	case "LEAVE":
		if len(m.memory) == 0 {
			return errors.New("ERROR: scope exhausted")
		}
		i := len(m.memory) - 1
		m.memory[i] = nil
		m.memory = m.memory[:i]
	}
	return nil
}

func (m *StackMachine) testPattern(inst instruction) error {
	if len(m.stack) == 0 {
		return errStack
	}
	value := m.stack[len(m.stack)-1]
	ok := runtime.TestType(value, inst.pattern)
	if inst.pattern == "tag" {
		ok = runtime.TestTag(value, inst.operand, inst.value)
	}
	var result int32
	if ok {
		result = 1
	}
	m.replace(1, result)
	return nil
}
