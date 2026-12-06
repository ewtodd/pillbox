// Command pillbox prints a bash prompt drawn as a row of coloured pills: user,
// folder, git state, how long the last command took and whether it failed.
//
// It never lists or stats the working directory. The only filesystem access is
// git, run with a timeout, so a slow or hung mount cannot stall the prompt.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed init.bash
var bashInit string

// Palette slots rather than RGB, so the prompt follows the terminal's scheme.
const (
	black   = 0
	red     = 1
	green   = 2
	yellow  = 3
	blue    = 4
	magenta = 5
	cyan    = 6
	gray    = 8
	none    = -1 // the terminal's default background
)

const (
	capLeft  = ""
	capRight = ""
	arrow    = ""

	slowCommand   = 2 * time.Second
	statusTimeout = 300 * time.Millisecond
	branchTimeout = 100 * time.Millisecond
)

type pill struct {
	bg   int
	text string
}

func main() {
	switch {
	case len(os.Args) == 3 && os.Args[1] == "init" && os.Args[2] == "bash":
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "pillbox:", err)
			os.Exit(1)
		}
		quoted := "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
		fmt.Print(strings.ReplaceAll(bashInit, "@pillbox@", quoted))
	case len(os.Args) >= 2 && os.Args[1] == "prompt":
		fs := flag.NewFlagSet("prompt", flag.ExitOnError)
		status := fs.Int("status", 0, "exit status of the last command")
		took := fs.Int64("duration", 0, "how long the last command ran, in milliseconds")
		fs.Parse(os.Args[2:])
		fmt.Print(render(pills(*status, time.Duration(*took)*time.Millisecond)))
	default:
		fmt.Fprintln(os.Stderr, "usage: pillbox init bash | pillbox prompt [--status N] [--duration MS]")
		os.Exit(2)
	}
}

func pills(status int, took time.Duration) []pill {
	pwd := os.Getenv("PWD")
	if pwd == "" {
		pwd, _ = os.Getwd()
	}
	ps := []pill{
		{yellow, user()},
		{magenta, " " + folder(pwd, os.Getenv("HOME"))},
	}
	if g := gitStatus(pwd); g != nil {
		ps = append(ps, g.pill())
	}
	if took >= slowCommand {
		ps = append(ps, pill{blue, " " + formatDuration(took)})
	}
	if status != 0 {
		ps = append(ps, pill{red, " " + strconv.Itoa(status)})
	}
	return ps
}

func user() string {
	u := os.Getenv("USER")
	if os.Getenv("SSH_CONNECTION") == "" {
		return u
	}
	host, _ := os.Hostname()
	return u + "@" + host
}

func folder(pwd, home string) string {
	switch pwd {
	case "":
		return "?"
	case home:
		return "~"
	case "/":
		return "/"
	}
	return filepath.Base(pwd)
}

// render joins the pills with arrows, rounding off both ends of the row.
func render(ps []pill) string {
	var b strings.Builder
	b.WriteString(color(ps[0].bg, none) + capLeft)
	for i, p := range ps {
		if i > 0 {
			b.WriteString(color(ps[i-1].bg, p.bg) + arrow)
		}
		b.WriteString(color(black, p.bg) + " " + clean(p.text) + " ")
	}
	b.WriteString(color(ps[len(ps)-1].bg, none) + capRight + "\001\033[0m\002 ")
	return b.String()
}

// color returns the escape setting fg and bg, wrapped in readline's
// non-printing markers (\001 \002) so bash measures the prompt's width
// correctly. They stand in for \[ \], which bash does not decode in the
// expanded value of a variable.
func color(fg, bg int) string {
	return fmt.Sprintf("\001\033[%d;%dm\002", sgr(fg, 30), sgr(bg, 40))
}

// sgr maps a palette slot to its SGR code; base is 30 for fg, 40 for bg.
func sgr(c, base int) int {
	switch {
	case c == none:
		return base + 9
	case c >= 8:
		return base + 60 + c - 8
	}
	return base + c
}

// clean replaces control characters, so a folder name cannot inject escapes.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
}

func formatDuration(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

type gitState struct {
	branch, oid                            string
	upstream                               bool
	ahead, behind                          int
	staged, changed, untracked, conflicted int
	partial                                bool // status timed out: only the branch is known
}

// gitStatus returns nil outside a repository or when git cannot answer in time.
func gitStatus(dir string) *gitState {
	out, err := git(dir, statusTimeout, "status", "--porcelain=v2", "--branch", "-z")
	if err == nil {
		return parseStatus(out)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		if b, err := git(dir, branchTimeout, "branch", "--show-current"); err == nil {
			return &gitState{branch: strings.TrimSpace(string(b)), partial: true}
		}
	}
	return nil
}

// git runs a git subcommand in dir and kills it after timeout. Optional locks
// are off so the prompt never holds the index lock against a real git command.
func git(dir string, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	cmd.WaitDelay = 50 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, err
}

// parseStatus reads `git status --porcelain=v2 --branch -z` output.
func parseStatus(out []byte) *gitState {
	g := &gitState{}
	fields := bytes.Split(out, []byte{0})
	for i := 0; i < len(fields); i++ {
		f := string(fields[i])
		switch {
		case strings.HasPrefix(f, "# branch.head "):
			g.branch = strings.TrimPrefix(f, "# branch.head ")
		case strings.HasPrefix(f, "# branch.oid "):
			g.oid = strings.TrimPrefix(f, "# branch.oid ")
		case strings.HasPrefix(f, "# branch.upstream "):
			g.upstream = true
		case strings.HasPrefix(f, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(f, "# branch.ab "), "+%d -%d", &g.ahead, &g.behind)
		case strings.HasPrefix(f, "? "):
			g.untracked++
		case strings.HasPrefix(f, "u "):
			g.conflicted++
		case len(f) > 3 && (f[0] == '1' || f[0] == '2') && f[1] == ' ':
			if f[2] != '.' {
				g.staged++
			}
			if f[3] != '.' {
				g.changed++
			}
			if f[0] == '2' {
				i++ // a rename's original path is the next field
			}
		}
	}
	if g.branch == "(detached)" && len(g.oid) >= 7 {
		g.branch = g.oid[:7]
	}
	return g
}

func (g *gitState) pill() pill {
	text := " " + g.branch
	if g.partial {
		return pill{gray, text + " …"}
	}
	switch {
	case !g.upstream:
	case g.ahead == 0 && g.behind == 0:
		text += " ≡"
	default:
		if g.ahead > 0 {
			text += fmt.Sprintf(" ↑%d", g.ahead)
		}
		if g.behind > 0 {
			text += fmt.Sprintf(" ↓%d", g.behind)
		}
	}
	var work []string
	for _, c := range []struct {
		sym string
		n   int
	}{{"~", g.changed}, {"?", g.untracked}, {"!", g.conflicted}} {
		if c.n > 0 {
			work = append(work, c.sym+strconv.Itoa(c.n))
		}
	}
	if len(work) > 0 {
		text += "  " + strings.Join(work, " ")
	}
	if g.staged > 0 {
		text += "  " + strconv.Itoa(g.staged)
	}

	bg := green
	switch {
	case len(work) > 0 || g.staged > 0:
		bg = yellow
	case g.ahead > 0 && g.behind > 0:
		bg = red
	case g.ahead > 0:
		bg = cyan
	case g.behind > 0:
		bg = gray
	}
	return pill{bg, text}
}
