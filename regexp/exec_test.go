package regexp

import (
	"fmt"
	"testing"
)

// execMatch runs the forward machine over the whole text and returns the
// whole-match range and whether a match was found.
func execMatch(t *testing.T, pattern, text string) (Range, bool) {
	t.Helper()
	re, err := Compile(pattern)
	if err != nil {
		t.Fatalf("Compile(%q): %v", pattern, err)
	}
	m, ok := re.Exec([]rune(text), 0, len([]rune(text)))
	if !ok {
		return Range{}, false
	}
	return m[0], true
}

func TestExecBasic(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          string
		ok            bool
	}{
		{"a", "banana", "a", true},
		{"an", "banana", "an", true},
		{"b", "banana", "b", true},
		{"x", "banana", "", false},
		{"", "banana", "", true}, // empty pattern matches the null string
		{"", "", "", true},
		{"ab", "abab", "ab", true},
		{"aba", "abab", "aba", true},
		{"ab", "a", "", false},
		{"abc", "ab", "", false},
		{"abc", "abc", "abc", true},
		{"abc", "xabcy", "abc", true},
		{"xx", "x", "", false},
	}
	for _, c := range cases {
		got, ok := execMatch(t, c.pattern, c.text)
		gotText := ""
		if ok {
			gotText = string([]rune(c.text)[got.P1:got.P2])
		}
		if ok != c.ok || gotText != c.want {
			t.Errorf("exec(%q,%q) = %q ok=%v, want %q ok=%v", c.pattern, c.text, gotText, ok, c.want, c.ok)
		}
	}
}

func TestExecLeftmostLongest(t *testing.T) {
	// sam matches the longest leftmost string, regardless of alternation
	// order (unlike Perl-style leftmost-first engines).
	cases := []struct {
		pattern, text string
		want          string
		ok            bool
	}{
		{"a|ab", "ab", "ab", true}, // longest wins over "a"
		{"ab|a", "ab", "ab", true}, // order does not matter
		{"a|aa", "aa", "aa", true},
		{"aa|a", "aa", "aa", true},
		{"ba|a", "ba", "ba", true}, // leftmost beats longest: "ba" at 0 vs "a" at 1
		{"a*", "baaab", "", true},  // leftmost-longest: empty at 0, not "aaa" at 1
		{"a*", "b", "", true},
		{"a+", "b", "", false},
		{"a+", "baaab", "aaa", true},
		{"b*a", "bbbbba", "bbbbba", true},
		{"(a|aa)*", "aa", "aa", true},
		{"(a|b)*", "abab", "abab", true},
		{"a?b", "ab", "ab", true},
		{"a?b", "b", "b", true},
		{"a?b", "aaab", "ab", true}, // leftmost start is 2; "ab" there
		{"(ab|a)b", "ab", "ab", true},
		{"(ab)*", "ababab", "ababab", true},
		{"a(a|aa)", "aa", "aa", true},
		{"a(a|aa)", "aaa", "aaa", true},
		{".*", "abc", "abc", true},
		{"a*ab", "aaab", "aaab", true},
	}
	for _, c := range cases {
		got, ok := execMatch(t, c.pattern, c.text)
		gotText := ""
		if ok {
			gotText = string([]rune(c.text)[got.P1:got.P2])
		}
		if ok != c.ok || gotText != c.want {
			t.Errorf("exec(%q,%q) = %q ok=%v, want %q ok=%v", c.pattern, c.text, gotText, ok, c.want, c.ok)
		}
	}
}

func TestExecAnchorsAndNewline(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          string
		ok            bool
	}{
		{"^", "ab", "", true},
		{"$", "ab\n", "", true}, // $ matches before newline
		// sam quirk (faithful): forward $ does not match at the end of a
		// buffer without a trailing newline.
		{"$", "ab", "", false},
		{"^b", "a\nb", "b", true},
		{"b$", "a\nb\n", "b", true},
		{"b$", "a\nb", "", false},
		{"^$", "\n", "", true}, // empty line
		{"^$", "", "", false},  // sam quirk: no newline in an empty buffer
		{"^a$", "a\n", "a", true},
		{".", "a\nb", "a", true}, // . never matches newline
		{"\n", "a\nb", "\n", true},
		{"a\nb", "xa\nby", "a\nb", true},
		{"^b", "b", "b", true},
		{"a$", "ba\n", "a", true},
		{".*", "ab\ncd", "ab", true}, // .* cannot cross newline
		{".*$", "ab\n", "ab", true},
		{"^.*$", "ab\n", "ab", true},
		{"^.*\n", "ab\ncd\n", "ab\n", true},
		{"a$", "a", "", false}, // no trailing newline: $ does not match
	}
	for _, c := range cases {
		got, ok := execMatch(t, c.pattern, c.text)
		gotText := ""
		if ok {
			gotText = string([]rune(c.text)[got.P1:got.P2])
		}
		if ok != c.ok || gotText != c.want {
			t.Errorf("exec(%q,%q) = %q ok=%v, want %q ok=%v", c.pattern, c.text, gotText, ok, c.want, c.ok)
		}
	}
}

func TestExecClasses(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          string
		ok            bool
	}{
		{"[abc]", "xby", "b", true},
		{"[abc]+", "cabac", "cabac", true},
		{"[^abc]", "abxd", "x", true},
		{"[^abc]+", "abxxcd", "xx", true},
		{"[a-z]+", "abc123", "abc", true},
		{"[0-9]*", "abc123", "", true}, // leftmost-longest: empty at 0
		{"[0-9]+", "abc123", "123", true},
		{"[a-zA-Z0-9]+", "aZ9_", "aZ9", true},
		{"[^a]", "a\nb", "b", true}, // negated class does not match newline
		{"[^a]", "aa", "", false},
		// sam quirks: an empty class never matches; [^] is any-but-newline.
		{"[]", "abc", "", false},
		{"[^]", "abc", "a", true},
		{"[^]", "a\nb", "a", true},
		// metacharacters are literal inside classes
		{"[.+*|()^$]", "x.x", ".", true},
		{"[.+*|()^$]", "x|y", "|", true},
		// escaped ] inside a class
		{"[a\\]]", "x]y", "]", true},
		// \n inside a class matches newline
		{"[ab\\n]+", "a\nb\n", "a\nb\n", true},
		{"[a-c]", "az", "a", true},
		{"[z-a]", "a", "", false}, // inverted range matches nothing
		{"[a-c][d-f]", "ad", "ad", true},
		{"[^abc]", "abc", "", false},
	}
	for _, c := range cases {
		got, ok := execMatch(t, c.pattern, c.text)
		gotText := ""
		if ok {
			gotText = string([]rune(c.text)[got.P1:got.P2])
		}
		if ok != c.ok || gotText != c.want {
			t.Errorf("exec(%q,%q) = %q ok=%v, want %q ok=%v", c.pattern, c.text, gotText, ok, c.want, c.ok)
		}
	}
}

func TestExecEscapes(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          string
	}{
		{`\.`, "a.b", "."},
		{`\*`, "a*b", "*"},
		{`\\`, `a\b`, `\`},
		{`\n`, "a\nb", "\n"},
		{`\q`, "xqy", "q"}, // \x is always the literal rune x
		{`\x`, "xy", "x"},
		{`\^`, "^", "^"},
		{`\$`, "$", "$"},
		{`\[`, "[", "["},
		{`\n\n`, "a\n\nb", "\n\n"},
		{`a\{2}`, `a{2}`, `a{2}`}, // {n,m} is not sam syntax; literal braces
	}
	for _, c := range cases {
		got, ok := execMatch(t, c.pattern, c.text)
		gotText := ""
		if ok {
			gotText = string([]rune(c.text)[got.P1:got.P2])
		}
		if !ok || gotText != c.want {
			t.Errorf("exec(%q,%q) = %q ok=%v, want %q", c.pattern, c.text, gotText, ok, c.want)
		}
	}
}

func TestExecSubexpressions(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          []string // whole match, sub1, sub2, ...
	}{
		{"(ab|a)", "ab", []string{"ab", "ab"}},
		{"(a|ab)", "ab", []string{"ab", "ab"}}, // longest wins inside the group
		{"(a)(b)", "ab", []string{"ab", "a", "b"}},
		{"(a|b)+", "abab", []string{"abab", "b"}}, // last iteration recorded
		{"(a)(b)(c)", "abc", []string{"abc", "a", "b", "c"}},
		{"a(a|b)", "ab", []string{"ab", "b"}},
		{"((ab))", "ab", []string{"ab", "ab", "ab"}},
		{"(a*)b", "aaab", []string{"aaab", "aaa"}},
		{"(a*)(b*)", "aaabb", []string{"aaabb", "aaa", "bb"}},
		{"((a)|(b))*", "ab", []string{"ab", "b", "a", "b"}},
		{"(x)", "abc", nil}, // no match at all
	}
	for _, c := range cases {
		re, err := Compile(c.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", c.pattern, err)
		}
		m, ok := re.Exec([]rune(c.text), 0, len([]rune(c.text)))
		if !ok {
			if c.want != nil {
				t.Errorf("exec(%q,%q): no match, want %v", c.pattern, c.text, c.want)
			}
			continue
		}
		var got []string
		for i := range c.want {
			got = append(got, string([]rune(c.text)[m[i].P1:m[i].P2]))
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("exec(%q,%q) submatches = %v, want %v", c.pattern, c.text, got, c.want)
		}
	}
}

func TestExecNullMatches(t *testing.T) {
	// Null matches are reported; sam's command layer expands them to whole
	// lines (see ExpandToLine).
	re := MustCompile("")
	m, ok := re.Exec([]rune("abc"), 0, 3)
	if !ok || m[0].P1 != 0 || m[0].P2 != 0 {
		t.Errorf("empty pattern match = %v ok=%v, want [0,0)", m[0], ok)
	}
	re2 := MustCompile("x*")
	m2, ok := re2.Exec([]rune("abc"), 0, 3)
	if !ok || m2[0].P1 != 0 || m2[0].P2 != 0 {
		t.Errorf("x* match = %v ok=%v, want [0,0)", m2[0], ok)
	}
}

func TestExecSearchFrom(t *testing.T) {
	// Exec searches only in [startp, eof). "banana": b a n a n a.
	re := MustCompile("a")
	m, ok := re.Exec([]rune("banana"), 1, 6)
	if !ok || m[0].P1 != 1 {
		t.Errorf("search from 1 = %v ok=%v, want start 1", m[0], ok)
	}
	// Bounded search [4,6): the only 'a' is at 5.
	m2, ok := re.Exec([]rune("banana"), 4, 6)
	if !ok || m2[0].P1 != 5 {
		t.Errorf("bounded search [4,6) = %v ok=%v, want start 5", m2[0], ok)
	}
	// No match in an empty range.
	_, ok = re.Exec([]rune("banana"), 3, 3)
	if ok {
		t.Errorf("empty range search matched, want none")
	}
	// After a match, continuing from its end finds the next one.
	m3, ok := re.Exec([]rune("banana"), 2, 6)
	if !ok || m3[0].P1 != 3 {
		t.Errorf("search from 2 = %v ok=%v, want start 3", m3[0], ok)
	}
}

func TestExecUnicode(t *testing.T) {
	// Positions are rune offsets, not byte offsets.
	text := []rune("héllo wörld")
	re := MustCompile("llo")
	m, ok := re.Exec(text, 0, len(text))
	if !ok || m[0].P1 != 2 || m[0].P2 != 5 {
		t.Errorf("unicode match = %v ok=%v, want [2,5)", m[0], ok)
	}
	if got := string(text[m[0].P1:m[0].P2]); got != "llo" {
		t.Errorf("unicode match text = %q", got)
	}
	re2 := MustCompile(`\n`)
	m2, ok := re2.Exec([]rune("λ\nζ"), 0, 3)
	if !ok || m2[0].P1 != 1 || m2[0].P2 != 2 {
		t.Errorf("newline at rune 1 = %v ok=%v", m2[0], ok)
	}
}

func TestExecWrap(t *testing.T) {
	re := MustCompile("a")
	// Wrap: no 'a' after 2 in "abbbbb", so wrap and find 'a' at 0.
	m, ok := re.ExecWrap([]rune("abbbbb"), 2)
	if !ok || m[0].P1 != 0 {
		t.Errorf("wrap match = %v ok=%v, want start 0", m[0], ok)
	}
	// No wrap: searching [2,6) finds nothing.
	_, ok = re.Exec([]rune("abbbbb"), 2, 6)
	if ok {
		t.Errorf("no-wrap search from 2 matched, want none")
	}
	// Wrap from position 0: finds 'a' at 4.
	m2, ok := re.ExecWrap([]rune("bbbbab"), 0)
	if !ok || m2[0].P1 != 4 {
		t.Errorf("wrap from 0 = %v ok=%v, want start 4", m2[0], ok)
	}
	// Wrap from the end of text: finds the first match.
	m3, ok := re.ExecWrap([]rune("abab"), 4)
	if !ok || m3[0].P1 != 0 {
		t.Errorf("wrap from end = %v ok=%v, want start 0", m3[0], ok)
	}
}

func TestExecEmptyText(t *testing.T) {
	cases := []struct {
		pattern string
		ok      bool
		p1, p2  int
	}{
		{"", true, 0, 0},
		{"a", false, 0, 0},
		{"^", true, 0, 0}, // BOL matches at position 0 of an empty buffer
		{"$", false, 0, 0},
		{"a*", true, 0, 0},
		{"a?", true, 0, 0},
	}
	for _, c := range cases {
		re := MustCompile(c.pattern)
		m, ok := re.Exec(nil, 0, 0)
		if ok != c.ok || (ok && (m[0].P1 != c.p1 || m[0].P2 != c.p2)) {
			t.Errorf("exec(%q, empty) = %v ok=%v, want [%d,%d) ok=%v", c.pattern, m[0], ok, c.p1, c.p2, c.ok)
		}
	}
}

// TestExecLinearTime guards against catastrophic backtracking: the NFA thread
// simulation must handle nested quantifiers on large input in linear time.
func TestExecLinearTime(t *testing.T) {
	text := make([]rune, 200000)
	for i := range text {
		text[i] = 'a'
	}
	re := MustCompile(`(a*)*b`)
	_, ok := re.Exec(text, 0, len(text))
	if ok {
		t.Errorf("(a*)*b matched aaa... without b")
	}
	text2 := append(text, 'b')
	m, ok := re.Exec(text2, 0, len(text2))
	if !ok || m[0].P1 != 0 || m[0].P2 != len(text2) {
		t.Errorf("(a*)*b match = %v ok=%v", m[0], ok)
	}
}
