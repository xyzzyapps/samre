package regexp

import (
	"testing"
)

func TestMatchAndFind(t *testing.T) {
	re := MustCompile("an")
	if !re.MatchString("banana") {
		t.Errorf("MatchString(banana) = false, want true")
	}
	if re.MatchString("cherry") {
		t.Errorf("MatchString(cherry) = true, want false")
	}
	got, ok := re.FindString("banana")
	if !ok || got != "an" {
		t.Errorf("FindString = %q ok=%v, want %q", got, ok, "an")
	}
	if _, ok := re.FindString("cherry"); ok {
		t.Errorf("FindString(cherry) matched, want none")
	}
}

func TestFindAll(t *testing.T) {
	re := MustCompile("a")
	ms := re.FindAll([]rune("banana"))
	if len(ms) != 3 {
		t.Errorf("FindAll a in banana = %d matches, want 3 (%v)", len(ms), ms)
	}
	for i, want := range []int{1, 3, 5} {
		if ms[i][0].P1 != want || ms[i][0].P2 != want+1 {
			t.Errorf("match %d = %v, want [%d,%d)", i, ms[i][0], want, want+1)
		}
	}
	// Null matches advance one rune, so scanning always terminates.
	re2 := MustCompile("")
	ms2 := re2.FindAll([]rune("abc"))
	if len(ms2) != 4 {
		t.Errorf("FindAll empty on abc = %d matches, want 4", len(ms2))
	}
	re3 := MustCompile("a*")
	ms3 := re3.FindAll([]rune("baaab"))
	if len(ms3) != 4 {
		t.Errorf("FindAll a* on baaab = %d matches, want 4 (%v)", len(ms3), ms3)
	}
	re4 := MustCompile("\\n")
	ms4 := re4.FindAll([]rune("a\nb\nc"))
	if len(ms4) != 2 {
		t.Errorf("FindAll newline = %d matches, want 2", len(ms4))
	}
}

func TestFindAllString(t *testing.T) {
	re := MustCompile("[0-9]+")
	got := re.FindAllString("a12b345c6")
	want := []string{"12", "345", "6"}
	if len(got) != len(want) {
		t.Fatalf("FindAllString = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("match %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestReplace(t *testing.T) {
	re := MustCompile("a")
	// & is the matched text. "banana": a's at rune positions 1, 3, 5.
	if got := re.ReplaceAllString("banana", "<&>"); got != "b<a>n<a>n<a>" {
		t.Errorf("ReplaceAllString(banana, <&>) = %q", got)
	}
	// First match only.
	if got := re.ReplaceString("banana", "<&>"); got != "b<a>nana" {
		t.Errorf("ReplaceString(banana, <&>) = %q", got)
	}
	// \d refers to the d-th subexpression (d-th left parenthesis).
	re2 := MustCompile("(a)(b)")
	if got := re2.ReplaceAllString("ab", "\\2\\1"); got != "ba" {
		t.Errorf("ReplaceAllString(ab, \\2\\1) = %q", got)
	}
	re3 := MustCompile("(x)")
	if got := re3.ReplaceAllString("x y x", "[\\1]"); got != "[x] y [x]" {
		t.Errorf("ReplaceAllString(x y x, [\\1]) = %q", got)
	}
	// Escapes: \\ and \n.
	re4 := MustCompile(",")
	if got := re4.ReplaceAllString("a,b", ";"); got != "a;b" {
		t.Errorf("ReplaceAllString = %q", got)
	}
	if got := re4.ReplaceAllString("a,b", "\\n"); got != "a\nb" {
		t.Errorf("ReplaceAllString with \\n = %q", got)
	}
	// No match: input unchanged.
	if got := re.ReplaceAllString("xyz", "<&>"); got != "xyz" {
		t.Errorf("ReplaceAllString(no match) = %q", got)
	}
	// Overlapping replacements are non-overlapping (sam s///g).
	re5 := MustCompile("aa")
	if got := re5.ReplaceAllString("aaaa", "X"); got != "XX" {
		t.Errorf("ReplaceAllString(aaaa, X) = %q, want XX", got)
	}
}

func TestExpandToLine(t *testing.T) {
	text := []rune("ab\ncd\nef")
	// Null match in the first line expands to the whole first line.
	if r := ExpandToLine(text, Range{0, 0}); r != (Range{0, 3}) {
		t.Errorf("ExpandToLine at 0 = %v, want [0,3)", r)
	}
	// Null match inside a line.
	if r := ExpandToLine(text, Range{1, 1}); r != (Range{0, 3}) {
		t.Errorf("ExpandToLine at 1 = %v, want [0,3)", r)
	}
	// Null match in the middle line.
	if r := ExpandToLine(text, Range{4, 4}); r != (Range{3, 6}) {
		t.Errorf("ExpandToLine at 4 = %v, want [3,6)", r)
	}
	// Null match in the last line (no trailing newline).
	if r := ExpandToLine(text, Range{7, 7}); r != (Range{6, 8}) {
		t.Errorf("ExpandToLine at 7 = %v, want [6,8)", r)
	}
	// Non-null ranges pass through unchanged.
	if r := ExpandToLine(text, Range{1, 4}); r != (Range{1, 4}) {
		t.Errorf("ExpandToLine non-null = %v", r)
	}
}

func TestCompileAPI(t *testing.T) {
	if _, err := Compile("(a"); err == nil {
		t.Errorf("Compile((a) succeeded, want error")
	} else if _, ok := err.(*SyntaxError); !ok {
		t.Errorf("Compile error = %T, want *SyntaxError", err)
	}
	if _, err := Compile(""); err != nil {
		t.Errorf("Compile(empty) = %v, want nil", err)
	}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("MustCompile should panic on a bad pattern")
			}
		}()
		MustCompile(")")
	}()
	if re := MustCompile("ok"); re.String() != "ok" {
		t.Errorf("String() = %q", re.String())
	}
}

func TestRegexpReusable(t *testing.T) {
	// A compiled Regexp is a value: it can be used for many searches.
	re := MustCompile("[0-9]+")
	for i := 0; i < 100; i++ {
		m, ok := re.Exec([]rune("ab12cd34"), 0, 8)
		if !ok || m[0].P1 != 2 || m[0].P2 != 4 {
			t.Fatalf("repeated exec %d = %v ok=%v", i, m[0], ok)
		}
	}
}

func TestDumpAndTracing(t *testing.T) {
	re := MustCompile("a|b")
	d := re.Dump()
	if d == "" || !stringsContains(d, "OR") {
		t.Errorf("Dump() = %q", d)
	}
	if re.DumpBackward() == "" {
		t.Errorf("DumpBackward() empty")
	}
	// Tracing hooks must not affect results.
	SetDebug(true)
	SetTrace(true)
	defer func() { SetDebug(false); SetTrace(false) }()
	if !re.MatchString("a") || !re.MatchString("b") || re.MatchString("c") {
		t.Errorf("tracing changed match results")
	}
}

func stringsContains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
