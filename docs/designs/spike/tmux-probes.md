# Spike: tmux probes for the Open Questions

This report answers the tmux-only rows of the Open Questions table in `docs/designs/tmux-automation-engine.md`. Each answer comes from an experiment on a private tmux server. Each section gives the probe commands, the observed output, the answer, and whether the design needs its fallback.

*   **Versions**: tmux 3.5a (Debian package `3.5a-3`), glibc 2.41 (Debian `2.41-12+deb13u5`), caller locale `LANG=en_US.UTF-8`.
*   **Date run**: 2026-12-07.
*   **Isolation**: every server was `tmux -L litty-probe-<n> -f /dev/null` with `TMUX_TMPDIR` on disk, so no user configuration, plugin or session was loaded or touched. Every server was killed afterwards, and no probe process was left running.

## Summary

| # | Question | Answer | Fallback needed |
|---|---|---|---|
| 1 | Control client gets `%output` only for its own session's panes? | Yes. A pane in a window linked into several sessions, or in a session group, reaches the control client of every such session. | No |
| 2 | `display-popup -c` from a separate process: returns at once or when the popup closes? | It waits until the popup closes. | No |
| 3 | `display-popup` while the client already shows a popup or menu? | It returns in about 10 ms with exit 0 and does not run the body. | No |
| 4 | `capture-pane -p` prints exactly `pane_height` lines? | Yes, including trailing blank rows. | No |
| 5 | `#{C:pattern}`: substring or whole line, and which row? | Substring. It returns the topmost matching row, 1-based, or 0 when no row matches. | No |
| 6 | `list-clients -F '#{pane_id}'` gives each client's active pane? | Yes. The design's fallback command is wrong and must not be used. | No |
| 7 | `client_activity` changes only on key presses? | Yes: only on key and mouse input from the client's terminal. | No |
| 8 | BEL to `#{pane_tty}` sets `window_bell_flag`, and comes back as one `\007` payload? | Payload: yes. Flag: only when the window is not its session's current window, or the session has no client; a control client counts as attached. | Yes, partly |
| 9 | `#{s/[^ -~]/?/:pane_current_path}` replaces tab and newline? | Yes. It also replaces ESC and DEL, and each non-ASCII character becomes one `?`. | No |
| 10 | `-e 'LITTY_CLIENT=#{client_name}'` expanded in `display-popup` from a key binding? | No. Neither `-e` nor the popup's shell-command is expanded. A `run-shell` wrapper works. | Yes |
| 11 | fnmatch `?` against one multi-byte character or one byte? | One character. glibc also accepts the match when the whole pattern matches the bytes. The tmux server always runs in a UTF-8 locale. | No |
| 12 | A command without `-c` resolves to a control client? | Yes. A control client wins whenever it attached after the person's last key press, and in any session where it is the only client. | Yes |
| 13 | Number of `%begin` blocks after `-C attach` before the first reply | Exactly one: an empty block with flags 0. | No |
| 14 | `if-shell -F -t <pane> cond 'cmd1 ; cmd2' 'cmd3'` as separate argv elements runs a command list? | Yes. The condition is expanded against the `-t` pane. | No |

**Needs the user (not tmux-only; not probed here):**
*   the program name each agent reports;
*   Enter right after a bracketed paste;
*   whether rows above the prompt are stable within 5 s;
*   cursor and footer rows while each agent shows a prompt;
*   cel-go partial evaluation;
*   the live Jev call.

## How to reproduce

The probe scripts and their logs are in `/home/john/.local/state/claude-tmp/litty/probes/`: `pNN.sh` and `pNN.log`, where `NN` is the question number. Lettered suffixes (`p01b`, `p09b`, `p10b`, `p10c`, `p11b`, `p11c`) are follow-up probes. That folder is scratch space and may be cleared. The helper library below and the commands in each section are enough to rebuild the probes.

Run each script inside the resource cap:

```bash
systemd-run --user --scope -q -p TasksMax=512 -p MemoryMax=16G -- timeout 300 bash <script>
```

Every script starts with `N=<n>; . lib.sh; trap cleanup EXIT`. `lib.sh`:

```bash
set -u
D=/home/john/.local/state/claude-tmp/litty/probes
export TMPDIR=$D TMUX_TMPDIR=$D/sock
unset TMUX TMUX_PANE
S="litty-probe-$N"
t() { tmux -L "$S" -f /dev/null "$@"; }
# control client on session $1; commands via cc, output in $D/cc$N.out
cc_start() {
  rm -f $D/cc$N.in; mkfifo $D/cc$N.in
  tmux -L "$S" -C attach -E -f ignore-size,pause-after=10 -t "$1" < $D/cc$N.in > $D/cc$N.out 2>&1 &
  CCPID=$!; exec 7>$D/cc$N.in
}
cc() { printf '%s\n' "$*" >&7; }
cleanup() { exec 7>&- 2>/dev/null; t kill-server 2>/dev/null; }
# real (pty) client on session $1; keys are written to fd 8; terminal output in $D/rc$N.out
rc_start() {
  rm -f $D/rc$N.in; mkfifo $D/rc$N.in
  script -qfc "stty rows 40 cols 120; exec tmux -L $S -f /dev/null attach -t $1" /dev/null < $D/rc$N.in > $D/rc$N.out 2>&1 &
  RCPID=$!; exec 8>$D/rc$N.in; sleep 1
}
# rc2_start <tag> <session> <fd>: another real client, keys on <fd>
rc2_start() {
  rm -f $D/rc$N$1.in; mkfifo $D/rc$N$1.in
  script -qfc "stty rows 40 cols 120; exec tmux -L $S -f /dev/null attach -t $2" /dev/null < $D/rc$N$1.in > /dev/null 2>&1 &
  eval "exec $3>$D/rc$N$1.in"; sleep 1
}
```

## 1. Control-mode output scope

**Probe** (`p01.sh`, `p01b.sh`):

```bash
t new-session -d -s A -x 80 -y 24 'exec sh'; t new-session -d -s B -x 80 -y 24 'exec sh'
cc_start '$0'                                  # control client on A
t send-keys -t A: 'echo MARK_IN_A' Enter; t send-keys -t B: 'echo MARK_IN_B' Enter
grep MARK $D/cc1.out
# p01b: G grouped with A, and window B:1 linked into A as A:5; control clients on $0 and $1
t new-session -d -s G -t A; t new-window -d -t B:; t link-window -s B:1 -t A:5
```

**Observed**:

```text
%extended-output %0 0 : echo MARK_IN_A\015\012
%extended-output %0 0 : MARK_IN_A\015\012$
(no MARK_IN_B line)
p01b, control client on A:  %extended-output %3 0 : MARK_LINKED\015\012$
p01b, control client on B:  %extended-output %3 0 : MARK_LINKED\015\012$
```

**Answer**: yes. A control client receives output only for panes in windows linked into its own session. With `pause-after` set, output arrives as `%extended-output`, never as `%output`.

A pane whose window is linked into several sessions reaches every one of those sessions' control clients: here pane `%3` reached both. A session group behaves the same way (G shares A's windows). tmux-resurrect restores grouped sessions.

**Fallback**: none. However, the "pane this client owns" rule in file 3 must pick exactly one owner for a pane that appears in several sessions, for example the lowest session ID. Otherwise the pane's emulator is fed twice.

## 2. Does `display-popup` from a separate process wait?

**Probe** (`p02.sh`), with a real client on session A:

```bash
t display-popup -c "$C" -E "touch $D/p02.1.mark; sleep 3"     # timed
t display-popup -c "$C" -E "true"                              # timed
t display-popup -c "$C" -E "sleep 5" & sleep 1; t detach-client -t "$C"; wait   # exit status
```

**Observed**:

```text
exit=0 elapsed=3.018651944s  marker1=yes
exit=0 elapsed=.014132670s           (body exits at once)
popup process exit=129 .012684567s after detach
```

**Answer**: the `tmux display-popup` process waits until the popup closes. It exits 0 when the body ends. When the client detaches while the popup is open, it exits 129 at once.

**Fallback**: none. The design's assumption in file 14 holds: the process exit marks the popup's end.

## 3. `display-popup` when the client already shows an overlay

**Probe** (`p02.sh`):

```bash
t display-popup -c "$C" -E "touch $D/p02.2.mark; sleep 4" &       # popup 1
sleep 1; t display-popup -c "$C" -E "touch $D/p02.3.mark; sleep 2"  # popup 2, timed
t display-menu -c "$C" -x 0 -y 0 one 1 'display -p x' two 2 'display -p y' &
sleep 0.5; t display-popup -c "$C" -E "touch $D/p02.4.mark; sleep 1"
t choose-tree -t A:; t display-popup -c "$C" -E "touch $D/p02.5.mark; sleep 1"
```

**Observed**:

```text
second popup: exit=0 elapsed=.010254138s marker3=no
first popup process exited rc=0 ... marker2=yes
popup while menu: exit=0 elapsed=.009945284s marker4=no
popup while choose-tree: exit=0 elapsed=1.019832219s marker5=yes
```

**Answer**: yes. While a popup or a menu shows, `display-popup` does nothing. It returns in about 10 ms with exit status 0, and its body never runs, so the exit status cannot tell this case apart from a body that ended at once.

A pane mode such as `choose-tree` or copy mode is not an overlay: the popup opens over it.

**Fallback**: none beyond the design's plan. The missing `.started` marker is the only reliable signal, as file 14 step 5 already specifies.

## 4. `capture-pane -p` line count

**Probe** (`p04.sh`). The pane shows the content of a file, then idles:

```bash
t respawn-pane -k -t %0 "cat $FILE; exec sleep 1000"
t capture-pane -p -t %0 | wc -l
t display-message -p -t %0 'H=#{pane_height}' \; capture-pane -p -t %0 | wc -l
```

Cases: two lines on a 24-row pane; after a split (heights 16 and 7); 100 lines with scrolled history; the alternate screen; copy mode; trailing spaces.

**Observed**:

```text
pane_height=24 cursor_y=2; capture-pane -p line count: 24   (rows 3-24 print as empty lines)
display ; capture in one invocation, line count: 25
after split: %0 height=16 lines=16; %1 height=7 lines=7
full screen + scrolled history: lines=24 history_size=77
alternate screen: alternate_on=1 lines=24
trailing spaces kept? first line: x$    (trailing spaces removed)
in copy-mode: pane_in_mode=1 lines=24
```

**Answer**: yes. `capture-pane -p` prints exactly `pane_height` lines, blank rows included. Trailing spaces are trimmed. The combined `display-message ; capture-pane` call in file 4 prints `pane_height + 1` lines, as `Capture` expects.

**Fallback**: none.

## 5. `#{C:pattern}` semantics

**Probe** (`p05.sh`). The pane shows these rows:

```text
1 alpha
2   Do you want to proceed?
3 foo bar
4 Do you want to proceed? (again)
5 foo
```

Each format was printed with `t display -p -t %0 '<format>'`.

**Observed**:

```text
#{C:foo}                     -> [3]
#{C:fo}                      -> [3]
#{C:proceed}                 -> [2]
#{C:Do you want to proceed?} -> [2]
#{C:zzz}                     -> [0]
#{C:ALPHA}                   -> [0]
#{C/i:ALPHA}                 -> [1]
#{C/r:^foo$}                 -> [5]
in copy mode at history-top: #{pane_in_mode} #{C:hist1} #{C:live-bottom} -> [1 2 23]  (same rows as before copy mode)
non-active pane: display -p -t %0 '#{C:only-in-pane1}' -> 0 ; -t %1 -> 1
```

**Answer**:
*   `C` matches a substring: the pattern is wrapped in `*…*`, so `fo` matches `foo bar`.
*   It returns the **topmost** matching row, counted from 1. It returns 0 when no row matches.
*   `?` and `*` in the pattern are fnmatch wildcards.
*   Matching is case-sensitive unless `/i` is given.
*   It searches the pane's live screen, not the copy-mode view or the history.
*   It searches the pane named by `-t`, not the active pane.

**Fallback**: none. The design's `anchor_not_first` check, `*<sanitized anchor>*` against earlier rows, matches tmux exactly. Wrapping the anchor in `*…*` is not needed.

## 6. `list-clients -F '#{pane_id}'`

**Probe** (`p06.sh`): session A has windows @0 (panes %0, %1) and @1 (pane %2). Session B has panes %3 and %4. One real client is on A, one on B, and a control client is on A.

```bash
t list-clients -F '#{client_name} ctl=#{client_control_mode} session=#{session_name} window=#{window_id} pane=#{pane_id}'
for c in $(t list-clients -F '#{client_name}'); do t display -p -c "$c" '#{session_name} #{window_id} #{pane_id}'; done
t select-pane -t B:0.1; t select-window -t A:0; t select-pane -t A:0.0   # then list-clients again
```

**Observed**:

```text
/dev/pts/22 ctl=0 session=A window=@1 pane=%2
/dev/pts/23 ctl=0 session=B window=@2 pane=%3
client-4004538 ctl=1 session=A window=@1 pane=%2
display -p -c /dev/pts/23 -> A @1 %2        <- wrong session for the client on B
after selects:
/dev/pts/22 ctl=0 session=A window=@0 pane=%0
/dev/pts/23 ctl=0 session=B window=@2 pane=%4
```

**Answer**: yes. `list-clients` reports each client's current session, window and active pane, and it follows `select-pane` and `select-window`.

**Fallback**: not needed, and the listed fallback is wrong. `display-message -p -c <client> '#{pane_id}'` does not resolve the target from that client: for the client on B it printed A's pane. Remove that fallback from the Open Questions table.

## 7. What changes `client_activity`

**Probe** (`p07.sh`): one real client on A and one control client on A. After each step, the probe waited 1.2–3 s and read `list-clients -F '#{client_name} ctl=#{client_control_mode} activity=#{client_activity}'`.

**Observed** (real client, then control client; `now` is the current time):

```text
baseline (nothing, 2.5 s)                         real=...840 ctl=...841  -> unchanged
pane output every 0.3 s (started by send-keys)    -> unchanged
pane output from respawn-pane, window current      -> unchanged
control client sends 'display -p x' every 0.2 s    -> unchanged (also its own activity)
display -c C / refresh-client -t C / switch-client -c C (separate process) -> unchanged
send-keys -t A:0 (separate process)                -> unchanged
key 'q' written to the client's pty                -> real=...864 (now=...864)
SGR mouse event on the pty (mouse on)              -> real=...867
pty resize with stty -F                            -> unchanged
```

**Answer**: yes. `client_activity` changes only when the client's own terminal sends input (keys or mouse events). Pane output, commands from other processes, `send-keys`, and commands sent by a control client leave it unchanged. A control client's own `client_activity` stays at its attach time.

**Fallback**: none. The typing wait works as designed. Question 12 depends on the last point.

## 8. Engine bell

**Probe** (`p08.sh`): session A has windows A:0 (current) and A:1, and only a control client attached. Session B gets a real client later. Session Z never has a client. Defaults: `monitor-bell on`, `bell-action any`, `visual-bell off`.

```bash
tty=$(t display -p -t A:0 '#{pane_tty}'); printf '\a' > "$tty"
t list-windows -a -F '#{session_name}:#{window_index} active=#{window_active} bell=#{window_bell_flag} flags=[#{window_flags}] session_attached=#{session_attached}'
```

**Observed**:

```text
BEL to A:0 (current window; A has only the control client) -> A:0 bell=0 flags=[*]  session_attached=1
BEL to A:1 (not current)                                   -> A:1 bell=1 flags=[!]
BEL to Z:0 (current window; no client at all)              -> Z:0 bell=1 flags=[!*] session_attached=0
BEL to B:0 (current window; real client attached)          -> B:0 bell=0; the real client's terminal received 1 BEL byte
select-window -t A:1                                       -> A:1 bell=0 (cleared when the window becomes current)
control client A received:
%extended-output %0 0 : \007
%extended-output %1 0 : \007
```

**Answer**:
*   **Payload**: yes. An idle pane's BEL comes back to the owning control client as exactly one `%extended-output` payload, `\007`.
*   **Flag**: only partly. tmux sets `window_bell_flag` only when the window is not its session's current window, or when the session has no attached client. A control client counts as attached (`session_attached=1`). With the daemon's control client on every session, a bell in a session's current window never sets the flag, even when no person is looking at that session. A real client on that session still receives the BEL byte (`bell-action any`).

**Fallback**: needed for windows that are their session's current window. For those, only the `⚑` marker (`@litty_attention`) flags the window. For other windows, the bell flag works. Separately, file 3 needs one rule: a program's own BEL that lands in the same output read can share a payload with other bytes. Only an engine BEL written to an idle pane arrives alone.

## 9. `#{s/[^ -~]/?/:…}` on unusual paths

**Probe** (`p09.sh`, `p09b.sh`): panes started with `-c` in folders named `tab<TAB>x`, `nl<LF>y`, `uni-é-│`, `del<DEL>z` and `esc<ESC>z`. The probe printed each path directly and through the subscription format of file 3 (`refresh-client -B` with real tabs) on a control client.

**Observed** (`cat -A`; `|` marks a line break in the raw output):

```text
raw  : .../tab^Ix$|              s/: .../tab?x$
raw  : .../nl$|y$|               s/: .../nl?y$
raw  : .../uni-M-CM-)-M-bM-^TM-^B s/: .../uni-?-?
raw  : .../del\177z              s/: .../del?z
raw  : .../esc\033z              s/: .../esc?z
%subscription-changed litty-pane $0 @1 1 %1 : 3995714^I$0^I@1^Isleep^I/.../p09dirs/nl?y$
(one line per pane, exactly five tab-separated fields)
```

**Answer**: yes. Tab, newline, DEL and ESC each become `?`. Each non-ASCII character becomes a single `?`. The subscription value always has five fields on one line.

**Fallback**: none.

**Side finding for `PaneFacts` (file 4)**: `display-message -p` (also with `-u`, and also on a control client) prints control characters other than tab and newline as backslash-octal text (`\033`), and leaves a real backslash unescaped. A folder literally named `bs\033z` prints the same as `bs<ESC>z`. So the "exact" path from `PaneFacts` is ambiguous for paths containing such characters. Tab and newline arrive raw, and `PaneFacts` already rejects those through its field and line counts.

## 10. Format expansion in `display-popup` from a key binding

**Probe** (`p10.sh`, `p10b.sh`, `p10c.sh`): one real client; the probe pressed `prefix y` by writing `\002y` to the client's pty.

```bash
t bind y display-popup -e 'LITTY_CLIENT=#{client_name}' -e 'LITTY_PANE=#{pane_id}' -E "printf '%s %s' \"\$LITTY_CLIENT\" \"\$LITTY_PANE\" > $D/p10.bind.out"
t display-popup -c "$C" -e 'LITTY_CLIENT=#{client_name}' -E "printf '%s' \"\$LITTY_CLIENT\" > $D/p10.cli.out"
t bind y display-popup -E "LITTY_CLIENT='#{client_name}' sh -c 'printf %s \"\$LITTY_CLIENT\" > $D/p10.cmdstr.out'"
t bind y run-shell -b "tmux display-popup -c '#{client_name}' -e 'LITTY_CLIENT=#{client_name}' -E 'read -r k; printf \"%s %s\" \"\$LITTY_CLIENT\" \"\$k\" > $D/p10.rk.out'"
```

**Observed**:

```text
key binding, -e:                         [#{client_name} #{pane_id}]
separate process, -e:                    [#{client_name}]
key binding, format in shell-command:    [#{client_name}]
run-shell wrapper (with and without -b): [/dev/pts/18 hello]   (the body also read keys typed on the client)
```

**Answer**: no. In tmux 3.5a, `display-popup` expands neither `-e` values nor its shell-command, whether it runs from a key binding or from the command line.

**Fallback**: needed. The design's fallback (`litty programs` prints the window name, and the person uses `choose-tree`) would remove the direct switch. A tested alternative keeps the switch: `run-shell` expands formats in its command, with the key's client as context. So the binding can be:

```text
bind-key <key> run-shell -b "tmux display-popup -c '#{client_name}' -e 'LITTY_CLIENT=#{client_name}' -w 100% -h 100% -E '@LITTY@ programs'"
```

Client names are tty paths such as `/dev/pts/18`. The inner `tmux` reaches the same server through `$TMUX`. Do not let the body ask `tmux display -p '#{client_name}'` itself: that query names no client, so by question 12 it can resolve to a control client.

## 11. fnmatch `?` and multi-byte characters

**Probe** (`p11.sh`, `p11b.sh`, `p11c.sh`): `t display -p '#{m:<pattern>,<string>}'`, plus `#{C:}` on a pane showing `aéb`, `a€b`, `a😀b`, `a│b` and `a漢b`. The probe ran with servers started under `LANG=en_US.UTF-8`, `LC_ALL=C LANG=C`, and `LC_ALL=C`. A cross-check called glibc `fnmatch` directly (`python3 -I fnm.py <locale>`).

**Observed** (the same under all three server locales):

```text
#{m:a?b,axb} -> 1     #{m:a?b,axyb} -> 0    #{m:a??b,axyb} -> 1   (controls)
#{m:a?b,aéb} -> 1     #{m:a??b,aéb} -> 1    #{m:a???b,aéb} -> 0   (é = 2 bytes)
#{m:a?b,a€b} -> 1     #{m:a??b,a€b} -> 0    #{m:a???b,a€b} -> 1   (€ = 3 bytes)
#{m:a?b,a😀b} -> 1    #{m:a????b,a😀b} -> 1 #{m:a?????b,a😀b} -> 0
#{m:a?b?c,aéb€c} -> 1   #{m:a??b???c,aéb€c} -> 1   #{m:a?b???c,aéb€c} -> 0   #{m:a??b?c,aéb€c} -> 0
#{C:a?b} -> 1   #{C:a???b} -> 2   #{C:a????b} -> 3   #{C:a€b} -> 2
glibc fnmatch, en_US.UTF-8: a?b/aéb match, a??b/aéb match, a?b???c/aéb€c no
glibc fnmatch, C:           a?b/aéb no,    a??b/aéb match
```

**Answer**:
*   `?` matches one multi-byte character, so the per-rune sanitizer's patterns match.
*   The tmux server always runs with a UTF-8 `LC_CTYPE`, even when it is started under `LC_ALL=C`.
*   glibc 2.41's `fnmatch` in a UTF-8 locale also accepts a match when the whole pattern matches the raw bytes. It never mixes the two readings within one pattern: `a?b???c` does not match `aéb€c`.

**Fallback**: none. `Check`'s own matcher (file 12) must report a match when either the character reading or the byte reading matches. If it implements only the character reading, tmux's `#{C:}` can match an earlier row that `Check` missed, and the atomic check then refuses with `refused:atomic_check`. That outcome is safe but spurious.

## 12. Commands without `-c` and control clients

**Probe** (`p12.sh`):
*   A real client attached to session A first. Control clients attached afterwards to A (`$0`) and B (`$1`). Each control client sent `display -p tick` every 0.3 s for the whole probe.
*   With `F='#{client_name}|sess=#{client_session}|ctl=#{client_control_mode}'`, the probe ran these commands:
    *   from outside tmux (no `TMUX`): `tmux -L $S display -p "$F"`;
    *   from a shell inside a pane of A and of B: `tmux display -p "$F"`;
    *   from a status-line job: `status-right "#(tmux display -p '$F' > file)"`;
    *   from a `run-shell` key binding on the real client;
    *   from outside tmux: `tmux -L $S switch-client -t B`.

These are the commands tmux-resurrect issues without `-c`: `save.sh` runs `tmux display-message -p "$(state_format)"`, and `restore.sh` runs `tmux switch-client -t …` and `tmux display -p "#{client_session}"`.

**Observed**:

```text
Phase 1: control clients attached after the real client's last key press
   /dev/pts/19 ctl=0 session=A activity=...906 ; client-4030173 ctl=1 A ...909 ; client-4030177 ctl=1 B ...909
   (a) outside tmux:            client-4030177|sess=B|ctl=1
   (b) inside a pane of A:      client-4030173|sess=A|ctl=1
   (d) status-right #() job:    /dev/pts/19|sess=A|ctl=0
   (b') inside a pane of B:     client-4030177|sess=B|ctl=1
Phase 2: real client pressed a key (activity ...915)
   (a) outside tmux:            /dev/pts/19|sess=A|ctl=0
   (b) inside a pane of A:      /dev/pts/19|sess=A|ctl=0
   (d) status-right #() job:    /dev/pts/19|sess=A|ctl=0
   (b') inside a pane of B:     client-4030177|sess=B|ctl=1     <- B has no real client
   outside 'switch-client -t B' moved /dev/pts/19 to B
   (c) run-shell from key binding: /dev/pts/19|sess=A|ctl=0
Phase 3: a new control client (client-4033546) attached to A after the last key press
   (a) outside tmux:            client-4033546|sess=A|ctl=1
   (b) inside a pane of A:      client-4033546|sess=A|ctl=1
   outside 'switch-client -t B' -> client-4033546 ctl=1 session=B   <- the control client was moved
control client A's notifications include: %client-session-changed client-4033546 $1 B
```

**Answer**: yes. Without `-c`, tmux picks the client with the newest `client_activity`. Run from inside a pane, it picks among the clients attached to that pane's session, when that session has any. Control clients are not excluded. By question 7, a control client's activity stays at its attach time, and a real client's activity changes only on key and mouse input. So:
*   From the moment the daemon attaches until the person's next key press, commands from outside tmux, and from panes in the person's session, resolve to a litty control client.
*   Commands from a pane in any session that has no real client always resolve to that session's control client.
*   Status-line `#()` jobs, the path tmux-continuum's auto-save takes, resolved to the real client in every phase.
*   `run-shell` from a key binding resolved to the real client: the key press makes that client the newest.

A `switch-client -t B` with no `-c` moved litty's control client from A to B. The moved control client received `%session-changed $1 B` on its own stream, which is the signal file 3's recovery relies on.

This probe tested how tmux resolves the client. It did not run tmux-resurrect or tmux-continuum: they would read the user's resurrect folder and plugin configuration. How continuum's restore at server start resolves depends on when the daemon attaches relative to the restore, and was not tested.

**Fallback**: needed. Use file 29 (pass `-c` with the most recently active non-control client to tmux-resurrect's calls). The `%session-changed` recovery in file 3 is still required: any other script that calls `switch-client` without `-c` from a pane in an unwatched session moves litty's control client.

## 13. `%begin` blocks after `-C attach`

**Probe** (`p13.sh`): attach to a session with three windows, write `display-message -p litty-ready` at once, and count the blocks before the reply. Five runs ran idle, and five ran with a real client attached and a pane printing every 0.05 s.

**Observed** (identical in all 10 runs):

```text
%begin 1796638981 304 0
%end 1796638981 304 0
%session-changed $0 A
%begin 1796638981 308 1
litty-ready
%end 1796638981 308 1
blocks_before_reply=1  total_blocks=2   (x10)
attach to a missing session '$9':
%begin 1796638985 355 0
can't find session: $9
%error 1796638985 355 0
%exit
```

**Answer**: exactly one block arrives before the first reply. It is empty and comes from the attach command itself; its third field (flags) is 0. Replies to commands the control client sent carry flags 1. A failed attach produces one `%error` block, then `%exit`.

**Fallback**: none. The `litty-ready` handshake in file 3 works. The flags field is a second way to tell the attach's own block from command replies.

## 14. `if-shell -F -t <pane>` with command lists as argv elements

**Probe** (`p14.sh`): pane `%0` runs `cat` and is not the active pane; `%1` is active.

```bash
t if-shell -F -t %0 1 'set -g @a 1 ; set -g @b 2' 'set -g @c 3'
t if-shell -F -t %0 0 'set -g @a 1 ; set -g @b 2' 'set -g @c 3 ; set -g @a else'
t if-shell -F -t %0 '#{==:#{pane_id},%0}' 'set -g @a target' 'set -g @a active'
t if-shell -F -t %0 '#{&&:#{==:#{cursor_y},0},#{?pane_in_mode,0,1}}' 'send-keys -t %0 -l 1 ; send-keys -t %0 Enter' 'set -g @c refused'
t if-shell -F -t %0 '#{&&:#{==:#{C:1},1},#{==:#{cursor_y},2}}' 'set -g @a yes' 'set -g @a no'
t if-shell -F -t %0 1 'send-keys -t %0 -l a;b' ''
t if-shell -F -t %0 1 'set -g @a 1 ; bogus-cmd ; set -g @b 2' ''
```

**Observed**:

```text
true branch:   exit=0  @a=[1] @b=[2] @c=[]
false branch:  exit=0  @a=[else] @b=[] @c=[3]
-t pane:       @a=[target]
real send:     pane %0 rows: 1|1|  (tty echo, then cat's output: digit and Enter delivered); %1 untouched
#{C:} inside nested &&, against the non-active pane: @a=[yes]
'a;b':         ambiguous command: b, could be: bind-key, break-pane
bogus command: unknown command: bogus-cmd ; exit=1 ; @a=[] @b=[]  (nothing in the list ran)
```

**Answer**: yes. Each branch argument is parsed as a command list, and all its commands run. The condition, including `#{C:}` and `#{cursor_y}`, is expanded against the `-t` pane, not the active pane.

A `;` inside a branch always separates commands, even inside a `send-keys -l` argument. If any command in a branch fails to parse, no command of that branch runs and `tmux` exits 1.

**Fallback**: none. Two notes for file 12:
*   The sanitizer must keep `;` out of `<send>`; the key and ID tokens already do.
*   `Send` should treat a non-zero exit of the `if-shell` call as a refusal. Without that check, a parse failure leaves `@litty_refused` unset and reaches the post-send check as `uncertain`.
