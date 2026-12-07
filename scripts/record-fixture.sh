#!/usr/bin/env bash
# Record agent fixtures on a private tmux server (never your own server).
#
#   scripts/record-fixture.sh <agent> <case> [cols rows]      (default 120 40)
#
# Starts `tmux -L litty-rec` with one session of exactly cols x rows, records
# the pane's output stream to fixtures/streams/<agent>-<case>.bin (with the
# sidecar .json) and attaches your terminal. Run the agent by hand. Then:
#   prefix + F   save a screen fixture: fixtures/<agent>/<version>/<case>-<n>.txt
#                and .json (the version comes from AGENT_VERSION, default "unknown")
#   prefix + d   (detach) finish: the final screen is written to
#                fixtures/streams/<agent>-<case>.txt and the private server is killed.
# Do not type `exit` in the pane: the pane is kept after its shell exits, but
# detaching is the way to finish. The prefix is tmux's default, Ctrl-b.
#
# Test hooks: LITTY_REC_ROOT (output root, default: the repo), LITTY_REC_SOCKET
# (default litty-rec) and LITTY_REC_DRIVER (a shell command run instead of
# attaching, with $PANE and $REC_SNAP_CMD set).
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=${LITTY_REC_ROOT:-$(dirname "$here")}
SOCK=${LITTY_REC_SOCKET:-litty-rec}
export LITTY_REC_ROOT=$ROOT LITTY_REC_SOCKET=$SOCK

die_usage() { echo "record-fixture: $*" >&2; echo "usage: $0 <agent> <case> [cols rows]" >&2; exit 2; }

word='^[A-Za-z0-9._-]+$'
check_word() { # name value
  [[ $2 =~ $word && $2 != . && $2 != .. ]] || die_usage "$1 must match [A-Za-z0-9._-]+, got '$2'"
}
[[ $ROOT =~ ^[A-Za-z0-9/._-]+$ && $here =~ ^[A-Za-z0-9/._-]+$ ]] ||
  die_usage "the repo path may contain only [A-Za-z0-9/._-] (it is placed in tmux command strings)"

# Every tmux call goes to the private socket; -f /dev/null keeps your tmux.conf out.
tm() { command tmux -u -L "$SOCK" -f /dev/null "$@"; }

# Escapes backslash, quote and every control character so the value is valid in
# a JSON string. A tab or newline in a path would otherwise break the fixture.
json_escape() {
  local s=$1 out= c i
  for ((i = 0; i < ${#s}; i++)); do
    c=${s:i:1}
    case $c in
      \\) out+='\\' ;;
      '"') out+='\"' ;;
      $'\n') out+='\n' ;;
      $'\t') out+='\t' ;;
      $'\r') out+='\r' ;;
      [[:cntrl:]]) printf -v c '\\u%04x' "'$c"; out+=$c ;;
      *) out+=$c ;;
    esac
  done
  printf '%s' "$out"
}

# --escape <text>: print json_escape(text) (used by the tests).
if [[ ${1:-} == --escape ]]; then json_escape "${2-}"; echo; exit 0; fi

# --snap <agent> <case> <version> <pane>: save one screen fixture (prefix + F).
if [[ ${1:-} == --snap ]]; then
  [[ $# == 5 ]] || die_usage "--snap needs agent case version pane"
  agent=$2 case_=$3 version=$4 pane=$5
  check_word agent "$agent"; check_word case "$case_"; check_word version "$version"
  [[ $pane =~ ^%[0-9]+$ ]] || die_usage "bad pane id '$pane'"
  cd "$ROOT"
  dir=fixtures/$agent/$version
  mkdir -p "$dir"
  n=1
  while [[ -e $dir/$case_-$n.txt ]]; do n=$((n + 1)); done
  # One display-message per field: tmux 3.5a prints a control character in the
  # format as the literal text "\037", so no separator can split one call, and
  # an empty field keeps its place.
  field() { tm display-message -p -t "$pane" "$1"; }
  cols=$(field '#{pane_width}') rows=$(field '#{pane_height}')
  cy=$(field '#{cursor_y}') cx=$(field '#{cursor_x}')
  cmd=$(field '#{pane_current_command}') cwd=$(field '#{pane_current_path}')
  sid=$(field '#{session_id}') wid=$(field '#{window_id}')
  tm capture-pane -p -t "$pane" >"$dir/$case_-$n.txt"
  {
    printf '{"cols": %s, "rows": %s, "cursor_row": %s, "cursor_col": %s,\n' "$cols" "$rows" "$cy" "$cx"
    printf ' "command": "%s", "cwd": "%s", "project": "%s",\n' "$(json_escape "$cmd")" "$(json_escape "$cwd")" "$(json_escape "$cwd")"
    printf ' "session": "%s", "window": "%s", "idle_seconds": 0,\n' "$sid" "$wid"
    printf ' "in_mode": false, "input_off": false, "synchronized": false,\n'
    printf ' "new_lines": "",\n'
    printf ' "expect": {"rule": "-", "action": "-", "result": "-"}}\n'
  } >"$dir/$case_-$n.json"
  tm display-message "litty: saved $dir/$case_-$n" || true
  exit 0
fi

[[ $# == 2 || $# == 4 ]] || die_usage "expected <agent> <case> [cols rows]"
agent=$1 case_=$2 cols=${3:-120} rows=${4:-40}
version=${AGENT_VERSION:-unknown}
check_word agent "$agent"; check_word case "$case_"; check_word version "$version"
[[ $cols =~ ^[0-9]+$ && $rows =~ ^[0-9]+$ ]] || die_usage "cols and rows must be numbers"
((cols >= 20 && rows >= 5)) || die_usage "size must be at least 20x5"

cd "$ROOT"
mkdir -p fixtures/streams
base=$ROOT/fixtures/streams/$agent-$case_

if tm has-session 2>/dev/null; then
  echo "record-fixture: a server is already running on socket '$SOCK'; finish or kill it first" >&2
  exit 1
fi

tm new-session -d -s rec -x "$cols" -y "$rows" -c "$ROOT"
# From here on the private server must always be cleaned up.
pane=$(tm display-message -p -t rec '#{pane_id}')
finish() {
  sleep 0.3
  if tm capture-pane -p -t "$pane" >"$base.txt.tmp" 2>/dev/null; then
    mv "$base.txt.tmp" "$base.txt"
  else
    rm -f "$base.txt.tmp"
    echo "record-fixture: could not capture the final screen" >&2
  fi
  tm pipe-pane -t "$pane" 2>/dev/null || true # no command: stops the pipe
  # cat leaves a marker once it has copied everything tmux sent (up to 10 s).
  for _ in $(seq 100); do [[ -e $base.bin.done ]] && break; sleep 0.1; done
  rm -f "$base.bin.done"
  tm kill-server 2>/dev/null || true
}
trap finish EXIT

# A fixed-size window: attaching must not resize it, and the status line must
# not take a row from the pane.
tm set-option -g status off
tm set-option -g window-size manual
tm set-option -g remain-on-exit on
tm resize-window -t rec -x "$cols" -y "$rows"
size=$(tm display-message -p -t "$pane" '#{pane_width}x#{pane_height}')
[[ $size == "${cols}x${rows}" ]] || { echo "record-fixture: pane is $size, wanted ${cols}x${rows}" >&2; exit 1; }

export REC_SNAP_CMD="bash $here/record-fixture.sh --snap $agent $case_ $version #{pane_id}"
tm bind-key F run-shell -b "$REC_SNAP_CMD"

# Start the pipe before `clear`: the stream then begins at a known state (clear
# wipes whatever the shell drew before), and replays to the recorded screen.
rm -f "$base.bin.done"
tm pipe-pane -o -t "$pane" "cat > $base.bin; : > $base.bin.done"
printf '{"cols":%s,"rows":%s}\n' "$cols" "$rows" >"$base.json"
tm send-keys -t "$pane" clear Enter
sleep 0.5

rc=0
if [[ -n ${LITTY_REC_DRIVER:-} ]]; then
  export PANE=$pane
  bash -c "$LITTY_REC_DRIVER" || rc=$?
else
  [[ -t 0 && -t 1 ]] || { echo "record-fixture: needs a terminal to attach to" >&2; exit 1; }
  echo "Recording $agent/$case_ at ${cols}x${rows} (make your terminal at least that big)."
  echo "Run the agent by hand. Ctrl-b F saves a screen fixture; Ctrl-b d finishes."
  sleep 1
  tm attach-session -f ignore-size -t rec || true
fi
exit "$rc"
