// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command traceability lists the functions of the Ruby original that no Go
// code claims to have come from. It is the check of PORTING.md section 8,
// and goes when the Ruby does.
//
//	go run ./tools/traceability [-v] [-root dir]
//
// A Ruby function is every "def" in the .rb and .cgi files at the root of
// the repository. It is traced when its name stands as a word in a Go comment
// that has a "Ruby:" line, and waived when waived.txt, beside this file,
// names it with a reason. The command lists the rest and exits with status 1
// if there are any. A waiver for a function that is traced, or that the Ruby
// does not have, is reported too, so the list cannot go stale.
//
// The match is by name alone. A method is found as Class#name, which claims
// that class's method only, or under its bare name, which claims the method
// of every class that has one; and a short name such as "x" is found
// wherever that word is.
// The check finds what was forgotten; it does not prove what was done.
package main

import (
	"bufio"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed waived.txt
var waivedText string

// skipped are the Ruby files whose functions are not part of the game.
var skipped = map[string]string{
	"test.rb":     "the tests, a source of cases and not of code",
	"importdb.rb": "a one-off import of an older database",
	"data.rb":     "a literal, converted to data.json",
}

// def is one function of the Ruby original.
type def struct {
	name  string // as written after "def", without "self."
	class string // the class it is a method of, if any
	file  string
	line  int
}

// key is how a def is named in waived.txt: Class#name for a method.
func (d def) key() string {
	if d.class != "" {
		return d.class + "#" + d.name
	}
	return d.name
}

var (
	defLine   = regexp.MustCompile(`^(\s*)def\s+(?:[A-Za-z_]+\.)?([A-Za-z_][A-Za-z0-9_]*[?!=]?|\[\]=?|[-+*/<=>!]+)`)
	classLine = regexp.MustCompile(`^(\s*)class\s+([A-Z][A-Za-z0-9_]*)`)
	// word finds the Ruby names in a comment, with the class before a "#".
	word = regexp.MustCompile(`(?:[A-Z][A-Za-z0-9_]*#)?[A-Za-z_][A-Za-z0-9_]*[?!]?`)
)

func main() {
	root := flag.String("root", ".", "the root of the repository")
	verbose := flag.Bool("v", false, "list the traced and the waived functions too")
	flag.Parse()
	ok, err := run(os.DirFS(*root), os.Stdout, *verbose)
	if err != nil {
		fmt.Fprintln(os.Stderr, "traceability:", err)
		os.Exit(2)
	}
	if !ok {
		os.Exit(1)
	}
}

// run writes the report and reports whether every function is traced or
// waived, and every waiver needed.
func run(fsys fs.FS, out io.Writer, verbose bool) (bool, error) {
	defs, err := rubyDefs(fsys)
	if err != nil {
		return false, err
	}
	claimed, err := goClaims(fsys)
	if err != nil {
		return false, err
	}
	waived, err := waivers(waivedText)
	if err != nil {
		return false, err
	}

	var traced, excused, missing []def
	used := map[string]bool{}
	for _, d := range defs {
		_, isWaived := waived[d.key()]
		switch {
		case claimed[d.key()] || (d.class == "" && claimed[d.name]):
			traced = append(traced, d)
			if isWaived {
				used[d.key()] = false // a waiver that is not needed
			}
		case isWaived:
			excused = append(excused, d)
			used[d.key()] = true
		default:
			missing = append(missing, d)
		}
	}

	ok := len(missing) == 0
	if verbose {
		for _, d := range traced {
			fmt.Fprintf(out, "traced   %s:%d %s\n", d.file, d.line, d.key())
		}
		for _, d := range excused {
			fmt.Fprintf(out, "waived   %s:%d %s: %s\n", d.file, d.line, d.key(), waived[d.key()])
		}
	}
	for _, d := range missing {
		fmt.Fprintf(out, "MISSING  %s:%d %s\n", d.file, d.line, d.key())
	}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range waived {
			if !yield(name) {
				return
			}
		}
	}) {
		needed, found := used[name]
		switch {
		case !found:
			fmt.Fprintf(out, "STALE    waived.txt: %s is not a function of the Ruby\n", name)
			ok = false
		case !needed:
			fmt.Fprintf(out, "STALE    waived.txt: %s is traced and needs no waiver\n", name)
			ok = false
		}
	}
	fmt.Fprintf(out, "%d functions: %d traced, %d waived, %d missing\n",
		len(defs), len(traced), len(excused), len(missing))
	return ok, nil
}

// rubyDefs returns every def in the Ruby files at the root, in file and
// line order.
func rubyDefs(fsys fs.FS) ([]def, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var defs []def
	for _, e := range entries {
		name := e.Name()
		if ext := filepath.Ext(name); e.IsDir() || (ext != ".rb" && ext != ".cgi") {
			continue
		}
		if _, skip := skipped[name]; skip {
			continue
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		// A class lasts until a line that is indented no deeper than it
		// and is not blank: the Ruby is indented consistently enough.
		class, classIndent := "", -1
		for i, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if m := classLine.FindStringSubmatch(line); m != nil {
				class, classIndent = m[2], indent
				continue
			}
			if class != "" && indent <= classIndent && strings.TrimSpace(line) != "end" {
				class, classIndent = "", -1
			}
			if m := defLine.FindStringSubmatch(line); m != nil {
				defs = append(defs, def{name: m[2], class: class, file: name, line: i + 1})
			}
		}
	}
	return defs, nil
}

// goClaims returns the Ruby names the Go code says it came from: every word
// of every comment block that has a "Ruby:" line, from that line on.
func goClaims(fsys fs.FS) (map[string]bool, error) {
	claimed := map[string]bool{}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "tmp", "doc", "tools":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		inClaim := false
		for _, line := range strings.Split(string(data), "\n") {
			text, isComment := strings.CutPrefix(strings.TrimSpace(line), "//")
			if !isComment {
				inClaim = false
				continue
			}
			if _, after, found := strings.Cut(text, "Ruby:"); found {
				inClaim, text = true, after
			}
			if !inClaim {
				continue
			}
			for _, w := range word.FindAllString(text, -1) {
				claimed[w] = true
			}
		}
		return nil
	})
	return claimed, err
}

// waivers reads waived.txt: a name, then the reason it is not ported. Blank
// lines and lines that start with # are skipped.
func waivers(text string) (map[string]string, error) {
	waived := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, _ := strings.Cut(line, " ")
		if reason = strings.TrimSpace(reason); reason == "" {
			return nil, fmt.Errorf("waived.txt:%d: %s has no reason", n, name)
		}
		if _, twice := waived[name]; twice {
			return nil, fmt.Errorf("waived.txt:%d: %s is waived twice", n, name)
		}
		waived[name] = reason
	}
	return waived, sc.Err()
}
