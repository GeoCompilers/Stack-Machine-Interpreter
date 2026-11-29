package stackmachine

import (
	"errors"
	"fmt"
	"io"
	"stack-machine-interpreter/internal/runtime"
)

var errStack = errors.New("ERROR: stack exhausted")

type StackMachine struct {
	stack              []runtime.Value
	globals            map[string]runtime.Value
	frame              *activation
	control            []controlFrame
	memory             namespace
	scopes             []namespace
	instructions       []instruction
	instructionPointer int32
	labels             map[string]int32
}

func (m *StackMachine) Run(input io.Reader, output io.Writer) error {
	m.stack = nil
	m.frame = nil
	m.control = nil
	m.memory = namespace{make(map[string]runtime.Value)}
	m.globals = m.memory[0]
	m.scopes = nil
	m.instructionPointer = 0
	values, err := runtime.ReadInput(input)
	if err != nil {
		return err
	}
	results, err := m.run(values)
	if err != nil {
		return runtime.NormalizeError(err)
	}
	return runtime.WriteOutput(output, results)
}

func (m *StackMachine) run(input []runtime.Value) ([]runtime.Value, error) {
	inputIndex := 0
	var output []runtime.Value
	for int(m.instructionPointer) < len(m.instructions) {
		inst := m.instructions[m.instructionPointer]
		var err error
		switch inst.opcode {
		case "CALL":
			m.control = append(m.control, controlFrame{m.instructionPointer, m.frame})
			m.frame = nil
			m.instructionPointer = m.labels[inst.operand]
		case "BEGIN":
			err = m.begin(inst)
		case "END":
			if len(m.control) == 0 {
				return output, nil
			}
			if m.frame == nil || len(m.stack) != m.frame.base+1 {
				return nil, fmt.Errorf("ERROR: invalid function result stack")
			}
			i := len(m.control) - 1
			m.instructionPointer = m.control[i].address
			m.frame = m.control[i].frame
			m.control[i] = controlFrame{}
			m.control = m.control[:i]
		case "READ":
			if inputIndex == len(input) {
				err = errors.New("ERROR: input exhausted")
			} else {
				m.stack = append(m.stack, input[inputIndex])
				inputIndex++
			}
		case "WRITE":
			var v runtime.Value
			v, err = m.pop()
			if err == nil {
				output = append(output, v)
			}
		case "CONST":
			m.stack = append(m.stack, inst.value)
		case "STRING":
			m.stack = append(m.stack, runtime.NewString(inst.operand))
		case "ARRAY":
			err = m.makeArray(inst.value)
		case "SEXP":
			err = m.makeSExpression(inst.operand, inst.value)
		case "LENGTH", "ELEM", "SET":
			err = m.aggregate(inst.opcode)
		case "LD":
			if inst.location.Kind != "" {
				err = m.access(inst)
			} else {
				err = m.load(inst.operand)
			}
		case "ST":
			if inst.location.Kind != "" {
				err = m.access(inst)
			} else {
				err = m.store(inst.operand)
			}
		case "BINOP":
			err = m.binary(inst.operand)
		case "JMP", "JZ", "JNZ":
			err = m.jump(inst.opcode, inst.operand)
		case "LABEL":
		case "DUP":
			if len(m.stack) == 0 {
				err = errStack
			} else {
				m.stack = append(m.stack, m.stack[len(m.stack)-1])
			}
		case "DROP":
			_, err = m.pop()
		case "PATT":
			err = m.testPattern(inst)
		case "SCOPE", "ENTER", "LEAVE":
			err = m.scope(inst.opcode)
		case "MF":
			var value runtime.Value
			value, err = m.pop()
			if err == nil {
				err = runtime.MatchFailure(value)
			}
		}
		if err != nil {
			return nil, err
		}
		m.instructionPointer++
	}
	return output, nil
}

func (m *StackMachine) pop() (runtime.Value, error) {
	if len(m.stack) == 0 {
		return nil, errStack
	}
	i := len(m.stack) - 1
	v := m.stack[i]
	m.stack[i] = nil
	m.stack = m.stack[:i]
	return v, nil
}

func (m *StackMachine) load(name string) error {
	for i := len(m.memory) - 1; i >= 0; i-- {
		if value, exists := m.memory[i][name]; exists {
			m.stack = append(m.stack, value)
			return nil
		}
	}
	return fmt.Errorf("ERROR: variable \"%s\" is undefined", name)
}

func (m *StackMachine) store(name string) error {
	v, err := m.pop()
	if err != nil {
		return err
	}
	if len(m.memory) == 0 {
		return errors.New("ERROR: scope exhausted")
	}
	for i := len(m.memory) - 1; i >= 0; i-- {
		if _, exists := m.memory[i][name]; exists {
			m.memory[i][name] = v
			return nil
		}
	}
	m.memory[0][name] = v
	return nil
}

func (m *StackMachine) replace(count int, value runtime.Value) {
	i := len(m.stack) - count
	clear(m.stack[i:])
	m.stack = append(m.stack[:i], value)
}

func (m *StackMachine) binary(operator string) error {
	if len(m.stack) < 2 {
		return errStack
	}
	i := len(m.stack) - 2
	v, err := runtime.Binary(operator, m.stack[i], m.stack[i+1])
	if err != nil {
		return err
	}
	m.replace(2, v)
	return nil
}

func (m *StackMachine) jump(opcode, label string) error {
	if opcode != "JMP" {
		v, err := m.pop()
		if err != nil {
			return err
		}
		condition, err := runtime.Integer(v)
		if err != nil {
			return err
		}
		if opcode == "JZ" && condition != 0 || opcode == "JNZ" && condition == 0 {
			return nil
		}
	}
	m.instructionPointer = m.labels[label]
	return nil
}

func (m *StackMachine) makeArray(count int32) error {
	if int64(count) > int64(len(m.stack)) {
		return errStack
	}
	value := runtime.NewArray(m.stack[len(m.stack)-int(count):])
	m.replace(int(count), value)
	return nil
}

func (m *StackMachine) makeSExpression(name string, count int32) error {
	if int64(count) > int64(len(m.stack)) {
		return errStack
	}
	value := runtime.NewSExpression(name, m.stack[len(m.stack)-int(count):])
	m.replace(int(count), value)
	return nil
}

func (m *StackMachine) aggregate(opcode string) error {
	count := 1
	if opcode == "ELEM" {
		count = 2
	} else if opcode == "SET" {
		count = 3
	}
	if len(m.stack) < count {
		return errStack
	}
	i := len(m.stack) - count
	var value runtime.Value
	var err error
	switch opcode {
	case "LENGTH":
		value, err = runtime.Length(m.stack[i])
	case "ELEM":
		value, err = runtime.Element(m.stack[i], m.stack[i+1])
	case "SET":
		err = runtime.Set(m.stack[i], m.stack[i+1], m.stack[i+2])
	}
	if err != nil {
		return err
	}
	if opcode == "SET" {
		clear(m.stack[i:])
		m.stack = m.stack[:i]
	} else {
		m.replace(count, value)
	}
	return nil
}
