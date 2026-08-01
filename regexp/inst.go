package regexp

// Instruction model for the compiled sam regexp program, ported from
// /sys/src/cmd/sam/regexp.c (struct Inst in that file).

// Instruction types. Any value below operatorBase is a literal rune to match;
// values at or above are operators/actions. This mirrors sam's encoding where
// "type < OPERATOR" means literal rune.
const (
	operatorBase = 0x1000000 // sam: OPERATOR, bit set in all operators
	anyBase      = 0x2000000 // sam: ANY, base of operand tokens

	// Operators (used during compilation; only opOr survives into the
	// compiled program).
	opStart = operatorBase + 0 // start marker on the operator stack
	opRBra  = operatorBase + 1 // ) right parenthesis
	opLBra  = operatorBase + 2 // ( left parenthesis
	opOr    = operatorBase + 3 // | alternation
	opCat   = operatorBase + 4 // implicit concatenation
	opStar  = operatorBase + 5 // * closure
	opPlus  = operatorBase + 6 // + one or more
	opQuest = operatorBase + 7 // ? zero or one

	// Operands (runtime instructions).
	opAny    = anyBase      // .  any character but newline
	opNop    = anyBase + 1  // no operation; removed by optimize
	opBol    = anyBase + 2  // ^ beginning of line
	opEol    = anyBase + 3  // $ end of line
	opClass  = anyBase + 4  // [..] character class
	opNClass = anyBase + 5  // [^..] negated character class
	opEnd    = anyBase + 77 // terminate: match found
)

// quoted marks an escaped character inside a character class, mirroring sam's
// QUOTED bit. It is stripped when a class member is stored, except in range
// endpoints (faithful to the original).
const quoted = 0x4000000

// runemax marks the start of a range triple (runemax, lo, hi) in a class
// table entry. It is the maximum Unicode code point, as in Plan 9.
const runemax = 0x10FFFF

// NSUBEXP is the number of subexpression ranges recorded, as in sam
// (sam.h: #define NSUBEXP 10). Ranges[0] is the whole match; Ranges[1..8]
// are the first nine parenthesized groups. Further groups are silently
// ignored, exactly like sam.
const NSUBEXP = 10

// Inst is a single instruction of the compiled program. Programs live in a
// slice and instructions are referenced by index (sam used pointers; indices
// are stable under Go slice growth).
//
// Next is the fall-through successor for every instruction. For opOr it is
// the "keep going" branch and Right is the forked branch (mirroring sam's
// union of lleft/lnext). SubID is set on opLBra/opRBra to the subexpression
// number (left-parenthesis count), or -1 when not recorded. Class indexes the
// shared character-class table for opClass/opNClass.
type Inst struct {
	Type  int32 // literal rune, or an op* constant
	SubID int   // subexpression number for opLBra/opRBra; -1 if not recorded
	Class int   // class-table index for opClass/opNClass
	Next  int   // successor instruction index (opOr: fall-through branch)
	Right int   // opOr: forked branch; -1 otherwise
}

// Range is a half-open rune position interval [P1, P2).
type Range struct {
	P1, P2 int
}

// Rangeset holds the match ranges for a whole match and its subexpressions.
// Ranges[0] is the entire match; Ranges[1..] are the subexpressions in order
// of their left parenthesis (up to NSUBEXP-1 of them).
type Rangeset [NSUBEXP]Range

// thread is a single NFA thread: the current instruction index and the
// subexpression positions accumulated along this path (sam's Ilist).
type thread struct {
	inst int
	se   Rangeset
}

// addinst adds {inst, se} to list, deduplicating on the instruction index and
// keeping the thread whose match started earliest (sam's addinst; the
// earliest-start preference is what makes leftmost-longest matching work for
// subexpressions). It reports whether a new thread was appended.
func addinst(list []thread, inst int, se Rangeset) ([]thread, bool) {
	for i := range list {
		if list[i].inst == inst {
			if se[0].P1 < list[i].se[0].P1 {
				list[i].se = se
			}
			return list, false
		}
	}
	return append(list, thread{inst: inst, se: se}), true
}
