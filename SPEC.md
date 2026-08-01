# SPEC — samre: Sam/Acme Regular Expression Engine in Go

## 1. Overview

`samre` is a Go port of the regular expression engine of the **sam** and
**acme** editors (Plan 9 / plan9port). The port is a direct transliteration
of `/sys/src/cmd/sam/regexp.c` (and the constants in `sam.h`), preserving
the algorithm, the instruction set, the matching semantics, and the quirks of
the original. It is a single-package library (`samre/regexp`) plus a small
CLI (`samre/cmd/samre`).

Authoritative references:

- regexp(7) notation: <https://9fans.github.io/plan9port/man/man7/regexp.html>
- sam(1) behavior: <https://9fans.github.io/plan9port/man/man1/sam.html>
- C source: <https://github.com/9fans/plan9port/blob/master/src/cmd/sam/regexp.c>
- addresses/null-match handling: `.../src/cmd/sam/address.c`

## 2. Language

### 2.1 Grammar (regexp(7), with sam's `\n`)

```
e3:  literal | charclass | '.' | '^' | '$' | '(' e0 ')'
e2:  e3 | e2 REP            REP: '*' | '+' | '?'
e1:  e2 | e1 e2
e0:  e1 | e0 '|' e1
```

- A **literal** is any non-metacharacter, or a metacharacter
  (one of `.\*+?[]()|\^$`) escaped with `\`, or the delimiter.
- `\n` matches newline; every other `\x` denotes the literal rune `x`.
  A literal newline may not appear in a pattern.
- A **charclass** is `[s]` or `[^s]`. Ranges `a-b` are inclusive and must be
  ascending (sam does not sort them; inverted ranges simply never match).
  Inside a class, `-`, `]`, an initial `^`, and `\n` are special; all other
  metacharacters are literal. A **negated class never matches newline** (sam
  prepends `\n` to the class table so `classmatch` can never return true for
  it). A leading or trailing unescaped `-` is an error; `[]` is a valid
  never-matching class; `[^]` matches any character except newline.
- `.` matches any rune except newline.
- `^`/`$` match the beginning/end of a **line** (not of the text).
- `{n,m}`, `\d \w \s` etc. and non-capturing groups are **not** supported;
  braces and letters are literals.

### 2.2 Semantics

- **Leftmost-longest**: among all matches, the one starting at the earliest
  position wins; among those, the one extending farthest wins. Alternation
  order is irrelevant (`a|ab` matches `ab` on "ab").
- **Linear time**: the engine is an NFA simulated with a thread set, not a
  backtracking VM, so nested quantifiers cannot cause catastrophic blowup
  (guarded by `TestExecLinearTime`).
- **Null matches** are reported as `[p, p)`; sam's command layer expands them
  to whole lines (`ExpandToLine` helper provided).

### 2.3 Quirks preserved (faithful to sam)

| Pattern / case | Behavior |
|---|---|
| `a*` on "baaab" | matches the null string at 0 (leftmost), not "aaa" at 1 |
| `$` forward | matches only **before a newline**; not at end of text without a trailing newline |
| `$` backward | also matches at the end of the text (asymmetry from the C code) |
| `^$` on `""` | no match (an empty buffer has no lines) |
| `()`, `(())` | compile error (`missing operand`) |
| `[]` | never matches |
| `[^]` | any rune but newline |
| `[z-a]` | never matches (inverted range) |
| `[-a]`, `[a-]`, `[a-b-c]` | compile error |
| `{2}` | literal braces |
| `*a`, `a|`, `|a`, `a||b` | compile error (`missing operand`) |
| >9 groups | groups 10+ are silently ignored (SubID -1) |

## 3. Architecture

The engine is a pipeline with two compiled programs (forward and backward)
sharing one character-class table, then two matching machines.

```
                 pattern ([]rune)
                      |
                      v
   +------------------+------------------+
   |           compileProgram ×2        |
   |  (forward: backwards=false,        |
   |   backward: backwards=true)        |
   +------------------+------------------+
          |                       |
          v                       v
   forward program          backward program
   ([]Inst, start idx)      ([]Inst, bstart idx)
          |                       |
          v                       v
   Exec / ExecWrap          ExecBackward
   (execute port)           (bexecute port)
          |                       |
          v                       v
   Rangeset (whole match + 9 subexpressions), bool
```

### 3.1 Compilation (regexp/compile.go)

`Compile` runs two passes of a **shunting-yard parser** over the runes of the
pattern, exactly like sam's `realcompile`/`evaluntil`. Each pass keeps an
operand (fragment) stack `and []node` and an operator stack `ator []int32`
with a parallel `subids []int` stack recording the subexpression id of each
pushed operator.

- Operator precedence (lower pops later): `START < `)` ` < `(` ` < `|` <
  (implicit concatenation) < `*`,`+`,`?`.
- `(a)` is compiled as a fragment `LBRA[sub] → body → RBRA[sub]`; the
  instruction array order is `body…, RBRA, LBRA` (sam emits RBRA before
  LBRA; the `Next` pointers build the correct structure).
- `a*` → `a → OR{Next: exit, Right: body}`; `a+` → body must pass once then
  loop through the same OR; `a?` → `OR{Next: NOP-exit, Right: body}` with a
  join NOP.
- `optimize` rewrites every `Next` to skip NOP chains.
- Error handling mirrors sam's `regerror` longjmp: a `compileError` panic is
  recovered in `Compile` and converted to `*SyntaxError`.
- The program-size limit `maxProgram = 1024` (sam's `NPROG`) is enforced
  with "regular expression too long". The fixed C stacks (`NSTACK 20`,
  `NLIST 127`) are replaced by Go slices (no artificial nesting/thread
  limits) — a deliberate, documented deviation.

### 3.2 Character classes (regexp/compile.go, regexp/class.go)

Classes are compiled to a flat `[]rune`: single runes stand alone; a range
is the triple `(runemax, lo, hi)`; a negated class is prefixed with `\n`.
Both programs index the **same** `classes` table (the forward pass appends
first, the backward pass appends its own copies afterwards). `classMatch`
walks the table; the `\n` prefix is what enforces the "negated class never
matches newline" rule.

### 3.3 Forward machine (regexp/exec.go)

Port of sam's `execute`. Two lists of threads alternate per text position:

- A **thread** is `{inst int, se Rangeset}` — the current instruction index
  and the accumulated subexpression ranges.
- Each pass: seed a new start-thread if no match has been found yet; then for
  each thread, follow zero-width transitions (LBRA/RBRA, `^`, `$`, OR forks)
  and, on a char-consuming instruction, either move the thread to the next
  list (if the rune matches) or drop it.
- `addinst` deduplicates threads by instruction index, keeping the one whose
  match started **earliest** — this is what makes leftmost-longest work for
  subexpressions.
- Every `END` records a candidate; `newMatch` keeps the candidate that starts
  earliest, then ends latest.
- The outer scan covers every start position; the wrap logic (wrapped
  counter, EOF "clicks") is ported verbatim: with `Exec` there is no wrap,
  with `ExecWrap` the scan restarts at the beginning when nothing was found.
- A fast path skips positions whose first rune cannot begin the match.

### 3.4 Backward machine (regexp/bexec.go)

Port of sam's `bexecute`, used for `?re?`. The pattern is recompiled with
concatenation operands swapped (`backwards` flag in `compileProgram`). The
machine scans `p` downward; thread start positions are stored **negated**
(`-p`) so `addinst`'s earliest-start preference works in the reversed frame,
and `bnewMatch` restores and reverses the ranges at `END`. Backward search
always wraps (sam's `bexecute` has no non-wrapping mode).

### 3.5 API (regexp/regexp.go)

- `Compile(pattern) (*Regexp, error)` / `MustCompile` / `String`
- `Exec(text, startp, eof) (Rangeset, bool)` — leftmost-longest in
  `text[startp:eof)`, no wrap
- `ExecWrap(text, startp) (Rangeset, bool)` — wrap-around `/re/` search
- `ExecBackward(text, startp) (Rangeset, bool)` — wrap-around `?re?` search
- `Match` / `MatchString`, `Find` / `FindString`, `FindAll` /
  `FindAllString` (null matches advance one rune so scans terminate)
- `ReplaceString` / `ReplaceAllString` — sam `s///` / `s///g` with `&` for
  the match and `\d` for the d-th subexpression (`\&`, `\\`, `\n` escapes)
- `ExpandToLine(text, r)` — sam's null-match-to-line expansion
- `Dump` / `DumpBackward` — program listings; `SetDebug` / `SetTrace` enable
  stderr logging (`log.Printf`)

All positions are **rune offsets** into the input. A `Regexp` is immutable
after compilation and safe for concurrent use.

### 3.6 CLI (cmd/samre/main.go)

`samre [options] pattern [file ...]` — reads files or stdin. Options: `-r`
replace all matches (`s///g`), `-o` print matched text only, `-B` backward
search, `-D` dump programs, `-e` pattern (leading-dash safe), `-v` verbose.
Default mode prints each line containing a match (sam `x`-style); lines
include their terminating newline so `^`/`$` work per line.

## 4. Data structures

```go
type Inst struct {            // one NFA instruction (sam's struct Inst)
    Type  int32               // literal rune (< operatorBase) or an op* constant
    SubID int                 // subexpression id for opLBra/opRBra; -1 if ignored
    Class int                 // index into Regexp.classes for opClass/opNClass
    Next  int                 // fall-through successor (opOr: keep-going branch)
    Right int                 // opOr: forked branch; -1 otherwise
}

type Range  struct { P1, P2 int }             // half-open rune interval
type Rangeset [NSUBEXP]Range                  // [0]=match, [1..9]=subexpressions
const NSUBEXP = 10                            // sam's limit (9 recorded groups)

type Regexp struct {
    src          string
    patternRunes []rune
    prog         []Inst   // forward program
    start        int      // first instruction of the forward program
    bprog        []Inst   // backward program
    bstart       int
    classes      [][]rune // shared class table (both passes append)
}
```

Instruction type constants mirror sam's encoding (`operatorBase 0x1000000`,
`anyBase 0x2000000`); the executor tests `Type < operatorBase` for literal
runes (a bug fixed during bring-up: the startchar fast path originally used
`anyBase`, treating operators as literals and skipping every position).

## 5. Testing

Table-driven tests in `regexp/*_test.go`:

- `compile_test.go` — exact program shapes (`progShape`), class table
  contents, subid assignment and the 9-group limit, error patterns, the
  1024-instruction limit, weird-but-valid patterns.
- `exec_test.go` — basic literals, leftmost-longest corpus, anchors and
  newline rules (including the `$`-needs-newline quirk), classes, escapes,
  subexpressions, null matches, bounded `[startp,eof)` searches, unicode
  rune offsets, wrap-around search, empty text, and a 200k-rune linear-time
  guard.
- `bexec_test.go` — rightmost matches, wrap-around, submatches, anchors.
- `regexp_test.go` — API surface: Match/Find/FindAll/Replace/ExpandToLine,
  error types, MustCompile panics, reuse and tracing.

Commands: `go build ./...`, `go vet ./...`, `go test ./...`.

## 6. Deviations from the C original (all deliberate)

1. Instructions use indices into a `[]Inst` instead of pointers (stable under
   slice growth).
2. Compiler stacks and thread lists are unbounded slices instead of the fixed
   `NSTACK`/`NLIST` arrays (sam panics beyond 20 nesting levels / 127
   threads).
3. Text input is `[]rune` rather than sam's `File` disk-backed buffer;
   `filereadc` is replaced by direct indexing with `-1` for out of range.
4. Package-global executor state (sam's `program`, `list`, `sel`) is moved
   into `Regexp` and function locals, making matching reentrant and
   concurrency-safe.
5. Error reporting uses Go errors (`*SyntaxError`) instead of `error()`
   longjmp; the `compileError` panic/recover is contained inside `Compile`.
6. The empty-pattern "last expression" cache (sam's `lastregexp`) is not
   implemented; `Compile("")` produces a valid null-matching program.
