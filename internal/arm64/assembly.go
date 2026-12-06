// Package arm64 emits assembly for macOS on Apple silicon.
package arm64

import (
	"fmt"
	"regexp"
	"strings"

	"stack-machine-interpreter/internal/stackmachine"
)

type emitter struct {
	assemblyProgram
	frameBytes int64
}

func Generate(code []byte) ([]byte, error) {
	program, err := stackmachine.Analyze(code)
	if err != nil {
		return nil, err
	}
	var maxDepth int64
	labels := make(map[string]symbol)
	for i, inst := range program {
		maxDepth = max(maxDepth, inst.Depth)
		if inst.Opcode == "LABEL" {
			labels[inst.Operand] = branchLabel(inst.Operand, i)
		}
	}
	out := emitter{frameBytes: (maxDepth*4 + 15) &^ 15}
	globals := make(map[string]symbol)
	for i, inst := range program {
		if inst.Depth < 0 {
			continue
		}
		switch inst.Opcode {
		case "BEGIN":
			if i != 0 {
				return nil, fmt.Errorf("arm64: instruction %d: functions are unsupported", i)
			}
			out.adjustFrame(opSub)
		case "END":
			out.exit(0)
		case "CONST":
			out.loadImmediate(w9, uint64(uint32(inst.Value)))
			out.slot(opStr, w9, inst.Depth)
		case "LD", "ST":
			if inst.Location.Kind != "Glob" {
				return nil, fmt.Errorf("arm64: instruction %d: unsupported location %s", i, inst.Location.Kind)
			}
			name := inst.Location.Name
			label, exists := globals[name]
			if !exists {
				label = symbol(globalSymbol(name))
				globals[name] = label
				out.globals = append(out.globals, label)
			}
			out.emit(opAdrp, x10, page(label))
			global := address{x10, pageOffset(label)}
			if inst.Opcode == "LD" {
				out.emit(opLdr, w9, global)
				out.slot(opStr, w9, inst.Depth)
			} else {
				out.slot(opLdr, w9, inst.Depth-1)
				out.emit(opStr, w9, global)
			}
		case "LABEL":
			out.bind(labels[inst.Operand])
		case "JMP":
			out.emit(opB, labels[inst.Operand])
		case "JZ", "JNZ":
			out.slot(opLdr, w9, inst.Depth-1)
			op := opCbz
			if inst.Opcode == "JNZ" {
				op = opCbnz
			}
			out.emit(op, w9, labels[inst.Operand])
		case "BINOP":
			if err := out.binary(inst.Operand, inst.Depth); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("arm64: instruction %d: unsupported opcode %s", i, inst.Opcode)
		}
	}
	out.expandLongBranches()
	return out.render(), nil
}

var plainLocalLabel = regexp.MustCompile(`^L[A-Za-z0-9_]*$`)
var quotableLabel = regexp.MustCompile(`^[\pL\pN_ /.-]+$`)

func branchLabel(name string, index int) symbol {
	if !quotableLabel.MatchString(name) {
		return symbol(fmt.Sprintf("Lsm$%d", index))
	}
	if strings.HasPrefix(name, "_") || strings.HasPrefix(name, "Ldiv_") ||
		strings.HasPrefix(name, "Lskip_") || strings.HasPrefix(name, "ltmp") || name == "." {
		name = "Lsm$" + name
	}
	if plainLocalLabel.MatchString(name) {
		return symbol(name)
	}
	return symbol(`"` + name + `"`)
}

func globalSymbol(name string) string {
	var symbol strings.Builder
	symbol.WriteString("_l0_")
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			symbol.WriteByte(c)
		} else {
			fmt.Fprintf(&symbol, "_%02x", c)
		}
	}
	return symbol.String()
}

func (out *emitter) loadImmediate(reg register, value uint64) {
	out.emit(opMovz, reg, immediate(value&0xffff))
	for shift := 16; value>>shift != 0; shift += 16 {
		if part := (value >> shift) & 0xffff; part != 0 {
			out.emit(opMovk, reg, immediate(part), leftShift(shift))
		}
	}
}

func (out *emitter) adjustFrame(op opcode) {
	switch {
	case out.frameBytes == 0:
	case out.frameBytes <= 4095:
		out.emit(op, sp, sp, immediate(out.frameBytes))
	default:
		out.loadImmediate(x11, uint64(out.frameBytes))
		out.emit(op, sp, sp, x11)
	}
}

func (out *emitter) exit(status immediate) {
	out.emit(opMov, w0, status)
	out.adjustFrame(opAdd)
	out.emit(opRet)
}

func (out *emitter) slot(op opcode, reg register, index int64) {
	if index <= 4095 { // LDR/STR encode a 12-bit index scaled by the operand size.
		out.emit(op, reg, address{sp, immediate(index * 4)})
		return
	}
	out.loadImmediate(x11, uint64(index*4))
	out.emit(op, reg, address{sp, x11})
}

func (out *emitter) binary(op string, depth int64) error {
	left := depth - 2
	out.slot(opLdr, w9, left)
	out.slot(opLdr, w10, depth-1)
	switch op {
	case "+":
		out.emit(opAdd, w9, w9, w10)
	case "-":
		out.emit(opSub, w9, w9, w10)
	case "*":
		out.emit(opMul, w9, w9, w10)
	case "/", "%":
		// ARM division by zero would silently produce zero
		nonzero := symbol(fmt.Sprintf("Ldiv_%d", len(out.instructions)))
		out.emit(opCbnz, w10, nonzero)
		out.exit(1)
		out.bind(nonzero)
		out.emit(opSdiv, w9, w9, w10)
		if op == "%" {
			// Remainder = dividend - quotient * divisor
			out.emit(opMul, w10, w9, w10)
			out.slot(opLdr, w9, left)
			out.emit(opSub, w9, w9, w10)
		}
	case "==", "!=", "<", "<=", ">", ">=":
		conditions := map[string]condition{"==": "eq", "!=": "ne", "<": "lt", "<=": "le", ">": "gt", ">=": "ge"}
		out.emit(opCmp, w9, w10)
		out.emit(opCset, w9, conditions[op])
	case "&&":
		out.emit(opCmp, w9, immediate(0))
		out.emit(opCset, w9, condition("ne"))
		out.emit(opCmp, w10, immediate(0))
		out.emit(opCset, w10, condition("ne"))
		out.emit(opAnd, w9, w9, w10)
	case "!!":
		out.emit(opOrr, w9, w9, w10)
		out.emit(opCmp, w9, immediate(0))
		out.emit(opCset, w9, condition("ne"))
	default:
		return fmt.Errorf("arm64: unsupported BINOP %q", op)
	}
	out.slot(opStr, w9, left)
	return nil
}
