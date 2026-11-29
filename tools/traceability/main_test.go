// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const ruby = `
# def not_this, it is a comment
def ported(a, b)
end

def forgotten
end

def asks?
end

class Thing
  def Thing.build(x)
  end

  def name
    "the thing"
  end

  def size
  end
end

def after_the_class
end
`

const golang = `package x

// ported does it.
//
// Ruby: ported. It also did what asks? did,
// on the next line of the comment.
func ported() {}

// name is not claimed by the word alone: forgotten is not a claim either,
// since this comment has no marker.
func name() {}

// Ruby: Thing#size and after_the_class.
func size() {}
`

func TestRun(t *testing.T) {
	fsys := fstest.MapFS{
		"functions.rb":         {Data: []byte(ruby)},
		"page.cgi":             {Data: []byte("def in_a_page\nend\n")},
		"test.rb":              {Data: []byte("def test_skipped\nend\n")},
		"doc/generated.rb":     {Data: []byte("def in_doc\nend\n")},
		"internal/x/x.go":      {Data: []byte(golang)},
		"tools/y/y.go":         {Data: []byte("package y\n\n// Ruby: forgotten.\n")},
		"internal/x/notes.txt": {Data: []byte("// Ruby: in_a_page.\n")},
	}
	var out strings.Builder
	ok, err := run(fsys, &out, true)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("run is content with functions missing")
	}
	got := out.String()
	for _, want := range []string{
		"traced   functions.rb:3 ported\n",
		"traced   functions.rb:9 asks?\n",
		"traced   functions.rb:20 Thing#size\n",
		"traced   functions.rb:24 after_the_class\n",
		"MISSING  functions.rb:6 forgotten\n",
		"MISSING  functions.rb:13 Thing#build\n",
		// A method is claimed by Class#name only.
		"MISSING  functions.rb:16 Thing#name\n",
		"MISSING  page.cgi:1 in_a_page\n",
		"8 functions: 4 traced, 0 waived, 4 missing\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"test_skipped", "in_doc", "not_this"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("report has %q:\n%s", unwanted, got)
		}
	}
}

func TestWaivers(t *testing.T) {
	got, err := waivers("# a comment\n\nThing#name  it is a field\nold one reason\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["Thing#name"] != "it is a field" || got["old"] != "one reason" {
		t.Errorf("waivers = %q", got)
	}
	for _, bad := range []string{"no_reason\n", "twice a\ntwice b\n"} {
		if _, err := waivers(bad); err == nil {
			t.Errorf("waivers(%q) succeeded", bad)
		}
	}
}

// TestRepository holds the port to the check: every function of the Ruby is
// traced or waived, and every waiver is needed. It goes with the Ruby.
func TestRepository(t *testing.T) {
	var out strings.Builder
	ok, err := run(os.DirFS("../.."), &out, false)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Errorf("the port is not traceable:\n%s", out.String())
	}
}
