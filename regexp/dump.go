package regexp

// Program listing and instruction naming, used by tests, the CLI (-D flag)
// and debug logging.

import (
	"fmt"
	"strings"
)

// instName returns a human-readable name for an instruction type.
func instName(t int32) string {
	switch t {
	case opStart:
		return "START"
	case opRBra:
		return "RBRA"
	case opLBra:
		return "LBRA"
	case opOr:
		return "OR"
	case opCat:
		return "CAT"
	case opStar:
		return "STAR"
	case opPlus:
		return "PLUS"
	case opQuest:
		return "QUEST"
	case opAny:
		return "ANY"
	case opNop:
		return "NOP"
	case opBol:
		return "BOL"
	case opEol:
		return "EOL"
	case opClass:
		return "CCLASS"
	case opNClass:
		return "NCCLASS"
	case opEnd:
		return "END"
	}
	if t < anyBase {
		return fmt.Sprintf("char %q", rune(t))
	}
	return fmt.Sprintf("0x%x", uint32(t))
}

// Dump returns a textual listing of the compiled forward program, one
// instruction per line, in the style of sam's DEBUG dump.
func (re *Regexp) Dump() string {
	return dumpProgram(re.prog, re.classes)
}

// DumpBackward returns a textual listing of the compiled backward program.
func (re *Regexp) DumpBackward() string {
	return dumpProgram(re.bprog, re.classes)
}

func dumpProgram(prog []Inst, classes [][]rune) string {
	var b strings.Builder
	for i, inst := range prog {
		next, right := -1, -1
		if inst.Next >= 0 && inst.Next < len(prog) {
			next = inst.Next
		}
		if inst.Right >= 0 && inst.Right < len(prog) {
			right = inst.Right
		}
		extra := ""
		if inst.SubID >= 0 {
			extra += fmt.Sprintf(" sub=%d", inst.SubID)
		}
		if inst.Class >= 0 {
			extra += fmt.Sprintf(" class=%v", classes[inst.Class])
		}
		fmt.Fprintf(&b, "%d:\t%s\tnext=%d right=%d%s\n", i, instName(inst.Type), next, right, extra)
	}
	return b.String()
}
