package arm64

import (
	"fmt"
	"strings"
)

// A label marks a position between instructions, so several labels can share an address.
type assemblyProgram struct {
	instructions []instruction
	labels       map[int][]symbol
	globals      []symbol
}

type instruction struct {
	opcode   opcode
	operands []operand
}

type opcode string

const (
	opAdd  opcode = "add"
	opSub  opcode = "sub"
	opMul  opcode = "mul"
	opAdrp opcode = "adrp"
	opLdr  opcode = "ldr"
	opStr  opcode = "str"
	opB    opcode = "b"
	opCbz  opcode = "cbz"
	opCbnz opcode = "cbnz"
	opMovz opcode = "movz"
	opMovk opcode = "movk"
	opMov  opcode = "mov"
	opRet  opcode = "ret"
	opSdiv opcode = "sdiv"
	opCmp  opcode = "cmp"
	opCset opcode = "cset"
	opAnd  opcode = "and"
	opOrr  opcode = "orr"
	opBr   opcode = "br"
)

type operand interface{ String() string }

type register string
type symbol string
type immediate uint64
type leftShift int
type condition string
type page symbol
type pageOffset symbol
type address struct {
	base   register
	offset operand
}

const (
	w0  register = "w0"
	w9  register = "w9"
	w10 register = "w10"
	x10 register = "x10"
	x11 register = "x11"
	sp  register = "sp"
)

func (r register) String() string   { return string(r) }
func (s symbol) String() string     { return string(s) }
func (c condition) String() string  { return string(c) }
func (n immediate) String() string  { return fmt.Sprintf("#%d", uint64(n)) }
func (n leftShift) String() string  { return fmt.Sprintf("lsl #%d", int(n)) }
func (s page) String() string       { return string(s) + "@PAGE" }
func (s pageOffset) String() string { return string(s) + "@PAGEOFF" }
func (a address) String() string    { return fmt.Sprintf("[%s, %s]", a.base, a.offset) }

func (p *assemblyProgram) emit(op opcode, args ...operand) {
	p.instructions = append(p.instructions, instruction{op, args})
}

func (p *assemblyProgram) bind(label symbol) {
	if p.labels == nil {
		p.labels = make(map[int][]symbol)
	}
	index := len(p.instructions)
	p.labels[index] = append(p.labels[index], label)
}

func (p *assemblyProgram) render() []byte {
	var text strings.Builder
	text.WriteString(".text\n.globl _main\n.p2align 2\n_main:\n")
	for i := 0; i <= len(p.instructions); i++ {
		for _, label := range p.labels[i] {
			fmt.Fprintf(&text, "%s:\n", label)
		}
		if i < len(p.instructions) {
			inst := p.instructions[i]
			fmt.Fprintf(&text, "    %s", inst.opcode)
			for j, arg := range inst.operands {
				if j == 0 {
					text.WriteByte(' ')
				} else {
					text.WriteString(", ")
				}
				text.WriteString(arg.String())
			}
			text.WriteByte('\n')
		}
	}
	if len(p.globals) > 0 {
		text.WriteString("\n.data\n.p2align 2\n")
		for _, name := range p.globals {
			fmt.Fprintf(&text, ".globl %s\n%s: .long 0\n", name, name)
		}
	}
	return []byte(text.String())
}
