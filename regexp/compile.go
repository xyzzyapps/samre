package regexp

// Compiler: a faithful port of sam's regexp.c parser. It parses the
// regexp(7) grammar
//
//	e3:  literal | charclass | '.' | '^' | '$' | '(' e0 ')'
//	e2:  e3 | e2 REP           REP: '*' | '+' | '?'
//	e1:  e2 | e1 e2
//	e0:  e1 | e0 '|' e1
//
// using a shunting-yard algorithm over an operator stack and an operand
// (fragment) stack, exactly as in sam's realcompile/evaluntil. The result is
// a linear program of Inst instructions.

import "fmt"

// maxProgram is sam's NPROG: the maximum number of program instructions.
const maxProgram = 1024

// Regexp is a compiled sam regular expression: a forward program used by
// Exec/ExecWrap and a backward program used by ExecBackward. Both programs
// share one character-class table, as in sam.
type Regexp struct {
	src          string
	patternRunes []rune
	prog         []Inst
	start        int
	bprog        []Inst
	bstart       int
	classes      [][]rune
}

// String returns the source pattern.
func (re *Regexp) String() string { return re.src }

// node is a compiled fragment: the indices of its first and last instructions
// (sam's Node).
type node struct{ first, last int }

// compiler holds the state of one compilation pass (sam's realcompile
// globals).
type compiler struct {
	re          *Regexp
	expr        []rune
	pos         int
	backwards   bool
	prog        []Inst
	and         []node // operand stack
	ator        []int32
	subids      []int
	cursubid    int
	lastwasand  bool
	nbra        int
	negateclass bool
}

// compileError aborts a compilation pass. It is recovered in Compile,
// mirroring sam's regerror longjmp.
type compileError struct{ msg string }

func fail(format string, args ...any) {
	panic(compileError{fmt.Sprintf(format, args...)})
}

func (c *compiler) newinst(t int32) int {
	if len(c.prog) >= maxProgram {
		fail("regular expression too long")
	}
	c.prog = append(c.prog, Inst{Type: t, SubID: -1, Class: -1, Next: -1, Right: -1})
	return len(c.prog) - 1
}

func (c *compiler) pushand(first, last int) {
	c.and = append(c.and, node{first: first, last: last})
}

func (c *compiler) popand() node {
	if len(c.and) == 0 {
		fail("missing operand")
	}
	n := c.and[len(c.and)-1]
	c.and = c.and[:len(c.and)-1]
	return n
}

func (c *compiler) pushator(t int32) {
	c.ator = append(c.ator, t)
	if c.cursubid >= NSUBEXP {
		c.subids = append(c.subids, -1)
	} else {
		c.subids = append(c.subids, c.cursubid)
	}
}

func (c *compiler) popator() (int32, int) {
	i := len(c.ator) - 1
	t := c.ator[i]
	sub := c.subids[i]
	c.ator = c.ator[:i]
	c.subids = c.subids[:i]
	return t, sub
}

// realcompile compiles one program (forward or backward) and returns the
// index of its first instruction (sam's realcompile).
func (c *compiler) realcompile() int {
	c.pushator(opStart - 1) // start with a low-priority operator to prime the parser
	for {
		tok := c.lex()
		if tok == opEnd {
			break
		}
		if tok&operatorBase != 0 {
			c.operator(tok)
		} else {
			c.operand(tok)
		}
	}
	c.evaluntil(opStart) // close with a low-priority operator
	c.operand(opEnd)     // force END
	c.evaluntil(opStart)
	if c.nbra != 0 {
		fail("unmatched (")
	}
	first := c.and[len(c.and)-1].first // the single remaining operand
	return first
}

func (c *compiler) operand(t int32) {
	if c.lastwasand {
		c.operator(opCat) // concatenation is implicit
	}
	i := c.newinst(t)
	if t == opClass {
		if c.negateclass {
			c.prog[i].Type = opNClass
		}
		c.prog[i].Class = len(c.re.classes) - 1
	}
	c.pushand(i, i)
	c.lastwasand = true
}

func (c *compiler) operator(t int32) {
	if t == opRBra {
		c.nbra--
		if c.nbra < 0 {
			fail("unmatched )")
		}
	}
	if t == opLBra {
		c.cursubid++ // subexpressions beyond NSUBEXP are silently ignored
		c.nbra++
		if c.lastwasand {
			c.operator(opCat)
		}
	} else {
		c.evaluntil(t)
	}
	if t != opRBra {
		c.pushator(t)
	}
	c.lastwasand = false
	if t == opStar || t == opQuest || t == opPlus || t == opRBra {
		c.lastwasand = true // these look like operands
	}
}

func (c *compiler) evaluntil(pri int32) {
	for len(c.ator) > 0 {
		if pri != opRBra && c.ator[len(c.ator)-1] < pri {
			break
		}
		t, sub := c.popator()
		switch t {
		case opLBra:
			op1 := c.popand()
			inst2 := c.newinst(opRBra)
			c.prog[inst2].SubID = sub
			c.prog[op1.last].Next = inst2
			inst1 := c.newinst(opLBra)
			c.prog[inst1].SubID = sub
			c.prog[inst1].Next = op1.first
			c.pushand(inst1, inst2)
			return // must have been RBRA
		case opOr:
			op2 := c.popand()
			op1 := c.popand()
			inst2 := c.newinst(opNop)
			c.prog[op2.last].Next = inst2
			c.prog[op1.last].Next = inst2
			inst1 := c.newinst(opOr)
			c.prog[inst1].Right = op1.first
			c.prog[inst1].Next = op2.first
			c.pushand(inst1, inst2)
		case opCat:
			op2 := c.popand()
			op1 := c.popand()
			if c.backwards && c.prog[op2.first].Type != opEnd {
				op1, op2 = op2, op1
			}
			c.prog[op1.last].Next = op2.first
			c.pushand(op1.first, op2.last)
		case opStar:
			op2 := c.popand()
			inst1 := c.newinst(opOr)
			c.prog[op2.last].Next = inst1
			c.prog[inst1].Right = op2.first
			c.pushand(inst1, inst1)
		case opPlus:
			op2 := c.popand()
			inst1 := c.newinst(opOr)
			c.prog[op2.last].Next = inst1
			c.prog[inst1].Right = op2.first
			c.pushand(op2.first, inst1)
		case opQuest:
			op2 := c.popand()
			inst1 := c.newinst(opOr)
			inst2 := c.newinst(opNop)
			c.prog[inst1].Next = inst2
			c.prog[inst1].Right = op2.first
			c.prog[op2.last].Next = inst2
			c.pushand(inst1, inst2)
		default:
			fail("unknown regexp operator")
		}
	}
}

// optimize removes NOP instructions by following next chains, as in sam's
// optimize.
func optimize(prog []Inst) {
	for i := 0; i < len(prog) && prog[i].Type != opEnd; i++ {
		target := prog[i].Next
		for target >= 0 && target < len(prog) && prog[target].Type == opNop {
			target = prog[target].Next
		}
		prog[i].Next = target
	}
}

// lex returns the next token: a literal rune, an op* constant, or opEnd
// (sam's lex). Only \n is a special escape outside character classes; \x
// always denotes the literal rune x.
func (c *compiler) lex() int32 {
	if c.pos >= len(c.expr) {
		return opEnd
	}
	ch := c.expr[c.pos]
	c.pos++
	switch ch {
	case '\\':
		if c.pos < len(c.expr) {
			ch = c.expr[c.pos]
			c.pos++
			if ch == 'n' {
				return '\n'
			}
		}
		return ch
	case 0:
		return opEnd
	case '*':
		return opStar
	case '?':
		return opQuest
	case '+':
		return opPlus
	case '|':
		return opOr
	case '.':
		return opAny
	case '(':
		return opLBra
	case ')':
		return opRBra
	case '^':
		return opBol
	case '$':
		return opEol
	case '[':
		c.buildClass()
		return opClass
	}
	return ch
}

// nextrec reads one member of a character class, returning it and whether it
// was quoted (sam's nextrec).
func (c *compiler) nextrec() int32 {
	if c.pos >= len(c.expr) ||
		(c.expr[c.pos] == 0) ||
		(c.expr[c.pos] == '\\' && c.pos+1 >= len(c.expr)) {
		fail("bad character class")
	}
	if c.expr[c.pos] == '\\' {
		c.pos++
		if c.expr[c.pos] == 'n' {
			c.pos++
			return '\n'
		}
		ch := c.expr[c.pos]
		c.pos++
		return ch | quoted
	}
	ch := c.expr[c.pos]
	c.pos++
	return ch
}

// buildClass parses the character class that follows '[' (sam's bldcclass)
// and appends its table entry to the shared class table. A negated class
// begins with '\n' so it never matches newline. The class table entry is a
// flat []rune: single runes stand alone, ranges are (runemax, lo, hi)
// triples.
func (c *compiler) buildClass() {
	var classp []rune
	if c.pos < len(c.expr) && c.expr[c.pos] == '^' {
		classp = append(classp, '\n') // don't match newline in the negated case
		c.negateclass = true
		c.pos++
	} else {
		c.negateclass = false
	}
	for {
		c1 := c.nextrec()
		if c1 == ']' {
			break
		}
		if c1 == '-' {
			fail("bad character class")
		}
		if c.pos < len(c.expr) && c.expr[c.pos] == '-' {
			c.pos++ // eat '-'
			c2 := c.nextrec()
			if c2 == ']' {
				fail("bad character class")
			}
			classp = append(classp, runemax, c1, c2)
		} else {
			classp = append(classp, c1&^quoted)
		}
	}
	c.re.classes = append(c.re.classes, classp)
}
