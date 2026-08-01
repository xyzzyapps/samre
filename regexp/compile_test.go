package regexp

import (
	"fmt"
	"strings"
	"testing"
)

// progShape renders a program compactly for comparison.
func progShape(prog []Inst) string {
	var b strings.Builder
	for i, inst := range prog {
		n, r := -1, -1
		if inst.Next >= 0 && inst.Next < len(prog) {
			n = inst.Next
		}
		if inst.Right >= 0 && inst.Right < len(prog) {
			r = inst.Right
		}
		sub := ""
		if inst.SubID >= 0 {
			sub = fmt.Sprintf("[%d]", inst.SubID)
		}
		if r >= 0 {
			fmt.Fprintf(&b, "%d:%s%s->%d|%d ", i, instName(inst.Type), sub, n, r)
		} else {
			fmt.Fprintf(&b, "%d:%s%s->%d ", i, instName(inst.Type), sub, n)
		}
	}
	return b.String()
}

func TestCompileProgramShapes(t *testing.T) {
	// These shapes are exactly what sam produces (including the instruction
	// order: for a group, RBRA is emitted before LBRA; the Next pointers
	// build the correct structure).
	cases := []struct {
		pattern, want string
	}{
		{"a", "0:char 'a'->1 1:END->-1 "},
		{"ab", "0:char 'a'->1 1:char 'b'->2 2:END->-1 "},
		{"a|b", "0:char 'a'->4 1:char 'b'->4 2:NOP->4 3:OR->1|0 4:END->-1 "},
		{"a*", "0:char 'a'->1 1:OR->2|0 2:END->-1 "},
		{"a+", "0:char 'a'->1 1:OR->2|0 2:END->-1 "},
		{"a?", "0:char 'a'->3 1:OR->3|0 2:NOP->3 3:END->-1 "},
		{"(a)", "0:char 'a'->1 1:RBRA[1]->3 2:LBRA[1]->0 3:END->-1 "},
		{"(a)(b)", "0:char 'a'->1 1:RBRA[1]->5 2:LBRA[1]->0 3:char 'b'->4 4:RBRA[2]->6 5:LBRA[2]->3 6:END->-1 "},
		{"^a$", "0:BOL->1 1:char 'a'->2 2:EOL->3 3:END->-1 "},
		{".", "0:ANY->1 1:END->-1 "},
		{"[ab]", "0:CCLASS->1 1:END->-1 "},
		{"[^ab]", "0:NCCLASS->1 1:END->-1 "},
		{"", "0:END->-1 "},
	}
	for _, c := range cases {
		re, err := Compile(c.pattern)
		if err != nil {
			t.Errorf("Compile(%q): %v", c.pattern, err)
			continue
		}
		if got := progShape(re.prog); got != c.want {
			t.Errorf("program(%q) = %s\nwant           %s", c.pattern, got, c.want)
		}
	}
}

func TestCompileClassTable(t *testing.T) {
	// Both compilation passes (forward and backward) append to the shared
	// class table, exactly as in sam: one class in the pattern yields two
	// entries, and the forward program references the first.
	re, err := Compile("[a-c]x")
	if err != nil {
		t.Fatal(err)
	}
	if len(re.classes) != 2 {
		t.Fatalf("class count = %d, want 2 (forward + backward passes)", len(re.classes))
	}
	cl := re.classes[0]
	want := []rune{runemax, 'a', 'c'}
	if len(cl) != 3 || cl[0] != want[0] || cl[1] != want[1] || cl[2] != want[2] {
		t.Errorf("class = %v, want %v", cl, want)
	}
	if !classMatch(cl, 'b', false) {
		t.Errorf("class should match 'b'")
	}
	if classMatch(cl, 'z', false) {
		t.Errorf("class should not match 'z'")
	}
	// Negated class begins with '\n' so it never matches newline.
	re2, err := Compile("[^ab]")
	if err != nil {
		t.Fatal(err)
	}
	cl2 := re2.classes[0]
	if len(cl2) < 1 || cl2[0] != '\n' {
		t.Errorf("negated class = %v, want leading \\n", cl2)
	}
	if !classMatch(cl2, 'c', true) {
		t.Errorf("negated class should match 'c'")
	}
	if classMatch(cl2, '\n', true) {
		t.Errorf("negated class must never match newline")
	}
	if classMatch(cl2, 'a', true) {
		t.Errorf("negated class must not match listed member 'a'")
	}
}

func TestCompileErrors(t *testing.T) {
	bad := []string{
		")",       // unmatched right paren
		"a)",      // unmatched right paren
		"(",       // unmatched left paren
		"a(",      // unmatched left paren
		"(a",      // unmatched left paren
		"()",      // empty group (sam errors: missing operand)
		"(())",    // empty nested group
		"[a-]",    // trailing - in class
		"[-a]",    // leading - in class
		"[a-b-c]", // '-' after a range is an error
		"[abc",    // unterminated class
		`[a\]`,    // unterminated class with trailing backslash
		"*a",      // missing operand
		"a|",      // missing operand
		"|a",      // missing operand
		"a||b",    // empty alternation branch
	}
	for _, p := range bad {
		if _, err := Compile(p); err == nil {
			t.Errorf("Compile(%q) succeeded, want error", p)
		} else if _, ok := err.(*SyntaxError); !ok {
			t.Errorf("Compile(%q) error = %T %v, want *SyntaxError", p, err, err)
		}
	}
}

func TestCompileValidWeird(t *testing.T) {
	// Patterns that sam accepts (some may look odd by other conventions).
	valid := []string{
		"[]",    // empty class, never matches
		"[^]",   // negated empty class = any-but-newline
		"[z-a]", // inverted range, never matches
		"a**",   // nested star is fine: (a*)*
		"a{2}",  // braces are literals
		"\\",    // trailing backslash is a literal backslash
		"a?*",   // ? then *
		"a*?",   // * then ?
		"[a-]",  // handled in errors
	}
	valid = valid[:8] // drop the comment-only entry
	for _, p := range valid {
		re, err := Compile(p)
		if err != nil {
			t.Errorf("Compile(%q): unexpected error %v", p, err)
			continue
		}
		if re.Dump() == "" {
			t.Errorf("Compile(%q): empty dump", p)
		}
	}
}

func TestCompileTooLong(t *testing.T) {
	// 1024-instruction limit (sam's NPROG). Each paren pair costs two
	// instructions; 600 nested pairs exceed the limit.
	pat := strings.Repeat("(", 600) + "a" + strings.Repeat(")", 600)
	if _, err := Compile(pat); err == nil {
		t.Errorf("Compile(600 nested parens) succeeded, want 'too long' error")
	} else if se, ok := err.(*SyntaxError); !ok || !strings.Contains(se.Msg, "too long") {
		t.Errorf("Compile(600 nested parens) error = %v, want *SyntaxError 'too long'", err)
	}
}

func TestCompileSubidLimit(t *testing.T) {
	// Only subids 1..NSUBEXP-1 are recorded; groups beyond that are
	// silently ignored, exactly as in sam. The 10th and 11th groups
	// compile to LBRA/RBRA instructions with SubID -1.
	pat := "(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)(k)"
	re, err := Compile(pat)
	if err != nil {
		t.Fatal(err)
	}
	subids := make([]int, 0, 11)
	for _, inst := range re.prog {
		if inst.Type == opLBra {
			subids = append(subids, inst.SubID)
		}
	}
	want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, -1, -1}
	if len(subids) != len(want) {
		t.Fatalf("LBRA subids = %v, want %v", subids, want)
	}
	for i := range want {
		if subids[i] != want[i] {
			t.Fatalf("LBRA subids = %v, want %v", subids, want)
		}
	}
	m, ok := re.Exec([]rune("abcdefghijk"), 0, 11)
	if !ok {
		t.Fatal("no match")
	}
	// First nine groups recorded in m[1]..m[9].
	for i := 1; i <= 9; i++ {
		if m[i].P1 != i-1 || m[i].P2 != i {
			t.Errorf("sub %d = %v, want [%d,%d)", i, m[i], i-1, i)
		}
	}
}

func TestCompileSubidAssign(t *testing.T) {
	// The d-th subexpression is the one begun by the d-th left parenthesis.
	re := MustCompile("(a(b))")
	m, ok := re.Exec([]rune("ab"), 0, 2)
	if !ok {
		t.Fatal("no match")
	}
	if m[1].P1 != 0 || m[1].P2 != 2 {
		t.Errorf("sub1 = %v, want [0,2)", m[1])
	}
	if m[2].P1 != 1 || m[2].P2 != 2 {
		t.Errorf("sub2 = %v, want [1,2)", m[2])
	}
}
