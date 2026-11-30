package stackmachine

import "stack-machine-interpreter/internal/runtime"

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
