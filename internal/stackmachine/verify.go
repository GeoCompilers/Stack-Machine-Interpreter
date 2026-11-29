package stackmachine

import "fmt"

func (m *StackMachine) stackDepths() ([]int64, error) {
	for _, inst := range m.instructions {
		if inst.opcode == "BEGIN" {
			return m.functionDepths()
		}
	}
	for i, inst := range m.instructions {
		if inst.opcode == "CALL" || inst.opcode == "END" || inst.location.Kind == "Loc" || inst.location.Kind == "Arg" {
			return nil, fmt.Errorf("instruction %d: activation instruction requires BEGIN", i)
		}
	}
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

func (m *StackMachine) effect(inst instruction) (int64, int64) {
	switch inst.opcode {
	case "BEGIN":
		return int64(inst.nArgs), -int64(inst.nArgs)
	case "CALL":
		begin := m.instructions[m.labels[inst.operand]+1]
		return int64(begin.nArgs), 1 - int64(begin.nArgs)
	}
	return inst.stackEffect()
}

// Each activation is verified with a relative, initially empty operand stack.
// CALL uses the callee's declared arity, including for recursive calls.
func (m *StackMachine) functionDepths() ([]int64, error) {
	depths := make([]int64, len(m.instructions)+1)
	for i := range depths {
		depths[i] = -1
	}
	starts := []int{0}
	for i, inst := range m.instructions {
		if inst.opcode == "BEGIN" && i != 0 {
			if m.instructions[i-1].opcode != "LABEL" {
				return nil, fmt.Errorf("instruction %d: function BEGIN requires a label", i)
			}
			starts = append(starts, i-1)
		}
		if inst.opcode == "CALL" {
			target := int(m.labels[inst.operand]) + 1
			if target >= len(m.instructions) || m.instructions[target].opcode != "BEGIN" {
				return nil, fmt.Errorf("instruction %d: CALL target requires BEGIN", i)
			}
		}
	}
	starts = append(starts, len(m.instructions))
	for region := 0; region < len(starts)-1; region++ {
		start, end := starts[region], starts[region+1]
		begin := start
		if m.instructions[begin].opcode == "LABEL" {
			begin++
		}
		header := m.instructions[begin]
		if header.opcode != "BEGIN" || (region == 0 && header.nArgs != 0) {
			return nil, fmt.Errorf("invalid main BEGIN")
		}
		for i := start; i < end; i++ {
			inst := m.instructions[i]
			loc := inst.location
			if loc.Kind == "Arg" && loc.Index >= header.nArgs || loc.Kind == "Loc" && loc.Index >= header.nLocals {
				return nil, fmt.Errorf("instruction %d: location out of bounds", i)
			}
			switch inst.opcode {
			case "JMP", "JZ", "JNZ":
				target := int(m.labels[inst.operand])
				if target <= begin || target >= end {
					return nil, fmt.Errorf("instruction %d: jump outside function body", i)
				}
			}
		}
		depths[start] = int64(header.nArgs)
		work := []int{start}
		for len(work) > 0 {
			i := work[len(work)-1]
			work = work[:len(work)-1]
			inst := m.instructions[i]
			need, change := m.effect(inst)
			if depths[i] < need {
				return nil, fmt.Errorf("instruction %d: %w", i, errStack)
			}
			depth := depths[i] + change
			if inst.opcode == "END" {
				expected := int64(1)
				if region == 0 {
					expected = 0
				}
				if depth != expected {
					return nil, fmt.Errorf("instruction %d: END expects stack depth %d, got %d", i, expected, depth)
				}
				continue
			}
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
				if target >= end {
					return nil, fmt.Errorf("instruction %d: function falls through without END", i)
				}
				if depths[target] == -1 {
					depths[target] = depth
					work = append(work, target)
				} else if depths[target] != depth {
					return nil, fmt.Errorf("instruction %d: conflicting stack depths", target)
				}
			}
		}
	}
	return depths, nil
}
