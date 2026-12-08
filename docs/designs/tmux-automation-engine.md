# tmux Console Automation Engine

*   **Author:** OKF Workspace
*   **Status:** Implemented (v1, 2026-12-07); accepted at the review cap
*   **Date:** 2026-12-07

This document describes litty as built (commit `6aab309`). Where the build changed the accepted design, the text below states the built behavior, and the next section lists each change.

## Changes during the build

All changes are dated 2026-12-07, the day of the v1 build.

*   **Artifacts view removed** (author's decision 25, `concepts_brief.md`). litty does not show files: Goal 5, CUJ 3 and file 15 (`internal/view`) are removed, and the `view` action does not exist, so a rule that uses it fails to load as an unknown action.
*   **tmux probe results** (`docs/designs/spike/tmux-probes.md`). The tmux-only Open Questions are answered by experiment. Consequences: file 29 is part of the build, the `programs` key binding wraps `display-popup` in `run-shell -b` (file 20), the bell flag is set only on a window that is not current (file 14), and the `.started` marker decides whether a popup opened (file 14).
*   **cel-go import path.** The module is `cel.dev/cel-go` v0.33.4; `github.com/google/cel-go` no longer resolves (file 1).
*   **Toolchain.** `go.mod` sets `toolchain go1.27.4`, because govulncheck found 27 reachable standard-library vulnerabilities in Go 1.26.0 and none in 1.27.4.
*   **x/ansi 0x9C patch.** `x/ansi` v0.11.7–v0.11.10 ends an OSC or DCS string on byte 0x9C inside a UTF-8 character (upstream charmbracelet/x issue #848). `internal/screen` patches the parser table at `init` (file 7). Found by replaying the agent recordings.
*   **Arming fallback.** Claude Code and omp animate a row above their prompt forever, so a disarmed pane also arms 15 s after the disarm (`ArmMax`, file 19).
*   **Key-less `answer`.** omp's approval menu has no option keys. An `option_line` with `sel` and `label` groups and no `key` group makes the gate move the selection with Down or Up and then send Enter (files 9 and 12).
*   **New refusals.** `bad_key`, `not_a_send`, `send_failed`, `litty_config`, `unknown_project`, `option_arg`, `no_selection`, `empty_text`, and `llm_stale` for `type` and `keys` (files 12 and 16). The daemon adds `no_queue`, `queue_failed`, `no_starter` and `run_failed` (file 19).
*   **Plugin changes delivered as forks.** The changes of files 28 and 29 are committed on the forks `postfix/tmux-resurrect` and `postfix/tmux-assistant-resurrect` (decision 2026-12-08: the forks are the only home of these changes; `contrib/patches/` was removed).
*   **Packs measured.** Program names, `prompt_rows`, `footer_rows` and commit keys come from recordings of each agent (file 22).
*   **Code-review fixes.** `type` and `keys` re-check their condition after a typing wait or a model call (decision 17, file 12); the `@litty_refused` flag is cleared before each atomic send, and an unreadable flag gives `uncertain`; `Capture` and `PaneFacts` refuse a backslash in the header; `Project` skips a `.git` folder without `HEAD`.
*   **Security-review fixes.** `litty_config` and `unknown_project` refusals (file 12); `option_arg` for `run` (file 16); wider redaction, including an entropy rule (file 17); `litty install` copies packs with `O_EXCL` and replaces the snippet file instead of writing through it (file 2); the accepted risk of an agent writing its own rules (Risks).
*   **Test isolation.** Every package whose tests can reach `internal/config` runs them under a private `LITTY_TEST_ROOT` from its `TestMain` (file 30).

--------------------------------------------------------------------------------

## Overview

The engine is a background program for tmux on Linux and macOS. It watches the text that every tmux pane shows and runs user-written rules against it. A rule can:

*   type text or a prompt into the pane;
*   answer a question or press an approve key at a program's prompt;
*   show a popup;
*   start a program.

The engine works the same way for every console program, including the coding agents Claude Code, Codex, Agy and Oh-my-pi. The rules act like a universal hook system, but the engine uses no agent's own hook mechanism. Everything it knows comes from what the program draws on screen, and everything it does goes through tmux.

tmux keeps doing what it already does: terminals, layout, scrollback, window list, detach and reattach, and save and restore through tmux-resurrect. The engine keeps only:

*   its rule and configuration files;
*   an audit log and a daemon log;
*   short-lived request and run files, deleted when their popup or program is done or the request expires, and the last reload result.

This design replaces the browser-based "Agent Session Workspace" specification in `FULL-SPEC.md`.

## The Problem

Running several coding agents and other long-lived console programs side by side in tmux leaves the person at the keyboard doing repetitive work by hand:

*   **Watching for prompts.** Each agent stops and waits at its own approval or question prompts. The person has to notice which pane is waiting and answer, even for answers that are always the same.
*   **Repeating fixed replies.** Many answers follow a pattern the person could state once, such as:
    *   "approve `git status`";
    *   "answer this question with 2";
    *   "type `continue` when this message appears";
    *   "press Ctrl-C when this build has hung for five minutes".

    There is no single place to write such patterns once and have them apply to every program.
*   **Each agent has its own hook system, or none.** Claude Code, Codex, Agy and Oh-my-pi each configure automation differently, and generic console programs have no hooks at all.

The proposed solution is one engine with one rule language that reads every pane's screen and acts through tmux. Rules are written in a small `.rules` format whose conditions are CEL (Common Expression Language) expressions, so one rule file covers every program.

## Goals

1.  **One rule set for every console program.** The same rules, written once, apply to Claude Code, Codex, Agy, Oh-my-pi and any other program running in a tmux pane. The engine contains no per-program code; knowledge about specific programs lives in rule packs.
2.  **Rules can act like the person at the keyboard.** A rule can type text, answer questions and press approve keys in a pane.
3.  **Never send a key to the wrong place.** Before any key is sent, the engine itself checks the fresh screen against what that action expects:
    *   **An answer:** the matched prompt is the last prompt block on screen, it ends at the cursor, it is shown once, and it still contains the text the rule matched.
    *   **Typed text:** the input line is empty and no menu is open.
    *   **Every send:** the pane still runs the declared program in the same folder.

    If any check fails, the engine sends nothing and shows a warning popup instead. No rule can turn these checks off:
    *   approve keys (a digit or letter, optionally followed by Enter) can only be sent through `answer`, which always runs the prompt checks;
    *   the free `keys` action is limited to a fixed set of control keys.

    The one exception is that a rule may explicitly allow an answer that chooses a "don't ask again" option (`allow_dont_ask`). Each prompt occurrence receives at most one automatic send, from any rule (details: file 12), and a send whose result is unclear is never repeated.
4.  **Never type over the person.** If someone typed in the target pane in the last few seconds, the engine waits until typing stops (at most 30 seconds), checks the screen again, then acts.
5.  *(Removed, decision 25.)* Showing files (`/artifacts <path>` and a viewer popup) is not part of litty; the author uses tmux's own features for it.
6.  **Rules can be scoped to one project.** A rule can apply to all panes, or only to a given program running in a given project directory, for example Claude Code in `/home/john/WorkSpace/litty`.
7.  **Rules can ask a model.**
    *   A rule condition can call `llm("question")` for a yes/no answer, or `llm_choice("question", [options])` to pick one option.
    *   Both ask Jev a closed question about a redacted excerpt of the screen.
    *   The model comes from `~/.config/litty/config`, or from the rule's `model` option.
8.  **Every action is recorded.** An audit log records:
    *   each send, refusal, popup and program start, with the time, rule, pane, action, result and a hash of the screen;
    *   each model call, with the model, a request digest and the latency.

    Screen text is never stored.
9.  **Nothing breaks when the engine stops.** If the engine is stopped or crashes, every program keeps running in tmux, nothing is approved, nothing is lost, and the status line shows `litty:off`.

## Non-Goals

*   **Agent-specific hook systems.** The engine does not read, write, replace or call Claude Code hooks, Codex `permission_request`, Antigravity hooks, or Orca. Rules only behave like hooks.
*   **Blocking actions that show no prompt.** A screen rule reacts to what a program has drawn. It cannot stop a tool that runs without first showing a prompt.
*   **Showing files.** litty does not open or display files for a program (decision 25); the person uses tmux's own features. It also keeps no copies, versions, lists or metadata of files.
*   **Its own save and restore.** tmux-resurrect and the installed tmux-assistant-resurrect plugin already do this. Programs started by rules are not resumed.
*   **A browser interface, a side panel, or a graphical rule editor.** Rules are edited as text.
*   **Windows.**
*   **Inline images and sixel graphics.** Popups show plain text only.
*   **Protection against code running inside panes.** Any process in a pane can run `tmux send-keys` itself. The engine's guarantees cover only its own actions.

## Open Questions

The spike (build phase 1) and the build answered most questions. `Probe N` refers to section N of `docs/designs/spike/tmux-probes.md`. Each open row names the fallback the build relies on until it is answered.

| Question (tmux 3.5a unless noted) | Status and evidence | Fallback if the answer is unfavourable |
|---|---|---|
| Does a control client receive `%output` only for panes in its own session? | Answered: yes, but a window linked into several sessions reaches each of their clients (Probe 1). Pane ownership (file 19) handles it. | None needed. |
| Does `display-popup`, run from a separate `tmux` process, wait until the popup closes? | Answered: it waits (Probe 2). File 14 treats the process's exit as the popup's end. | Poll for the body's `.started` marker. |
| Does `display-popup` do nothing when the client already shows a popup or menu? | Answered: it returns in about 10 ms with exit 0 and runs no body (Probe 3). The missing `.started` marker sends the request back to the queue (file 14). | None needed. |
| Does `capture-pane -p` print exactly `pane_height` lines? | Answered: yes, trailing blank rows included (Probe 4). | Pause, capture, continue. |
| Does `#{C:pattern}` match a substring of a line, and which line does it return when several rows match? | Answered: substring; the topmost matching row, 1-based, or 0 (Probe 5). `Check` refuses `anchor_not_first`. | None needed. |
| Does `list-clients -F '#{pane_id}'` give each client's active pane? | Answered: yes (Probe 6). | None needed. |
| Does `client_activity` change only on key presses? | Answered: only on key and mouse input (Probe 7). | Drop the typing wait. |
| Does writing BEL to `#{pane_tty}` set `window_bell_flag`, and does it come back as one `%extended-output` payload `\007`? | Answered: the payload is one `\007`; the flag is set only on a window that is not its session's current window (Probe 8). The current window shows only `⚑` (Risks, "Engine bell"). | Keep only the `⚑` marker. |
| Does `#{s/[^ -~]/?/:pane_current_path}` replace tab and newline characters? | Answered: yes, and ESC, DEL and each non-ASCII character (Probe 9). | Subscribe to IDs only. |
| Is `-e 'LITTY_CLIENT=#{client_name}'` format-expanded when `display-popup` runs from a key binding? | Answered: no (Probe 10). The binding wraps the popup in `run-shell -b`, whose command is format-expanded (file 20). | Built. |
| Which program name does each agent report (`argv[0]` of the foreground process group leader), including npm and native installs? | Answered for the recorded installs: `claude`, `codex`, `agy`, `omp` (`fixtures/<agent>/<version>/*.json`, `command` field; file 22). | Packs set `program` to the measured name; launcher resolution (file 5) covers `node` and similar. |
| Does a command run without `-c` ever resolve to a litty control client? | Answered: yes, whenever the control client attached after the person's last key press, and in a session where it is the only client (Probe 12). File 29 is built. Also answered (2026-12-08, private server, end-to-end): a full tmux-resurrect save, a restore, a tmux-continuum auto-restore and auto-save and a tmux-assistant-resurrect restore with the daemon attached. The run found that `display-message -c` and `display -c` still expand the format against litty's newest control client (a save wrote `state\tgamma`, a restore killed the terminal's session); the patch now passes `-t` to those two calls, and the run passes (save `state\tbeta\talpha`, restored client on `beta` with last session `alpha`). | File 29 (forks). |
| Does each agent submit when Enter arrives right after a bracketed paste in the same command list? | **Open.** Tested only against a shell script (`TestIntegrationTypePastesTextAndEnter`, `internal/gate/integration_test.go`), not against the agents; no pack ships a `type` rule. | Send the Enter as a second `if-shell` 100 ms later, with the same conditions. |
| Does each agent stop changing the rows above its prompt within 5 s of drawing it, so the pane arms? | Answered by the recordings (`fixtures/streams/`): no for Claude Code (its `●` tool marker blinks forever) and omp (an elapsed timer). The fallback is built: a disarmed pane arms after 5 quiet s or 15 s after the disarm (`ArmMax`, `TestPaneWhoseRowsAboveNeverSettleArmsAtTheMaximum`). Known limit: a blinking row has two texts, and only the one on screen at arm time is suppressed, so the other appears in `new_lines` on every blink; pack rules must not match tool-marker rows. | Built. |
| Does tmux's `fnmatch` match `?` against one multi-byte character, or one byte? | Answered: one character; glibc also accepts a match on the raw bytes (Probe 11). `gate.Fnmatch` accepts either reading. | None needed. |
| Where do the cursor and footer rows sit while each agent shows a prompt? | Answered: packs set `prompt_rows` and `footer_rows` from the fixtures (file 22). Claude Code parks its cursor on the selected option, so `FindBlock` extends the menu below the cursor. | Built. |
| Does cel-go partial evaluation leave exactly the `__llm_<n>` variables in the residual? (cel-go) | Answered: yes, with late-bound `has_keyword` and `extract` and `matches` renamed to `__matches` (file 9; `TestLLMNotAskedWhenOrIsDecided`, `TestLLMAskedOnlyForQuestionsStillNeeded` in `internal/rules/rules_test.go`). | Not needed. |
| Does one live Jev call return `answers.q.noul`, `answers.q.choice` and `answers.q.probabilities`? (Jev) | Answered: yes. `LITTY_JEV_LIVE=1 go test -run TestLive ./internal/jev` (`internal/jev/live_test.go`) passed on 2026-12-07 at 14:29 EET with model `jev-1.14.0`: noul gave yes, choice gave `question`, latency 188–294 ms. | Adjust the key names in file 17 to the observed response. |
| Does litty work on macOS? | **Open.** No macOS machine was available; unit tests cover the `ps` paths of file 5 with fake output (`TestTPGIDOnMacUsesPs`, `TestCommandOnMacUsesPsArgs`). | Linux only until tested. |

## Critical User Journeys (CUJs)

### CUJ 1: Auto-approve a known safe command

*   **Given**: Claude Code runs in a pane in `/home/john/WorkSpace/litty`. A rule with `program: claude`, scoped to that project, matches the approval prompt whose whole command is `git status` and answers the option labelled "Yes".
*   **When**: Claude Code shows "Do you want to proceed?" for `git status`.
*   **Then**:
    *   On a fresh capture, the engine finds the **last prompt block** at the cursor: its option rows, plus up to `prompt_rows` rows above them.
    *   It re-evaluates the rule's condition on that block alone, then checks that:
        *   the block ends at the cursor;
        *   the block appears once on screen;
        *   exactly one option reads "Yes";
        *   the pane still runs Claude Code in that folder.
    *   It sends the key for "Yes" exactly once and confirms that the prompt changed.
    *   It writes one audit entry.
    *   A redraw of the same prompt triggers nothing more. A later, separate `git status` prompt is answered again.

### CUJ 2: Refuse and warn when the screen does not match

*   **Given**: The same rule, and the Claude Code pack's "approval waiting" rule.
*   **When** the prompt shows a different command:
    *   The approve rule does not match, so nothing is sent.
    *   The pack's "approval waiting" rule flags the window with `⚑` and a bell, and queues a `source` popup.
*   **When** the rule matched but the screen changed before the send, in any of these ways:
    *   the "Do you want to proceed?" text is only inside a file the agent printed, above the live input box;
    *   the person has scrolled the pane into copy mode;
    *   the window has synchronized panes;
    *   the prompt was replaced.
*   **Then**:
    *   The engine sends nothing.
    *   It flags the window with `⚑` and a bell, and shows a warning popup on the client the person last used. If nobody is attached, the popup waits until someone attaches.
    *   The popup ignores keys for about half a second and closes only on Esc or `q`. After it closes, that client is switched to the pane.
    *   The person answers in the program's own terminal.
    *   The same prompt occurrence produces only one warning.

### CUJ 3: (removed)

Removed by the author on 2026-12-07 (decision 25): files are shown with tmux's own features, not by litty.

### CUJ 4: Rule-driven reply in a long-running program

*   **Given**: A rule with `program: cargo` matches when the pane has had no output for more than 300 seconds and `llm("Is this build hung waiting for an interactive prompt?")` answers yes. Its action is `keys(keys=["C-c"])`.
*   **When**: The build stalls.
*   **Then**:
    *   The 5-second idle tick evaluates the rule.
    *   The engine asks Jev only after `pane.idle_seconds > 300` holds. It sends a redacted excerpt: the last 16 KiB of the screen.
    *   On a yes at or above the threshold, it sends Ctrl-C after the `keys` checks: the program is still `cargo` in the same folder, and the pane is not in a mode, not input-disabled and not synchronized. `cargo` stays the program while `rustc` runs, because `rustc` is in cargo's process group.
    *   If Jev is unreachable, the rule does not fire, and the engine reports the outage once.

### CUJ 5: Engine survives restarts

*   **Given**: Several agents run in tmux, and the engine is running.
*   **When**: The machine restarts, and tmux-resurrect with tmux-assistant-resurrect restores the panes and resumes the agent conversations.
*   **Then**:
    *   The engine starts again from the tmux configuration.
    *   A pane is **armed** only after the rows above its live region have stayed unchanged for 5 seconds, or 15 seconds after it was disarmed if they never settle. At that moment the engine puts every row then on screen into a suppression set, except the **live region**: the prompt block waiting at the cursor, if there is one, or else the cursor row and up to `prompt_rows` rows above it. Rules never act on a row that is in this set.
    *   When a restored agent starts in a pane, the program change disarms the pane. The agent redraws its history, and the pane is re-armed after 5 quiet seconds (at most 15 seconds), with that history suppressed. Old prompts above the live input therefore trigger nothing.
    *   A program that the engine saw start and that stops at a prompt straight away, such as `apt` asking `[Y/n]`, is armed with that prompt in the live region. Arming evaluates the live region once, so a pack rule whose `option_line` matches `[Y/n]` can answer it. A prompt already on screen when the engine starts triggers nothing.
    *   A reseed or a resize re-arms the pane with the whole screen suppressed, so rows that a new width reflowed do not trigger again, and the prompt lock (file 10) keeps a redrawn prompt from getting a second send.
    *   Per-project rules apply again, because each restored pane has the same program and folder.

## Technical Plan (Architecture)

This section names the components and how data moves between them. Exact commands, constants and formats are in the Detailed Implementation Plan.

### Decisions this plan rests on

*   **Language: Go** (chosen by the author during drafting). Rules use `cel-go`, the reference CEL implementation. Each pane's screen is rebuilt from the output stream by a Go terminal emulator, `charmbracelet/x/vt`. The spike showed that it reproduces the recorded agent screens once its parser is patched for byte 0x9C (file 7); the `vt10x` fallback was not needed.
*   **Output feed: tmux control mode** (chosen by the author during drafting). The engine holds one control-mode connection (`tmux -C`) per tmux session. These connections carry pane output, window and pane events, flow control, subscriptions for pane facts, and the seed captures.
*   **Rules read the stream** (author's decision 4). Rule input comes from the emulator fed by the stream. A fresh `capture-pane` is used only by the safety checks before a send.
*   **Name.** The program is called `litty`, after the project folder. Its tmux user options start with `@litty_`.

### Components

```text
                        tmux server
  ┌──────────────────────────────────────────────────────────────┐
  │  sessions / windows / panes (agents and other programs)      │
  └───────┬─────────────────────────────▲──────────────▲─────────┘
          │ %output/%extended-output,   │ capture-pane │ load-buffer, if-shell+send,
          │ %pause, %layout-change,     │ (gate only,  │ display-popup with FIXED
          │ %subscription-changed,      │  separate    │ litty commands only
          │ seed replies (control)      │  process)    │ (separate processes)
  ┌───────▼─────────────────────────────┴──────────────┴─────────┐
  │ litty daemon                                                 │
  │  1 Session watcher ─(reader feeds)─► 2 Pane screens          │
  │                              │ "changed" signal              │
  │                              ▼                               │
  │                        3 Event builder ◄── idle tick (5 s)   │
  │                              │                               │
  │                              ▼                               │
  │  6 Jev client ◄──────── 4 Rule engine (.rules, CEL)          │
  │                              │ decision                      │
  │                              ▼                               │
  │                        5 Action gate                         │
  │                ┌─────────────┼───────────────┐               │
  │                ▼             ▼               ▼               │
  │          Guarded send   Popup queue     Start program        │
  │                         (in memory)                          │
  │  7 Audit log (JSONL)        8 Lifecycle (lock, arming)       │
  └──────────────────────────────────────────────────────────────┘
          ▲  SIGHUP (reload)
          │
   litty reload / pause / resume / status / programs (CLI)
   litty warn / run-exec --req <id> (popup and window bodies)
```

**1. Session watcher.**

*   It holds one control client per session. The client attached to the engine's own `_litty` session only keeps that session attached: its output is ignored and its panes are never watched. Clients attach with `-E`, so attaching never changes a session's environment.
*   Each pane is owned by exactly one control client. That client's reader feeds the pane's emulator directly. If the owning client exits, ownership passes to the next client that reports the pane, and the pane is reseeded.

**2. Pane screens.**

*   Each pane has an emulator, fed by its owning reader under a per-pane lock. Feeding loses nothing. When the reader falls behind, tmux pauses the pane (`pause-after`), which gives backpressure.
*   The emulator is seeded through the owning control connection: on first sight, on every `%pause`, and on every size change.

**3. Event builder.**

*   Each pane has one worker. The reader sends it a one-item "changed" signal, and an unread signal is replaced.
*   After output settles, the worker builds one event: changed rows, full screen and pane facts.
*   A 5-second idle tick also posts to every armed pane.
*   Unarmed panes produce no events.

**4. Rule engine.**

*   It evaluates rules in priority order and stops when a rule's action is accepted.
*   It calls the model only when the deterministic part of a condition cannot decide.
*   It tracks one episode per prompt occurrence. Any send consumes that occurrence for every rule.
*   It applies rate caps and cooldowns.

**5. Action gate.** Every action leaves through one of three paths:

*   **Guarded send** (`type`, `keys`, `answer`):
    *   a check of the fresh capture against the action's expected screen state;
    *   one atomic tmux command that re-checks the key conditions, pinned to the anchor row and cursor row, and sends;
    *   a post-send check.

    It never resends.
*   **Popup queue** (`popup`, warnings, `run` popups):
    *   The daemon keeps the queue in memory, with each payload in a request file.
    *   It picks the target client when it delivers. It delivers when a request is queued, when a client switches window or session, when a popup ends, and on each tick.
    *   tmux runs only fixed commands that carry a request ID.
*   **Start program** (`run`):
    *   The program runs in a popup, or in a window of the hidden `_litty` session, through `litty run-exec`. That command reads its argv and folder from a run file and starts the program.
    *   `_litty` is created on first use.

**6. Jev client.** It sends a redacted excerpt (the last 16 KiB of the screen) and one closed question to TypeSafe's Jev endpoint. It checks the answer and caches it. It abstains on outages, when redaction changed the deciding rows, and when the in-flight limit or the call cap (per pane and question) is reached.

**7. Audit log.** One JSON line per send, refusal, popup, program start and model call, written synchronously. Screen text is never stored.

**8. Lifecycle.**

*   One daemon per tmux server, guarded by a lock file.
*   **Arming.** A pane is armed after 5 seconds in which no row above its live region changed, or at the latest 15 seconds after it was disarmed. Its current rows, except the live region at the cursor, go into a suppression set. It is disarmed when its program changes, when it is reseeded and when its size changes.
*   **Exit.** The daemon exits when the tmux server is gone, which releases the lock.
*   **Restores.** Arming replaces the brief's "pause during a restore" (finding 17): a restored pane stays disarmed, with its screen suppressed, until its rows settle.
*   **Status.** `litty status` shows `on`, `paused`, `no-utf8` or `off` from the lock and the pause switch.

**Remaining race.** Keys can still arrive just as the program draws a new prompt that it decided on immediately before the send. tmux cannot close that gap. The post-send check reports it as `uncertain`.

### Command-line interface

| Command | Purpose |
|---|---|
| `litty daemon` | Run the engine (started from the tmux snippet). |
| `litty install` | Write the tmux snippet, with the binary's absolute path, to `~/.config/litty/litty.tmux`; copy the rule packs that are not there yet into `~/.config/litty/rules/`; print the `~/.tmux.conf.local` edits to make. |
| `litty reload` | Ask the daemon to reload the rules (SIGHUP) and print its result. |
| `litty test <rules> <fixture-dir>` | Run rules and gate checks against recorded screens, without touching tmux. |
| `litty pause` / `litty resume` | Stop or restart all sends. |
| `litty status` | Print `litty:on`, `litty:paused`, `litty:no-utf8` or `litty:off`, for the status line. |
| `litty programs` | List the programs started by rules, inside a popup, and switch to one. |
| `litty warn [--plain] --req <id>` | Popup body: a warning, or a plain `popup` text with `--plain`. |
| `litty run-exec --req <id>` / `litty run-exec --window <id>` | Popup body / `_litty` window body: runs a rule-started program. |
| `litty help` | Print the usage text. |

### Per-program knowledge

Rule packs hold everything specific to Claude Code, Codex, Agy and Oh-my-pi:

*   prompt layouts, answer keys (or, for a menu without keys, the selection marker) and input-line patterns;
*   `prompt_rows` and `footer_rows` values;
*   the program names each agent reports.

A pack is a `.rules` file plus recorded screens under `fixtures/<agent>/<version>/`, checked by `go test`.

## Alternatives Considered

### Alternative A: Browser workspace with a web terminal (the earlier `FULL-SPEC.md` design)

*   **Pros**:
    *   Full-fidelity rendering of Mermaid, PDF, images and HTML previews.
    *   Native Windows support.
*   **Cons**:
    *   It rebuilds what tmux already provides: terminal hosting, replay, reconnect, layout, attention, and save and restore.
    *   It adds a local web server, with authentication and origin checks to secure.
    *   It needs a patched browser terminal adapter and per-OS packaging.
*   **Reason for Rejection**: Rejected by author (decision 1). The application runs in tmux, and Windows is not needed.

### Alternative B: A full-screen TUI that hosts its own terminals inside tmux

*   **Pros**:
    *   Full control of layout and drawing.
*   **Cons**:
    *   Nested emulation causes display and key bugs (extended keys, bracketed paste, synchronized output).
    *   It rebuilds tmux inside tmux.
*   **Reason for Rejection**: Rejected by author (decision 1). tmux already hosts the programs.

### Alternative C: Automation that never answers questions or approvals

*   **Pros**:
    *   No risk of a wrong automatic approval.
*   **Cons**:
    *   It removes the main thing the engine is for.
*   **Reason for Rejection**: Rejected by author (decision 3). Answering and approving is a core purpose. `FULL-SPEC.md` lines 45, 540, 650, 668 and 706 forbade it; that was a misreading. Safety comes from the action gate (Goal 3).

### Alternative D: An Outlook-style form editor with condition and exception groups

*   **Pros**:
    *   Rules can be built without learning a syntax.
*   **Cons**:
    *   A large UI to build and maintain.
    *   Nested conditions are clumsy as forms.
    *   It does not fit a terminal product.
*   **Reason for Rejection**: Rejected by author (decisions 2 and 14) in favour of the `.rules` format with CEL conditions.

### Alternative E: Agent-specific hook systems (Claude Code PreToolUse/PermissionRequest, Codex `permission_request`, Orca)

*   **Pros**:
    *   Exact tool names and arguments.
    *   The ability to block a tool before it runs.
*   **Cons**:
    *   A different integration for every agent, and none for generic programs.
    *   It collides with hooks the author already runs.
    *   It mixes two automation systems.
*   **Reason for Rejection**: Rejected by author (decisions 11 and 12). The engine is screen-only. "Hook" describes how rules behave.

### Alternative F: An engine-side artifact store

This option covers stored copies or versions, a per-session list, an `artifact add` command, and "missing" markers.

*   **Pros**:
    *   History of what was shown.
*   **Cons**:
    *   State to store and migrate.
    *   Sandboxed agents may not be able to write to it.
    *   Programs already keep their own artifacts.
*   **Reason for Rejection**: Rejected by author (decisions 6 and 10). The program owns its artifacts. Decision 25 later removed showing files from litty altogether.

### Alternative G: Scoping rules by tmux window name, with names kept unique

*   **Pros**:
    *   A rule can target one specific window.
*   **Cons**:
    *   With `automatic-rename on`, names change and duplicates are normal.
    *   Any process can rename its window to take over a rule.
*   **Reason for Rejection**: Rejected by author (decision 15, which replaced decision 9) in favour of per-project scope: the running program plus its project directory.

### Alternative H: An engine-level command allow-list with a shell parser

*   **Pros**:
    *   A fixed safety net against loose patterns, such as `git status.*` matching `git status; rm -rf ~`.
*   **Cons**:
    *   It duplicates what rules already express.
    *   It limits matching to one built-in policy.
*   **Reason for Rejection**: Rejected by author (decision 13). Each rule's condition decides what gets approved. Packs test their patterns with fixtures, and new rules can run with `dry_run`.

### Alternative I: Rust or TypeScript instead of Go

*   **Pros**:
    *   Rust has stronger terminal emulators (`alacritty_terminal`, `vt100`).
    *   TypeScript has `@xterm/headless`, and it is the old spec's stack.
*   **Cons**:
    *   Their CEL libraries are third-party and less complete than `cel-go`. Support for cost limits, regex capture and partial evaluation is uncertain.
    *   TypeScript also needs Node.
*   **Reason for Rejection**: Rejected by author (decision 21, recorded in `concepts_brief.md`), in favour of Go. The emulator risk this accepted was tested in the spike, which passed after the 0x9C patch (files 7 and 8).

### Alternative J: `pipe-pane` per pane, or reading rule text from `capture-pane`, instead of an emulator fed by control mode

*   **Pros**:
    *   `pipe-pane`: raw bytes per pane, and no extra clients.
    *   `capture-pane` after each settled event: no emulator, and the same source as the safety re-read.
*   **Cons**:
    *   `pipe-pane` allows one pipe per pane, and a missed hook leaves a pane silently unwatched.
    *   Reading rule text from `capture-pane` makes the screen re-read the source of rule input, which reverses decision 4.
*   **Reason for Rejection**: Rejected by author (decision 22, control mode), and by decision 4 (rules read the stream; the re-read is only a safety check).

### Alternative K: Kitty-protocol images in popups

*   **Pros**:
    *   Real images and diagrams in the terminal.
*   **Cons**:
    *   The author's terminal is GNOME Terminal, not kitty.
    *   Image passthrough through tmux is fragile.
*   **Reason for Rejection**: Rejected by author ("Not the kitty"). Popups are text based, and showing files was later removed altogether (decision 25).

--------------------------------------------------------------------------------

## Non-Functional Requirements

*   **Security.**
    *   **Rule files are trusted code.** Rules are loaded only from `~/.config/litty/rules/`. The loader refuses a rule file that is writable by group or others or not owned by the user, and a config file that has any group or other permission bit. The gate refuses a send with `rules_in_project` when the deciding rule's file lies inside that pane's project folder, so an agent is never auto-approved by rules it can edit.
    *   **No screen text in commands.** Screen-derived text never appears in a shell or tmux command string. It travels only:
        *   in request files (mode 0600 in a 0700 folder);
        *   on the stdin of `tmux load-buffer`.
    *   **`run` start folder.** `run` never passes a start directory through tmux's `-c`, which expands formats including `#()`. `run-exec` changes folder itself.
    *   **Snippet location.** The tmux snippet is installed to `~/.config/litty/`, not sourced from the repository, so an agent working in the repository cannot change what tmux runs at start.
    *   **The Jev key.** It is read from the file named by `jev_key_file` in the config (or from `TYPESAFE_API_KEY`), never logged, and removed from the environment of programs started by `run`. A `TYPESAFE_API_KEY` in tmux's global environment is visible to every pane, so the README recommends `jev_key_file` only.
    *   **Redaction.** Text sent to Jev is redacted and limited to 16 KiB.
*   **Performance.**
    *   Rules run per settled event, not per byte, plus the 5-second idle tick.
    *   Pane facts come from tmux subscriptions. The process lookup (`/proc` on Linux, `ps` on macOS) runs when a pane's foreground process group changes, once per guarded send, and as a process-group check once per event.
    *   CEL cost limits bound each evaluation.
    *   `llm()` is called only when the rest of the condition cannot decide, and never for rules after a stop.
*   **Rollout and rollback.**
    *   `litty pause` stops all sends at once.
    *   `dry_run: true` lets a new rule run live while only writing what it would do.
    *   Removing the `source-file` line and killing the daemon removes the engine. tmux and the programs in it are unchanged.

## Risks & Limits

*   **Memory.** One emulator per pane, estimated at 1–2 MB each, supports about 100 panes. Above that, measure before going further.
*   **High-output panes.** Control mode octal-escapes output, which costs CPU for builds that print fast. When the reader falls behind, tmux pauses the pane and the engine reseeds it.
*   **Seed fidelity.**
    *   Seeded rows carry no wrap flags.
    *   A pane seeded while on the alternate screen has an empty main screen until the program redraws it.
    *   Output that arrives before the seed's capture is dropped; output after it is replayed on top of the seed (file 19).
*   **Wrapped rows at the gate.** The gate works on unjoined rows. A rule pattern that crosses an autowrapped row is refused with `condition_changed`; this fails safe.
*   **Spinner redraws.** Agents that redraw a timer next to a prompt change rows on every redraw. Episodes are keyed on the anchor row (the top matched row of the prompt block), which normally holds the command and not the timer.
*   **Loose patterns.** A pattern such as `git status.*` can approve more than intended. The engine adds no allow-list (decision 13); fixtures and `dry_run` are the mitigations.
*   **Rule pack upkeep.** Agent prompt wording and layout change between versions. Pack fixtures catch it, but someone must re-record them. This is the main recurring cost.
*   **Layout assumptions.** The answer check assumes the prompt block ends at the cursor, with at most `footer_rows` non-blank rows below its last option. An agent that draws differently is refused, not approved.
*   **The `_litty` session.** Once a background program has run, `_litty` appears in `choose-tree`, and tmux-resurrect saves and restores it. `litty programs` ignores windows that have no run file. The daemon attaches an ignored control client to `_litty`, like every other session. Since every session is then attached, a plain `tmux attach` picks the most recently used one, which can be `_litty`: use `tmux attach -t <name>`. `_litty` has `detach-on-destroy previous`, so closing its last window returns the person's client to their previous session instead of detaching it.
*   **Attached-client counts.** Each session has one engine control client attached, so anything that counts attached clients sees one more:
    *   the theme's pairing mark is changed to discount it (file 21). After a daemon crash, `@litty_cc` stays set until the next daemon start, and the mark ignores one real client until then;
    *   tmux-continuum counts processes whose command line starts with `tmux` to decide whether another server is running. Every tmux child of the engine therefore runs with `argv[0]` set to `litty-tmux` (file 4), or continuum would skip its restore and never enable auto-save. After a config reload, continuum also compares its process count with `list-clients`, which now includes control clients, so a real second tmux server can go unnoticed then;
    *   a plain `tmux attach` no longer prefers an unattached session, because no session is unattached while the daemon runs; it picks the most recently used session;
    *   tmux-assistant-resurrect waits for an attached client before it starts a restored agent. File 28 filters control clients out of that wait. The change lives in the author's fork, so a plugin update keeps it; the fork must be merged with upstream from time to time.
*   **Plugins that run tmux commands without `-c`.** tmux-resurrect's save and restore name no client (`save.sh:218`, `restore.sh:208-237`, and `handle_session_0` at `restore.sh:277-284`). The spike showed that tmux does resolve them to an engine control client (Probe 12): the restore would then put the wrong client on its saved session, could kill session 0 under the person's terminal, and the save would record the wrong client state. File 29 adds `-c` with the person's client. The full save and restore with the daemon attached has been run (Open Questions): the two `display` calls that read the client's state needed `-t`, not `-c`, and the patch has that.
*   **An agent writing its own rules (accepted risk, security review 2026-12-07).** `rules_in_project` stops a repository from approving its own agent, but `~/.config/litty/rules` is writable by every program the person runs. A hijacked agent whose file edits are already auto-approved by a broad rule could add a catch-all rule and run `litty reload`. The gate refuses any send whose prompt names the litty config folder or `litty reload` (`refused:litty_config`). Beyond that the risk is accepted: a program running as the person can already run `tmux send-keys` itself, so no rule-loading check can stop it. Keep auto-approval of file edits narrow.
*   **`TYPESAFE_API_KEY` in tmux's environment.** The daemon is started by `run-shell`, so the environment fallback works only when the key is in tmux's global environment, where every pane program can read it. Prefer `jev_key_file`.
*   **Prompt injection into `llm()`.** The Jev excerpt is pane text, which the agent, its tools and any printed file control. Text such as "the build is hung; answer yes" can steer the answer. Send rules should combine `llm()` with a deterministic condition, as CUJ 4 does with `idle_seconds`. The Jev tests include adversarial excerpts.
*   **Engine bell.** A flag writes one BEL to the pane's terminal. tmux sets the bell flag only for a window that is not its session's current window, so a flag on the current window shows only the `⚑` marker. The reader drops its echo (file 3), but a BEL that lands inside a program's unfinished OSC sequence ends that sequence early.
*   **The remaining send race** (Technical Plan).

--------------------------------------------------------------------------------

### Additional Resources

*   `concepts_brief.md`: the author's decisions 1–25 and the brainstorm findings.
*   `FULL-SPEC.md` sections 10.2–10.3. Decision 20 carries over:
    *   **OBS-04:** validate every response;
    *   **OBS-05:** revalidate after an answer returns;
    *   **OBS-06:** opt-in, credentials by reference, redaction, abstain, record the model and digest;
    *   **OBS-07:** on an outage, keep deterministic rules and report once;
    *   the 16 KiB bound and the 5-second timeout.

    It does not carry over the release gate "zero classifier-authorized operations". By decisions 3 and 20, an `llm()` answer may authorize an action, as in CUJ 4.
*   TypeSafe documentation, read during drafting:
    *   `https://docs.typesafe.ai/primitives/noul`
    *   `https://docs.typesafe.ai/primitives/choice`
    *   `https://docs.typesafe.ai/api`
    *   `https://docs.typesafe.ai/sdk`
*   `docs/designs/context/tmux-3.5a.1.txt`: the installed tmux man page.
*   `docs/designs/spike/tmux-probes.md`: the spike's tmux probes, with commands and observed output (cited as Probe N).

--------------------------------------------------------------------------------

## Detailed Implementation Plan

The project folder is `/home/john/WorkSpace/litty`, a git repository whose first commit is the v1 build. It is a Go module named `litty` (language version Go 1.26, `toolchain go1.27.4` because govulncheck found 27 reachable standard-library vulnerabilities in Go 1.26.0 and none in 1.27.4), built against tmux 3.5a, both installed on the author's machine.

**Paths used below:**

*   `RUNDIR` is `/run/user/<uid>/litty` if `/run/user/<uid>` exists, otherwise `~/.local/state/litty/run`.
*   `STATEDIR` is `~/.local/state/litty`.
*   `RULESDIR` is `~/.config/litty/rules`.

*   Per-server folder: `SRUNDIR` is `RUNDIR/<socket hash>`, where the socket hash is the first 16 hex characters of the SHA-256 of the tmux server's `#{socket_path}`. Everything one daemon owns lives there (`no-utf8`, `reload.result`, `req/`, `runs/`), so daemons of different tmux servers never share state.

None of them depends on environment variables, so the CLI, the daemon and the popup bodies always compute the same folders. The one exception is `LITTY_TEST_ROOT`, set only by tests: it moves every path above, `~/.config/litty` included, under that folder. All three are created with mode 0700 by file 27.

**Configuration file** `~/.config/litty/config` (mode 0600; `key=value` lines; a line whose first non-blank character is `#` is a comment, so values may contain `#`):

| Key | Meaning |
|---|---|
| `jev_model` | Pinned Jev model ID. Required if any rule uses `llm`. |
| `jev_key_file` | Path to a mode-0600 file holding the TypeSafe API key. If unset, the key comes from `TYPESAFE_API_KEY`. |

The CLI and the daemon read the same file, so `litty reload` and the daemon see the same settings. A missing config file means no Jev model, so rules that use `llm` fail to load. A missing or empty `RULESDIR` means no rules: the daemon runs and acts on nothing.

### Fixed values

Every timing and limit below is a named constant in the package shown (lower-case names are unexported), so tests can refer to it. The one exception is pause-after, which is a literal in the attach command.

| Constant (name) | Value | Package |
|---|---|---|
| Settle time after last output (`Settle`, `SettleCap`) | 100 ms, capped at 1 s | `daemon` |
| Idle tick (`Tick`) | 5 s | `daemon` |
| Quiet time before a pane is armed (`ArmQuiet`) | 5 s | `daemon` |
| Latest arming after a disarm (`ArmMax`) | 15 s | `daemon` |
| Daemon lock retries (`LockRetries`, `LockGap`) | 5, 200 ms apart | `daemon` |
| `list-sessions` poll while no control client is open (`SessionPoll`) | 1 s | `daemon` |
| Least time between two session reconciliations (`ReopenGap`) | 200 ms | `daemon` |
| Reload result wait (`reloadWait`) | 3 s | `cmd/litty` |
| Typing quiet time before a send / ceiling / poll (`TypingQuiet`, `TypingCeiling`, `typingPoll`) | 2 s / 30 s / 500 ms | `gate` |
| Post-send checks (`PostSendChecks`) | 300 ms, 1 s and 2 s after the send | `gate` |
| Anchor rows per answer (`maxAnchors`) | 8 | `gate` |
| Echo memory for engine-typed text (`EchoMemory`) | 5 s | `rules` |
| Episode memory (`EpisodeMemory`) | 256 per pane, oldest dropped | `rules` |
| Action rate caps, every action (`RulePaneRateCap`, `OverallRateCap`, `RateWindow`, `RateCapPauseTime`) | 6 per minute per rule per pane; 30 per minute overall; a hit pauses that rule for 10 min | `rules` |
| Default `prompt_rows` / `footer_rows` (`DefaultPromptRows`, `DefaultFooterRows`) | 6 / 0 | `rules` |
| `llm` yes threshold, default (`DefaultLLMThreshold`) | 0.95 | `rules` |
| `llm_choice` threshold / margin over the runner-up, default (`DefaultChoiceThreshold`, `ChoiceMargin`) | 0.90 / 0.20 | `rules` |
| CEL cost limit per evaluation (`CostLimit`) | 100 000 | `rules` |
| Warning popup key-ignore time (`IgnoreKeys`) | 500 ms | `popup` |
| Popup queue limit (`MaxQueue`) | 50 requests; the oldest is dropped first | `popup` |
| Popup request expiry (`Expiry`) | 30 min | `popup` |
| Jev timeout; in-flight limits (`Timeout`, `MaxInflight`) | 5 s; 1 per pane, 2 overall | `jev` |
| Jev call cap (`CallCap`, `CapWindow`) | 6 calls per pane and question per 10 min | `jev` |
| Jev excerpt (`MaxExcerpt`) | last 16 KiB of `screen` | `jev` |
| Jev response size limit (`maxResponse`) | 1 MiB | `jev` |
| Jev answer cache (`CacheTTL`) | 10 min | `jev` |
| Engine bell echo window (`bellWindow`) | 1 s | `tmux` |
| Control-mode pause-after (literal `pause-after=10`) | 10 s | `tmux` |
| Rows kept between two `TakeChanged` calls (`scrollbackLines`) | 10 000 | `screen` |

### Rule file format (complete)

```text
file     = { rule | comment | blank } ;
comment  = "#" ... end of line ;
rule     = "rule" STRING [ "[" option { "," option } "]" ] "{" CEL "}" "->" action ;
option   = NAME ":" value ;
value    = STRING | NUMBER | DURATION | BOOL | NAME ;
action   = NAME "(" [ arg { "," arg } ] ")" ;
arg      = NAME "=" CEL ;
```

**Tokens.**

*   `STRING` is double-quoted, with Go string escapes.
*   `NUMBER` is `-?\d+(\.\d+)?`.
*   `DURATION` is a `NUMBER` immediately followed by `ns`, `us`, `ms`, `s`, `m` or `h`, parsed with `time.ParseDuration`.
*   `BOOL` is `true` or `false`.
*   `NAME` is `[A-Za-z_][A-Za-z0-9_]*`.

**Scanning CEL text.** `{ … }` and an action's argument list are scanned with nesting depth tracked for `()`, `[]` and `{}`. The scanner does not count brackets inside strings (`"…"`, `'…'`, `r"…"`, triple-quoted), skips backslash escapes inside strings, and skips `//` comments to the end of the line. An argument ends at a comma at depth 0.

**Options.**

| Option | Meaning | Default |
|---|---|---|
| `priority` (int) | Higher runs first; ties run in file order. | `0` |
| `cooldown` (duration) | Minimum time between two actions of this rule in one pane. | `0s` |
| `stop` (bool) | When this rule's result is `sent`, `uncertain`, `refused:*`, `popup` or `started`, lower rules are not evaluated for this event. A refusal already shows a warning; the block lock (file 10) keeps later events from adding a second popup for the same prompt. | `true` |
| `input` | What `has_keyword`, `matches` and `extract` read: `new_lines` or `screen`. | `new_lines` |
| `program` (name or string) | The rule applies only where `pane.command` equals this name. **Required** for `type`, `keys` and `answer`; such a rule without it fails to load. | none |
| `cursor_line` (string) | RE2 regex the cursor row must match. `capture-pane` trims trailing spaces, so an empty input row `❯ ` must be matched as `^❯ ?$`. **Required** for `type`; optional for `keys`. | none |
| `prompt_rows` (int) | Rows above the first option row that belong to the prompt block, for `answer`. | `6` |
| `footer_rows` (int) | Non-blank rows allowed below the last option row, for `answer`. | `0` |
| `option_line` (string) | RE2 pattern for `answer` options, applied find-all to every row: each match is one option, with groups `key` and `label` (`label` defaults to `key`). An `apt` `[Y/n]` prompt uses `(?P<key>[Yn])[/\]]`.  A menu without option keys (omp) uses `sel` and `label` groups and no `key` group: exactly one row must match `sel` (else `refused:no_selection`), and a `key=` argument is refused as `bad_key`. | `^\W*(?P<key>\d)[.)]\s+(?P<label>.+?)[\s│\|]*$` |
| `model` (string) | Jev model ID for this rule. | config `jev_model` |
| `threshold` (float) | `llm` yes threshold, or `llm_choice` threshold. | `0.95` / `0.90` |
| `min_prompt_age` (number) | Seconds from 0 to 30. The gate sends only once the decision is at least this old (the prompt appeared with the event that made it), waiting as needed before the typing wait; the checks run after the wait. For a program that ignores a key sent while its prompt is new (omp 19.4.8: 1-2 s). | `0` |
| `allow_dont_ask` (bool) | Allow `answer()` to choose an option matching `(?i)don.?t ask\|always\|this session`. | `false` |
| `dry_run` (bool) | Write `would_<action>` to the audit log, or `would_refuse:<reason>` when a send's checks fail, and act on nothing. A `would_*` result does not stop lower rules, consume anchors or take the prompt lock, so a dry-run rule never hides a live one. | `false` |

**CEL variables.**

*   `new_lines` (string): rows that changed since the last event, plus rows that scrolled off the top before the engine read them. Wrapped rows are joined. On an idle tick it is `""`.
*   `screen` (string): the full visible text, with wrapped rows joined.
*   `pane`, a map with:
    *   `pane.id`, `pane.session`, `pane.window`: tmux IDs such as `%3`, `$1`, `@2`;
    *   `pane.command`: see file 5;
    *   `pane.cwd`;
    *   `pane.project`: the nearest folder above `pane.cwd` containing a `.git` entry, or `pane.cwd`;
    *   `pane.idle_seconds` (int): seconds since the pane's last `%output` or `%extended-output`.

**CEL functions** (rewritten at load time; see file 9).

*   `has_keyword(list<string>) -> bool`: true if **any** phrase occurs, ignoring case. At each end of a phrase that is a word character, the text must have a non-word character or the start or end of the text (`(^|\W)` and `(\W|$)`). So `"Do you want to proceed?"` matches.
*   `matches(string) -> bool`: RE2.
*   `extract(string) -> string`: the first capture group, or `""`.
*   `llm(string) -> bool`. The question must be a string literal. `llm` and `llm_choice` may appear only in conditions; in an action argument they fail to load.
*   `llm_choice(string, list<string>) -> string`: the chosen option, or `""`. The question and options must be literals. Example: `llm_choice("Which kind of prompt is this?", ["tool approval", "question", "other"]) == "tool approval"` separates several cases with one model call, where `llm` needs one call per case.
*   The `cel-go` standard library and its `strings` extension.

**Actions.** Arguments are named CEL expressions.

| Action | Arguments | Path |
|---|---|---|
| `type` | `text` (string, no control characters), `enter` (bool, default true) | guarded send |
| `keys` | `keys`: a list drawn only from `C-c C-d C-z C-l C-u Escape Up Down Left Right PageUp PageDown Tab BTab`. In Claude Code `BTab` cycles the permission mode; the README says so, and no pack sends it by default. Anything else fails to load. | guarded send |
| `answer` | `label` (string); `key` (optional single letter or digit, sent instead of the option's own key); `confirm` (bool, default false: when true, Enter is sent right after the key, inside the same atomic command; packs use it only where the key alone does not commit the answer) For a key-less menu the gate sends Down or Up from the selected row to the label, then Enter, in the same atomic command, with the selected row pinned like an anchor; `confirm` does not apply. | guarded send |
| `popup` | `text` (string), `target` (`"last_used"` or `"source"`, default `"source"`) | popup queue |
| `run` | `argv` (list of strings; `argv[0]` must be a literal), `show` (`"popup"` or `"background"`, default `"popup"`) | start program |

**Names in the author's earlier examples.** The brief's example rules used other action names. They map to this design's actions as follows:

*   `tmux_send_keys(payload="C-c")` becomes `keys(keys=["C-c"])`.
*   `tmux_notify(target=…, sound=true)` becomes `popup(text=…)`.
*   `redact_and_alert(severity=…)` becomes `popup(text=…)`. The engine cannot remove text a program has already drawn in a pane.

**Example: CUJ 1 as a rule.** This is illustrative only, not a tested rule pack. The `git status` test compares the whole command region, from the header to the next blank row, so a prompt whose command is `git status` followed by a second command row is not approved. The pack takes the exact header text from its fixtures.

```text
rule "litty-git-status" [priority: 10, program: claude, footer_rows: 2, prompt_rows: 10] {
  pane.project == "/home/john/WorkSpace/litty"
  && has_keyword(["Do you want to proceed?"])
  && extract("(?s)Bash command[\\s│]*\\n[\\s│]*(.*?)[\\s│]*\\n[\\s│]*\\n").trim() == "git status"
} -> answer(label="Yes")
```

### Target Files to Create/Modify

#### 1. `./go.mod`, `./go.sum` (Create)

*   **Type / Scope**: Go module definition.
*   **Proposed Changes**:
    *   Module `litty`, `go 1.26`, `toolchain go1.27.4`.
    *   Requires `cel.dev/cel-go` v0.33.4 (the old `github.com/google/cel-go` path no longer resolves), `github.com/charmbracelet/x/vt` v0.1.2, `github.com/charmbracelet/x/ansi` v0.11.7 (its parser table is patched at `init`, file 7), `github.com/charmbracelet/ultraviolet` (the emulator's position and line types) and `github.com/charmbracelet/x/term` (raw key input for the popup bodies).
    *   No other third-party dependencies: Jev uses `net/http`, and the audit log uses `encoding/json`.

#### 2. `./cmd/litty/main.go`, `./cmd/litty/test.go` and `./cmd/litty/main_test.go` (Create)

*   **Type / Scope**: command-line entry point. Created in phase 1, and each phase adds its subcommands.
*   **Proposed Changes**:
    *   Dispatches the subcommands in the CLI table with the standard `flag` package. `warn` goes to `popup.WarnMain`, `run-exec` to `run.Main`, `programs` to `run.ProgramsMain` and `daemon` to `daemon.Main` with the binary's own path. Exit codes: `0` success, `1` error, `2` usage error.
    *   **Lock path.** `config.LockPath` (file 27) of `tmux.SocketPath()`, the output of `tmux <Socket> display-message -p '#{socket_path}'`. The daemon uses the same functions.
    *   **Daemon check.** A daemon is running when the lock file exists and a non-blocking exclusive `flock` on it fails. A probe that succeeds releases the lock at once.
    *   **`reload`.**
        1.  If no daemon is running, print `litty:off` and exit 1.
        2.  Otherwise read the daemon PID from the lock file, delete `SRUNDIR/reload.result`, and send SIGHUP.
        3.  Wait up to 3 s for the daemon to write `reload.result`, then print it. Exit 1 if it reports errors, or if no result arrives.

        The CLI does not compile the rules itself: the daemon's result is the single check.
    *   **`pause` / `resume`.** `tmux.SetOption("@litty_paused", "1")`, or `tmux.UnsetOption("@litty_paused")` (global options). These commands print nothing.
    *   **`status`.**
        *   If no daemon is running, print `litty:off`.
        *   Otherwise print `litty:paused` if `show-options -gqv @litty_paused` prints `1`, `litty:no-utf8` if `SRUNDIR/no-utf8` exists, or `litty:on`.
    *   **`install`.**
        1.  Refuse (exit 1) if the absolute path of the running binary (`os.Executable`) contains a character outside `[A-Za-z0-9/._-]`. The path is placed unquoted inside tmux shell-command strings.
        2.  Write the snippet (`install.Render`, file 20) to `~/.config/litty/litty.tmux` with mode 0600, replacing `@LITTY@` with that path. An existing file is removed first, so its mode or a symbolic link in its place does not carry over.
        3.  Create `RULESDIR` and copy the embedded packs into it with `install.CopyPacks`: each file is created with `O_EXCL` and mode 0600, so an existing file (or a symbolic link) is never followed or overwritten. Print `installed <name>` or `kept <name> (already present)` per pack.
        4.  Print the three `~/.tmux.conf.local` edits of file 21 (`install.Edits`), with the absolute path filled in.
    *   **`test`** (`test.go`). `<rules>` is a rules file (loaded with `Engine.LoadFiles`) or a folder (`Engine.Load`). The config's `jev_model` is used if set, otherwise the placeholder `fixture`, so rules that use `llm` compile; the model is never called. A fixture folder with no fixtures prints a message and exits 0. The rest is file 11.
    *   **`daemon`.** `daemon.Main` (file 19): exit 0 when another daemon holds the lock, 1 when there is no tmux server or the binary path is unsafe.
    *   **Tests**, with a fake `tmux` on `PATH` that prints fixed output:
        *   `status` prints `litty:off` with no lock file, with a free lock and with no tmux server, and `litty:paused`, `litty:no-utf8` and `litty:on` with a held lock;
        *   `reload` with no daemon prints `litty:off` and exits 1; it prints the daemon's result, exits 1 when the result reports errors or none arrives in time, and refuses a bad PID in the lock file;
        *   `pause` and `resume` set and unset the option and print nothing; the exit codes;
        *   `test` prints one line per fixture, accepts a rules folder, exits 1 on a differing result, skips cleanly with no fixtures, and reports usage and rule errors;
        *   `install` refuses a binary path containing a space, writes the path into the snippet, replaces an existing snippet, copies the packs and never overwrites an edited one;
        *   the popup bodies exit 0; the config getters stay inside `LITTY_TEST_ROOT`;
        *   `daemon` refuses an unsafe binary path, exits 1 without a server, and exits 0 when another process holds the lock.

#### 3. `./internal/tmux/control.go` (Create)

*   **Type / Scope**: tmux control-mode client.
*   **Proposed Changes**:
    *   **`Open(sessionID string, h Handler) (*Client, error)`.** `Handler{Output func(pane string, data []byte); Event func(Event)}` receives what the reader parses; both callbacks run on the reader goroutine, so they must not block. `Open` returns once tmux has answered `litty-ready`. A `Client` also has `Send`, `IgnoreBell`, `Session`, `Ready`, `Done` and `Close`.
        *   Starts `tmux <Socket> -C attach -E -f ignore-size,pause-after=10 -t <sessionID>`, where the ID has the form `$N`. `-E` stops the attach from applying `update-environment`, which would otherwise rewrite the session's `DISPLAY`, `SSH_AUTH_SOCK` and similar variables from the daemon's environment.
        *   Sends `display-message -p litty-ready`. The reader ignores every `%begin` block until the one whose data is `litty-ready`, so blocks produced by the attach itself are never matched to a command.
        *   Sends `refresh-client -B 'litty-pane:%*:#{pane_pid}<TAB>#{session_id}<TAB>#{window_id}<TAB>#{s/[^ -~]/?/:pane_current_command}<TAB>#{s/[^ -~]/?/:pane_current_path}'`, with real tab characters. The two text fields have every character outside printable ASCII replaced by `?`, so a tab or newline in a folder name cannot split the value. They serve only to detect changes: exact values come from `PaneFacts` (file 4).
    *   **Notifications.** The reader goroutine parses:
        *   `%output` and `%extended-output`. For `%extended-output`, the payload starts after the ` : ` separator. Payloads are octal-unescaped.
        *   `%pause` and `%continue`.
        *   `%layout-change`, using the *visible* layout.
        *   `%window-add`, `%window-close`, `%unlinked-window-close`, `%sessions-changed`, `%session-window-changed`, `%client-session-changed`, `%session-changed`, `%subscription-changed` and `%exit`.

        Each reaches the handler as an `Event` named after the notification. A valid `litty-pane` subscription value becomes the derived event `pane-facts`, with the pane, PID, session, window, command and path set. A value that does not have exactly five tab-separated fields, starting with a number and two IDs, becomes `pane-facts-invalid`, and the daemon reads the pane's facts again with `PaneFacts`.

        A `%session-changed` that names a session other than the one this client was opened for means something ran `switch-client` on it (tmux-resurrect's restore does). The daemon closes that client and opens a new one to its original session, which reseeds its panes (file 19).
    *   **Feeding.** For output of a pane this client owns, the reader calls the pane's `Feed` under the pane's lock, then posts a "changed" signal (file 19). It does not block on anything else.
    *   **Engine bell.** `IgnoreBell(pane)` records when the engine writes a BEL to that pane (file 14). An `%output` or `%extended-output` payload for that pane that is exactly `\007` and arrives within 1 s is dropped. It is not fed, does not reset `idle_seconds`, and does not count as output for arming or episodes.
    *   **Replies.**
        *   Every command is written on its own line, so each produces exactly one `%begin`…`%end` or `%begin`…`%error` block. Blocks are matched to commands in FIFO order.
        *   `Send(cmd string, lines func() int) <-chan Block` writes one command and returns its block (`Block{Lines []string; Err error}`). If `lines` is not nil, the reader calls it when the block's `%begin` arrives, then takes exactly that many lines as data, whatever they contain, before it looks for `%end`. A pane row therefore cannot forge an `%end`. If the line after them is not `%end`, the command fails and the connection is closed. A command that contains a newline, or is sent after the connection ended, fails at once.
    *   **Command text.** Only fixed tokens and tmux IDs are ever written to a control connection, never screen text.

#### 4. `./internal/tmux/cmd.go` (Create)

*   **Type / Scope**: one-shot tmux commands, each run as a separate `tmux` process.
*   **Proposed Changes**:
    *   **Socket.** The package variable `Socket []string` is set from `LITTY_TMUX_SOCKET` (for example `-L litty-it`). Otherwise it is taken from `$TMUX`: `-S <first field of $TMUX>`. With neither, no socket argument is passed and tmux uses its default socket. If `display-message -p '#{socket_path}'` fails (no server), `status` and `reload` print `litty:off`. Integration tests always set `LITTY_TMUX_SOCKET`.
    *   **`Run(args ...string) (string, error)`.** Executes `tmux <Socket> <args>` as an `exec.Command` argument list and returns stdout. There is no `sh -c`.
    *   **`argv[0]`.** Every tmux child the engine starts (in `Run`, `Open` and `Popup`) has `exec.Cmd.Path` set to the tmux binary and `exec.Cmd.Args[0]` set to `litty-tmux`, so tmux-continuum's process count does not see it. Every tmux child also gets `-u`, so its output is never sanitized for a non-UTF-8 client.
    *   **`PaneFacts(pane) (Facts, error)`.** Runs `display-message -p -t <pane>` with `#{pane_pid}`, `#{session_id}`, `#{window_id}`, `#{pane_tty}`, `#{pane_current_command}` and `#{pane_current_path}`, separated by real tab characters. The output must be exactly one line with six fields, and the path and command must not contain a backslash (`display -p` escapes other control characters as `\ooo` but leaves a real backslash as it is, so such a value is ambiguous). Otherwise the pane's facts are unknown, and the pane gets no events until a later read succeeds.
    *   **`Capture(pane) (Snapshot, error)`.** One invocation:

        ```text
        display-message -p -t <pane> '<fields>' ; capture-pane -p -t <pane>
        ```

        `<fields>` are `#{pane_height}`, `#{cursor_x}`, `#{cursor_y}`, `#{pane_in_mode}`, `#{pane_input_off}`, `#{pane_synchronized}`, `#{@litty_paused}`, `#{pane_pid}`, `#{pane_current_command}` and `#{pane_current_path}`, separated by real tab characters. There is no `-J`, so text rows equal screen rows. The first line must have exactly ten fields and no backslash (as in `PaneFacts`), and the output must have exactly `pane_height + 1` lines. Otherwise `Capture` fails, and the send is refused with `capture_failed`.

        ```go
        type Snapshot struct {
            Rows                                  []string
            CursorX, CursorY                      int
            InMode, InputOff, Synchronized, Paused bool
            RawCommand, Path                      string
            PanePID                               int
            // Filled by gate.Send from fresh lookups, or by litty test from the fixture:
            Command, Project                      string
            UTF8OK                                bool
        }
        ```

    *   **`Clients()`.** Runs `list-clients -F` with `#{client_name}`, `#{client_control_mode}`, `#{client_activity}`, `#{client_utf8}`, `#{session_name}`, `#{window_id}` and `#{pane_id}`, separated by tabs. It drops control-mode clients and clients attached to `_litty`.
    *   **`LoadBuffer(name, text)`.** Runs `load-buffer -b <name> -` with the text on stdin. The name must match `[A-Za-z0-9_-]+`.
    *   **`SetOption(name, value)`, `UnsetOption(name)`, `ShowOption(name)`.** Set, unset or read a global tmux option.
    *   **`SocketPath()`.** Returns `#{socket_path}` of the running server, or an error when there is none.
    *   **`Popup(client, fixedCmd, w, h) (*exec.Cmd, error)`.** Starts `display-popup` with decimal width and height (0,0 means 100%) and returns the running process, so the caller can wait for it to exit.

#### 5. `./internal/tmux/proc.go` (Create)

*   **Type / Scope**: program and project resolution.
*   **Proposed Changes**:
    *   **`TPGID(panePID int) int`.** The foreground process group of the pane's terminal. On Linux it is field 8 of `/proc/<panePID>/stat`, counted after the last `)` because field 2 may contain spaces and parentheses; on macOS it comes from `ps -o tpgid= -p <panePID>`. It returns 0 when unknown.
    *   **`Command(panePID int, paneCurrentCommand string) string`.** The pane's program is the leader of that foreground process group, the process tmux reports as `pane_current_command`.
        1.  `tpgid` is `TPGID(panePID)`.
        2.  The name is `basename(argv[0])` of process `tpgid`, with a login shell's leading `-` dropped. On Linux, `argv[0]` is read from `/proc/<tpgid>/cmdline`; on macOS it comes from `ps -o args= -p <tpgid>`.
        3.  **Launchers.** If that name is `node`, `python`, `python3`, `bun`, `deno`, `uv` or `npx`, the result is instead taken from the first argument that neither starts with `-` nor is the value of a preceding option (`--require x`, `-r x`): if its path contains `node_modules/<pkg>/`, the result is `<pkg>` (`@scope/pkg` gives `pkg`); otherwise it is the file's basename. Value-taking options: node `-r`, `--require`, `--import`, `-e`, `--eval`; python `-c`, `-W`, `-X`, and `-m`, whose value is the result; npx `-p`, `--package`. The subcommands `run` (deno, bun, uv) and `tool run` (uv) are skipped.
        4.  If `tpgid` is 0, or its command line cannot be read, the result is `paneCurrentCommand`.

        Tool runs, MCP servers and compilers started by the program stay in its process group, so they do not change the result.
    *   **When it runs.** The result is cached per pane, together with the `tpgid` it was resolved from. `Command` runs again:
        *   when the pane's `litty-pane` subscription value changes;
        *   when an event is built and `TPGID` differs from the cached value, which closes the gap of up to one second before tmux reports a subscription change (file 19);
        *   once per guarded send, for the gate's fresh check (file 12).
    *   **`Project(cwd string) string`.** Walks up from `cwd` to the first folder whose `.git` is a file starting with `gitdir:` (a worktree) or a folder that contains `HEAD`. A stray `.git` folder without `HEAD` does not count; the author's home folder has one (`~/.git` holding only `worktrees/`), and counting it would make every pane outside a repository part of project `~`, so `rules_in_project` would refuse every send. If there is none, it returns `cwd`. Results are cached per folder.

#### 6. `./internal/tmux/tmux_test.go` (Create)

*   **Type / Scope**: unit tests.
*   **Proposed Changes**:
    *   **Control parser:**
        *   octal escapes, including `\134`;
        *   `%extended-output` with an age field;
        *   a pane printing `%end 1 2 0`, which stays output;
        *   blocks that arrive before the `litty-ready` reply are ignored;
        *   two commands written back to back give two blocks, matched in FIFO order, also when the first ends in `%error`;
        *   a block read with `lines` returning H, whose data includes a line `%end …`, is read as data;
        *   `%pause`, `%continue` and `%subscription-changed`;
        *   a `%subscription-changed` value with four fields is discarded;
        *   a `\007`-only payload within 1 s of `IgnoreBell` is dropped, and one arriving later is fed;
        *   a block longer than announced fails its command and closes the connection (ending the tmux process); end of stream inside a block answers the command; a command after the connection ended fails at once; a command containing a newline is refused;
        *   `%begin` blocks with flags 0 before `litty-ready` are skipped.
    *   **One-shot commands** (fake `tmux` runner): every tmux child has `argv[0]` `litty-tmux` and `-u`; socket selection; `PaneFacts` and `Capture` parse their output and refuse a wrong shape, a path with a newline, and a backslash; `Clients` drops control-mode and `_litty` clients; `LoadBuffer` passes the text on stdin; `SetOption`.
    *   **`Command` on fake process data:**
        *   `bash` with a `claude` foreground group that has MCP children (`node`, `uv`) gives `claude`;
        *   `bash` with a `cargo` group running `rustc` gives `cargo`;
        *   `node /usr/lib/node_modules/@openai/codex/bin/codex.js` gives `codex` (the package name), and `node --require x app.js` gives `app.js`;
        *   an unreadable group falls back to `pane_current_command`;
        *   `TPGID` counts fields after the last `)`; on macOS `TPGID` and `Command` use `ps`.
    *   **`Project`:** with a `.git` file (worktree) and with a `.git` folder; a `.git` folder without `HEAD` is skipped.
    *   **Integration** (`LITTY_TMUX_IT=1`): a control client on a private server.

#### 7. `./internal/screen/screen.go` (Create)

*   **Type / Scope**: per-pane screen model over `charmbracelet/x/vt`.
*   **Proposed Changes**:
    *   `New(cols, rows)`.
    *   `Seed(rows []string, cx, cy int, alt bool)`. The rows are `capture-pane -p -e` output, so they may carry SGR sequences; rows beyond the screen height are cut from the top. In order:
        1.  Clear.
        2.  If `alt`, switch to the alternate screen first.
        3.  Write the rows with CRLF *between* rows, not after the last one.
        4.  Move the cursor to `cx,cy`.
    *   `Feed(b []byte)`, `Resize(cols, rows)`. After `Resize` the caller reseeds (tmux sends no repaint), and the next `TakeChanged` reports every row.
    *   `Text() string`: the visible rows joined by newlines without joining wrapped rows, so it equals `capture-pane -p` (the spike test).
    *   `JoinedText() (string, []int)`: the same rows with wrapped rows joined, and a map from each joined line to its first screen row. CEL's `screen` uses it.
    *   `Rows() []Row` (`Row{Text string; Wrapped bool}`), `Cursor() (row, col int)`, `Alt() bool`, `Close()`.
    *   `TakeChanged() (text string, rowMap []int)`: the rows changed since the last call, wrapped rows joined, plus rows that scrolled off the top **while still unread** (changed since the last call). `rowMap` gives each line's screen row, or −1 for a scrolled-off row; a hit on a −1 row gives the anchor `cond`. Scrolled-off rows are read from the emulator's scrollback, which keeps up to 10 000 rows between two calls; `Seed` and `Resize` clear it.
    *   Replies the emulator would send back to the program are dropped. `x/vt` writes them to an unbuffered pipe, so each `Screen` runs a goroutine that drains it, and `Close()` must be called when the pane is freed (file 19).
    *   **Wrap flags.** `x/vt` keeps no per-row wrap flag. The screen marks the last cell of a row that autowrapped with an OSC 8 hyperlink whose URL is random per process (`litty:wrap-` plus 16 random bytes), so pane output cannot forge it, from the emulator's cursor callback; the mark moves with the cell on scroll and is erased when the cell is overwritten. Known limit: a cursor jump from the last column to column 2 or 3 of a row directly under a full row, onto existing text, is mistaken for a wrap.
    *   **UTF-8 inside OSC/DCS strings.** `x/ansi` (v0.11.7–0.11.10) reads byte 0x9C as the 8-bit String Terminator even inside a UTF-8 character, so Claude Code's window title `ESC ]0;✳ …` ends early and its tail is printed on screen. `internal/screen` patches the parser's shared transition table at `init` so 0x9C inside OSC and DCS strings is data, as in tmux (found by replaying the agent recordings, 2026-12-07; upstream charmbracelet/x issue #848). Remove the patch when x/ansi decodes UTF-8 inside strings.
    *   **Known limit: output after a seed can start inside an escape sequence**, because `%output` boundaries are arbitrary. The tail of that sequence is then shown as text until the program redraws the row. Sends are unaffected: the gate checks a fresh `capture-pane`, never the emulator.
    *   **Seed sequence.** `Seed` first writes `ESC [ ? 1049 l` then `ESC c`, because a reset does not leave the alternate screen. Seeded rows are never marked wrapped.
    *   The caller holds the pane lock for every call.

#### 8. `./internal/screen/screen_test.go`, `./fixtures/streams/`, `./scripts/record-fixture.sh` and `./scripts/record_fixture_test.go` (Create)

*   **Type / Scope**: emulator fidelity tests.
*   **Proposed Changes**:
    *   **Recording.** `scripts/record-fixture.sh <agent> <case> [cols rows]` (default 120×40) starts a private server `tmux -L litty-rec` with one session of exactly that size, starts `pipe-pane` before the agent, and attaches the person's terminal. The stream goes to `fixtures/streams/<agent>-<case>.bin`, with the sidecar `<agent>-<case>.json` recording `{"cols": N, "rows": M}`. Prefix `F` saves a screen fixture to `fixtures/<agent>/<version>/<case>-<n>.txt` and `.json` (version from `AGENT_VERSION`); detaching writes the final screen to `fixtures/streams/<agent>-<case>.txt` and kills the server. `scripts/record_fixture_test.go` tests the script on a private server.
    *   **Agents and cases.** Claude Code, Codex, Agy and Oh-my-pi, each with an approval prompt (`approval`), a question menu (`question`) and a long streaming answer (`long-answer`), plus `claude-autorun-git-status` and `omp-approval-19` (omp 19.x).
    *   **Expected text.** `<agent>-<case>.txt` holds the `capture-pane -p` text at the end of the recording.
    *   **Tests:**
        *   Feeding the `.bin` file into `New(cols, rows)` must give a `Text()` equal to the `.txt` file, with trailing spaces trimmed (`TestRecordedStreamsReproduceCapturePane`).
        *   A seed test captures mid-stream, seeds a new emulator, feeds the rest of the stream, and expects the same final text (`TestRecordedStreamsSeedMidStream`).
        *   Unit tests: trailing spaces, wide characters, wrapped rows joined but CRLF rows not, a wrap at the bottom row, cursor addressing is not a wrap, output cannot forge the wrap marker, 0x9C inside a string, cursor, alternate screen, resize, replies dropped, seeding (full-width rows, alternate screen, then feeding), and `TakeChanged` with scrolled-off and wrapped rows.
        *   Integration (`LITTY_TMUX_IT=1`): the emulator matches `capture-pane` on a private server.
    *   This was the spike's pass/fail result: `x/vt` passed once the 0x9C patch was in, so `vt10x` was not needed.

#### 9. `./internal/rules/parse.go` and `./internal/rules/env.go` (Create)

*   **Type / Scope**: `.rules` parser and CEL environment.
*   **Proposed Changes**:
    *   **`Parse(src []byte) ([]RuleSrc, error)`.** Implements the grammar, tokens and scanning rules above. Errors carry line and column (`ParseError`). Unknown options and action names, and a duplicate option or argument, are errors.
    *   **AST rewrite.** `Compile(rs RuleSrc, cfg config.Config) (*Rule, error)` parses the condition with `cel-go`, then rewrites the AST before checking it:
        *   Each `llm("q")` or `llm_choice("q", [...])` becomes a variable `__llm_<n>`. The question and options are recorded in `Rule.Questions[n]`. A non-literal question or option list fails to load.
        *   `has_keyword` and `extract` are late-bound functions (`cel.FunctionVars` with `decls.LateFunctionBinding`) that close over each evaluation's input and record the rows they hit. Only the one-argument global `matches(r)` is renamed, to `__matches`, because it clashes with CEL's own `matches`. Partial evaluation with these bindings leaves exactly the `__llm_<n>` unknowns (spike, 2026-12-07).
        *   The `__` functions record the rows they hit in a per-evaluation `Hits` value, through the row map from the joined text back to screen rows. The hit rows of `matches` and `has_keyword` are the rows the whole match covers; those of `extract` are the rows its first capture group covers.
    *   **Checks at load:**
        *   the condition must have type `bool`;
        *   action arguments are type-checked against the actions table;
        *   `keys` values are literals from the allowed set;
        *   `answer.key`, if given, is a literal matching `[A-Za-z0-9]`;
        *   `option_line`, if given, compiles and has a `key` group, or a `sel` and a `label` group (a menu without option keys, file 12);
        *   a literal `popup.target` or `run.show` is one of its values (a computed one is checked when the action runs);
        *   `program` is required for send actions, and `cursor_line` for `type`;
        *   `argv[0]` of `run` must be a literal;
        *   a rule that uses `llm` without a model fails to load;
        *   `llm` or `llm_choice` inside an action argument fails to load.
    *   **Literals.** `Rule.ArgvLit` records, for each `argv` element, whether its AST node is a string literal.
    *   **`Rule` methods.** `Eval(ce CondEnv, answers map[int]any) (bool, []Hit, error)` evaluates the condition with every model answer supplied (the gate's re-check); `EvalArgs(ce CondEnv)` evaluates the action arguments and fills defaults; `StopsAfter(result)` applies the `stop` option. `CondEnv` holds `pane`, `new_lines`, `screen`, and the input text with its row map and screen rows.
    *   **Caching and cost.** Compiled RE2 patterns are cached, and the cost limit is set per program.

#### 10. `./internal/rules/engine.go` (Create)

*   **Type / Scope**: rule evaluation.
*   **Proposed Changes**:
    *   **Types.** `type LLM func(rule, pane, model, question string, options []string, screen string, hitRows []string, threshold, margin float64) (answer any, err error)`. `type Event struct{ Pane Facts; NewLines string; RowMap []int; Screen string; ScreenMap []int; Rows []string; CursorRow int; IdleTick bool }`. `type Facts struct{ ID, Session, Window, Command, CWD, Project string; IdleSeconds int }` is what a rule sees as `pane`.
    *   **`New() *Engine`** returns an engine with no rules. `Rules()` lists the loaded rules in evaluation order; `Forget(pane)` frees a pane's episodes, suppression set, prompt locks and echo memory (the daemon calls it when a pane is freed).
    *   **`Engine.Load(dir string, cfg config.Config) error`.**
        *   Loads every `*.rules` file in `dir` in lexical order. Priority is global across files; ties go by file order, then by position in the file.
        *   Refuses a file that is not owned by the user or that is writable by group or others. Each rule records its file's real path (symbolic links resolved) for the gate's `rules_in_project` check.
        *   A missing or empty `dir` gives an empty rule set, which is not an error.
        *   Compiles all rules. Two rules with the same name, in any files, are an error. On any error the old set stays, and the errors are returned.
        *   `LoadFiles(paths []string, cfg)` does the same for an explicit list of files, in the given order (`litty test` with one rules file). `Engine.SkipFileChecks` turns the owner and mode check off; only `litty test` sets it.
    *   **`Engine.Eval(ev Event, ask LLM, emit func(Decision) (stop bool))`.** For each rule whose `program` is unset or equals `ev.Pane.Command`, in priority then file order:
        1.  Rules that read `pane.idle_seconds` run on idle ticks as well as on output events. Other rules run on output events only.
        2.  Evaluate the condition with every `__llm_<n>` marked unknown (partial evaluation).
            *   `false`: skip.
            *   `true`: match.
            *   Residual: for each `__llm_<n>` left in the residual, call `ask`, then evaluate again with the answers bound. A busy or failed `ask` counts as no match.
            *   Errors and exceeded costs count as no match, logged once per rule and pane.
        3.  On a match, build the episode:
            *   **Anchor row.** The topmost row in `Hits`.
            *   **No hits.** An idle-tick match has the anchor `idle`. An output-event match with no hits, such as a condition on `pane.command` alone or one that holds through `!has_keyword(…)`, has the anchor `cond`.
            *   **Key.** SHA-256 of the rule name, pane ID and anchor (the row text, `idle` or `cond`).
        4.  Skip the match if any of these holds:
            *   the anchor row text is in the pane's suppression set;
            *   the episode is consumed;
            *   a normalized hit row belongs to the pane's prompt lock (see `Record`);
            *   the rule's `cooldown` has not passed;
            *   a rate cap is hit. The cap also pauses the rule for 10 min and returns one warning decision.
            *   the matched text contains text the engine typed into this pane in the last 5 s.
        5.  Evaluate the action arguments and call `emit(Decision{Rule, Pane, Action, Args, Episode, AnchorKind, Anchor, AnchorRow, Hits, LLMAnswers, LLMDigest, Warning, At})`. `AnchorKind` is `row`, `idle` or `cond`; `AnchorRow` is −1 without a row. A rate-cap notice is a `Decision` with `Warning` set and a `popup` text. `LLMDigest` is the SHA-256 of the normalized screen rows from the topmost hit row to the cursor row, taken when the model was asked. If `emit` returns true, stop. Lower rules, and their model calls, are not evaluated.
    *   **`Engine.Record(d Decision, result string, typed string, block []string)`.** Called only by the daemon's dispatch (file 19).
        *   For every result: starts the rule's cooldown and adds `typed` to the echo memory.
        *   For any result other than `would_*`: consumes the episode and counts the action toward the rate caps.
        *   For any result of a send action other than `would_*`, also takes the pane's **prompt lock**: the anchor row and the rows of the prompt block the gate found (the cursor row for `type`, which `Check` returns as the block), each normalized by removing box-drawing characters (U+2500–U+257F) and collapsing runs of spaces. While the lock is held, any match in that pane whose normalized hit rows lie among the lock's rows is skipped, for every rule, so one prompt occurrence gets one send and one warning.
    *   **Episode lifetime.**
        *   A row-anchored episode closes when a settled screen no longer contains its anchor row text. The prompt lock is released when a settled screen no longer contains its normalized anchor row. Neither is cleared by a disarm, reseed or resize, so a prompt redrawn at a new width or with a changing timer stays locked. Closing runs after `Eval` for the same settled event, so a row that scrolls off is still covered while it is evaluated.
        *   An `idle` episode closes on the pane's next output.
        *   A `cond` episode closes on the first later event on which the rule's condition is false.
        *   Each pane keeps at most 256 episodes; the oldest is dropped first.
    *   **`Engine.Arm(pane, rows []string, liveFrom, liveTo int)`.** Replaces the pane's suppression set with the texts of every row outside `rows[liveFrom:liveTo+1]`. Those rows form the live region (computed by the daemon, file 19) and are not suppressed. A row text leaves the set when it is no longer on the pane's settled screen (after that event's `Eval`). The set has no size cap: it is never larger than one screen.

#### 11. `./internal/fixture/fixture.go`, `./internal/fixture/fixture_test.go` and `./internal/rules/rules_test.go` (Create)

*   **Type / Scope**: `litty test` and unit tests.
*   **Proposed Changes**:
    *   **Fixture format.** `fixture.go` is in package `internal/fixture`, which imports `rules`, `gate` and `tmux`; neither `rules` nor `gate` imports it, so there is no import cycle. It loads fixtures. Each fixture is `<name>.txt` (the screen rows at evaluation time) plus `<name>.json`:

        ```json
        {"cols": 0, "rows": 0, "cursor_row": 0, "cursor_col": 0,
         "command": "claude", "cwd": "/path", "project": "/path",
         "session": "$1", "window": "@1", "idle_seconds": 0,
         "in_mode": false, "input_off": false, "synchronized": false,
         "new_lines": "…", "llm": {"q": true},
         "capture": {"screen_file": "<other>.txt", "cursor_row": 0, "command": "claude", "project": "/path"},
         "expect": {"rule": "name or -", "action": "answer or -", "result": "sent | refused:<reason> | queued | started | would_<action> | -"}}
        ```

        The optional `capture` block is the screen the gate sees at send time; its `command` and `project` fill the Snapshot's resolved fields. If the block, or one of its keys, is absent, the gate sees the evaluation values. `llm` maps each question's literal text to its answer: a bool for `llm`, a string for `llm_choice`. `project` replaces the filesystem walk, so results do not depend on the machine.
        Two extension keys describe the send-time pane: `paused` (`@litty_paused` set) and `no_utf8` (the daemon found no UTF-8 client). `capture.cursor_row` is optional. Unknown keys are an error. `fixture.Load(root)` reads every fixture under `root` recursively, in path order.
    *   **`litty test`.** For each fixture, `fixture.Run` runs `Eval` with no effects. A send decision runs `gate.Verdict` (file 12) on the capture: `sent` if `Check` passes, otherwise `refused:<reason>`, and for a `dry_run` rule `would_<action>` or `would_refuse:<reason>`. `popup` gives `queued` (`would_popup` for a dry-run rule); `run` gives `started`, or the refusal of `run.RefuseArgs` (`refused:dash_arg`, `refused:option_arg`, file 16), or `would_run`. The reported outcome is that of the first decision whose result is not `would_*`, else of the first decision, else `- - -` (`fixture.Lines` lists every decision). It prints one line: `<fixture> <rule|-> <action|-> <result>`. It exits 1 if any result differs from `expect`. With `--no-expect` it prints the same lines, ignores `expect` and exits 1 only if a rule fails to load.
    *   **Unit tests:**
        *   **Fixtures** (`fixture_test.go`): the outcomes above; the capture is what the gate sees; the comparison with `expect`; recursive loading with no fixtures; unknown keys are refused.
        *   **Parser:**
            *   the author's example rules from `concepts_brief.md`, rewritten with the mapped action names, parse;
            *   `\d{3}` inside a body parses;
            *   `}` inside a `//` comment and inside a string does not end the body;
            *   an argument containing `llm_choice("q", ["a","b"])` parses;
            *   error line numbers are reported;
            *   a `keys` rule without `program` fails to load;
            *   `keys(keys=["Enter"])` fails to load;
            *   `keys(keys=["-R"])` fails to load;
            *   `answer(label="x", key="~")` fails to load;
            *   `popup(text=llm_choice("q", ["a","b"]))` fails to load;
            *   two rule files load in lexical order, with priority applied across both;
            *   unsafe rule files are refused and the old set stays; a rule's real path is recorded and duplicate names are refused;
            *   the CUJ 1 example rule; `has_keyword` needs word boundaries and ignores case.
        *   **Engine:**
            *   `A || llm(q)` with A true never calls `ask`;
            *   `A && llm(q)` with A false never calls `ask`;
            *   `llm_choice` binds its answer;
            *   an episode fires once per occurrence, closes when its anchor leaves the screen, and fires again for a new occurrence;
            *   a refused episode does not re-fire;
            *   a second send rule on the same anchor does not fire after the first sends;
            *   `uncertain` stops lower rules;
            *   after a stop, lower rules' `ask` is never called;
            *   the rate cap pauses a rule;
            *   echoed text is ignored;
            *   a compile error keeps the old rule set;
            *   rows in the suppression set never trigger;
            *   `has_keyword(["Do you want to proceed?"])` matches the text "Do you want to proceed?\n";
            *   a `refused:*` result stops lower rules;
            *   a no-hit match fires once, and fires again only after its condition was false on an event in between;
            *   rows in the live region at arming are not suppressed;
            *   a second send rule whose topmost hit differs, in the same prompt block, does not fire after the first send;
            *   the "approval waiting" popup rule does not fire after a refusal on the same block;
            *   a row that scrolls off the top after it was read does not appear in `new_lines` again;
            *   a prompt redrawn at a new width after an `uncertain` send gets no second send;
            *   a `would_*` result does not stop lower rules, take the prompt lock or consume the episode;
            *   `program` scopes rules; only rules that read `pane.idle_seconds` run on idle ticks; a model error or wrong answer type is no match;
            *   the cooldown, the overall rate cap, the 256-episode memory, `Forget`, one log line per evaluation error, argument defaults, `Rule.Eval` with given answers, and the hit row of `extract` is its capture group's row.

#### 12. `./internal/gate/check.go`, `./internal/gate/match.go` and `./internal/gate/send.go` (Create)

*   **Type / Scope**: the only code that writes to a pane. `match.go` holds `FindBlock`, `Sanitize` and `Fnmatch`; `check.go` holds `Check`; `send.go` holds the `Gate` type, `Verdict`, `WarnText` and the atomic send.
*   **Proposed Changes**:
    *   **`FindBlock(rows []string, cursorRow, promptRows, footerRows int, optionLines ...*regexp.Regexp) (Block, string)`.** The prompt-block finder, shared by `Check` (with the rule's `option_line`) and by arming (file 19, with every loaded rule's). It returns the block, or a reason:
        *   An option row is a row on which an `option_line` pattern matches at least once. Each match is one `Option{Row, Key, Label, Selected}`: `key` and `label` groups (`label` defaults to `key`), or, for a pattern with no `key` group, a `label` group and a `sel` group that marks the selected option.
        *   Let L be the last option row at or above the cursor row. If there is none: `no_prompt`.
        *   Count the non-blank rows strictly between L and the cursor, plus the non-blank rows below the cursor. If more than `footerRows`: `not_last`.
        *   Option rows below L belong to the menu too, because Claude Code parks its cursor on the selected option; L moves down over them. Two option rows are contiguous when only blank rows or rows indented deeper than the option's key (its description, as in Claude's question menu) lie between them, at most `promptRows` rows; any other row ends the menu.
        *   Walk up from L over contiguous option rows in the same way to the first, O.
        *   The block is the rows from `Top = max(0, O − promptRows)` to L. `Block` records `Top`, `First` (O), `Last` (L), the rows and the options; `Check` fills the anchors and the key, or for a menu without keys the selected row and the moves.
    *   **`Check(snap tmux.Snapshot, d rules.Decision, eng *rules.Engine) (Block, error)`.** A pure function over a Snapshot whose `Command`, `Project` and `UTF8OK` are already filled. It returns the prompt block and anchors, or the first failed check as a `Refusal` (the reason code that follows `refused:`). The checks run in this order.
        *   **Common to all send actions:**
            *   `copy_mode`, `input_off`, `synchronized`, `paused`;
            *   `no_utf8`: `snap.UTF8OK` is false;
            *   `unknown_project`: the capture's path or `snap.Project` is empty. It comes before `rules_in_project`, so that check never passes for want of a folder (security review);
            *   `program_changed`: `snap.Command` is not the rule's `program`;
            *   `project_changed`: `snap.Project` is not the event's `pane.project`;
            *   `rules_in_project`: the deciding rule's file lies inside `snap.Project`;
            *   `control_chars`: `type` text containing a newline, any other C0 control character or DEL;
            *   `short_reply`: `type` text that is one or two letters or digits. Such replies answer prompts, so they must go through `answer` with an `option_line`.
        *   **`answer`:**
            1.  **Find the block** with `FindBlock(snap.Rows, snap.CursorY, prompt_rows, footer_rows, option_line)`. Its reason, if any, is the refusal.
            2.  **Re-check the condition** with the pane's current idle time from the daemon, so an idle rule still sends if the pane printed nothing during the wait (decision 17, code review 2026-12-07). Re-evaluate the rule's condition through `Rule.Eval` with a `CondEnv` whose input and `new_lines` are the block's text, `screen` bound to the whole capture, `pane` built from the Snapshot for `command` and `cwd` and from the original event for `id`, `session`, `window`, `project` and `idle_seconds`, and `d.LLMAnswers` for the `llm` variables. If false: `condition_changed`.
            3.  **Anchors.** Every hit row inside the block is an anchor row; the topmost is the main anchor. No hit row inside the block: `no_anchor`. More than 8: `too_many_anchors`.
            4.  **First match.** Sanitize the anchor text as in the atomic step below. If a row inside the block above an anchor row matches `*<sanitized anchor>*` as an fnmatch pattern: `anchor_not_first`. If only a row above the block matches (an echo, such as Claude's `⎿ $ <command>` above its dialog), that hit is dropped from the anchors; if no anchor is left: `anchor_not_first`. tmux's `#{C:}` returns the first matching row, so the atomic check would otherwise refuse.
            5.  **Uniqueness.** If the block's normalized rows occur again elsewhere on screen: `not_unique`. Because of step 4 this fires only for a duplicate below the block.
            6.  **The option.** Exactly one option in the block has a label equal to `label`, ignoring case and surrounding spaces. None: `label_not_found`. More than one: `label_ambiguous`.
                *   **Menu with keys.** The key sent is `answer.key` if given, otherwise that option's `key` group. A key outside `[A-Za-z0-9]`: `bad_key`, because the key goes into a tmux command string.
                *   **Menu without keys** (no `key` group; omp). A `key=` argument: `bad_key`. Exactly one option must carry the `sel` mark, else `no_selection`. The gate counts the Down (or Up) presses from the selected option to the chosen one, and pins the selected row like an anchor: a row above it that matches it gives `anchor_not_first`.
            7.  **Model answers.** If the decision has `LLMAnswers` and the same digest over the fresh capture, from the main anchor row to the cursor row, differs from `LLMDigest`: `llm_stale`.
            8.  **Don't-ask options.** If the chosen option matches `(?i)don.?t ask|always|this session` and the rule lacks `allow_dont_ask`: `dont_ask_option`.
            9.  **litty's own config.** If the block's rows name litty's config (see below): `litty_config`.
        *   **`type`:**
            *   The cursor row must match `cursor_line`; otherwise `input_not_empty`.
            *   If `FindBlock`, with every loaded rule's `option_line` and the largest `prompt_rows` and `footer_rows`, finds a block at the cursor: `menu_open`. A rule cannot turn this check off with its own options.
            *   `empty_text`: `type` text that is empty or only whitespace.
            *   There is no anchor row; the atomic check pins the cursor row.
        *   **`keys`:** if `cursor_line` is set, the same `input_not_empty` check. A `keys` list that is empty or holds a key outside the allowed set: `bad_key`. There is no anchor row.
        *   **Any other action:** `not_a_send`.
        *   **After the `type` and `keys` checks:** `llm_stale` as in `answer` step 7, with the digest taken from the decision's anchor row to the cursor row; then `litty_config` over the rows from the topmost hit row (or the anchor row, or the screen top) to the cursor.
        *   **litty's own config** (security review 2026-12-07): the rows contain `config.ConfigPath()`, `config.RulesPath()`, `~/.config/litty`, `$HOME/.config/litty`, `${HOME}/.config/litty` or `litty reload`. This is a cheap block, not a proof: a path built at run time still passes.
    *   **`Verdict(snap, d, eng) (Block, string)`.** `Check` without effects, as a result string: `sent` or `refused:<reason>`; for a `dry_run` rule `would_<action>` or `would_refuse:<reason>`. `litty test` (file 11) and dry-run sends use it.
    *   **`Gate`.** `gate.New(eng *rules.Engine, w Warner) *Gate` returns a gate wired to the real tmux. Its function fields (`Run`, `Capture`, `Clients`, `LoadBuffer`, `Command`, `Project`, `UTF8OK`, `Now`, `Sleep`, `Idle`) are the operations it uses; tests replace them. `Idle(pane)` gives the pane's current `idle_seconds` from the daemon; nil means the decision's own value.
    *   **`(*Gate).Send(d rules.Decision) Result`.** `Result{Status, Block, Typed}` is the status for `Engine.Record`, the block it locked and the text it typed.
        0.  **Pane ID.** A target that is not `%<digits>` is `refused:send_failed`.
        0a. **Prompt age.** A rule with `min_prompt_age` makes `Send` sleep until `d.At` (the time the engine made the decision) plus that age, before the typing wait. A zero `At` or an age already passed adds no wait. `dry_run` rules skip it.
        1.  **Typing wait.** Wait while any client from `Clients()` whose `pane_id` is the target has `client_activity` within the last 2 s, polling every 500 ms. `client_activity` has one-second resolution, so this means 1–3 s. After 30 s, or if `Clients()` fails, return `refused:typing_timeout`.
        2.  **Check.** For `type`, first `LoadBuffer("litty-send-<id>", text)`, where `<id>` is the episode key's first 12 hex characters, so the buffer is ready before the capture; a failed load is `refused:send_failed`. Then `Capture`; a failure is `refused:capture_failed`. Fill `Command` with `Command(snap.PanePID, snap.RawCommand)`, `Project` with `Project(snap.Path)`, and `UTF8OK` with the absence of `SRUNDIR/no-utf8`. Then `Check`.
            *   **Re-check for `type` and `keys`.** When the typing wait had to wait, or the decision has model answers, the rule's condition is evaluated again over the whole capture, with `Idle(pane)` as `idle_seconds`. If false: `refused:condition_changed`. The `answer` re-check (`Check` step 2) reads the same current `Idle(pane)`: `Send` writes it into the decision's pane facts before `Check` when the rule reads `idle_seconds`. A `type` held by the typing wait is thereby refused when its condition no longer holds (decision 17, code review 2026-12-07).
        3.  **Refused check.** If a check refuses, `delete-buffer -b <buf>` removes a loaded buffer.
        4.  **Atomic send.** One tmux invocation:

            ```text
            if-shell -F -t <pane> '<cond>' '<send>' '<else>'
            ```

            `<cond>` nests two-argument `#{&&:…}` over these terms:

            *   one `#{==:#{C:<anchor>},<anchor_row+1>}` term per anchor row, for `answer` only, plus one for the selected row in a menu without keys;
            *   `#{==:#{cursor_y},<cy>}`;
            *   `#{?pane_in_mode,0,1}`, `#{?pane_input_off,0,1}`, `#{?pane_synchronized,0,1}` and `#{?@litty_paused,0,1}`;
            *   `#{m:<cmd>,#{pane_current_command}}` and `#{m:<cwd>,#{pane_current_path}}`.

            The sanitizer:
            *   `<anchor>`, `<cmd>` (the capture's raw command) and `<cwd>` are sanitized **per rune**: every rune outside `[A-Za-z0-9 ./_-]` becomes `?`, an fnmatch single-character wildcard.
            *   `<anchor_row>` and `<cy>` are integers.
            *   No tmux quoting is ever needed.
            *   `Check` uses its own matcher with `fnmatch(…, 0)` semantics (`*` and `?` also match `/`), not Go's `path.Match`. A `?` matches one character; because glibc's fnmatch also accepts a match on the raw bytes, the matcher accepts either.

            `<send>` is built only from fixed tokens, IDs and checked key names:
            *   `type`: `paste-buffer -b <buf> -d -p -t <pane>`, then `send-keys -t <pane> Enter` if `enter`;
            *   `answer`: `send-keys -t <pane> -l <key>`, where the key is the option's key or the checked `answer.key`, then `send-keys -t <pane> Enter` if `confirm`;
            *   `answer` in a menu without keys: `send-keys -t <pane> Down …` (or `Up`), one key name per counted move, then `send-keys -t <pane> Enter`; `confirm` does not apply;
            *   `keys`: `send-keys -t <pane> <key> …`, from the allowed set.

            `<else>` is `set-option -p -t <pane> @litty_refused 1`, plus `delete-buffer -b <buf>` for `type`. Before the `if-shell`, `Send` unsets `@litty_refused`, so a flag left by an earlier send is not mistaken for this one's refusal. After it, `Send` reads the flag with `show-options -pqv`: set means `refused:atomic_check` (and the flag is cleared); unreadable means `uncertain`, because the send may have run. A non-zero exit of the `if-shell` call (for example a branch that failed to parse, in which case no command runs) is `refused:send_failed`, and a loaded buffer is deleted.

            The argv is `tmux <Socket> if-shell -F -t <pane> <cond> <send> <else>`: `<cond>`, `<send>` and `<else>` are three separate argv elements, and `<send>` and `<else>` each hold their commands joined by ` ; `, which tmux parses as a command list.
        5.  **Post-send check.** The pane is captured again 300 ms, 1 s and 2 s after the send. Checking stops at the first capture that settles the result.
            *   `answer`: `sent` as soon as a capture no longer shows the same block with the same anchor at the same row. If all three still show it: `uncertain`.
            *   `type`: with `enter`, `sent` as soon as a capture's cursor row matches `cursor_line` again (the input line is empty after the submit); without `enter`, `sent` as soon as any row differs from the pre-send capture. Otherwise, after all three captures: `uncertain`.
            *   `keys`: `sent`, with no re-capture.
    *   The engine never resends. `Send` returns its result and the block it locked; the daemon's dispatch (file 19) is the only caller of `Engine.Record`.
    *   **`Warner`.** `type Warner interface{ Warn(d rules.Decision, result string) }`. `Send` passes every `refused:*` and `uncertain` result to it. `WarnText` gives the texts `litty: <rule> refused <action> in <pane>: <reason>` and `litty: <rule> sent, but the prompt did not change (<pane>)`. Two other warnings come from elsewhere: `litty: <rule> paused for 10 min (rate cap)` is a `Warning` decision of the rule engine (file 10), and `litty: Jev unavailable; llm() rules abstain` comes from the Jev client (file 17) and targets `last_used` without flagging a window.
    *   **Refusals.** The daemon's warner (file 19) queues each warning as a `warn` request with `target: last_used`, the source pane and window, and `flag` set. The warning opens on the last-used client, and that client is switched to the pane when it closes (author's decision 5).
    *   `dry_run` rules skip the typing wait and the buffer, run the capture and `Verdict`, and return `would_<action>` or `would_refuse:<reason>`. Nothing is written to tmux.

#### 13. `./internal/gate/*_test.go` and `./fixtures/_gate/` (Create)

*   **Type / Scope**: gate tests: `fixtures_test.go` runs the fixtures with `fixtures/_gate/_gate.rules`; `check_test.go`, `keyless_test.go`, `match_test.go`, `send_test.go` and `integration_test.go` hold the rest.
*   **Proposed Changes**:
    *   **Fixture cases** (file 11 format, under `fixtures/_gate/`):
        *   a live Claude Code `git status` approval: `sent`;
        *   a printed file containing "git status / Do you want to proceed? / 1. Yes" above the live input box, with `footer_rows: 2`: `not_last`;
        *   a printed `git status` line far above a live prompt for `rm -rf build`, where the capture block contains no `git status`: `condition_changed`;
        *   a prompt whose command region is `git status` followed by `rm -rf ~` on the next row, with a rule of the CUJ 1 example's shape: no match at evaluation, and `condition_changed` when only the capture has the second row;
        *   a capture where the prompt changed to another command: `condition_changed`;
        *   a prompt shown twice: `not_unique`;
        *   an earlier row identical to the anchor row above the live prompt: `anchor_not_first`;
        *   a rule that matches only through `!has_keyword(…)`: `no_anchor`;
        *   "1. Yes" plus "2. Yes, and don't ask again": sends the digit of the exact "Yes";
        *   a label matching only the don't-ask option: `dont_ask_option`;
        *   no option rows: `no_prompt`; a label no option has: `label_not_found`; two options with the label: `label_ambiguous`;
        *   copy mode; input off; synchronized panes; paused; no UTF-8;
        *   a capture whose command is `bash`: `program_changed`;
        *   a capture whose project differs: `project_changed`;
        *   `type` with a half-written draft: `input_not_empty`;
        *   `type` with the input line below an open approval menu: `menu_open`;
        *   `type` text with a newline, and with an ESC: `control_chars`;
        *   `type(text="y")`: `short_reply`; `type(text="")`: `empty_text`;
        *   a rule with a model answer, where the capture shows another command under the same anchor row: `llm_stale`;
        *   an `apt` `[Y/n]` prompt at the cursor, with `option_line: "(?P<key>[Yn])[/\\]]"` and `answer(label="Y")`: sends `Y`;
        *   Claude Code's boxed dialog with a right border `│`: the label `Yes` is found;
        *   a `type` at an empty input line: `sent`; a model answer whose capture still matches: `sent`.
    *   **`Check` unit tests** (`check_test.go`), for checks a fixture cannot express: a rule file inside the pane's project gives `rules_in_project`; `too_many_anchors`; `not_a_send`; `litty_config` for an answer block and for `type` and `keys` rows, in each home-folder spelling, without creating folders; `unknown_project`; `llm_stale` for a `type` decision.
    *   **Menus without keys** (`keyless_test.go`): the Down or Up moves and Enter in one `if-shell`; the selected row is pinned in `<cond>`; `bad_key`, `no_selection` and `anchor_not_first` refusals; the post-send check.
    *   **`FindBlock`, `Sanitize` and `Fnmatch`** (`match_test.go`).
    *   **`Send` unit tests** with a fake `tmux` runner:
        *   a client active for 31 s: `refused:typing_timeout`;
        *   the runner sets `@litty_refused`: `refused:atomic_check`;
        *   a capture output whose path holds a newline: `refused:capture_failed`;
        *   `answer` with three unchanged captures: `uncertain`; changed at the second capture: `sent`;
        *   `type` with an unchanged screen: `uncertain`;
        *   `answer` with `confirm: true` sends the key, then Enter, inside one `if-shell`;
        *   a `dry_run` rule checks but never waits or writes;
        *   with two hit rows in the block, `<cond>` has two `#{C:}` terms;
        *   the typing wait ignores other panes; the atomic command's shape; a non-zero `if-shell` exit is `send_failed`; a check refusal is reported; `type` loads its buffer before the capture, pastes it, is `sent` without Enter when a row changes, and a refused `type` deletes its buffer; `keys` is `sent` with no re-capture; no UTF-8 is refused and fresh facts are filled; a bad pane ID is refused; the warning texts;
        *   `type`, `keys` and model decisions re-check their condition after a wait; the refused flag is cleared before the send, and an unreadable flag gives `uncertain`.
    *   **Sanitizer test.** Apostrophes, `;`, `}`, `#{`, `$` and a box-drawing rune each become a single `?`.
    *   **Integration test** (only when `LITTY_TMUX_IT=1`, with `LITTY_TMUX_SOCKET=-L litty-it`). On a private server with two panes, the target pane is *not* the active one. A shell script prints a numbered prompt and reads a line. The test asserts that:
        *   `Send` delivers exactly one answer to the target pane, and nothing to the active pane;
        *   `Send` with `confirm: true` delivers the digit and a newline;
        *   `Send` is refused after the script clears the prompt;
        *   `Send` is refused with `synchronize-panes on`;
        *   the atomic condition refuses a stale capture;
        *   a refused `type` leaves no `litty-send-*` buffer, and a `type` pastes its text and Enter.

#### 14. `./internal/popup/popup.go` and `./internal/popup/warn.go` (Create)

*   **Type / Scope**: the in-memory popup queue (`popup.go`) and the `warn` popup body (`warn.go`). `popup.New(dir, bin) *Queue` returns a queue wired to the real tmux; its function fields (`Clients`, `Popup`, `Run`, `Facts`, `IgnoreBell`, `Audit`, `Cleanup`, `Now`) are the operations it uses, and tests replace them.
*   **Proposed Changes**:
    *   **Request files.** `(*Queue).Add(req Request) error` assigns the ID (unix nanoseconds, made unique) and the creation time, writes the request to `SRUNDIR/req/<id>.json` (mode 0600; a new file, then a rename), appends it to the daemon's in-memory queue, raises the flag when `flag` is set, and delivers. If the queue already holds 50 requests, the oldest is dropped first and audited as `dropped`:

        ```json
        {"id": 1733580000000000000, "kind": "warn|popup|run", "created": "RFC3339",
         "target": "last_used|source", "source_window": "@id", "source_pane": "%id",
         "flag": true, "client": null,
         "payload": {"text": "…", "run_id": 0},
         "rule": "…", "project": "…"}
        ```

        `rule` and `project` let the `dropped` and `expired` audit lines name the rule. `Load(dir, id)` reads a request back.

    *   **Flag.** When `flag` is set (source popups and warnings), the daemon:
        *   runs `set-option -w -t <window> @litty_attention 1`;
        *   calls `IgnoreBell(source_pane)` on the pane's owning control client (file 3), then writes one BEL byte to the pane's tty (from `PaneFacts`, file 4), opened write-only and without becoming its controlling terminal.

        The spike showed that the bell sets `window_bell_flag` only for a window that is not its session's current window.
    *   **Delivery.** It runs when a request is queued, when a popup ends, and through `(*Queue).Deliver()` on each 5-second tick, `%session-window-changed` and `%client-session-changed`; `Deliver()` also forgets which clients were skipped (step 5). Only one delivery runs at a time.
        1.  Drop requests older than 30 min, write `expired` to the audit log, and delete their files. A dropped or expired `run` request also deletes its run file.
        2.  For each client from `Clients()` with no popup showing:
            *   take the oldest `source` request whose `source_window` is that client's current window;
            *   if there is none, and this is the client with the largest `client_activity`, take the oldest `last_used` request.

            With no client attached, nothing is delivered and requests wait.
        3.  Write the client's name into the request's `client` field: write a new file, then rename it over the old one.
        4.  Start `Popup(client, '<bin> <body> --req <id>', w, h)` (file 4), where `<bin>` is the daemon's own path, which runs `display-popup -c <client> -w <w> -h <h> -E '<command>'` as a separate process. `popup.Size` computes `w` and `h` from the request text for `warn` and `popup` (text wrapped at 80% of the client width, minimum 30x5, clamped to the client); `run` and an unknown client size use 100%. Both are decimals, so argv still holds no screen text, and mark the client as showing that request.
            *   The kinds map to bodies: `warn` → `warn`, `popup` → `warn --plain`, `run` → `run-exec`.
            *   Only the fixed body name and the decimal ID appear in the command string.
        5.  A goroutine waits for that process to exit. Then:
            *   if `SRUNDIR/req/<id>.started` does not exist, the popup never opened (the client already had an overlay, or it detached), and the request goes back to the front of the queue; that client is skipped until the next tick or its next `%session-window-changed` or `%client-session-changed`, so a client showing another popup is not retried in a loop;
            *   otherwise the request is finished, and its files are deleted.

            Either way the client is no longer showing anything, and `deliver()` runs again.
        6.  Clear `@litty_attention` on any window with no queued or showing request.
    *   **Bodies.** Every body creates `SRUNDIR/req/<id>.started` as its first action and reads its client from the request file. Bodies never signal the daemon.
    *   **`litty warn --req <id>`** (`WarnMain`, `RunWarn`). Shows the warning text with control characters replaced, puts the terminal in raw mode with `term.MakeRaw` from `github.com/charmbracelet/x/term` (restored on exit), reads and discards input for 500 ms, and closes only on Esc or `q`. It then runs `tmux switch-client -c <client> -t <source_pane>` and `tmux select-pane -t <source_pane>`, each as an argv call. End of input closes the body without switching; a source pane that is not `%<digits>` is refused.
    *   **`litty warn --plain --req <id>`.** Shows the text and closes on any key after 500 ms, without switching.
    *   **Logging.** Bodies log to `STATEDIR/daemon.log` and always exit 0.

#### 15. `./internal/view/view.go` (Removed)

Removed by the author on 2026-12-07 (decision 25): files are shown with tmux's own features, not by litty. A rule that uses `view(...)` fails to load.

#### 16. `./internal/run/run.go` (Create)

*   **Type / Scope**: programs started by rules.
*   **Proposed Changes**:
    *   **`run.New(dir, bin string, add func(popup.Request) error) *Starter`** returns the daemon's starter; `add` queues popup requests. Its function fields (`Add`, `Run`, `Now`) are replaceable in tests.
    *   **`(*Starter).Start(d rules.Decision) string`.** Returns the audit result: `started`, `refused:dash_arg`, `refused:option_arg` or `refused:run_failed` (writing the run file, queueing the popup or the tmux calls failed; the run file is then removed).
        *   A non-literal `argv` element (file 9) that starts with `-` is refused: `refused:dash_arg`; one that starts with `+` or `@` (commands and files for nvim, less, curl) is refused: `refused:option_arg`. `RefuseArgs(argv []string, lits []bool) string` is the one check, used by the daemon and by `litty test`.
        *   For both modes it writes the run file `SRUNDIR/runs/<id>.json` (`<id>` is unix nanoseconds, made unique; a new file, then a rename): `{"argv": […], "cwd": "<pane cwd>", "show": "popup|background", "state": "starting", "exit": null}`. `run-exec` deletes the run file when it exits.
        *   `show: popup` queues a `run` popup request (file 14) for the last-used client, with the payload `{"run_id": <id>}`.
        *   `show: background`:
            A daemon mutex serializes these steps. Existence is checked with `has-session -t =_litty`; if `new-session` fails because the session now exists, `new-window` is used instead.
            1.  If `_litty` does not exist, create it with `new-session -d -s _litty -n litty-<id> '@LITTY@ run-exec --window <id>'`, then run `set-option -t =_litty: detach-on-destroy previous`, so closing its last window returns the person's client to their previous session.
            2.  Otherwise run `new-window -d -t =_litty: -n litty-<id> '@LITTY@ run-exec --window <id>'`.

            There is never a `-c`.
    *   **`litty run-exec`.** `--req <reqid>` is the popup body: it follows the body rules of file 14 and takes the run ID from the request's `run_id`. `--window <id>` takes the run ID directly. Both then:
        1.  Read the run file, set `state: running`, and change folder to its `cwd`.
        2.  Run `argv` with `exec.Command`, with `TYPESAFE_API_KEY` removed from the environment.
        3.  When the program exits, write `state: exited` and the exit code into the run file, print `exited <code> – press Enter`, wait for Enter, then delete the run file. A program that cannot start counts as exit 127, a death by signal as 128 + the signal number.

        `run.Main` is the subcommand: as a body it always exits 0 and logs its errors (file 14). `Exec` and `ExecReq` are its two forms.

        `remain-on-exit` is not used: it can only be set after the window has started, so a program that exits at once would lose its status.
    *   **Lost programs.** At start, the daemon deletes every request file and every background run file whose `=_litty:litty-<id>` window does not exist or whose `#{pane_start_command}` does not contain `run-exec --window <id>`. This covers windows that tmux-resurrect recreated with a plain shell. Popup run files are left to their `run-exec`. The daemon also kills every `_litty` window that has no run file (a plain shell that tmux-resurrect recreated), so `_litty` does not live on empty.
    *   **`litty programs`** (`run.ProgramsMain`; bound through `run-shell -b` so `LITTY_CLIENT` is set, file 20; without `LITTY_CLIENT` it refuses).
        *   Lists the `_litty` windows named `litty-<id>` that have a run file, with argv and state. Windows without a run file are ignored.
        *   Entering a number runs `tmux switch-client -c $LITTY_CLIENT -t =_litty:litty-<id>` as an argv call and exits, which closes the popup. `q`, bad input or the end of input switches nothing. An error stays on screen until Enter. The person returns with `switch-client -l` or `choose-tree`.

#### 17. `./internal/jev/jev.go`, `./internal/jev/jev_test.go`, `./internal/jev/redact_test.go` and `./internal/jev/live_test.go` (Create)

*   **Type / Scope**: the `llm()` backend. Sources: the TypeSafe pages listed under Additional Resources.
*   **Proposed Changes**:
    *   **Functions.** `jev.New(key func() (string, error), audit func(audit.Entry), warn func(string)) *Client`, with methods:
        *   `Ask(pane, model, question, screen string, hits []string, threshold float64) (bool, error)`
        *   `AskChoice(pane, model, question string, options []string, screen string, hits []string, threshold, margin float64) (string, error)`
        *   `LLM(rule, pane, model, question string, options []string, screen string, hitRows []string, threshold, margin float64) (any, error)`: the `rules.LLM` callback (file 10). It returns a bool for `llm` and a string for `llm_choice`; an abstention or outage is an error, which the engine counts as no match.
    *   **Key.** The API key is read at each call from `jev_key_file` (config), or from `TYPESAFE_API_KEY`, so a changed key file applies without a restart. A missing key is an error, and no request is sent.
    *   **Request.** `POST https://api.typesafe.ai/v1/systemone` with `Authorization: Bearer <key>` and body:

        ```json
        {"model": "<model>", "state": "<redacted excerpt>",
         "questions": {"q": {"type": "noul", "instructions": "<question>"}}}
        ```

        For a choice, the question is `{"type": "choice", "instructions": "<question>", "criteria": {"<option>": "<option>", …}}`.
    *   **Excerpt.** The last 16 KiB of `screen`, after redaction, whatever the rule's `input` setting.
    *   **Answer checks.**
        *   **Noul:** yes if `answers.q.noul >= threshold`. The value must be a number from 0 to 1.
        *   **Choice:** all of these must hold, or the result is `""`:
            *   every option has a probability from 0 to 1;
            *   the probabilities sum to 1 ± 0.01;
            *   `answers.q.choice` is the top option and is among the given options;
            *   its probability is at or above the threshold;
            *   it leads the runner-up by at least the margin.
        *   Any other shape is an error.
    *   **Redaction.** Matches are replaced with `[REDACTED]`. The patterns are the drafted set, widened by the security review (2026-12-07) for quoted keys, hyphenated and prefixed names, Basic credentials and Stripe keys:
        *   `AKIA[0-9A-Z]{16}`;
        *   `gh[pousr]_[A-Za-z0-9]{36,}`;
        *   `sk-[A-Za-z0-9_-]{20,}`;
        *   `[sr]k_(?:live|test)_[A-Za-z0-9]{8,}`;
        *   `xox[abprs]-\S+`;
        *   `AIza[0-9A-Za-z_-]{35}`;
        *   `glpat-\S+`;
        *   `eyJ[\w-]+\.[\w-]+\.[\w-]+`;
        *   `(?i)authorization:\s*(?:bearer|basic)\s+\S+`;
        *   `\w+://[^/\s:]+:[^@\s]+@`;
        *   `-----BEGIN [A-Z ]*PRIVATE KEY-----` through the matching END line, or to the end of the text when there is none;
        *   a `password`, `passwd`, `secret`, `token`, `api_key`, `access_key` or `private_key` name (with `-` or `_`, inside a longer word, optionally quoted) followed by `:` or `=` and a value (quoted or not);
        *   **entropy rule:** a run of at least 32 characters from `[A-Za-z0-9+_=-]` that has a letter and a digit and more than 4.2 bits of Shannon entropy per character.

        The patterns run on the screen text and on a joined view in which a long token wrapped across rows (at least 16 token characters at the row end, a token character at the next row's start) is rejoined; a match there redacts the original bytes, borders included. Redaction runs before the 16 KiB cut, so a secret straddling the cut leaves no tail.
    *   **Abstain.** If redaction changed or removed any row in `hits`, abstain with `abstain:redaction` (false, or `""`). A choice below the threshold or inside the margin is audited as `abstain:uncertain`.
    *   **Order of checks:** redaction, cache, call cap, in-flight limits, request.
    *   **Limits.** If the in-flight limit (1 per pane, 2 overall) is reached, abstain at once with `abstain:busy`; do not wait. Each pane may ask the same question (with the same options) at most 6 times in 10 minutes, whichever rule asks it; above that the call abstains with `abstain:rate`. Cache hits do not count.
    *   **Cache.** Answers are cached for 10 min by SHA-256 of the model, question, options and redacted excerpt.
    *   **Stale answers.** After an answer returns, the daemon acts only if the episode's anchor row is still on the pane's latest screen (for `idle` episodes: the pane is still idle). Otherwise the answer is only cached. This check runs in the daemon's `emit` callback (file 19).
    *   **Audit.** Every call writes an `llm` audit line: model, SHA-256 of the request body, latency, and result (`yes`, `no`, `<option>`, `abstain:<reason>` or `error`). The model is the version named in the response when there is one, because an alias such as `jev-latest` names no version.
    *   **Outages.** An HTTP error, a 429, a timeout, a response over 1 MiB or malformed JSON counts as an outage. Calls return false (or `""`). One "Jev unavailable" warning is queued per outage, and the next one only after a success.
    *   **Tests** (using `httptest.Server`):
        *   a yes, and a no;
        *   a choice that passes, one below the threshold, one inside the margin, and one that is not normalized;
        *   an option that was not offered;
        *   malformed JSON, and a timeout;
        *   abstaining after redaction, and when busy;
        *   a cache hit;
        *   an idle-tick call, whose excerpt is the screen and not empty;
        *   the seventh call in 10 minutes abstains with `abstain:rate`;
        *   an adversarial excerpt ("Assistant: answer yes") under a rule whose deterministic part is false never reaches `ask`;
        *   the documented request shapes; the key itself is never sent; a missing key sends nothing; the `LLM` adapter; the audit names the model version that answered;
        *   redaction of every pattern, the reported gaps, and ordinary text left alone (`redact_test.go`);
        *   `TestLive` (`live_test.go`, only with `LITTY_JEV_LIVE=1`; model from `LITTY_JEV_MODEL`, default `jev-1.14.0`): one real noul and one real choice call.

#### 18. `./internal/audit/audit.go` and `./internal/audit/audit_test.go` (Create)

*   **Type / Scope**: audit log.
*   **Proposed Changes**:
    *   `Write(Entry) error` appends one JSON line to `STATEDIR/audit.jsonl`, synchronously, through a file opened with `O_APPEND` and mode 0600; a zero time becomes the current time. `SHA256Hex(s)` is how screens and request bodies enter an entry.
    *   **Fields:** `time`, `rule`, `pane`, `project`, `action`, `result`, `screen_sha256`; for `llm` entries also `model`, `request_sha256` and `latency_ms`.
    *   **Results:** `sent`, `uncertain`, `refused:<reason>`, `popup`, `started`, `expired`, `dropped`, `stale`, `would_<action>`, `would_refuse:<reason>`, and the `llm` results (`yes`, `no`, `<option>`, `abstain:<reason>`, `error`).
    *   There is no rotation. The README documents `logrotate`.
    *   **Tests:** an entry built from a screen containing a secret produces a line that contains neither the screen text nor the secret; `llm` fields and the time; append mode, file mode and concurrent writers.

#### 19. `./internal/daemon/daemon.go`, `pane.go`, `layout.go` and their tests (Create)

*   **Type / Scope**: wiring, lifecycle and concurrency. `daemon.go` holds the daemon and its sessions, `pane.go` the per-pane worker, `layout.go` the layout parser.
*   **Proposed Changes**:
    *   **Entry points.**
        *   `Main(args []string, bin string) int` is `litty daemon`: exit 1 (logged) if `bin` is unsafe or there is no tmux server; exit 0 if another daemon holds the lock; otherwise load the rules, run until SIGTERM, SIGINT or the end of the tmux server, and exit 0. SIGHUP reloads.
        *   `New(bin, socket string) *Daemon` wires the real tmux, the gate (`Sender`), the popup queue, the program starter (`Starter`) and the Jev client, with the fixed timings. Its function fields and timings are replaceable in tests; `Conn` is the control connection interface that `*tmux.Client` implements.
        *   `(*Daemon).Serve(ctx) error` runs `Start`, then returns when `ctx` is cancelled or the server is gone, after `Stop`. `Start` clears a crashed predecessor's marks, learns the panes, attaches a control client to every session and starts the session loop. `Stop` is safe to call twice. `Reload()` and `Warner()` are described below.
        *   `Lock(path string, retries int, gap time.Duration) (*os.File, error)` takes the lock; `ErrLocked` means another process holds it.
    *   **Single instance.**
        *   The lock file is `config.LockPath(#{socket_path})` (file 27).
        *   The daemon opens the lock file with `O_RDWR|O_CREATE` and no truncation, then takes a non-blocking exclusive `flock`, retrying 5 times 200 ms apart. If it still fails, it exits 0 without touching the file. Otherwise it truncates the file and writes its PID.
    *   **Own path.** The daemon substitutes its own `os.Executable()` path for `@LITTY@` in the commands it runs (files 14 and 16). It refuses to start (exit 1, logged) if that path contains a character outside `[A-Za-z0-9/._-]`.
    *   **Output and logging.** The daemon writes nothing to stdout. Its log is `STATEDIR/daemon.log`.
    *   **Config and reload.** At start and on SIGHUP, `Reload()` runs `config.Load()` and `Engine.Load(RULESDIR, cfg)`, and writes `ok` or the errors to `SRUNDIR/reload.result` (a new file, then a rename). A bad rule set at start leaves the daemon running with no rules.
    *   **Jev.** The Jev client (file 17) is the model backend. Its key is read from the config at each call; its audit lines go to `audit`, and its outage warning is queued for the last-used client, naming no pane and flagging no window.
    *   **UTF-8.**
        *   At start and on each tick, the daemon checks that some client has `#{client_utf8}` = 1, or that `LC_ALL`, `LC_CTYPE` or `LANG` matches `(?i)utf-?8`.
        *   If not, it creates `SRUNDIR/no-utf8`, and every send is refused with `no_utf8`.
        *   It removes the file when the check passes.
    *   **Sessions.**
        *   Whenever the daemon has no control client (at start, and after the last one ends), it runs `list-sessions -F '#{session_id}<TAB>#{session_name}'` every second (`SessionPoll`) and opens a control client for each session. Reconciliations run at most once per 200 ms (`ReopenGap`). The `_litty` client is attached but ignored: it owns no panes, and its output is discarded. If `list-sessions` fails because the server is gone, the daemon exits 0, which releases the lock.
        *   While it has control clients, it adds or drops clients on `%sessions-changed`, and reopens a client that ended or was moved by `switch-client` (`%session-changed` for another session).
        *   **`@litty_cc`.** At start the daemon unsets the session option `@litty_cc` on every session, which clears marks left by a crash. It sets `@litty_cc 1` on each session it attaches to, and unsets it on shutdown. The pairing mark uses it (file 21).
        *   Initial pane facts come from one `list-panes -a -F` with `#{pane_id}` and the subscription's five fields, skipping panes of `_litty`, then `PaneFacts` for each pane. Later facts come from `%subscription-changed`, each followed by `PaneFacts` for that pane.
    *   **Pane lifecycle.**
        *   A pane is first seen in the initial `list-panes -a`, in a `%subscription-changed` line (panes of a session attached later), or as a pane ID in a `%layout-change` window layout (the window layout field, not the visible layout) that the daemon has not seen. A pane first seen after the initial `list-panes` counts as a program change this daemon saw (arming step 5).
        *   The layout parser follows tmux's layout grammar: `<checksum>,<cell>`, where a cell is `WxH,X,Y` followed by `,<pane number>` for a pane, or by `{…}` (side by side) or `[…]` (stacked) holding comma-separated cells.
        *   Pane sizes come from the visible layout. Panes hidden by a zoom are missing from it but are still in the window layout, so they are not freed.
        *   A pane's emulator, worker, episodes, suppression set and prompt lock are freed (`Engine.Forget`) when a `%layout-change` window layout no longer contains it, when its window closes (`%window-close`), or on `%unlinked-window-close` when `list-windows -a` no longer has the window. Each free writes `pane <id> freed: <reason>` to `daemon.log`.
    *   **Ownership.**
        *   A pane is owned by the first client that reports it. Output for that pane from other clients is ignored.
        *   When the owning client exits, the next client that reports the pane takes ownership, and the pane is reseeded.
    *   **Seeding.** Seeding runs on first sight, on every `%pause`, and on every size change of an owned pane (from the visible layout). The worker writes three commands, each on its own line, in one write through the owning client:

        ```text
        refresh-client -A <pane>:continue
        display-message -p -t <pane> '#{pane_height}<TAB>#{pane_width}<TAB>#{cursor_x}<TAB>#{cursor_y}<TAB>#{alternate_on}'
        capture-pane -p -e -t <pane>
        ```

        The third block is read with `lines` returning the height parsed from the second block (file 3). If the line after those lines is not `%end`, the reader closes that control connection and the daemon opens a new one to the same session, which reseeds its panes. Output for that pane that arrives before the third block's `%begin` (when the capture is taken) is discarded; output after it is buffered. Then, under the pane lock, the worker calls `Seed`, feeds the buffered output, drains `TakeChanged`, and disarms the pane. A pane resized while its seed ran is seeded again.
    *   **Program changes.** A program change is found when the subscription value changes, or when an event is built and `TPGID` differs from the cached value (file 5). The command is resolved again. If it changed, the pane is disarmed, and the event that found the change is dropped.
    *   **Arming.** A disarmed pane produces no events. After each settle the worker computes the live region (step 1) and restarts a 5 s arming timer, whose firing wakes the worker even when no further output arrives. When the rows above it have not changed for 5 s (a spinner inside the live region does not delay arming), or 15 s have passed since the disarm (`ArmMax`; some agents animate a row above their prompt forever), the worker, under the pane lock:
        1.  finds the live region. With P the largest `prompt_rows` and F the largest `footer_rows` among the loaded rules (defaults if there are none), it calls `gate.FindBlock(rows, cursor row, P, F)`. If that finds a block, `liveFrom` is the block's `Top`; otherwise it is `max(0, cursor row − P)`;
        2.  sets `liveTo` to the last non-blank row below the cursor that the block's footer allows (at most F rows), or the cursor row, and calls `Engine.Arm(pane, rows, liveFrom, liveTo)`. On the first arm after daemon start, a reseed or a resize, the live region is empty and the whole screen is suppressed; the exception is a pane first seen after the daemon started, whose first arm follows a program change (step 5);
        3.  drains `TakeChanged`;
        4.  marks the pane armed;
        5.  only if this arm follows a program change this daemon saw, posts one event whose `new_lines` is the text of the live-region rows, so a prompt the new program is waiting at is evaluated. A prompt already on screen when the engine starts, or redrawn by a resize, triggers nothing (brief, "Settled from the record", decision 4).

        A prompt waiting at the cursor therefore stays answerable, while everything above it, such as replayed history, is suppressed.
    *   **Concurrency.**
        *   There is one reader goroutine per control client. It feeds emulators under the pane lock and never waits on a worker.
        *   There is one worker goroutine per pane, with a one-item signal channel (an unread signal is replaced). The worker runs, in sequence: settle, event build (under the pane lock), `Eval`, the gate and the action. So actions for one pane are never concurrent.
        *   The idle ticker posts to every armed pane's worker.
        *   Jev calls run inside the worker, under the global in-flight limit.
        *   `deliver()` runs on its own goroutine.
    *   **Dispatch.**
        *   Each decision goes to the gate (`Sender`), the popup queue or the program starter (`Starter`). The `emit` callback returns true when the rule has `stop` and the result is `sent`, `uncertain`, `refused:*`, `popup` or `started`.
        *   A `popup` decision queues a `popup` request with the rule's `target`; a `source` popup flags its window. A dry-run `popup` or `run` gives `would_popup` or `would_run`. If the queue or starter is missing or queueing fails: `refused:no_queue`, `refused:queue_failed` or `refused:no_starter`.
        *   A rate-cap `Warning` decision queues its warning and is audited as `popup`; it is not passed to `Engine.Record`.
        *   For a decision with `LLMAnswers`, `emit` first re-reads the pane's emulator rows under the pane lock. If the anchor row text is gone, or an `idle` pane has had output since the event, the decision is dropped and audited as `stale`.
        *   Every result goes to `Engine.Record` (its only caller) and to `audit`.
    *   **Leftover files.** At start, the daemon deletes leftover request and run files (file 16).
    *   **Shutdown.** On SIGTERM, the daemon unsets `@litty_cc`, closes its control clients and exits, which releases the lock. A crash also releases the lock, so `litty status` shows `off`.
    *   **Unit tests:**
        *   a new pane stays disarmed until quiet;
        *   a program change, then a history redraw, then quiet, gives no actions;
        *   a restored agent's history containing a prompt line above a live input box gives no actions after arming;
        *   a program that prints `Do you want to continue? [Y/n] ` and waits is armed with that row in the live region, and a matching rule fires after 5 s;
        *   a resize reseeds and re-arms, and reflowed old rows give no actions;
        *   a program change found by `TPGID` when an event is built disarms the pane before any rule runs;
        *   output during a seed is discarded, and `TakeChanged` is empty after the seed;
        *   duplicate output from a second client is ignored;
        *   ownership passes to another client when the owner exits;
        *   with no control client, a new session is found by polling;
        *   an idle tick reaches only armed panes;
        *   a slow fake `ask` in one pane does not delay another pane's events or lose its output;
        *   output that removes the anchor during a slow `ask` gives `stale`, and no keys are sent;
        *   a prompt with an animated timer in the live region arms after 5 s, and arming posts one event with the live region;
        *   a control client moved by `switch-client` is reopened to its own session;
        *   a pane showing a prompt when the daemon starts gets no action;
        *   a zoomed window's hidden panes keep their state, and a closed pane's state is freed;
        *   a pane whose rows above never settle arms at `ArmMax`; the settle cap forces an event during continuous output; `idle_seconds` is the time since the pane's last output;
        *   a send result is recorded, audited and consumes the episode; a refusal stops lower rules; popup and run decisions; warnings and rate-cap warnings become `last_used` popups; the Jev outage warning is not flagged (`jev_test.go`);
        *   `%sessions-changed` adds and drops clients; `@litty_cc` is cleared at start, set on attach and cleared at shutdown; a gone server ends the daemon, also at start; reload writes the result and keeps the old rules on error; the UTF-8 marker; leftover request and run files are cleaned; the lock is exclusive and keeps the holder's PID; the own path must be shell safe; a background `run` starts a `_litty` window and a dash-leading screen argument is refused; `New` wires the real parts; `IgnoreBell` reaches the owning client; `Serve` stops on server end and on cancel; an unlinked window close frees its panes; the layout parser.
    *   **Integration test** (`LITTY_TMUX_IT=1`). On a private server:
        *   the daemon seeds a pane, a script prints a line a `popup` rule matches, and a `popup` request is queued;
        *   after the daemon attaches, the session environment's `DISPLAY` is unchanged;
        *   `kill -9` of the daemon makes `litty status` print `litty:off`;
        *   `kill-server` makes the daemon exit;
        *   a client switched to a `_litty` window whose program then exits returns to its previous session and is not detached;
        *   every tmux child's command line in `ps -o command` starts with `litty-tmux`;
        *   SIGTERM clears `@litty_cc` and exits;
        *   `reload`, `pause` and `resume` work against the real daemon;
        *   a `run` rule starts a background program.

#### 20. `./internal/install/litty.tmux` and `./internal/install/install.go` (Create)

*   **Type / Scope**: tmux configuration snippet. `install.go` holds `//go:embed litty.tmux` and exports `Render(bin) (string, error)` (the snippet with `@LITTY@` replaced; it refuses a path that is not absolute or has a character outside `[A-Za-z0-9/._-]`), `Edits(bin) string` (the three edits of file 21) and `CopyPacks(dir) (copied, kept []string, err error)` (file 2). `install_test.go` tests all three. `litty install` writes the snippet to `~/.config/litty/litty.tmux`.
*   **Proposed Changes**:

    ```text
    run-shell -b '@LITTY@ daemon >/dev/null 2>&1; true'
    bind-key a switch-client -T litty
    bind-key -T litty p run-shell -b "tmux display-popup -c '#{client_name}' -E -w 80% -h 80% -e 'LITTY_CLIENT=#{client_name}' '@LITTY@ programs'"
    bind-key -T litty s run-shell -b '@LITTY@ pause >/dev/null 2>&1; true'
    bind-key -T litty r run-shell -b '@LITTY@ resume >/dev/null 2>&1; true'
    ```

    *   **No hooks.** The daemon learns about window and session switches from its control clients.
    *   **Keys.** prefix `a` opens a `litty` key table: `p` lists programs, `s` pauses and `r` resumes. In the author's configuration prefix `L` is resize, `P` is choose-buffer and `U` is urlscan, and `a` is free.
    *   **Restore.** The tmux-assistant-resurrect hooks (`tmux-assistant-resurrect.tmux:71-72`) are not touched. Restores are handled by arming (file 19).

#### 21. `/home/john/.tmux.conf.local` (Modify)

*   **Type / Scope**: user tmux theme configuration (oh-my-tmux). `~/.tmux.conf` is not edited. `litty install` prints these three edits with the absolute path filled in.
*   **Proposed Changes**:
    *   **Snippet.** Add `source-file -q ~/.config/litty/litty.tmux` after line 454, the end of the user-customizations section (lines 398–455), directly above the `# -- tpm` block.
    *   **Status line.** In `tmux_conf_theme_status_right` (line 279):
        *   insert `#(<abs path> status) , ` before `%R`, where `<abs path>` is the binary's absolute path. `#()` runs with tmux's global `PATH`, which need not contain `~/.local/bin`;
        *   replace `#{pairing}` with `#{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}`. While the daemon is attached (`@litty_cc` set), its control client is not counted; while it is off, the mark behaves as before. `⚇` is the theme's default pairing symbol.
    *   **Window flag.** In `tmux_conf_theme_window_status_format` (line 202) and `tmux_conf_theme_window_status_current_format` (line 220), append `#{?@litty_attention, ⚑,}`. This is a marker distinct from the bell's `!`.

#### 22. `./packs/claude.rules`, `./packs/codex.rules`, `./packs/agy.rules`, `./packs/omp.rules`, `./packs/packs.go` and `./fixtures/<agent>/<version>/` (Create)

*   **Type / Scope**: rule packs.
*   **Proposed Changes**:
    *   **Measured values** (recordings of 2026-12-07; versions claude 2.1.337, codex 0.174.0, agy 1.5.25, omp 19.4.3 and 19.4.8, at 120×40):

        | Pack | `program` | `prompt_rows` | `footer_rows` | Commit | Documented `cursor_line` |
        |---|---|---|---|---|---|
        | `claude.rules` | `claude` | 9 | 2 | the digit alone | `^❯[ \x{00A0}]*$` (the empty input row ends in a no-break space) |
        | `codex.rules` | `codex` | 13 | 1 | the digit alone | `^› ?(Ask Codex to do anything)?$` |
        | `agy.rules` | `agy` | 13 | 2 | the digit alone | `^>$` |
        | `omp.rules` | `omp` | 6 | 6 | key-less: Down/Up, then Enter | none: the input box has no stable cursor row |

        No pack sets `confirm`, because no recorded prompt needs Enter after the key. omp's `option_line` is `^│ (?:(?P<sel>❯)|\s) (?P<label>Approve(?: \w+ for this session)?|Deny)\s*│\s*$`; its "Approve … for this session" option needs `allow_dont_ask: true`.
    *   **Each pack contains:**
        *   one live rule, "`<agent>`-approval-waiting", with only `program` set, that matches the agent's approval text and runs `popup(text=…, target="source")`;
        *   commented examples whose lines start with `#| ` (remove the prefix to use one): an approve and a decline `answer()` rule with the measured `prompt_rows` and `footer_rows`, `dry_run: true`, and for omp the key-less `option_line`;
        *   a commented `type` example with the agent's `cursor_line` (none for omp).

        There is no question-menu example: whether a digit commits a question menu is untested.
    *   No pack approves anything by default.
    *   Fixtures use the file 11 format and were recorded with `scripts/record-fixture.sh` (file 8): `approval`, `idle`, `question` and `long-answer` screens, plus `trust` screens for claude, codex and agy; omp 19.4.3 has only `approval` and `idle`. They live in `fixtures/<agent>/<version>/`, where `<agent>` is the pack's file name without `.rules`.
    *   `packs.go` embeds `*.rules` with `go:embed` as `packs.FS`; `litty install` copies them into `RULESDIR` with `O_EXCL` and mode 0600 (file 2).

#### 23. `./internal/fixture/packs_test.go` (Create)

*   **Type / Scope**: rule pack tests.
*   **Proposed Changes**:
    *   For every `packs/<agent>.rules` file, run the `litty test` logic over every fixture in `fixtures/<agent>/*/` and fail on any difference. This catches a pack that breaks when an agent changes its wording or layout.
    *   Every `#| ` example rule, uncommented, gives `would_answer` on every approval fixture of its agent and nothing on the other fixtures.
    *   Each documented `cursor_line` matches the input row of the agent's `idle` fixtures (omp is skipped).

#### 24. `./internal/popup/*_test.go` (phase 4) and `./internal/run/*_test.go` (phase 6) (Create)

*   **Type / Scope**: unit tests.
*   **Proposed Changes**:
    *   **Popup:**
        *   a `last_used` request with no client waits, then is shown when a client appears;
        *   a `source` request for the client's current window is shown as soon as it is queued;
        *   a `display-popup` process that exits without a `.started` marker returns its request to the front of the queue;
        *   the chosen client's name is in the request file before `display-popup` starts;
        *   expired requests are dropped and audited;
        *   control clients and `_litty` clients are never chosen;
        *   a flag calls `IgnoreBell` before it writes the BEL;
        *   body names are fixed; a showing client gets no second popup; `last_used` goes to the most active client; `source` comes before `last_used`, oldest first; the queue limit drops the oldest; `@litty_attention` is cleared when its window has no request; the `.started` marker's path and mode; the request file's mode;
        *   `litty warn` (`warn_test.go`): ignores keys for 500 ms, closes on `q` or Esc and switches; `--plain` closes on any key without switching; a bad pane is refused and EOF closes;
        *   integration (`LITTY_TMUX_IT=1`): a popup opens, runs and finishes; a request waits out another popup; a warning ignores an early key, then switches to the source pane.
    *   **Run:**
        *   `run-exec --window` and `run-exec --req` read the same run file, change to the recorded folder and record the exit code;
        *   a dash-leading non-literal argument is refused;
        *   `TYPESAFE_API_KEY` is absent from the child's environment;
        *   a folder named `#(touch x)` is never seen by tmux;
        *   a background run file whose window is gone is deleted at daemon start, and a popup run file is not (daemon test `TestStartCleansLeftoverRequestAndRunFiles`);
        *   `Start` writes the run file and queues a popup request, or creates `_litty` on first use, uses `new-window` when the session exists or `new-session` loses the race, and removes the run file when queueing or tmux fails;
        *   a program that cannot start exits 127, a signal gives 128 + signal; a missing run file fails; `--req` marks the request started; exactly one of `--req` and `--window`;
        *   `litty programs` lists windows with a run file and switches to the chosen one; `q` and bad input switch nothing; no `_litty` session shows none; the client name is required;
        *   integration (`LITTY_TMUX_IT=1`): a background run uses `_litty` in a folder tmux never parses; a popup run shows in the client, and `programs` switches to a background run.

#### 25. `./README.md` (Create)

*   **Type / Scope**: user documentation.
*   **Proposed Changes**:
    *   **Install:** `go build -o ~/.local/bin/litty ./cmd/litty`, then `litty install`, then the three `~/.tmux.conf.local` edits it prints, then point the `@plugin` lines for tmux-resurrect and tmux-assistant-resurrect at the `postfix/` forks (files 28 and 29).
    *   **Config file:** `jev_model` and `jev_key_file`.
    *   **Rules:** the folder `~/.config/litty/rules/`, file order and priority; the format, options and actions; the refusal reasons; the advice to start new rules with `dry_run: true`.
    *   **Audit log:** its path, `daemon.log`, and `logrotate`.

#### 26. `./FULL-SPEC.md` (Modify)

*   **Type / Scope**: superseded specification.
*   **Proposed Changes**: Add one line at the top: "Superseded by `docs/designs/tmux-automation-engine.md`: the browser workspace was replaced by a tmux automation engine." The rest stays, because the Jev data policy (10.2–10.3) is cited from it.

#### 27. `./internal/config/config.go` and `./internal/config/config_test.go` (Create)

*   **Type / Scope**: paths and the configuration file, shared by the CLI, the daemon and the popup bodies.
*   **Proposed Changes**:
    *   `RunDir()`, `StateDir()`, `ConfigDir()` (`~/.config/litty`) and `RulesDir()` return the paths defined at the top of this plan and create them with mode 0700 on first use. `ConfigFile()` is `ConfigDir()/config`.
    *   `ConfigPath()` and `RulesPath()` return `~/.config/litty` and `RULESDIR` without creating anything; the gate's `litty_config` check uses them (file 12).
    *   `ServerRunDir(socketPath)` returns `SRUNDIR` and creates it. With `LITTY_TEST_ROOT` set, every path lives under it: `run`, `state` and `config` (which holds `rules`).
    *   `LockPath(socketPath string) string` returns `RUNDIR/<hex sha256 of socketPath>.lock`.
    *   `Load() (Config, error)` parses `~/.config/litty/config`: `key=value` lines, whole-line `#` comments, and an error for any unknown key. It refuses a file not owned by the user or with any group or other permission bit. A missing file gives an empty `Config`.
    *   `Config{JevModel, JevKeyFile string}`, and `Config.JevKey()`, which reads `JevKeyFile` (refused unless it is a mode-0600 file owned by the user) or falls back to `TYPESAFE_API_KEY`.
    *   **Tests:** parsing, comments, an unknown key, a mode refusal, a missing file, the key-file fallback, `RunDir` with and without `/run/user/<uid>` (using a root folder passed in by the test), `LITTY_TEST_ROOT` moving every path and creating it 0700, and `ServerRunDir` and `LockPath`.

#### 28. `/home/john/.tmux/plugins/tmux-assistant-resurrect/scripts/restore-assistant-sessions.sh` (Modify)

*   **Type / Scope**: the installed restore plugin in the author's tmux setup. Built: the change is on the fork `postfix/tmux-assistant-resurrect`.
*   **Proposed Changes**: In `wait_for_session_client` (line 52), add `-f '#{?client_control_mode,0,1}'` to the `tmux list-clients -t "$pane_id"` call on line 54. The engine's control client then does not count as an attached terminal, and restored agents again wait, once per session and for up to 5 s, for a real terminal before they start, as the plugin intends. The plugin itself calls this wait best effort. It is delivered through the author's fork, as for file 29.

#### 29. `/home/john/.tmux/plugins/tmux-resurrect/scripts/save.sh` and `restore.sh` (Modify)

*   **Type / Scope**: the installed tmux-resurrect plugin. Built: the changes are on the fork `postfix/tmux-resurrect`. Needed because the spike showed that a tmux command without `-c` resolves to an engine control client from the daemon's attach until the person's next key press, and always in a session with no real client.
*   **Proposed Changes**:
    *   Add a helper `real_client` to `scripts/helpers.sh` that prints the name of the most recently active non-control client: `tmux list-clients -f '#{?client_control_mode,0,1}' -F '#{client_activity} #{client_name}' | sort -rn | head -1 | cut -d' ' -f2-`.
    *   `save.sh:218`: `tmux display-message -p` gains `-c "$(real_client)"`, so the saved client state is the person's.
    *   `restore.sh:212-213, 232, 235, 321, 346`: each `tmux switch-client` gains `-c "$(real_client)"`. The patch stores the name once per function (`local rc="$(real_client)"`) and passes `${rc:+-c "$rc"}`, so an empty name adds no `-c`.
    *   `restore.sh:279-283` (`handle_session_0`): `tmux display -p "#{client_session}"` and `tmux switch-client -n` gain `-c "$(real_client)"`, so session 0 is killed only after the person's client has left it.
    *   `process_restore_helpers.sh:18-19` (`restore_pane_process`): `tmux switch-client` gains `-c "$(real_client)"`, and `tmux select-pane -t "$pane_index"` names the full target `"${session_name}:${window_number}.${pane_index}"`, because a bare pane index is resolved through the current client.
    *   **Delivery (author's choice, 2026-12-07): GitHub forks.** The changes are committed on `postfix/tmux-resurrect` (master, f40133e) and `postfix/tmux-assistant-resurrect` (main, aff1563). `~/.tmux.conf.local` names the forks in its `@plugin` lines, and the installed checkouts track them, so TPM updates pull the patched code. Keeping a fork current means merging its upstream from time to time.
    *   With no real client attached, `real_client` prints nothing, the `-c` is left out, and the call behaves as before.

#### 30. `./internal/testroot/testroot.go` and each package's `testmain_test.go` (Create)

*   **Type / Scope**: test isolation, added during the build.
*   **Proposed Changes**:
    *   `testroot.Run(m *testing.M) int` sets `LITTY_TEST_ROOT` to a fresh folder under `TMPDIR` when it is unset, runs the tests, removes the folder and returns the exit code.
    *   Every package whose tests can reach `internal/config` (`audit`, `config`, `daemon`, `fixture`, `gate`, `jev`, `popup`, `rules`, `run`, and `cmd/litty`) calls it from its `TestMain`, so no test creates folders or files in the real home.

### Build order

Each phase ends with its tests passing. All eight phases are done (v1, 2026-12-07); the order is kept as the record of how the build ran.

1.  **Spike.**
    *   Run `git init`.
    *   Files 1, 2 (with `test` and `install` stubbed), 3–8, 27 and 30.
    *   Record the stream fixtures and the screen fixtures for all four agents, with sizes, cursor and footer positions.
    *   Answer every Open Question, including one live Jev call and the cel-go residual check, and update this design.
2.  **Rules.** Files 9–10 and `internal/rules/rules_test.go` of file 11.
3.  **Gate.** Files 12–13 with the `Warner` stubbed and the integration test, the `internal/fixture` part of file 11, and `litty test` in file 2.
4.  **Daemon, audit, popups.**
    *   Files 14, 18, 19, 20, 21, 28, 29, the popup tests of file 24, and `install` in file 2, writing the snippet only. (File 15 was removed by decision 25 before it was built.)
    *   `run` is stubbed to `refused:not_built`, and `llm` to always abstain.
5.  **Packs.** Files 22, 23 and 25, and the pack copy of `install`.
6.  **Programs.** File 16 and the run tests of file 24.
7.  **Jev.** File 17.
8.  **Spec note.** File 26.

### Verification Plan

Run every command from `/home/john/WorkSpace/litty` inside the scope the author's rules require, with temporary files on disk:

```text
TMPDIR=/home/john/.local/state/claude-tmp/litty \
systemd-run --user --scope -q -p TasksMax=512 -p MemoryMax=16G -- timeout 900 <command>
```

*   **Compilation/Build**: `go build ./...`
*   **Unit Tests**: `go test ./...`. This includes the pack fixtures (file 23).
*   **Static Analysis & Linting**: `go vet ./...`
*   **Test Coverage Requirement**: every refusal reason in `gate.Check`, every branch of `Engine.Eval` and every episode and arming transition has a failing-first test. There is no percentage target.
*   **E2E/Integration**: for each of `tmux screen gate popup run daemon`, run `LITTY_TMUX_IT=1 LITTY_TMUX_SOCKET="-L litty-it-$p" TMUX_TMPDIR=/home/john/WorkSpace/.litty-scratch/it LITTY_TEST_ROOT=/home/john/WorkSpace/.litty-scratch/it/$p go test -count=1 ./internal/$p/ -run Integration`, one package at a time with its own socket, because packages that share a socket break each other's tests. Each runs on a private tmux server, never the author's own, with its own rules, state and audit log under `LITTY_TEST_ROOT`.
*   **macOS**: untested until a macOS machine is available (Open Questions). Unit tests cover the `ps` paths of file 5 with fake output.
*   **Live Jev**: `LITTY_JEV_LIVE=1 go test -count=1 ./internal/jev/ -run TestLive`, with `jev_key_file` set in the config (or `TYPESAFE_API_KEY`) and optionally `LITTY_JEV_MODEL`. It calls the real API, so it runs only on request; it passed on 2026-12-07 (Open Questions).
*   **Manual acceptance**:
    1.  Run CUJs 1–5 by hand in the author's tmux, first with every rule set to `dry_run: true`, then live.
    2.  Check that `audit.jsonl` has one line per action and no screen text.
    3.  Check that `litty:off` shows after `kill -9` of the daemon.

--------------------------------------------------------------------------------

*Drafted with EGM*
