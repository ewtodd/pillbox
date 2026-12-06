package main

import (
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
		"1 .M N... 100644 100644 100644 aaa bbb a.go",
		"1 M. N... 100644 100644 100644 aaa bbb b.go",
		"2 R. N... 100644 100644 100644 aaa bbb R100 new.go", "old.go",
		"u UU N... 100644 100644 100644 100644 aaa bbb ccc c.go",
		"? notes.txt",
	))
	want := gitState{branch: "main", oid: "0123456789abcdef", upstream: true, ahead: 2, behind: 1,
		staged: 2, changed: 1, untracked: 1, conflicted: 1}
	if *g != want {
		t.Fatalf("got %+v, want %+v", *g, want)
	}
	if p := g.pill(); p.text != " main ↑2 ↓1  ~1 ?1 !1  2" || p.bg != yellow {
		t.Fatalf("pill = %+v", p)
	}
}

func TestParseStatusCleanAndDetached(t *testing.T) {
	g := parseStatus(status("# branch.oid 0123456789abcdef", "# branch.head (detached)"))
	if p := g.pill(); p.text != " 0123456" || p.bg != green {
		t.Fatalf("pill = %+v", p)
	}
	g = parseStatus(status("# branch.oid abc", "# branch.head main", "# branch.upstream o/main", "# branch.ab +0 -0"))
	if p := g.pill(); p.text != " main ≡" || p.bg != green {
		t.Fatalf("pill = %+v", p)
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
	out := render([]pill{{yellow, "me"}, {red, " 1"}})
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
