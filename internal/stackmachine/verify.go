package stackmachine

import "fmt"

func (m *StackMachine) stackDepths() ([]int64, error) {
	depths := make([]int64, len(m.instructions)+1)
	for i := range depths {
		depths[i] = -1
	}
	depths[0] = 0
	work := []int{0}
	for len(work) != 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		if i == len(m.instructions) {
			continue
		}
		inst := m.instructions[i]
		need, change := inst.stackEffect()
		if depths[i] < need {
			return nil, fmt.Errorf("instruction %d: %w (need %d, have %d)", i, errStack, need, depths[i])
		}
		depth := depths[i] + change
		if inst.opcode == "MF" {
			continue
		}
		next := []int{i + 1}
		switch inst.opcode {
		case "JMP":
			next = []int{int(m.labels[inst.operand])}
		case "JZ", "JNZ":
			next = append(next, int(m.labels[inst.operand]))
		}
		for _, target := range next {
			if depths[target] == -1 {
				depths[target] = depth
				work = append(work, target)
			} else if depths[target] != depth {
				return nil, fmt.Errorf("instruction %d: conflicting stack depths %d and %d", target, depths[target], depth)
			}
		}
	}
	return depths, nil
}

func (inst instruction) stackEffect() (need, change int64) {
	switch inst.opcode {
	case "READ", "LD", "CONST", "STRING":
		return 0, 1
	case "WRITE", "ST", "DROP", "JZ", "JNZ", "MF":
		return 1, -1
	case "DUP":
		return 1, 1
	case "LENGTH", "PATT":
		return 1, 0
	case "ELEM", "BINOP":
		return 2, -1
	case "SET":
		return 3, -3
	case "ARRAY", "SEXP":
		return int64(inst.value), 1 - int64(inst.value)
	}
	return 0, 0
}
