# pillbox's bash hooks; load with: eval "$(pillbox init bash)"
__pillbox_bin=@pillbox@
# Every prompt but a new terminal's first starts with a blank line. A shell
# started from a pillbox shell (nix develop, bash) is not at the top: its first
# prompt follows the output of the command that started it, so it gets one too.
# SHLVL cannot tell the two apart, as a desktop session can hand terminals a
# SHLVL above 1, so pillbox shells mark their children instead.
if [[ -n ${PILLBOX_SHELL-} ]]; then
    __pillbox_newline=$'\n'
else
    __pillbox_newline=
fi
export PILLBOX_SHELL=1
# Set but empty, never unset: bash skips the arithmetic in PS0's
# ${var:offset:length} when var is unset, and the start time is never taken.
__pillbox_start=

__pillbox_precmd() {
    local status=$? took=0
    if [[ -n $__pillbox_start ]]; then
        took=$(( (${EPOCHREALTIME/[.,]/} - __pillbox_start) / 1000 ))
        __pillbox_start=
    fi
    __pillbox_ps1=$__pillbox_newline$("$__pillbox_bin" prompt --duration "$took")
    __pillbox_newline=$'\n'
    # Hand the status on to any hook after this one (kitty reports it).
    return "$status"
}

# PS0 is expanded by the shell itself just before a command runs, so this
# records the start time (in microseconds) without forking, then leaves a
# blank line between the pills and the command's output. Bash shows no PS0 for
# an empty line, so pressing Enter alone still gives one blank line.
PS0='${__pillbox_start:0:$((__pillbox_start=${EPOCHREALTIME/[.,]/}, 0))}'$'\n'"${PS0-}"

# First, so it sees the command's real $?.
if [[ ${PROMPT_COMMAND@a} == *a* ]]; then
    PROMPT_COMMAND=(__pillbox_precmd "${PROMPT_COMMAND[@]}")
else
    PROMPT_COMMAND="__pillbox_precmd${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
fi

# Expanded once per prompt and never re-parsed, so a branch or folder named
# $(...) is printed, not run.
PS1='${__pillbox_ps1}'
