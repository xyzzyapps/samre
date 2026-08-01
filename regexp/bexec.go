package regexp

// Backward executor: a faithful port of sam's bexecute(). It runs the
// backward-compiled program over the text scanning from startp down to the
// beginning, wrapping around to the end of text if needed, and returns the
// rightmost-longest match (sam's ?re? search).
//
// Thread start positions are stored negated so that addinst's
// earliest-start preference works for the backward scan. At END the negated
// start is restored and bnewMatch reverses the stored ranges.

// bnewMatch returns the better of the current best and a backward candidate,
// mirroring sam's bnewmatch, which compares in the reversed frame and then
// reverses the stored ranges so the result is in forward order (p1 <= p2).
func bnewMatch(sel, sp Rangeset) Rangeset {
	if sel[0].P1 < 0 ||
		sp[0].P1 > sel[0].P2 ||
		(sp[0].P1 == sel[0].P2 && sp[0].P2 < sel[0].P1) {
		var out Rangeset
		for i := 0; i < NSUBEXP; i++ {
			// note the reversal; p1 <= p2
			out[i].P1 = sp[i].P2
			out[i].P2 = sp[i].P1
		}
		return out
	}
	return sel
}

// bexec runs the backward machine over text, searching for a match that ends
// at or before startp and wrapping to the end of text if none is found
// (sam's bexecute, always called with wrap-around behavior). It returns the
// rightmost match.
func (re *Regexp) bexec(text []rune, startp int) (Rangeset, bool) {
	var sel Rangeset
	sel[0].P1 = -1
	prog := re.bprog
	n := len(text)

	var startchar int32
	if prog[re.bstart].Type < operatorBase {
		startchar = prog[re.bstart].Type
	}

	var l0, l1 []thread
	wrapped := 0

	for p := startp; ; p-- {
	doloop:
		// c is the rune before position p.
		var c int32 = -1
		if p-1 >= 0 && p-1 < n {
			c = text[p-1]
		}

		if p-1 < 0 {
			switch wrapped {
			case 0, 2: // let the loop run one more click
				wrapped++
			case 1: // expired; wrap to end
				if sel[0].P1 >= 0 {
					return sel, true
				}
				l0, l1 = nil, nil
				p = n
				wrapped++
				goto doloop
			case 3:
				return sel, sel[0].P1 >= 0
			default:
				return sel, sel[0].P1 >= 0
			}
		} else if ((wrapped > 0 && p <= startp) || sel[0].P1 > 0) && len(l1) == 0 {
			break
		}

		if startchar != 0 && len(l1) == 0 && c != startchar {
			continue
		}

		cur, nxt := l1, l0
		nxt = nxt[:0]

		if sel[0].P1 < 0 && (wrapped == 0 || p > startp) {
			// The minus sign makes the optimizations in addinst work.
			var sempty Rangeset
			sempty[0].P1 = -p
			cur, _ = addinst(cur, re.bstart, sempty)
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
					if c == '\n' || p == 0 {
						instIdx = inst.Next
					} else {
						break zerowidth
					}
				case inst.Type == opEol:
					if p == n || text[p] == '\n' {
						instIdx = inst.Next
					} else {
						break zerowidth
					}
				case inst.Type == opOr:
					cur, _ = addinst(cur, inst.Right, cur[ti].se)
					instIdx = inst.Next
				case inst.Type == opEnd:
					cur[ti].se[0].P1 = -cur[ti].se[0].P1 // minus sign
					cur[ti].se[0].P2 = p
					sel = bnewMatch(sel, cur[ti].se)
					break zerowidth
				default:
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
