package stackmachine

import (
	"fmt"
	"strconv"
	"strings"
)

func Listing(code []byte) ([]byte, error) {
	machine, err := parseProgram(code)
	if err != nil {
		return nil, err
	}
	depths, err := machine.stackDepths()
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	label := false
	for i, inst := range machine.instructions {
		if inst.opcode == "LABEL" {
			if label {
				out.WriteByte('\n')
			}
			out.WriteString(pad(inst.operand+":", 31))
			out.WriteByte(' ')
			label = true
			continue
		}
		if !label {
			out.WriteString(strings.Repeat(" ", 32))
		}
		depth := "?"
		if depths[i] >= 0 {
			_, change := machine.effect(inst)
			depth = strconv.FormatInt(depths[i]+change, 10)
		}
		fmt.Fprintf(&out, "%s-- %3s\n", pad(inst.text(), 32), depth)
		label = false
	}
	return []byte(out.String()), nil
}

func pad(text string, width int) string {
	if len(text) < width {
		return text + strings.Repeat(" ", width-len(text))
	}
	return text
}

func (inst instruction) text() string {
	switch inst.opcode {
	case "BEGIN":
		return fmt.Sprintf("BEGIN %d, %d", inst.nArgs, inst.nLocals)
	case "CONST", "ARRAY":
		return fmt.Sprintf("%s %d", inst.opcode, inst.value)
	case "LD", "ST":
		if inst.location.Kind == "Glob" {
			return fmt.Sprintf("%s Glob(%q)", inst.opcode, inst.location.Name)
		}
		if inst.location.Kind != "" {
			return fmt.Sprintf("%s %s(%d)", inst.opcode, inst.location.Kind, inst.location.Index)
		}
		return inst.opcode + " " + inst.operand
	case "CALL", "JMP", "JZ", "JNZ":
		return inst.opcode + " " + inst.operand
	case "STRING", "BINOP":
		return inst.opcode + " \"" + inst.operand + "\""
	case "SEXP":
		return fmt.Sprintf("SEXP \"%s\", %d", inst.operand, inst.value)
	case "PATT":
		if inst.pattern == "tag" {
			return fmt.Sprintf("PATT TAG \"%s\", %d", inst.operand, inst.value)
		}
		return "PATT #" + inst.pattern
	}
	return inst.opcode
}
