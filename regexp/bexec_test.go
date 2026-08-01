package regexp

import (
	"testing"
)

func TestExecBackward(t *testing.T) {
	cases := []struct {
		pattern, text string
		startp        int
		want          string // matched text
		ok            bool
	}{
		{"a", "banana", 6, "a", true},   // rightmost 'a' at 5
		{"a", "banana", 5, "a", true},   // ends at 5: [5,6)
		{"a", "banana", 3, "a", true},   // 'a' at 3
		{"a", "banana", 1, "a", true},   // 'a' at 1
		{"an", "banana", 6, "an", true}, // only "an" is [1,3)
		{"x", "banana", 6, "", false},
		{"b", "banana", 6, "b", true},   // 'b' at 0
		{"a|b", "banana", 6, "a", true}, // rightmost match of a|b is 'a' at 5
		{"b", "a\nb\n", 4, "b", true},   // 'b' at 2
		{"b", "a\nb\nc", 5, "b", true},  // multiline: 'b' at 2
		{"b$", "a\nb\n", 4, "b", true},  // b followed by end of line
		{"a+", "baaab", 6, "aaa", true}, // rightmost run of a's
		{".*", "ab\ncd", 5, "cd", true}, // .* backward: rightmost line
	}
	for _, c := range cases {
		re, err := Compile(c.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", c.pattern, err)
		}
		m, ok := re.ExecBackward([]rune(c.text), c.startp)
		got := ""
		if ok {
			got = string([]rune(c.text)[m[0].P1:m[0].P2])
		}
		if ok != c.ok || got != c.want {
			t.Errorf("bexec(%q,%q,from %d) = %q ok=%v, want %q ok=%v", c.pattern, c.text, c.startp, got, ok, c.want, c.ok)
		}
	}
}

func TestExecBackwardWrap(t *testing.T) {
	// Backward search wraps around to the end of the text (sam's ?re?).
	re := MustCompile("a")
	m, ok := re.ExecBackward([]rune("bbbbab"), 0)
	if !ok || m[0].P1 != 4 || m[0].P2 != 5 {
		t.Errorf("bexec wrap from 0 = %v ok=%v, want [4,5)", m[0], ok)
	}
	// From the middle, still finds the rightmost match before the start.
	m2, ok := re.ExecBackward([]rune("abab"), 3)
	if !ok || m2[0].P1 != 2 || m2[0].P2 != 3 {
		t.Errorf("bexec from 3 = %v ok=%v, want [2,3)", m2[0], ok)
	}
	// No match at all.
	re2 := MustCompile("z")
	_, ok = re2.ExecBackward([]rune("abc"), 3)
	if ok {
		t.Errorf("bexec z matched, want none")
	}
}

func TestExecBackwardSubmatches(t *testing.T) {
	re := MustCompile("(a)(b)")
	m, ok := re.ExecBackward([]rune("ab"), 2)
	if !ok {
		t.Fatal("no match")
	}
	if m[0].P1 != 0 || m[0].P2 != 2 {
		t.Errorf("whole = %v, want [0,2)", m[0])
	}
	if m[1].P1 != 0 || m[1].P2 != 1 {
		t.Errorf("sub1 = %v, want [0,1)", m[1])
	}
	if m[2].P1 != 1 || m[2].P2 != 2 {
		t.Errorf("sub2 = %v, want [1,2)", m[2])
	}
}

func TestExecBackwardAnchors(t *testing.T) {
	// Backward $ also matches at the end of the buffer (a sam asymmetry:
	// forward $ requires a trailing newline, backward $ accepts end of
	// buffer too).
	re := MustCompile("$")
	m, ok := re.ExecBackward([]rune("ab"), 2)
	if !ok || m[0].P1 != 2 || m[0].P2 != 2 {
		t.Errorf("bexec $ = %v ok=%v, want [2,2)", m[0], ok)
	}
	re2 := MustCompile("^")
	m2, ok := re2.ExecBackward([]rune("ab\ncd"), 5)
	if !ok || m2[0].P1 != 3 || m2[0].P2 != 3 {
		t.Errorf("bexec ^ = %v ok=%v, want [3,3)", m2[0], ok)
	}
}
