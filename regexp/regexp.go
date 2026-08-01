// Package regexp is a faithful Go port of the regular expression engine used
// by the sam and acme editors (Plan 9), from /sys/src/cmd/sam/regexp.c.
//
// It implements the regexp(7) notation with sam's additions and semantics:
//
//   - literals, . (any rune but newline), ^ and $ (line anchors), (...) and
//     (?:-free) groups, | alternation, and the postfix operators * + ?
//   - character classes [abc], [^abc], [a-z] with ranges; a negated class
//     never matches newline; within a class only \n, \- and \] are special
//     (and an initial ^); other metacharacters are literal
//   - \n matches newline; \x always denotes the literal rune x; a literal
//     newline may not appear in a pattern
//   - leftmost-longest matching: a match extends as far as possible without
//     preventing a match to the remainder of the expression (sam's rule)
//   - subexpression positions are recorded for the first nine (...) groups
//     (NSUBEXP-1); further groups are silently ignored, exactly as in sam
//
// Matching is done by a Thompson NFA thread simulation, so it runs in linear
// time and is immune to catastrophic backtracking. The engine also compiles
// a reversed program for backward searches (?re?).
//
// Positions returned in Rangeset are rune offsets into the input.
package regexp

import "log"

// SyntaxError reports an error in a regular expression pattern.
type SyntaxError struct {
	Pattern string
	Msg     string
}

func (e *SyntaxError) Error() string { return "regexp: " + e.Msg }

var (
	debugLogging = false
	traceLogging = false
)

// SetDebug enables or disables compilation tracing (program dumps) on
// stderr.
func SetDebug(on bool) { debugLogging = on }

// SetTrace enables or disables execution tracing (per-position thread lists)
// on stderr.
func SetTrace(on bool) { traceLogging = on }

func logf(format string, args ...any) {
	log.Printf(format, args...)
}

// Compile parses pattern and compiles both the forward and the backward
// machine programs.
func Compile(pattern string) (re *Regexp, err error) {
	re = &Regexp{src: pattern, patternRunes: []rune(pattern)}
	defer func() {
		if r := recover(); r != nil {
			if ce, ok := r.(compileError); ok {
				re = nil
				err = &SyntaxError{Pattern: pattern, Msg: ce.msg}
				return
			}
			panic(r)
		}
	}()
	re.prog, re.start = compileProgram(re.patternRunes, re, false)
	re.bprog, re.bstart = compileProgram(re.patternRunes, re, true)
	if debugLogging {
		logf("compiled %q", pattern)
		logf("%s", re.Dump())
	}
	return re, nil
}

// MustCompile is like Compile but panics if the pattern is invalid.
func MustCompile(pattern string) *Regexp {
	re, err := Compile(pattern)
	if err != nil {
		panic(err)
	}
	return re
}

// compileProgram compiles one program pass (forward or backward) and returns
// the instruction slice and the index of its first instruction.
func compileProgram(expr []rune, re *Regexp, backwards bool) ([]Inst, int) {
	c := &compiler{
		re:        re,
		expr:      expr,
		backwards: backwards,
	}
	first := c.realcompile()
	optimize(c.prog)
	return c.prog, first
}

// Exec finds the leftmost-longest match of re in text[startp:eof). It returns
// the match ranges (Rangeset[0] is the whole match) and whether a match was
// found. startp and eof are clamped to the text.
func (re *Regexp) Exec(text []rune, startp, eof int) (Rangeset, bool) {
	n := len(text)
	if startp < 0 {
		startp = 0
	}
	if startp > n {
		startp = n
	}
	if eof < startp {
		eof = startp
	}
	if eof > n {
		eof = n
	}
	sel, ok := re.exec(text, startp, eof, false)
	if traceLogging {
		logf("exec %q in %q [%d,%d): %v ok=%v", re.src, string(text), startp, eof, sel, ok)
	}
	return sel, ok
}

// ExecWrap finds a match like sam's /re/ search: it searches text[startp:],
// then, if needed, wraps around and searches text[:startp].
func (re *Regexp) ExecWrap(text []rune, startp int) (Rangeset, bool) {
	n := len(text)
	if startp < 0 {
		startp = 0
	}
	if startp > n {
		startp = n
	}
	sel, ok := re.exec(text, startp, n, true)
	if traceLogging {
		logf("execwrap %q in %q at %d: %v ok=%v", re.src, string(text), startp, sel, ok)
	}
	return sel, ok
}

// ExecBackward finds a match like sam's ?re? search: it scans backward from
// startp, wrapping around to the end of text if needed.
func (re *Regexp) ExecBackward(text []rune, startp int) (Rangeset, bool) {
	n := len(text)
	if startp < 0 {
		startp = 0
	}
	if startp > n {
		startp = n
	}
	sel, ok := re.bexec(text, startp)
	if traceLogging {
		logf("bexec %q in %q at %d: %v ok=%v", re.src, string(text), startp, sel, ok)
	}
	return sel, ok
}

// Match reports whether re matches anywhere in text.
func (re *Regexp) Match(text []rune) bool {
	_, ok := re.Exec(text, 0, len(text))
	return ok
}

// MatchString reports whether re matches anywhere in s.
func (re *Regexp) MatchString(s string) bool {
	return re.Match([]rune(s))
}

// Find returns the leftmost-longest match of re in text.
func (re *Regexp) Find(text []rune) (Rangeset, bool) {
	return re.Exec(text, 0, len(text))
}

// FindString returns the text of the leftmost-longest match of re in s.
func (re *Regexp) FindString(s string) (string, bool) {
	m, ok := re.Find([]rune(s))
	if !ok {
		return "", false
	}
	return string([]rune(s)[m[0].P1:m[0].P2]), true
}

// FindAll returns every non-overlapping match of re in text, scanning left to
// right. Null matches advance by one rune so that the scan always terminates
// (sam's x command behavior).
func (re *Regexp) FindAll(text []rune) []Rangeset {
	var out []Rangeset
	p := 0
	for {
		m, ok := re.Exec(text, p, len(text))
		if !ok {
			break
		}
		out = append(out, m)
		if m[0].P2 > m[0].P1 {
			p = m[0].P2
		} else {
			p = m[0].P2 + 1 // null match: advance one rune
			if p > len(text) {
				break
			}
		}
	}
	return out
}

// FindAllString returns the text of every non-overlapping match of re in s.
func (re *Regexp) FindAllString(s string) []string {
	text := []rune(s)
	ms := re.FindAll(text)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, string(text[m[0].P1:m[0].P2]))
	}
	return out
}

// ReplaceString returns a copy of s with the first match of re replaced by
// repl, using sam's s command conventions: & stands for the matched text and
// \d (1-9) for the text matched by the d-th left parenthesis; \&, \\ and \n
// are the corresponding literals.
func (re *Regexp) ReplaceString(s, repl string) string {
	return re.replace([]rune(s), []rune(repl), false)
}

// ReplaceAllString is like ReplaceString but replaces every non-overlapping
// match (sam's s///g).
func (re *Regexp) ReplaceAllString(s, repl string) string {
	return re.replace([]rune(s), []rune(repl), true)
}

func (re *Regexp) replace(text, repl []rune, all bool) string {
	var out []rune
	p := 0
	for {
		m, ok := re.Exec(text, p, len(text))
		if !ok {
			break
		}
		out = append(out, text[p:m[0].P1]...)
		out = append(out, expandRepl(repl, m, text)...)
		if m[0].P2 > m[0].P1 {
			p = m[0].P2
		} else {
			p = m[0].P2 + 1
			if p > len(text) {
				break
			}
		}
		if !all {
			break
		}
	}
	out = append(out, text[p:]...)
	return string(out)
}

// expandRepl expands a sam replacement text: & becomes the whole match and
// \d becomes the d-th subexpression.
func expandRepl(repl []rune, m Rangeset, text []rune) []rune {
	var out []rune
	for i := 0; i < len(repl); i++ {
		ch := repl[i]
		if ch == '&' {
			out = append(out, text[m[0].P1:m[0].P2]...)
			continue
		}
		if ch == '\\' && i+1 < len(repl) {
			i++
			switch next := repl[i]; {
			case next == '&':
				out = append(out, '&')
			case next >= '1' && next <= '9':
				d := int(next - '0')
				out = append(out, text[m[d].P1:m[d].P2]...)
			case next == 'n':
				out = append(out, '\n')
			case next == '\\':
				out = append(out, '\\')
			default:
				out = append(out, next)
			}
			continue
		}
		out = append(out, ch)
	}
	return out
}

// ExpandToLine expands a null match to the full line containing it, following
// sam's rule that a match to the null string acts on the whole line. A line
// runs from just after the previous newline (or the start of text) through
// the next newline (inclusive, or the end of text). Non-null ranges are
// returned unchanged.
func ExpandToLine(text []rune, r Range) Range {
	if r.P1 != r.P2 {
		return r
	}
	p := r.P1
	start := 0
	for i := p - 1; i >= 0; i-- {
		if text[i] == '\n' {
			start = i + 1
			break
		}
	}
	end := len(text)
	for i := p; i < len(text); i++ {
		if text[i] == '\n' {
			end = i + 1
			break
		}
	}
	return Range{P1: start, P2: end}
}
