package stackmachine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"stack-machine-interpreter/internal/runtime"
)

type instruction struct {
	opcode   string
	operand  string
	value    int32
	pattern  string
	location Location
	nArgs    int
	nLocals  int
}

func NewStackMachine(code []byte) (*StackMachine, error) {
	machine, err := parseProgram(code)
	if err != nil {
		return nil, err
	}
	if _, err := machine.stackDepths(); err != nil {
		return nil, err
	}
	return machine, nil
}

func parseProgram(code []byte) (*StackMachine, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(code, &raw); err != nil {
		return nil, fmt.Errorf("invalid program: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("program must be a JSON array")
	}
	if len(raw) > math.MaxInt32 {
		return nil, fmt.Errorf("too many instructions")
	}
	machine := &StackMachine{
		instructions: make([]instruction, len(raw)),
		labels:       make(map[string]int32),
	}
	for i, data := range raw {
		inst, err := parseInstruction(data)
		if err != nil {
			return nil, fmt.Errorf("instruction %d: %w", i, err)
		}
		machine.instructions[i] = inst
		if inst.opcode == "LABEL" {
			if _, exists := machine.labels[inst.operand]; exists {
				return nil, fmt.Errorf("instruction %d: duplicate label %q", i, inst.operand)
			}
			machine.labels[inst.operand] = int32(i)
		}
	}
	for i, inst := range machine.instructions {
		switch inst.opcode {
		case "CALL", "JMP", "JZ", "JNZ":
			if _, exists := machine.labels[inst.operand]; !exists {
				return nil, fmt.Errorf("instruction %d: unknown label %q", i, inst.operand)
			}
		}
	}
	return machine, nil
}

func parseInstruction(data []byte) (instruction, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return instruction{}, err
	}
	if opcode, ok := token.(string); ok {
		switch opcode {
		case "END", "READ", "WRITE", "LENGTH", "ELEM", "SET", "DUP", "DROP", "MF":
		default:
			return instruction{}, fmt.Errorf("unknown instruction %q", opcode)
		}
		return instruction{opcode: opcode}, nil
	}
	if token != json.Delim('{') || !decoder.More() {
		return instruction{}, fmt.Errorf("expected a no-operand instruction or a single-key object")
	}
	key, err := decoder.Token()
	if err != nil {
		return instruction{}, err
	}
	opcode, ok := key.(string)
	if !ok {
		return instruction{}, fmt.Errorf("expected instruction name")
	}
	var operand json.RawMessage
	if err := decoder.Decode(&operand); err != nil {
		return instruction{}, err
	}
	if decoder.More() {
		return instruction{}, fmt.Errorf("instruction must have exactly one key")
	}
	return parseOperand(opcode, operand)
}

func parseOperand(opcode string, data []byte) (instruction, error) {
	inst := instruction{opcode: opcode}
	if opcode == "BEGIN" {
		var counts []json.RawMessage
		if json.Unmarshal(data, &counts) != nil || len(counts) != 2 {
			return instruction{}, fmt.Errorf("BEGIN requires [argument count, local count]")
		}
		if bytes.Equal(bytes.TrimSpace(counts[0]), []byte("null")) || bytes.Equal(bytes.TrimSpace(counts[1]), []byte("null")) || json.Unmarshal(counts[0], &inst.nArgs) != nil || json.Unmarshal(counts[1], &inst.nLocals) != nil || inst.nArgs < 0 || inst.nLocals < 0 {
			return instruction{}, fmt.Errorf("BEGIN requires nonnegative integer counts")
		}
		return inst, nil
	}
	if opcode == "LD" || opcode == "ST" {
		var err error
		inst.location, err = parseLocation(data)
		return inst, err
	}
	if opcode == "PATT" {
		if json.Unmarshal(data, &inst.pattern) == nil {
			switch inst.pattern {
			case "int", "string", "array", "sexp":
				return inst, nil
			}
			return instruction{}, fmt.Errorf("PATT requires int, string, array, sexp or a tag object")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil || len(fields) != 1 || fields["tag"] == nil {
			return instruction{}, fmt.Errorf("PATT requires a type or a tag object")
		}
		var tag map[string]json.RawMessage
		if json.Unmarshal(fields["tag"], &tag) != nil || len(tag) != 2 || tag["name"] == nil || tag["length"] == nil {
			return instruction{}, fmt.Errorf("PATT tag requires name and length")
		}
		if json.Unmarshal(tag["name"], &inst.operand) != nil || inst.operand == "" {
			return instruction{}, fmt.Errorf("PATT tag requires a nonempty name")
		}
		if bytes.Equal(bytes.TrimSpace(tag["length"]), []byte("null")) || json.Unmarshal(tag["length"], &inst.value) != nil || inst.value < 0 {
			return instruction{}, fmt.Errorf("PATT tag requires a nonnegative int32 length")
		}
		inst.pattern = "tag"
		return inst, nil
	}
	if opcode == "SEXP" {
		var operands []json.RawMessage
		if json.Unmarshal(data, &operands) != nil || len(operands) != 2 {
			return instruction{}, fmt.Errorf("SEXP requires [name, count]")
		}
		if json.Unmarshal(operands[0], &inst.operand) != nil || inst.operand == "" {
			return instruction{}, fmt.Errorf("SEXP requires a nonempty name")
		}
		if bytes.Equal(bytes.TrimSpace(operands[1]), []byte("null")) || json.Unmarshal(operands[1], &inst.value) != nil || inst.value < 0 {
			return instruction{}, fmt.Errorf("SEXP requires a nonnegative int32 count")
		}
		return inst, nil
	}
	if opcode == "CONST" || opcode == "ARRAY" {
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, &inst.value) != nil {
			return instruction{}, fmt.Errorf("%s requires an int32 JSON integer", opcode)
		}
		if opcode == "ARRAY" && inst.value < 0 {
			return instruction{}, fmt.Errorf("ARRAY requires a nonnegative count")
		}
		return inst, nil
	}
	if opcode == "STRING" {
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, &inst.operand) != nil {
			return instruction{}, fmt.Errorf("STRING requires a JSON string")
		}
		return inst, nil
	}
	switch opcode {
	case "CALL", "LABEL", "JMP", "JZ", "JNZ", "BINOP":
	default:
		return instruction{}, fmt.Errorf("unknown instruction %q", opcode)
	}
	if err := json.Unmarshal(data, &inst.operand); err != nil || inst.operand == "" {
		return instruction{}, fmt.Errorf("%s requires a nonempty string", opcode)
	}
	if opcode == "BINOP" && !runtime.ValidOperator(inst.operand) {
		return instruction{}, fmt.Errorf("unknown operator %q", inst.operand)
	}
	return inst, nil
}

// VerifiedInstruction describes an instruction and the operand stack depth on entry.
// Depth is -1 for unreachable instructions.
type VerifiedInstruction struct {
	Opcode   string
	Operand  string
	Value    int32
	Location Location
	Depth    int64
}

// Analyze decodes SM code and checks stack depths and variable accesses for code generation.
func Analyze(code []byte) ([]VerifiedInstruction, error) {
	machine, err := parseProgram(code)
	if err != nil {
		return nil, err
	}
	depths, err := machine.stackDepths()
	if err != nil {
		return nil, err
	}
	program := make([]VerifiedInstruction, len(machine.instructions))
	for i, inst := range machine.instructions {
		program[i] = VerifiedInstruction{
			Opcode: inst.opcode, Operand: inst.operand, Value: inst.value,
			Location: inst.location, Depth: depths[i],
		}
	}
	return program, nil
}
