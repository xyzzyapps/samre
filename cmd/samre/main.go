// samre is a small command-line tool built on the sam/acme regular expression
// engine (the Go port of Plan 9's /sys/src/cmd/sam/regexp.c).
//
// It behaves like a tiny grep: given a pattern and files (or standard input),
// it prints every line that contains a match. With -o it prints only the
// matched text; with -r it substitutes (sam s///g semantics, where & is the
// match and \d the d-th subexpression) and prints the result.
//
// Usage:
//
//	samre [options] pattern [file ...]
//	  -r repl   replace every match with repl and print the result
//	  -o        print only the matched text, one match per line
//	  -D        dump the compiled program(s) and exit
//	  -B        search backward (sam ?re? semantics, rightmost match)
//	  -e pattern  use pattern (allows patterns that start with '-')
//	  -v        verbose: trace compilation and matching to stderr
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	samregexp "samre/regexp"
)

func main() {
	var (
		repl = flag.String("r", "", "replacement text (& = match, \\d = subexpression)")
		only = flag.Bool("o", false, "print only matched text")
		dump = flag.Bool("D", false, "dump the compiled program and exit")
		back = flag.Bool("B", false, "search backward (rightmost match)")
		verb = flag.Bool("v", false, "verbose tracing to stderr")
		pat  = flag.String("e", "", "use pattern (allows patterns starting with -)")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: samre [options] pattern [file ...]\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *verb {
		samregexp.SetDebug(true)
		samregexp.SetTrace(true)
	}

	pattern := *pat
	if pattern == "" && flag.NArg() > 0 {
		pattern = flag.Arg(0)
	}
	if pattern == "" {
		fmt.Fprintln(os.Stderr, "samre: no pattern")
		flag.Usage()
		os.Exit(2)
	}

	re, err := samregexp.Compile(pattern)
	if err != nil {
		fmt.Fprintf(os.Stderr, "samre: %v\n", err)
		os.Exit(2)
	}

	if *dump {
		fmt.Println("forward program:")
		fmt.Print(re.Dump())
		fmt.Println("backward program:")
		fmt.Print(re.DumpBackward())
		return
	}

	if flag.NArg() > 1 {
		// Files given: the first argument was the pattern.
		for _, name := range flag.Args()[1:] {
			processFile(name, re, *repl, *only, *back)
		}
	} else {
		processReader(os.Stdin, re, *repl, *only, *back)
	}
}

func processFile(name string, re *samregexp.Regexp, repl string, only, back bool) {
	f, err := os.Open(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "samre: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	processReader(f, re, repl, only, back)
}

func processReader(r io.Reader, re *samregexp.Regexp, repl string, only, back bool) {
	data, err := io.ReadAll(r)
	if err != nil {
		fmt.Fprintf(os.Stderr, "samre: %v\n", err)
		os.Exit(1)
	}
	text := []rune(string(data))

	switch {
	case repl != "":
		fmt.Print(re.ReplaceAllString(string(text), repl))
	case only:
		for _, m := range re.FindAll(text) {
			fmt.Println(string(text[m[0].P1:m[0].P2]))
		}
	case back:
		if m, ok := re.ExecBackward(text, len(text)); ok {
			fmt.Println(string(text[m[0].P1:m[0].P2]))
		}
	default:
		printMatchingLines(text, re)
	}
}

// printMatchingLines prints each line that contains a match, sam x-style.
// A line runs from just after a newline through the next newline (inclusive),
// so that ^ and $ behave as line anchors within each line.
func printMatchingLines(text []rune, re *samregexp.Regexp) {
	start := 0
	for i := 0; i <= len(text); i++ {
		if i == len(text) || text[i] == '\n' {
			end := i
			if i < len(text) {
				end++ // include the newline
			}
			if re.Match(text[start:end]) {
				fmt.Print(string(text[start:end]))
			}
			start = end
			if i == len(text) {
				break
			}
		}
	}
}
