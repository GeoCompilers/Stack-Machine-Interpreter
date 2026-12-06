package arm64

import "strconv"

// branching ops can have only 19 or 25 signed bits of immediate value
// so for longer jumps we
func (p *assemblyProgram) expandLongBranches() {
	if len(p.instructions) < 1<<18 {
		return
	}
	// assume all branching is expanded to prevent situtations
	// where jump becomes impossible after expanding
	positions := make([]int, len(p.instructions)+1)
	targets := make(map[symbol]int)
	for i, inst := range p.instructions {
		size := 1
		switch inst.opcode {
		case opB:
			size = 3
		case opCbz, opCbnz:
			size = 4
		}
		positions[i+1] = positions[i] + size
	}
	for i, labels := range p.labels {
		for _, label := range labels {
			targets[label] = positions[i]
		}
	}
	var result assemblyProgram
	for i, inst := range p.instructions {
		for _, label := range p.labels[i] {
			result.bind(label)
		}
		var reach int
		switch inst.opcode {
		case opB:
			reach = 1 << 25
		case opCbz, opCbnz:
			reach = 1 << 18
		default:
			result.instructions = append(result.instructions, inst)
			continue
		}
		target := inst.operands[len(inst.operands)-1].(symbol)
		distance := targets[target] - positions[i]
		if distance >= -reach && distance < reach {
			result.instructions = append(result.instructions, inst)
			continue
		}
		var skip symbol
		if inst.opcode != opB {
			skip = symbol("Lskip_" + strconv.Itoa(i))
			inverse := opCbnz
			if inst.opcode == opCbnz {
				inverse = opCbz
			}
			result.emit(inverse, inst.operands[0], skip)
		}
		result.emit(opAdrp, x11, page(target))
		result.emit(opAdd, x11, x11, pageOffset(target))
		result.emit(opBr, x11)
		if skip != "" {
			result.bind(skip)
		}
	}
	for _, label := range p.labels[len(p.instructions)] {
		result.bind(label)
	}
	p.instructions, p.labels = result.instructions, result.labels
}
