# TODO

Sam/acme regex engine — Go port of Plan 9's `/sys/src/cmd/sam/regexp.c`.

## Tasks

- [x] Init module (go.mod) + git repo + TODO.md
- [x] Port instruction model (regexp/inst.go)
- [x] Port compiler: lexer, shunting-yard parser, optimize (regexp/compile.go)
- [x] Port character class builder + classmatch (regexp/class.go)
- [x] Port forward executor (regexp/exec.go)
- [x] Port backward executor (regexp/bexec.go)
- [x] Public API: Compile, Exec/ExecWrap/ExecBackward, Find, Replace, line expansion (regexp/regexp.go)
- [x] Program dump + tracing (regexp/dump.go)
- [x] Tests: compile, classes, forward exec, backward exec, API
- [x] CLI tool (cmd/samre/main.go)
- [x] gofmt, go vet, go test green
- [x] SPEC.md + README.md
- [ ] git commit (at end of session)

## Reference

- Source: https://github.com/9fans/plan9port/blob/master/src/cmd/sam/regexp.c
- Syntax: https://9fans.github.io/plan9port/man/man7/regexp.html (regexp(7))
- Editor behavior: https://9fans.github.io/plan9port/man/man1/sam.html (sam(1))
- Addresses/null-match expansion: .../src/cmd/sam/address.c
