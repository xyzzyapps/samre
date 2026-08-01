package regexp

// classMatch reports whether the rune c is matched by a character class table
// entry, following sam's classmatch. When negate is true it matches c only if
// c is not listed. A negated class always contains '\n' first, so it never
// matches newline (sam's rule for negated classes).
func classMatch(class []rune, c int32, negate bool) bool {
	for i := 0; i < len(class); {
		if class[i] == runemax {
			if class[i+1] <= c && c <= class[i+2] {
				return !negate
			}
			i += 3
		} else if class[i] == c {
			return !negate
		} else {
			i++
		}
	}
	return negate
}
