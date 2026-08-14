# samre — Sam's regular expression engine for Go

`samre` is a faithful Go port of the regular expression engine used by the
**sam** and **acme** editors of Plan 9, taken from
`/sys/src/cmd/sam/regexp.c` (plan9port). It implements the `regexp(7)`
notation with sam's semantics:

- **leftmost-longest matching** — a match extends as far as possible without
  preventing a match of the rest of the expression; alternation order does
  not matter
- **linear-time matching** — a Thompson NFA thread simulation, immune to
  catastrophic backtracking (ReDoS)
- **`^` and `$` are line anchors**; `.` and negated classes never match
  newline; `\n` matches newline
- **subexpressions** — positions of the first nine `(...)` groups are
  recorded (sam's `NSUBEXP` limit); further groups are silently ignored
- **backward search** (`?re?`) via a separately compiled, reversed program
- faithful quirks, including: `$` matches only before a newline when
  searching forward; `[]` compiles to a never-matching class; `[^]` is
  "any character but newline"; a leading or trailing `-` in a class is an
  error; `{n,m}` is not supported (braces are literal).

## Usage

```go
import samregexp "samre/regexp"

re, err := samregexp.Compile(`(cat|dog)s?`)
m, ok := re.Find([]rune("three cats and a dog"))   // Rangeset + bool
sub1 := string(text[m[1].P1:m[1].P2])              // "cat"
out := re.ReplaceAllString("cats and dogs", "<&>") // sam s///g style
```

The engine is a value and safe for concurrent use once compiled. Matching
positions are rune offsets.

## Code search

samre is a good fit for **code search** and editor-style find:

- **Leftmost-longest** matches the way programmers expect in an editor
  (`sam`, `acme`, and similar), not first-alternative-wins PCRE order.
- **Linear time** means untrusted or generated patterns will not ReDoS a
  search service or an interactive grep over a large tree.
- **Line-oriented anchors** (`^`, `$`) and a `.` that does not cross
  newlines match how people search source files.
- **Backward search** (`ExecBackward`) supports find-previous without
  reversing the haystack in the caller.
- **Subexpression ranges** give structure (e.g. capture an identifier
  inside a larger syntactic pattern) for indexers and rewrite tools.

Use it as a library from a code-search indexer, or via `cmd/samre` as a
small grep over files.

## License

MIT. See [LICENSE](LICENSE).

---

Ported and documented by **Grok (xAI)**.

## Layout

- `regexp/` — the engine (package `regexp`; import path `samre/regexp`)
  - `inst.go` — instruction model, `Range`/`Rangeset`, NFA threads
  - `compile.go` — lexer, shunting-yard parser, program optimizer
  - `class.go` — character-class table matching
  - `exec.go` — forward machine (`execute`)
  - `bexec.go` — backward machine (`bexecute`)
  - `regexp.go` — public API (`Compile`, `Exec`, `ExecWrap`,
    `ExecBackward`, `Find`, `FindAll`, `Replace*`, `ExpandToLine`)
  - `dump.go` — program listing (`Dump`, `DumpBackward`)
- `cmd/samre/` — a small grep-like CLI for testing the engine

## Building and testing

```sh
go build ./...
go test ./...
go run ./cmd/samre 'pattern' file...
```

## Reference

- Sam's source: <https://github.com/9fans/plan9port/blob/master/src/cmd/sam/regexp.c>
- Syntax: <https://9fans.github.io/plan9port/man/man7/regexp.html>
- Editor behavior: <https://9fans.github.io/plan9port/man/man1/sam.html>
