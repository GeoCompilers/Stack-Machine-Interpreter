package stackmachine

import (
	"encoding/json"
	"fmt"
	"stack-machine-interpreter/internal/runtime"
)

// Location identifies storage in the current activation or global memory.
type Location struct {
	Kind  string
	Index int
	Name  string
}

func (l Location) MarshalJSON() ([]byte, error) {
	if l.Kind == "Glob" {
		return json.Marshal(map[string]string{"Glob": l.Name})
	}
	return json.Marshal(map[string]int{l.Kind: l.Index})
}
func parseLocation(data []byte) (Location, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != 1 {
		return Location{}, fmt.Errorf("expected a location")
	}
	for kind, value := range fields {
		l := Location{Kind: kind}
		switch kind {
		case "Glob":
			if json.Unmarshal(value, &l.Name) != nil || l.Name == "" {
				return l, fmt.Errorf("Glob requires a name")
			}
		case "Arg", "Loc":
			if string(value) == "null" || json.Unmarshal(value, &l.Index) != nil || l.Index < 0 {
				return l, fmt.Errorf("%s requires a nonnegative index", kind)
			}
		default:
			return l, fmt.Errorf("unknown location %q", kind)
		}
		return l, nil
	}
	return Location{}, fmt.Errorf("expected a location")
}

type activation struct {
	args   []runtime.Value
	locals []runtime.Value
	base   int
}
type controlFrame struct {
	address int32
	frame   *activation
}

func (m *StackMachine) begin(inst instruction) error {
	if m.frame != nil {
		return fmt.Errorf("ERROR: frame already initialized")
	}
	if len(m.stack) < inst.nArgs {
		return errStack
	}
	base := len(m.stack) - inst.nArgs
	args := make([]runtime.Value, inst.nArgs)
	for i := range args {
		args[i] = m.stack[len(m.stack)-1-i]
	}
	clear(m.stack[base:])
	m.stack = m.stack[:base]
	locals := make([]runtime.Value, inst.nLocals)
	for i := range locals {
		locals[i] = int32(0)
	}
	m.frame = &activation{args: args, locals: locals, base: base}
	return nil
}
func (m *StackMachine) access(inst instruction) error {
	loc := inst.location
	if loc.Kind == "Glob" {
		if inst.opcode == "LD" {
			v, ok := m.globals[loc.Name]
			if !ok {
				return fmt.Errorf("ERROR: variable %q is undefined", loc.Name)
			}
			m.stack = append(m.stack, v)
			return nil
		}
		v, err := m.pop()
		if err == nil {
			m.globals[loc.Name] = v
		}
		return err
	}
	if m.frame == nil {
		return fmt.Errorf("ERROR: local access outside frame")
	}
	slots := m.frame.locals
	if loc.Kind == "Arg" {
		slots = m.frame.args
	}
	if loc.Index >= len(slots) {
		return fmt.Errorf("ERROR: location index out of bounds")
	}
	if inst.opcode == "LD" {
		m.stack = append(m.stack, slots[loc.Index])
		return nil
	}
	v, err := m.pop()
	if err == nil {
		slots[loc.Index] = v
	}
	return err
}
