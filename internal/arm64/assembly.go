// Package arm64 emits assembly for macOS on Apple silicon.
package arm64

import (
	"fmt"
	"strings"

	"stack-machine-interpreter/internal/stackmachine"
)

type emitter struct {
	strings.Builder
	frameBytes int64
}

// Generate translates a verified, straight-line integer main program.
func Generate(code []byte) ([]byte, error) {
	program, err := stackmachine.Analyze(code)
	if err != nil {
		return nil, err
	}
	var maxDepth int64
	for _, inst := range program {
		maxDepth = max(maxDepth, inst.Depth)
	}
	out := emitter{frameBytes: (maxDepth*4 + 15) &^ 15}
	out.WriteString(".text\n.globl _main\n.p2align 2\n_main:\n")
	var data strings.Builder
	globals := make(map[string]string)
	for i, inst := range program {
		if inst.Depth < 0 {
			continue
		}
		switch inst.Opcode {
		case "BEGIN":
			if i != 0 {
				return nil, fmt.Errorf("arm64: instruction %d: functions are unsupported", i)
			}
			out.adjustFrame("sub")
		case "END":
			out.WriteString("    mov w0, #0\n")
			out.adjustFrame("add")
			out.WriteString("    ret\n")
		case "CONST":
			out.immediate("w9", uint64(uint32(inst.Value)))
			out.slot("str", "w9", inst.Depth)
		case "LD", "ST":
			if inst.Location.Kind != "Glob" {
				return nil, fmt.Errorf("arm64: instruction %d: unsupported location %s", i, inst.Location.Kind)
			}
			name := inst.Location.Name
			symbol, exists := globals[name]
			if !exists {
				symbol = globalSymbol(name)
				globals[name] = symbol
				fmt.Fprintf(&data, ".globl %s\n%s: .long 0\n", symbol, symbol)
			}
			fmt.Fprintf(&out, "    adrp x10, %s@PAGE\n", symbol)
			if inst.Opcode == "LD" {
				fmt.Fprintf(&out, "    ldr w9, [x10, %s@PAGEOFF]\n", symbol)
				out.slot("str", "w9", inst.Depth)
			} else {
				out.slot("ldr", "w9", inst.Depth-1)
				fmt.Fprintf(&out, "    str w9, [x10, %s@PAGEOFF]\n", symbol)
			}
		case "BINOP":
			if err := out.binary(inst.Operand, inst.Depth); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("arm64: instruction %d: unsupported opcode %s", i, inst.Opcode)
		}
	}
	if data.Len() > 0 {
		out.WriteString("\n.data\n.p2align 2\n")
		out.WriteString(data.String())
	}
	return []byte(out.String()), nil
}

// Escape each non-alphanumeric byte, including the escape marker itself.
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

func (out *emitter) immediate(reg string, value uint64) {
	fmt.Fprintf(out, "    movz %s, #%d\n", reg, value&0xffff)
	for shift := 16; value>>shift != 0; shift += 16 {
		if part := (value >> shift) & 0xffff; part != 0 {
			fmt.Fprintf(out, "    movk %s, #%d, lsl #%d\n", reg, part, shift)
		}
	}
}

func (out *emitter) adjustFrame(op string) {
	switch {
	case out.frameBytes == 0:
	case out.frameBytes <= 4095:
		fmt.Fprintf(out, "    %s sp, sp, #%d\n", op, out.frameBytes)
	default:
		out.immediate("x11", uint64(out.frameBytes))
		fmt.Fprintf(out, "    %s sp, sp, x11\n", op)
	}
}

func (out *emitter) slot(op, reg string, index int64) {
	if index <= 4095 { // LDR/STR encode a 12-bit index scaled by the operand size.
		fmt.Fprintf(out, "    %s %s, [sp, #%d]\n", op, reg, index*4)
		return
	}
	out.immediate("x11", uint64(index*4))
	fmt.Fprintf(out, "    %s %s, [sp, x11]\n", op, reg)
}

func (out *emitter) binary(op string, depth int64) error {
	left := depth - 2
	out.slot("ldr", "w9", left)
	out.slot("ldr", "w10", depth-1)
	switch op {
	case "+":
		out.WriteString("    add w9, w9, w10\n")
	case "-":
		out.WriteString("    sub w9, w9, w10\n")
	case "*":
		out.WriteString("    mul w9, w9, w10\n")
	case "/", "%":
		// ARM division by zero would silently produce zero.
		out.WriteString("    cbnz w10, 1f\n    mov w0, #1\n")
		out.adjustFrame("add")
		out.WriteString("    ret\n1:\n    sdiv w9, w9, w10\n")
		if op == "%" {
			// Remainder = dividend - quotient * divisor. Reuse the saved dividend.
			out.WriteString("    mul w10, w9, w10\n")
			out.slot("ldr", "w9", left)
			out.WriteString("    sub w9, w9, w10\n")
		}
	case "==", "!=", "<", "<=", ">", ">=":
		conditions := map[string]string{"==": "eq", "!=": "ne", "<": "lt", "<=": "le", ">": "gt", ">=": "ge"}
		fmt.Fprintf(out, "    cmp w9, w10\n    cset w9, %s\n", conditions[op])
	case "&&":
		out.WriteString("    cmp w9, #0\n    cset w9, ne\n    cmp w10, #0\n    cset w10, ne\n    and w9, w9, w10\n")
	case "!!":
		out.WriteString("    orr w9, w9, w10\n    cmp w9, #0\n    cset w9, ne\n")
	default:
		return fmt.Errorf("arm64: unsupported BINOP %q", op)
	}
	out.slot("str", "w9", left)
	return nil
}
