package regexp

// Forward executor: a faithful port of sam's execute(). It runs a two-list
// NFA thread simulation over the text and finds the leftmost-longest match.
//
// The machine tries starting a match at every position; threads that cannot
// continue die, and each character step moves surviving threads to the next
// list. OR forks are added to the current list (same character, no
// consumption); LBRA/RBRA, ^ and $ advance without consuming a character.
// Every time a thread reaches END, newMatch keeps the best match so far:
// the one that starts earliest and, among those, ends latest — sam's
// "longest leftmost" rule. Because the simulation tracks a set of threads
// rather than backtracking, matching time is linear in the text length.

// newMatch returns the better of the current best and a candidate match:
// the candidate wins when it starts earlier, or starts at the same position
// and ends later (sam's newmatch).
func newMatch(sel, sp Rangeset) Rangeset {
	if sel[0].P1 < 0 ||
		sp[0].P1 < sel[0].P1 ||
		(sp[0].P1 == sel[0].P1 && sp[0].P2 > sel[0].P2) {
		return sp
	}
	return sel
}

// exec runs the forward machine over text, searching for a match that begins
// at or after startp and ends at or before eof. When wrap is true and no
// match is found, the search continues from the beginning of text up to
// startp (sam's /re/ behavior, execute(f, p, INFINITY)). It returns the
// leftmost-longest match.
func (re *Regexp) exec(text []rune, startp, eof int, wrap bool) (Rangeset, bool) {
	var sel Rangeset
	sel[0].P1 = -1
	prog := re.prog
	n := len(text)

	// Fast check: if the program starts with a literal rune, skip positions
	// whose character differs from it. Literals are any type below the
	// operator base (sam: type < OPERATOR).
	var startchar int32
	if prog[re.start].Type < operatorBase {
		startchar = prog[re.start].Type
	}

	var l0, l1 []thread // alternating thread lists
	wrapped := 0

	for p := startp; ; p++ {
	doloop:
		// The current character is read even at or past eof, exactly like
		// sam's filereadc, so the EOF "clicks" see text[eof] when eof < n.
		var c int32 = -1
		if p >= 0 && p < n {
			c = text[p]
		}

		if p >= eof || p >= n {
			switch wrapped {
			case 0, 2: // let the loop run one more click
				wrapped++
			case 1: // expired; wrap to beginning
				if sel[0].P1 >= 0 || !wrap {
					return sel, sel[0].P1 >= 0
				}
				l0, l1 = nil, nil
				p = 0
				wrapped++
				goto doloop
			default:
				return sel, sel[0].P1 >= 0
			}
		} else if ((wrapped > 0 && p >= startp) || sel[0].P1 > 0) && len(l1) == 0 {
			break
		}

		if startchar != 0 && len(l1) == 0 && c != startchar {
			continue
		}

		// cur is the list of threads alive at this position; nxt is built
		// from them for the next position. The two lists alternate.
		cur, nxt := l1, l0
		nxt = nxt[:0]

		// Start a new thread at this position if no match has been found
		// yet (and, when wrapped, only before the original starting point).
		if sel[0].P1 < 0 && (wrapped == 0 || p < startp || startp == eof) {
			var sempty Rangeset
			sempty[0].P1 = p
			cur, _ = addinst(cur, re.start, sempty)
		}

		for ti := 0; ti < len(cur); ti++ {
			instIdx := cur[ti].inst
		zerowidth:
			for {
				inst := prog[instIdx]
				switch {
				case inst.Type == opLBra:
					if inst.SubID >= 0 {
						cur[ti].se[inst.SubID].P1 = p
					}
					instIdx = inst.Next
				case inst.Type == opRBra:
					if inst.SubID >= 0 {
						cur[ti].se[inst.SubID].P2 = p
					}
					instIdx = inst.Next
				case inst.Type == opBol:
					if p == 0 || (p > 0 && text[p-1] == '\n') {
						instIdx = inst.Next
					} else {
						break zerowidth // thread dies
					}
				case inst.Type == opEol:
					if c == '\n' {
						instIdx = inst.Next
					} else {
						break zerowidth
					}
				case inst.Type == opOr:
					// Evaluate the right choice later in this pass.
					cur, _ = addinst(cur, inst.Right, cur[ti].se)
					// Advance and re-evaluate the left choice now.
					instIdx = inst.Next
				case inst.Type == opEnd:
					cur[ti].se[0].P2 = p
					sel = newMatch(sel, cur[ti].se)
					break zerowidth
				default:
					// Char-consuming instruction: match c and move to the
					// next list, or die.
					matched := false
					switch inst.Type {
					case opAny:
						matched = c != '\n'
					case opClass:
						matched = c >= 0 && classMatch(re.classes[inst.Class], c, false)
					case opNClass:
						matched = c >= 0 && classMatch(re.classes[inst.Class], c, true)
					default: // literal rune
						matched = inst.Type == c
					}
					if matched {
						nxt, _ = addinst(nxt, inst.Next, cur[ti].se)
					}
					break zerowidth
				}
			}
		}
		l0, l1 = cur, nxt
	}

	return sel, sel[0].P1 >= 0
}
