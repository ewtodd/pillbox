package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func status(fields ...string) []byte {
	return []byte(strings.Join(fields, "\x00") + "\x00")
}

func TestParseStatus(t *testing.T) {
	g := parseStatus(status(
		"# branch.oid 0123456789abcdef",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"# stash 3",
		"1 .M N... 100644 100644 100644 aaa bbb a.go",
		"1 M. N... 100644 100644 100644 aaa bbb b.go",
		"1 .D N... 100644 100644 000000 aaa bbb c.go",
		"1 D. N... 100644 000000 000000 aaa bbb d.go",
		"1 MD N... 100644 100644 000000 aaa bbb e.go",
		"1 .A N... 000000 000000 100644 aaa bbb f.go",
		"2 R. N... 100644 100644 100644 aaa bbb R100 new.go", "old.go",
		"2 RM N... 100644 100644 100644 aaa bbb R100 new2.go", "old2.go",
		"u UU N... 100644 100644 100644 100644 aaa bbb ccc g.go",
		"? notes.txt",
	))
	want := gitState{branch: "main", oid: "0123456789abcdef", upstream: true, ahead: 2, behind: 1,
		conflicted: 1, stashed: 3, deleted: 3, renamed: 2, modified: 3, staged: 2, untracked: 1}
	if *g != want {
		t.Fatalf("got %+v, want %+v", *g, want)
	}
	wantPills := []pill{
		{yellow, " main ↑2 ↓1"},
		{red, "=$✘»!+?"},
	}
	if ps := g.pills(); !slices.Equal(ps, wantPills) {
		t.Fatalf("pills = %+v, want %+v", ps, wantPills)
	}
}

func TestGitPills(t *testing.T) {
	for _, c := range []struct {
		name string
		g    *gitState
		want []pill
	}{
		{"detached, clean",
			parseStatus(status("# branch.oid 0123456789abcdef", "# branch.head (detached)")),
			[]pill{{green, " 0123456"}}},
		{"in sync",
			&gitState{branch: "main", upstream: true},
			[]pill{{green, " main ≡"}}},
		{"ahead, untracked",
			&gitState{branch: "main", upstream: true, ahead: 1, untracked: 2},
			[]pill{{cyan, " main ↑1"}, {red, "?"}}},
		{"behind, a stash",
			&gitState{branch: "main", upstream: true, behind: 4, stashed: 1},
			[]pill{{gray, " main ↓4"}, {red, "$"}}},
		{"timed out",
			&gitState{branch: "main", partial: true},
			[]pill{{gray, " main …"}}},
	} {
		if got := c.g.pills(); !slices.Equal(got, c.want) {
			t.Errorf("%s: pills = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		2345 * time.Millisecond:    "2.3s",
		42 * time.Second:           "42s",
		(3*60 + 7) * time.Second:   "3m 7s",
		(2*3600 + 5) * time.Second: "2h 0m 5s",
	} {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestRenderEnds(t *testing.T) {
	out := render([]pill{{yellow, "me"}, {red, "?"}})
	if !strings.HasPrefix(out, "\001\033[33;49m\002"+capLeft) {
		t.Errorf("left cap: %q", out)
	}
	if !strings.Contains(out, "\001\033[31;49m\002"+capRight) {
		t.Errorf("right cap should take the last pill's colour: %q", out)
	}
	if strings.Contains(render([]pill{{yellow, "a\033[2Jb"}}), "\033[2J") {
		t.Error("control characters in text must not reach the terminal")
	}
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	if got := lock(dir); got != "" {
		t.Errorf("writable folder: lock = %q, want none", got)
	}
	if got := lock(filepath.Join(dir, "gone")); got != "" {
		t.Errorf("missing folder: lock = %q, want none", got)
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755) // so TempDir's cleanup can remove it
	if got := lock(dir); got != " " {
		t.Errorf("read-only folder: lock = %q, want the padlock", got)
	}
}

func TestNixShell(t *testing.T) {
	for _, c := range []struct {
		inShell, name, want string
	}{
		{"", "pillbox-dev-env", ""},
		{"impure", "nix-shell-env", " "},
		{"impure", "shell", " "},
		{"pure", "pillbox-dev-env", " pillbox-dev"},
		{"impure", "hello-2.12.1", " hello-2.12.1"},
	} {
		t.Setenv("IN_NIX_SHELL", c.inShell)
		t.Setenv("name", c.name)
		if got := nixShell(); got != c.want {
			t.Errorf("IN_NIX_SHELL=%q name=%q: got %q, want %q", c.inShell, c.name, got, c.want)
		}
	}
}
