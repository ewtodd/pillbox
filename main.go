// Command pillbox prints a bash prompt drawn as a row of coloured pills: user,
// folder, git state and how long the last command took.
//
// It never lists the working directory or stats what is in it. The only
// filesystem access is git and a write check on the folder itself, each with a
// timeout, so a slow or hung mount cannot stall the prompt.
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
	"syscall"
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
	accessTimeout = 100 * time.Millisecond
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
		took := fs.Int64("duration", 0, "how long the last command ran, in milliseconds")
		fs.Parse(os.Args[2:])
		fmt.Print(render(pills(time.Duration(*took) * time.Millisecond)))
	default:
		fmt.Fprintln(os.Stderr, "usage: pillbox init bash | pillbox prompt [--duration MS]")
		os.Exit(2)
	}
}

func pills(took time.Duration) []pill {
	pwd := os.Getenv("PWD")
	if pwd == "" {
		pwd, _ = os.Getwd()
	}
	ps := []pill{
		{yellow, user()},
		{magenta, " " + folder(pwd, os.Getenv("HOME")) + lock(pwd)},
	}
	if n := nixShell(); n != "" {
		ps = append([]pill{{blue, n}}, ps...)
	}
	if g := gitStatus(pwd); g != nil {
		ps = append(ps, g.pills()...)
	}
	if took >= slowCommand {
		ps = append(ps, pill{blue, " " + formatDuration(took)})
	}
	return ps
}

// nixShell returns the nix pill's text inside nix-shell or nix develop, which
// set IN_NIX_SHELL, and "" elsewhere. `nix shell` sets nothing to tell it by,
// and PATH is no guide: it can hold store paths outside any nix shell.
func nixShell() string {
	if os.Getenv("IN_NIX_SHELL") == "" {
		return ""
	}
	// The icon keeps its space even alone: kitty draws a wide icon across the
	// space after it, and with only the pill's padding to take it would sit
	// half a cell right of centre.
	text := " " // nf-linux-nixos
	// The shell's own name, less the -env nix develop adds. The defaults,
	// mkShell's nix-shell and nix-shell -p's shell, say nothing.
	switch name := strings.TrimSuffix(os.Getenv("name"), "-env"); name {
	case "", "nix-shell", "shell":
	default:
		text += name
	}
	return text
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

// lock returns a padlock to follow the folder's name when the folder cannot be
// written to, as starship shows one: no permission, or a read-only filesystem.
// access(2) looks at the folder alone, never at what is in it, and is given up
// on after a timeout, leaving the goroutine behind, so a hung mount shows no
// lock rather than stalling the prompt.
func lock(dir string) string {
	const wOK = 2 // W_OK in <unistd.h>
	done := make(chan error, 1)
	go func() { done <- syscall.Access(dir, wOK) }()
	select {
	case err := <-done:
		if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EROFS) {
			return " " // nf-fa-lock
		}
	case <-time.After(accessTimeout):
	}
	return ""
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
	branch, oid   string
	upstream      bool
	ahead, behind int
	partial       bool // status timed out: only the branch is known

	// Counted as starship counts them: a file can be in more than one
	// (staged and then modified again, say); a staged deletion counts as
	// deleted, not staged.
	conflicted, stashed, deleted, renamed, modified, staged, untracked int
}

// gitStatus returns nil outside a repository or when git cannot answer in time.
func gitStatus(dir string) *gitState {
	out, err := git(dir, statusTimeout, "status", "--porcelain=v2", "--branch", "--show-stash", "-z")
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

// parseStatus reads `git status --porcelain=v2 --branch --show-stash -z` output.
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
		case strings.HasPrefix(f, "# stash "):
			g.stashed, _ = strconv.Atoi(strings.TrimPrefix(f, "# stash "))
		case strings.HasPrefix(f, "? "):
			g.untracked++
		case strings.HasPrefix(f, "u "):
			g.conflicted++
		case len(f) > 3 && (f[0] == '1' || f[0] == '2') && f[1] == ' ':
			// XY: the index's state, then the working tree's.
			x, y := f[2], f[3]
			if x == 'D' || y == 'D' {
				g.deleted++
			}
			if y == 'M' || y == 'T' || y == 'A' { // A here: git add -N
				g.modified++
			}
			if x == 'M' || x == 'T' || x == 'A' {
				g.staged++
			}
			if f[0] == '2' {
				g.renamed++
				i++ // a rename's original path is the next field
			}
		}
	}
	if g.branch == "(detached)" && len(g.oid) >= 7 {
		g.branch = g.oid[:7]
	}
	return g
}

// pills returns the branch pill, coloured by how it stands against its
// upstream, followed by a red pill for the working tree when there is
// anything in it, using starship's symbols.
func (g *gitState) pills() []pill {
	text := " " + g.branch
	if g.partial {
		return []pill{{gray, text + " …"}}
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
	bg := green
	switch {
	case g.ahead > 0 && g.behind > 0:
		bg = yellow
	case g.ahead > 0:
		bg = cyan
	case g.behind > 0:
		bg = gray
	}
	ps := []pill{{bg, text}}

	marks := ""
	for _, c := range []struct {
		sym string
		n   int
	}{
		{"=", g.conflicted},
		{"$", g.stashed},
		{"✘", g.deleted},
		{"»", g.renamed},
		{"!", g.modified},
		{"+", g.staged},
		{"?", g.untracked},
	} {
		if c.n > 0 {
			marks += c.sym
		}
	}
	if marks != "" {
		ps = append(ps, pill{red, marks})
	}
	return ps
}
