# pillbox

A bash prompt drawn as a row of coloured pills:

```
( user > 🗀 folder >  main ≡ > !? > ⏳ 4.2s )
```

- **nix**: first, in blue, inside `nix develop` or `nix-shell`, with the
  shell's name when it has its own (mkShell's `name`). `nix shell` sets
  nothing to tell it by, so it goes unmarked.
- **user**: `user@host` over SSH.
- **folder**: the current folder's name, `~` at home, with a padlock when you
  cannot write to it (no permission, or a read-only filesystem).
- **git**: branch; `≡` in sync with upstream, `↑n` ahead, `↓n` behind.
  Green in sync (or with no upstream), cyan ahead, gray behind, yellow diverged.
  If `git status` takes longer than 300 ms it is killed and the pill shows
  just the branch, in gray, with `…`.
- **git status**: a red pill, shown only when there is something to report,
  with starship's symbols, run together as starship shows them (`!?`):

  | | |
  |---|---|
  | `=` | conflicted |
  | `$` | stash entries |
  | `✘` | deleted (staged or not) |
  | `»` | renamed |
  | `!` | modified, not staged |
  | `+` | staged |
  | `?` | untracked |

  A file can show under two: one modified after staging gives both `+` and `!`.
- **duration**: shown when the last command ran for 2 s or more.

The last pill gets the rounded end, whichever it is. Colours are the
terminal's own palette slots (red, green, …), so the prompt follows the
terminal's theme. The caps and icons need a [Nerd Font](https://www.nerdfonts.com).

## Why

Prompts that detect project languages read, and often stat, every entry of
the working directory on each prompt. If that directory holds a network mount
whose server has gone away, the stat blocks and the prompt never appears.
pillbox never reads the working directory: the only filesystem access is
`git status` and a write check (`access(2)`) on the folder itself, each with a
timeout.

## Install

Needs bash 5 or newer.

With Nix and home-manager:

```nix
# flake.nix
inputs.pillbox = {
  url = "github:ewtodd/pillbox";
  inputs.nixpkgs.follows = "nixpkgs";
};

# a home-manager module
programs.bash.initExtra = ''
  eval "$(${lib.getExe inputs.pillbox.packages.${pkgs.system}.default} init bash)"
'';
```

Without Nix:

```sh
go install github.com/ewtodd/pillbox@latest
echo 'eval "$(pillbox init bash)"' >> ~/.bashrc
```

## Development

```sh
nix develop
go test ./...
```

The dev shell keeps Go's module cache under `~/.go` rather than `~/go`.
