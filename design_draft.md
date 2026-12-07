# tmux Console Automation Engine

*   **Author:** OKF Workspace
*   **Status:** Draft
*   **Date:** 2026-12-06

--------------------------------------------------------------------------------

## Overview

The engine is a background program for tmux on Linux and macOS. It watches the text that every tmux pane shows and runs user-written rules against it. A rule can:

*   type text or a prompt into the pane;
*   answer a question or press an approve key at a program's prompt;
*   show a popup;
*   start a program.

The engine works the same way for every console program, including the coding agents Claude Code, Codex, Agy and Oh-my-pi. In that sense the rules act like a universal hook system, but the engine uses no agent's own hook mechanism. Everything it knows comes from what the program draws on screen, and everything it does goes through tmux.

The engine also lets a program show a file to the person at the keyboard. The program prints a request line with the file's path, and a rule opens the file in a full-screen popup. The file's contents never pass through the program.

tmux keeps doing what it already does: terminals, layout, scrollback, window list, detach and reattach, and save and restore through tmux-resurrect. The engine keeps only its rule file and an audit log.

This design replaces the browser-based "Agent Session Workspace" specification in `FULL-SPEC.md`.

## The Problem

Running several coding agents and other long-lived console programs side by side in tmux leaves the person at the keyboard doing repetitive work by hand:

*   **Watching for prompts.** Each agent stops and waits at its own approval or question prompts. The person has to notice which pane is waiting and answer, even for answers that are always the same.
*   **Repeating fixed replies.** Many answers follow a pattern the person could state once, such as "approve `git status`", "answer this question with 2", "type `continue` when this message appears" or "press Ctrl-C when this build has hung for five minutes". There is no single place to write such patterns once and have them apply to every program.
*   **Showing files costs agent context.** When an agent wants the person to review a file (a plan, a diff, a diagram), the usual ways cost context. Either the agent prints the file, which puts the whole file into its context window, or the person copies the path and opens it by hand.
*   **Each agent has its own hook system, or none.** Claude Code, Codex, Agy and Oh-my-pi each configure automation differently, and generic console programs have no hooks at all.

The proposed solution is one engine with one rule language that reads every pane's screen and acts through tmux. Rules are written in a small `.rules` format whose conditions are CEL (Common Expression Language) expressions, so one rule file covers every program.

## Goals

1.  **One rule set for every console program.** The same rules, written once, apply to Claude Code, Codex, Agy, Oh-my-pi and any other program running in a tmux pane, with no per-program code in the engine.
2.  **Rules can act like the person at the keyboard.** A rule can type text, answer questions and press approve keys in a pane.
3.  **Never send a key to the wrong prompt.** Before any key is sent, the engine itself confirms that the prompt the rule matched is live on screen. That means it is the last block on screen, at the cursor, shown once, in the expected program. If any check fails, the engine sends nothing and shows a warning popup instead. No rule can turn these checks off. A prompt occurrence receives at most one automatic action, and a send whose result is unclear is never repeated.
4.  **Never type over the person.** If someone typed in the target pane in the last few seconds, the engine waits until typing stops and checks the screen again before acting.
5.  **Show files without spending agent context.** When a program prints `/artifacts <path>`, a rule opens that file (or a listing of that folder) in a full-screen tmux popup with a viewer chosen by file type. The program's context holds only the path.
6.  **Rules can be scoped to one project.** A rule can apply to all panes, or only to a given program running in a given project directory, for example Claude Code in `/home/john/WorkSpace/litty`.
7.  **Rules can ask a model.** A rule condition can call `llm("question")` for a yes/no answer or `llm_choice("question", [options])` to pick one option. By default both ask Jev a closed question about a redacted screen excerpt. Each rule can choose a different model.
8.  **Every action is recorded.** An audit log records each send and each refusal: time, rule, pane, action, reason and a hash of the screen. Screen text itself is not stored.
9.  **Nothing breaks when the engine stops.** If the engine is stopped or crashes, every program keeps running in tmux, nothing is approved, and nothing is lost.

## Non-Goals

*   **Agent-specific hook systems.** The engine does not read, write, replace or call Claude Code hooks, Codex `permission_request`, Antigravity hooks, or Orca. Rules only behave like hooks.
*   **Blocking actions that show no prompt.** A screen rule reacts to what a program has drawn. It cannot stop a tool that runs without first showing a prompt.
*   **An artifact store.** The engine keeps no copies, versions, lists or metadata of artifacts. Programs own their files.
*   **Its own save and restore.** tmux-resurrect and the installed tmux-assistant-resurrect plugin already do this.
*   **A browser interface, a side panel, or a graphical rule editor.** Rules are edited as text.
*   **Windows.**
*   **Inline images and sixel graphics.** Viewers are text based.
*   **Protection against code running inside panes.** Any process in a pane can run `tmux send-keys` itself. The engine's guarantees cover only its own rules.

## Open Questions

*   **tmux behaviour not yet tested.** These points were recalled from memory, not measured, and are scheduled for the first spike:
    *   whether control-mode output arrives only for the control client's own session;
    *   whether `display-popup` blocks the command queue that issued it;
    *   when tmux disconnects a control client that falls behind;
    *   which program name tmux reports for agents installed through npm.

## Critical User Journeys (CUJs)

### CUJ 1: Auto-approve a known safe command

*   **Given**: Claude Code runs in a pane in `/home/john/WorkSpace/litty`. A rule scoped to Claude Code in that project matches the approval prompt for `git status` and presses the option labelled "Yes".
*   **When**: Claude Code shows "Do you want to proceed?" for `git status`.
*   **Then**:
    *   The engine confirms the prompt is live: last block on screen, at the cursor, shown once, and the pane runs `claude`.
    *   It sends the key for "Yes" exactly once and confirms that the prompt changed.
    *   It writes one audit entry.
    *   A redraw of the same prompt triggers nothing more.

### CUJ 2: Refuse and warn when the screen does not match

*   **Given**: The same rule.
*   **When**: The prompt shows a different command, or the "Do you want to proceed?" text appears only inside a file the agent printed, or the person has scrolled the pane into copy mode.
*   **Then**:
    *   The engine sends nothing.
    *   It flags the window in the status line and shows a warning popup.
    *   The popup ignores keys for about half a second, closes only on Escape or q, and switches to the pane after it closes.
    *   The person answers in the program's own terminal.

### CUJ 3: Show an artifact without filling the agent's context

*   **Given**: Codex is told in its AGENTS.md to print `/artifacts <path>` when it wants the person to review a file. A rule matches that line.
*   **When**: Codex prints `/artifacts docs/plan.md`.
*   **Then**:
    *   The rule resolves the path against the pane's folder.
    *   It opens a full-screen tmux popup showing the file in glow, on the client the rule targets.
    *   Codex's context contains only the printed line.

### CUJ 4: Rule-driven reply in a long-running program

*   **Given**: A rule in the `.rules` file matches when a build program in a pane has been idle for more than 300 seconds and `llm("Is this build hung waiting for an interactive prompt?")` answers yes.
*   **When**: The build stalls.
*   **Then**:
    *   The engine asks Jev only after the deterministic part of the condition has passed, and sends only a redacted screen excerpt.
    *   On a yes above the threshold, it sends Ctrl-C through the same live-prompt checks.
    *   If Jev is unreachable, the rule does not fire, and the engine reports the outage once.

### CUJ 5: Engine survives restarts

*   **Given**: Several agents run in tmux, and the engine is running.
*   **When**: The machine restarts, and tmux-resurrect with tmux-assistant-resurrect restores the panes and resumes the agent conversations.
*   **Then**:
    *   The engine starts again from `tmux.conf`.
    *   It ignores replayed pane contents and prompts that were already on screen when it started.
    *   Per-project rules apply again, because each restored pane has the same program and folder.

## Technical Plan (Architecture)

### Decisions this plan rests on

*   **Language: Go.** Rules use `cel-go`, the reference CEL implementation. Each pane's screen is rebuilt by a Go terminal emulator (`charmbracelet/x/vt`, with `vt10x` as fallback). The first spike must show that the emulator reproduces what Claude Code and Codex draw.
*   **Output feed: tmux control mode.** The engine holds one control-mode connection (`tmux -C`) per tmux session. That connection carries pane output, window and pane events, and flow control.
*   **Name.** The program is called `litty` (after the project folder). Its tmux user options start with `@litty_`.

### Components

```text
                        tmux server
  ┌──────────────────────────────────────────────────────────────┐
  │  sessions / windows / panes (agents and other programs)      │
  └───────┬─────────────────────────────▲──────────────▲─────────┘
          │ %output, %window-*, %layout │ capture-pane │ send-keys, display-popup,
          │ (one control client per     │ (separate    │ set-option (separate
          │  session)                   │  process)    │  tmux processes)
  ┌───────▼─────────────────────────────┴──────────────┴─────────┐
  │ litty daemon                                                 │
  │                                                              │
  │  1 Session watcher ──► 2 Pane screens (emulator per pane)    │
  │                              │                               │
  │                              ▼                               │
  │                        3 Event builder                       │
  │                    (new lines, screen, pane facts)           │
  │                              │                               │
  │                              ▼                               │
  │  6 Jev client ◄──────── 4 Rule engine (.rules, CEL)          │
  │                              │ matched rule + action         │
  │                              ▼                               │
  │                        5 Action gate                         │
  │                ┌─────────────┼───────────────┐               │
  │                ▼             ▼               ▼               │
  │          Guarded send     Popup        Start program         │
  │                                                              │
  │  7 Audit log (JSONL)        8 Lifecycle (lock, heartbeat)    │
  └──────────────────────────────────────────────────────────────┘
          ▲
          │ `litty reload`, `litty pause`, `litty programs`, `litty view`
     user hotkeys / shell
```

**1. Session watcher.**

*   At start, the engine lists sessions and opens one control-mode client per session.
*   Each client runs `refresh-client -f ignore-size,pause-after=<seconds>`, so it never changes window sizes and tmux pauses its output instead of disconnecting it.
*   `%sessions-changed` adds or drops clients as sessions come and go.
*   If a client is paused or disconnected, every pane in that session is marked "gap": rules ignore that pane until the next resync.

**2. Pane screens.**

*   Each pane gets its own emulator, seeded once from `capture-pane -p -e` when the pane is first seen.
*   The emulator is then fed the decoded `%output` bytes and resized on `%layout-change`. It never answers terminal queries: tmux does that for the real terminal.
*   After a gap, the emulator is reseeded from `capture-pane`.

**3. Event builder.**

*   Output is collected per pane for a short settle time (about 100 ms after the last byte, capped at 1 s, so spinners cannot delay events for ever). The builder then produces one event with:
    *   `new_lines`: rows that changed or scrolled in since the last event;
    *   `screen`: the full visible text;
    *   pane facts: `pane.command`, `pane.cwd`, `pane.project`, `pane.idle_seconds` and `pane.session`.
*   `pane.command` comes from `#{pane_current_command}`. When that is `node` or a shell wrapper, it comes from the process tree under `#{pane_pid}` instead.
*   `pane.project` is the git root above `pane.cwd`, cached per folder, or the folder itself outside a repository.
*   Panes are ignored for a few seconds after they are created or restored, and during a tmux-resurrect restore. Replayed contents therefore fire nothing.

**4. Rule engine.**

*   `litty` reads `~/.config/litty/rules.rules` (the same path on Linux and macOS), in the author's format:

    ```text
    rule "<name>" [priority: <n>, cooldown: <duration>, ...] { <CEL expression> } -> <action>(<named args>)
    ```

*   **Parsing.** A small hand-written parser reads the header and the action. It passes the body to `cel-go` for compiling. It tracks string literals, so braces inside regex strings do not end the body.
*   **Loading.** All rules compile together. If any rule fails to compile, the previous rule set stays active and `litty reload` reports the error with a line number.
*   **CEL environment.**
    *   Variables: `new_lines`, `screen`, `pane.*`.
    *   Functions:
        *   `has_keyword(list)`: any of the listed words or phrases appears in the input;
        *   `matches(regex)`;
        *   `extract(regex)`: returns the first capture group, for example the path in `/artifacts <path>`;
        *   `llm(question)`: yes/no;
        *   `llm_choice(question, options)`: returns the chosen option, or `""` below the threshold.
    *   `has_keyword`, `matches` and `extract` read `new_lines` by default, and `screen` when a rule sets `[input: screen]`.
    *   Each evaluation has a cost limit. An error or exceeded limit counts as "no match" and is logged once per rule.
*   **Evaluation order.** For each event, rules run by descending priority, then file order. Each rule has a `stop` option, default true: the first rule whose action is accepted ends processing for that event.
*   **Calling `llm()` only when needed.** The engine first evaluates a condition with every `llm()` and `llm_choice()` call treated as unknown, using `cel-go` partial evaluation.
    *   Definitely false: the rule is skipped without calling a model.
    *   Unknown: the engine calls the model for each `llm()` or `llm_choice()` question the result depends on, then evaluates again.

    This keeps `(A) || llm(...)` from asking the model on every output change.
*   **Episodes.** For each pane and rule, the matched text (or the matched prompt block, for key-sending actions) is hashed into an episode key.
    *   An episode receives at most one action.
    *   A new action needs a new episode, and the rule's `cooldown` must have passed.
    *   Text the engine typed itself is remembered for a few seconds and ignored when it echoes back.

**5. Action gate.** Every action leaves through one of three paths.

*   **Guarded send** (`type(text)`, `keys(...)`, `answer(label)`):
    1.  **Typing wait.** If a client whose current pane is the target received a keypress in the last few seconds (`#{client_activity}`), wait until typing stops, then continue from step 2.
    2.  **Live-prompt checks** on a fresh `capture-pane`, run as a separate `tmux` process:
        *   the matched block is the last non-blank block on screen and touches the cursor row;
        *   it appears exactly once;
        *   the pane still runs the program, and is in the project, that the rule matched;
        *   for `answer(label)`, the option is found by its label, not its number;
        *   options containing "don't ask again" are refused unless the rule sets `allow_dont_ask: true`;
        *   the pane is not in copy mode and its input is not disabled.

        Any failure: send nothing, then show the warning popup.
    3.  **Atomic send.** One `tmux if-shell -F` command list re-checks copy mode, input-off, a fixed text anchor from the rule and the `@litty_paused` switch, then sends the keys. tmux runs it without processing pane output in between. Multi-line text is pasted with `set-buffer` + `paste-buffer -p -d`.
    4.  **Post-send check.** After about 300 ms, capture again. If the prompt is unchanged, the send is marked "uncertain", the engine shows a warning, and nothing is resent.

    **Remaining race.** Keys can still arrive before the program has drawn a new prompt that it decided on just before the send. tmux cannot close that gap.
*   **Popup** (`popup(...)`, `view(path)`, warnings):
    *   Popups are opened by a separate `tmux display-popup -c <client>` process, never through the control connection, so an open popup cannot block the engine.
    *   Each popup action has a target:
        *   `target: last_used` picks the client with the latest `#{client_activity}` and shows the popup at once;
        *   `target: source` rings the bell in the source pane, so the window shows tmux's bell flag `!` in the status line, and records the queued popup in `@litty_attention`. The popup opens when a client switches to that window: a tmux `session-window-changed` hook runs `litty popup-pending`.
    *   With no client attached, popups wait and open from the `client-attached` hook.
    *   Warning popups ignore keys for about 500 ms and close only on Escape or q. The switch to the source pane happens after the popup closes.
    *   `view(path)` resolves the path against the pane's folder and opens only regular files under a size cap, or a folder listing. It picks a viewer by file type:
        *   `glow -p` for Markdown;
        *   `bat` for code;
        *   `delta` for diffs;
        *   `mermaid-ascii` for `.mmd` files;
        *   `pdftotext -layout <file> - | less -R` for PDF;
        *   `less -R` otherwise.
*   **Start program** (`run(argv..., show: popup|background)`):
    *   `show: popup` runs the program inside `display-popup -E`.
    *   `show: background` runs it in a window of a hidden tmux session named `_litty`, kept open after exit. The hotkey `litty programs` opens a popup listing those programs with their state (running, exited with code) and lets the person open one.
    *   Arguments are passed as an argument list, never through a shell. Text extracted from the screen is refused if it starts with `-`.

**6. Jev client.**

*   `llm(question)` and `llm_choice(question, options)` send a redacted excerpt of the event's text and the closed question to the configured model: Jev by default, or another model named in the rule's header (`[model: <name>]`).
*   Jev answers with probabilities. A yes counts only at or above the threshold, and a choice counts only when its probability is at or above the threshold.
*   **Redaction:** before sending, strings that look like keys, tokens or passwords are replaced. If redaction removes the text the question depends on, the call abstains (no match).
*   **Limits:** answers are cached per screen hash and question. At most one request per pane and two overall are in flight, with a 5-second timeout.
*   **Outages:** on an outage the rule does not fire, and the engine reports the outage once.

**7. Audit log.** One JSON line per send, refusal, popup and program start goes to `$XDG_STATE_HOME/litty/audit.jsonl` (or `~/.local/state/litty/` when that variable is unset). Each line holds the time, rule, pane, project, action, result (`sent`, `refused:<reason>`, `uncertain`) and a SHA-256 of the screen. Screen text is never stored.

**8. Lifecycle.**

*   `tmux.conf` starts the daemon with `run-shell -b 'litty daemon'`.
*   A lock file under `$XDG_RUNTIME_DIR/litty/` (or `~/.local/state/litty/` on macOS), keyed by the tmux socket path, ensures one daemon per tmux server.
*   The daemon writes a heartbeat to `@litty_status`. The status line shows it, so a dead engine is visible rather than looking like "no rule matched".
*   `litty pause` and `litty resume` flip `@litty_paused`, which the atomic send checks.
*   Restore handling chains onto the existing tmux-assistant-resurrect hook options:
    *   `@resurrect-hook-pre-restore-all` pauses the engine;
    *   `@resurrect-hook-post-restore-all` resumes it after the existing command.

### Command-line interface

| Command | Purpose |
|---|---|
| `litty daemon` | Run the engine (started from `tmux.conf`). |
| `litty reload` | Recompile the rule file and report errors; keep the old rules on failure. |
| `litty test <rules> <fixture-dir>` | Run rules against recorded screens and print which rules would act, without touching tmux. |
| `litty pause` / `litty resume` | Stop or restart all sends. |
| `litty view <path>` | Viewer dispatcher used inside popups. |
| `litty programs` | Popup list of programs started by rules. |
| `litty popup-pending` | Called by tmux hooks to show queued popups. |

### Per-program knowledge

Prompt layouts and approve keys for Claude Code, Codex, Agy and Oh-my-pi live in rule packs. These are `.rules` files plus recorded screens under `fixtures/<agent>/<version>/`, checked with `litty test`.

The artifact convention is one entry per agent: an AGENTS.md or CLAUDE.md line telling the agent to print `/artifacts <path>`, plus the rule that opens it.

## Alternatives Considered

### Alternative A: Browser workspace with a web terminal (the earlier `FULL-SPEC.md` design)

*   **Pros**:
    *   Full-fidelity rendering of Mermaid, PDF, images and HTML previews in the browser.
    *   Native Windows support.
*   **Cons**:
    *   It rebuilds what tmux already provides: terminal hosting, replay, reconnect, layout, splits, attention, and save and restore.
    *   It adds a local web server, with authentication and origin checks to secure.
    *   It needs a patched browser terminal adapter and per-OS packaging of Node and native PTY bindings.
*   **Reason for Rejection**: Rejected by author. The application runs in tmux, and Windows is not needed. The one remaining advantage, rendering fidelity, does not justify rebuilding tmux.

### Alternative B: A full-screen TUI that hosts its own terminals inside tmux

*   **Pros**:
    *   The application fully controls layout and drawing.
*   **Cons**:
    *   Running Claude Code and Codex through an emulator inside another emulator causes display and key-handling bugs: extended keys, bracketed paste, synchronized output.
    *   It amounts to rebuilding tmux inside tmux.
*   **Reason for Rejection**: Rejected by author. tmux already hosts the programs, and the engine only needs to read and write panes.

### Alternative C: Automation that never answers questions or approvals

*   **Pros**:
    *   No risk of a wrong automatic approval.
*   **Cons**:
    *   It removes the main thing the engine is for.
*   **Reason for Rejection**: Rejected by author. Answering questions and pressing approve keys is a core purpose. `FULL-SPEC.md` lines 45, 540, 650, 668 and 706 forbade it; that was a misreading of the author's request to remove answer forms from the UI. Safety comes instead from the engine's live-prompt checks (Goal 3).

### Alternative D: An Outlook-style form editor with condition and exception groups

*   **Pros**:
    *   Rules can be built without learning a syntax.
*   **Cons**:
    *   A large UI to build and maintain.
    *   Nested conditions are clumsy as forms.
    *   It does not fit a terminal-only product.
*   **Reason for Rejection**: Rejected by author in favour of the text `.rules` format with CEL conditions.

### Alternative E: Using agent-specific hook systems (Claude Code PreToolUse/PermissionRequest, Codex `permission_request`, Orca)

*   **Pros**:
    *   Exact tool names and arguments.
    *   The ability to block a tool before it runs, even without a prompt.
*   **Cons**:
    *   A different integration for every agent, and none for generic console programs.
    *   It collides with hooks the author already runs (Orca).
    *   It mixes two automation systems.
*   **Reason for Rejection**: Rejected by author. The engine is screen-only and universal. "Hook" describes how rules behave, not an integration.

### Alternative F: An engine-side artifact store

This option covers stored copies or versions, a per-session list, an `artifact add` command, and "missing" markers.

*   **Pros**:
    *   History of what was shown, including files that were later deleted.
*   **Cons**:
    *   State to store, key and migrate.
    *   Sandboxed agents may not be able to write to it.
    *   Programs already keep their own artifacts.
*   **Reason for Rejection**: Rejected by author. The program owns its artifacts and asks for them to be shown with `/artifacts <path>`. Versioning is the program's job.

### Alternative G: Scoping rules by tmux window name, with names kept unique

*   **Pros**:
    *   A rule can target one specific window.
*   **Cons**:
    *   With `automatic-rename on`, names change with the running program, and duplicates are normal.
    *   Enforcing unique names means renaming windows.
    *   Any process can rename its window to take over a rule.
*   **Reason for Rejection**: Rejected by author in favour of per-project scope: the running program plus its project directory, written as a condition in the rule. That needs no renaming and survives a restore.

### Alternative H: An engine-level command allow-list with a shell parser

*   **Pros**:
    *   A fixed safety net against loose patterns, such as `git status.*` matching `git status; rm -rf ~`.
*   **Cons**:
    *   It duplicates what rules already express.
    *   It limits matching to one built-in policy.
*   **Reason for Rejection**: Rejected by author. What gets approved is decided by each rule's CEL condition (keywords, phrases, regular expressions). The engine adds only the live-prompt checks. Rule packs test their patterns against recorded screens.

### Alternative I: Rust or TypeScript instead of Go

*   **Pros**:
    *   Rust: stronger terminal emulators (`alacritty_terminal`, `vt100`).
    *   TypeScript: `@xterm/headless`, and the old spec's stack.
*   **Cons**:
    *   Their CEL libraries are third-party and less complete than `cel-go`. Cost limits, regex capture and partial evaluation, which the `llm()` gating depends on, are uncertain or missing.
    *   TypeScript also needs a Node runtime.
*   **Reason for Rejection**: Rejected by author in favour of Go. The emulator risk this accepts is tested in the first spike.

### Alternative J: `pipe-pane` per pane, or polling `capture-pane`, instead of control mode

*   **Pros**:
    *   `pipe-pane`: raw bytes per pane, and no extra attached clients.
    *   Polling: the simplest option, and it always reads the exact screen.
*   **Cons**:
    *   `pipe-pane` allows one pipe per pane, so it collides with logging plugins. A missed hook leaves a pane silently unwatched.
    *   Polling misses text that scrolls between reads, and contradicts decision 4 (rules trigger on streamed output).
*   **Reason for Rejection**: Rejected by author in favour of control mode. One connection per session carries output, events and flow control.

### Alternative K: Kitty-protocol viewers and inline images

*   **Pros**:
    *   Real images, diagrams and HTML in the terminal.
*   **Cons**:
    *   The author's terminal is GNOME Terminal (VTE 0.80), not kitty.
    *   Image passthrough through tmux is fragile.
*   **Reason for Rejection**: Rejected because the target terminal does not support it. Viewers are text based: glow, bat, delta, mermaid-ascii, pdftotext and less.

--------------------------------------------------------------------------------

## Non-Functional Requirements

*   **Security.**
    *   Rule files are trusted code: whoever can edit `~/.config/litty/rules.rules` can type into every pane. The engine refuses to load a rule file that is writable by group or others, or that belongs to another user.
    *   The Jev key is read from the `TYPESAFE_API_KEY` environment variable and is never logged.
    *   Screen text sent to Jev is redacted first (Technical Plan, component 6).
*   **Performance.**
    *   Rules run per settled event (about 100 ms after output stops, at most once a second for each pane), not per byte.
    *   CEL cost limits bound each evaluation.
    *   `llm()` is called only when the rest of the condition cannot decide.
*   **Rollout and rollback.**
    *   `litty pause` stops all sends at once.
    *   Removing the `run-shell` line from `tmux.conf` and killing the daemon removes the engine entirely. tmux and the programs in it are not changed.

--------------------------------------------------------------------------------

## Detailed Implementation Plan

The repository is `/home/john/WorkSpace/litty`, which is not yet a git repository. It is a Go module named `litty`, built with Go 1.26 against tmux 3.5a, both installed on the author's machine.

`glow`, `bat`, `delta` and `mermaid-ascii` are not installed. `litty view` falls back to `less -R` when a viewer is missing, and the README lists them as optional.

### Fixed values

Every timing and limit used below is a constant in the package named, so tests can refer to it.

| Constant | Value | Package |
|---|---|---|
| Settle time after last output | 100 ms, capped at 1 s | `daemon` |
| Ignore window after a pane is created or restored | 5 s | `daemon` |
| Typing quiet time before a send | 2 s | `gate` |
| Post-send check delay | 300 ms | `gate` |
| Echo memory for engine-typed text | 5 s | `rules` |
| Warning popup key-ignore time | 500 ms | `popup` |
| Largest file `litty view` opens | 10 MiB | `view` |
| CEL cost limit per evaluation | 100 000 | `rules` |
| Jev timeout, in-flight limits | 5 s; 1 per pane, 2 overall | `jev` |
| Jev yes threshold (default; `[threshold: n]` per rule) | 0.95 | `jev` |
| Control-mode pause-after | 10 s | `tmux` |

### Rule file format (complete)

```text
file    = { rule | comment | blank } ;
comment = "#" ... end of line ;
rule    = "rule" STRING [ "[" option { "," option } "]" ] "{" CEL "}" "->" action ;
option  = NAME ":" value ;            value = STRING | NUMBER | DURATION | BOOL | NAME
action  = NAME "(" [ arg { "," arg } ] ")" ;
arg     = NAME "=" CEL ;              (argument values are CEL expressions)
```

**Options.**

| Option | Meaning | Default |
|---|---|---|
| `priority` | Higher runs first; ties run in file order. | `0` |
| `cooldown` | Minimum time between two actions of this rule in one pane. | `0s` |
| `stop` | End processing of this event after this rule's action is accepted. | `true` |
| `input` | What `has_keyword`, `matches` and `extract` read: `new_lines` or `screen`. | `new_lines` |
| `model` | Model `llm()` asks. | `jev-latest` |
| `threshold` | Threshold for an `llm()` yes and an `llm_choice()` option. | `0.95` |
| `allow_dont_ask` | Allow `answer()` to pick an option containing "don't ask again". | `false` |
| `enabled` | Rule is active. | `true` |

**CEL variables.**

*   `new_lines` (string): the rows that changed or scrolled in.
*   `screen` (string): the full visible text.
*   `pane`, a map with:
    *   `pane.id`, `pane.session` and `pane.window` (strings);
    *   `pane.command`: the program, resolved through the process tree;
    *   `pane.cwd` and `pane.project` (strings);
    *   `pane.idle_seconds` (int).

**CEL functions.**

*   `has_keyword(list<string>) -> bool`: case-insensitive, matches whole words or phrases.
*   `matches(string) -> bool`: RE2 regular expression.
*   `extract(string) -> string`: first capture group, or `""` if there is no match.
*   `llm(string) -> bool`.
*   `llm_choice(string, list<string>) -> string`: the chosen option, or `""` when no option reaches the threshold.
*   The `cel-go` standard library and its `strings` extension.

**Actions.** Arguments are named and are CEL expressions.

| Action | Arguments | Path |
|---|---|---|
| `type` | `text` (string), `enter` (bool, default true) | guarded send |
| `keys` | `keys` (list of tmux key names, e.g. `["C-c"]`) | guarded send |
| `answer` | `label` (string): sends the digit printed before the option whose text contains the label; refuses if there is no digit | guarded send |
| `popup` | `text` (string), `target` (`"last_used"` or `"source"`, default `"source"`), `bell` (bool) | popup |
| `view` | `path` (string), `target` (as above, default `"last_used"`) | popup |
| `run` | `argv` (list of strings), `show` (`"popup"` or `"background"`) | start program |

**Names in the author's earlier examples.** The brief's example rules used other action names. They map to this design's actions as follows:

*   `tmux_send_keys(payload="C-c")` becomes `keys(keys=["C-c"])`.
*   `tmux_notify(target=…, sound=true)` becomes `popup(text=…, bell=true)`.
*   `redact_and_alert(severity=…)` becomes `popup(text=…, bell=true)`. The engine cannot remove text a program has already drawn in a pane.

**Example: CUJ 1 and CUJ 3 as rules.** This is illustrative only, not a tested rule pack.

```text
rule "litty-git-status" [priority: 10] {
  pane.command == "claude" && pane.project == "/home/john/WorkSpace/litty"
  && has_keyword(["Do you want to proceed?"]) && matches("(?m)^\\s*git status\\s*$")
} -> answer(label="Yes")

rule "artifacts" [priority: 5, input: new_lines] {
  matches("(?m)^/artifacts \\S+$")
} -> view(path=extract("(?m)^/artifacts (\\S+)$"))
```

### Target Files to Create/Modify

#### 1. `./go.mod`, `./go.sum` (Create)

*   **Type / Scope**: Go module definition.
*   **Proposed Changes**:
    *   Declare module `litty` with `go 1.26`.
    *   Require `github.com/google/cel-go` and `github.com/charmbracelet/x/vt`.
    *   No other third-party dependencies: the Jev client uses `net/http`, and the audit log uses `encoding/json`.

#### 2. `./cmd/litty/main.go` (Create)

*   **Type / Scope**: Command-line entry point.
*   **Proposed Changes**:
    *   Dispatch the subcommands in the Technical Plan's table using the standard `flag` package: `daemon`, `reload`, `test`, `pause`, `resume`, `view`, `programs`, `popup-pending`.
    *   Exit codes: `0` success, `1` error, `2` usage error.
    *   `reload`, `pause`, `resume` and `popup-pending` talk to the running daemon through tmux user options, set with a separate `tmux set-option -g` process:
        *   `reload` sets `@litty_reload` to a counter, and the daemon sees it through a `%subscription-changed` on that option. The daemon writes the result to `@litty_reload_result`, which the command waits for and prints.
        *   `pause` and `resume` set `@litty_paused` to `1` or empty.

        This avoids a second socket.

#### 3. `./internal/tmux/control.go` (Create)

*   **Type / Scope**: tmux control-mode client.
*   **Proposed Changes**:
    *   `Open(session string) (*Client, error)` starts `tmux -C attach -t <session>` and sends `refresh-client -f ignore-size,pause-after=10` and `refresh-client -B litty:@litty_reload:` (subscription).
    *   `Events() <-chan Event` delivers typed events: `Output{Pane, Bytes}`, `Pause{Pane}`, `Continue{Pane}`, `LayoutChange{Window}`, `WindowAdd`, `WindowClose`, `SessionsChanged`, `SubscriptionChanged{Name, Value}`, `Exit{Reason}`.
    *   **`%output` and `%extended-output`.** Payloads are octal-unescaped (`\ooo`).
    *   **Reply framing.** `%begin`/`%end`/`%error` blocks are matched by their command number to the command that sent them. A `%end` line inside output can never close a reply, because every pane output line starts with `%output`.
    *   `Continue(pane)` sends `refresh-client -A <pane>:continue`.
    *   The client sends no other commands. All captures, sends and popups use the separate `tmux` process in file 4.

#### 4. `./internal/tmux/cmd.go` (Create)

*   **Type / Scope**: one-shot tmux commands.
*   **Proposed Changes**:
    *   `Run(args ...string) (string, error)` executes `tmux` with the same socket as the daemon (taken from `$TMUX`, or `-S` if that is unset) and returns stdout.
    *   Helpers:
        *   `Capture(pane)` runs `capture-pane -p -J -t <pane>` and returns the text, `#{cursor_y}`, `#{pane_in_mode}`, `#{pane_input_off}`, `#{pane_current_command}`, `#{pane_current_path}` and `#{pane_pid}`. The values are fetched with one `display-message -p` in the same tmux command list.
        *   `Clients()` lists `#{client_name}`, `#{client_activity}` and `#{client_session}`.
        *   `SetOption`.
        *   `Popup(client, cmd...)`.
    *   All arguments are passed as an `exec.Command` argument list, never through `sh -c`.

#### 5. `./internal/tmux/control_test.go` (Create)

*   **Type / Scope**: Unit tests.
*   **Proposed Changes**:
    *   Feed recorded control-mode byte streams through the parser and assert events for these cases:
        *   octal escapes, including `\134` (backslash);
        *   a pane printing the literal text `%end 1 2 0`, which must stay output;
        *   interleaved `%begin`/`%end` with numbers;
        *   `%extended-output`;
        *   `%pause` and `%continue`.

#### 6. `./internal/screen/screen.go` (Create)

*   **Type / Scope**: per-pane screen model over `charmbracelet/x/vt`.
*   **Proposed Changes**:
    *   `New(cols, rows)` and `Seed(text string)`. Seed writes `capture-pane -e` output after a clear.
    *   `Feed(b []byte)` and `Resize(cols, rows)`.
    *   `Text() string`, `Cursor() (row, col int)`.
    *   `TakeChanged() string` returns rows changed since the last call, plus rows that scrolled off the top, which are caught from the emulator's scroll callback.
    *   Replies the emulator would write back to the program (terminal queries) are dropped.

#### 7. `./internal/screen/screen_test.go` and `./fixtures/streams/` (Create)

*   **Type / Scope**: emulator fidelity tests.
*   **Proposed Changes**:
    *   `fixtures/streams/<agent>-<case>.bin` holds raw output recorded with `tmux pipe-pane -o 'cat > file'` from real Claude Code and Codex sessions: an approval prompt, a question menu, and a long streaming answer.
    *   For each stream there is a matching `.txt` file, the `capture-pane -p` text taken at the end of the recording.
    *   The test feeds the `.bin` file and asserts that `Text()` equals the `.txt` file after trailing spaces are trimmed.
    *   This test is the first spike's pass/fail result for the emulator. If `x/vt` fails, `vt10x` replaces it behind the same three functions.

#### 8. `./internal/rules/parse.go` (Create)

*   **Type / Scope**: `.rules` file parser.
*   **Proposed Changes**:
    *   `Parse(src []byte) ([]RuleSrc, error)` implements the grammar above with a hand-written scanner.
    *   Inside `{ … }` it counts braces, ignoring those inside `"…"`, `'…'`, `r"…"` and triple-quoted strings, so a regex such as `\d{3}` cannot end the body.
    *   Errors carry line and column.
    *   Unknown options or action names are errors.

#### 9. `./internal/rules/env.go` (Create)

*   **Type / Scope**: CEL environment.
*   **Proposed Changes**:
    *   `NewEnv()` declares the variables and functions above.
    *   `has_keyword`, `matches` and `extract` are bound per evaluation to the rule's `input` text.
    *   `matches` and `extract` cache compiled RE2 patterns.
    *   `llm` is declared so it can be left unknown during partial evaluation (file 10).
    *   `Compile(RuleSrc) (*Rule, error)`:
        *   compiles the condition (it must have type `bool`) and every action argument;
        *   checks each argument's type against the action table;
        *   sets the cost limit.

#### 10. `./internal/rules/engine.go` (Create)

*   **Type / Scope**: rule evaluation.
*   **Proposed Changes**:
    *   `Engine.Load(path string) error` reads the file, refuses group- or other-writable files, and compiles every rule. If any rule fails, the old set stays active and the error is returned.
    *   `Engine.Eval(ev Event, ask LLM) []Decision` runs the steps below.
        1.  Order enabled rules by priority, then file order.
        2.  For each rule, evaluate the condition with `llm` marked unknown (`cel-go` `PartialVars` / residual AST).
            *   `false`: skip the rule.
            *   `true`: match.
            *   Residual: call `ask` for each `llm` question in the residual, then evaluate again with the answers bound.
            *   Evaluation errors and exceeded costs count as no match and are logged once per rule and pane.
        3.  On a match, compute the episode key: SHA-256 of rule name, pane ID and the matched block's text.
            *   Skip if this episode already acted, or if `cooldown` has not passed.
            *   Skip if the matched text equals text the engine typed into this pane in the last 5 s.
        4.  Evaluate the action arguments and return a `Decision{Rule, Pane, Action, Args, Episode, Block}`.
        5.  Stop at the first decision whose rule has `stop: true`. The daemon marks the episode used only after the gate accepts the action.
    *   **Matched block.** The block is the run of non-blank screen rows around the last row of `new_lines` (or of the regex match when `input: screen`) that contains the match.

#### 11. `./internal/rules/rules_test.go` (Create)

*   **Type / Scope**: unit tests.
*   **Proposed Changes**:
    *   **Parser:** the author's example rules from `concepts_brief.md`, rewritten with this design's action names (see the mapping under Actions), parse; a regex with `{3}` inside the body parses; error line numbers.
    *   **Engine:**
        *   `(A) || llm(q)` with A true never calls `ask`;
        *   `A && llm(q)` with A false never calls `ask`;
        *   `llm_choice(q, ["a","b"]) == "a"` calls `ask` once and binds the returned option;
        *   the same episode fires once;
        *   cooldown is respected;
        *   echoed text is ignored;
        *   priority and `stop` ordering;
        *   a compile error keeps the old rule set.

#### 12. `./internal/gate/gate.go` (Create)

*   **Type / Scope**: the only code path that writes to a pane.
*   **Proposed Changes**:
    *   `Check(snap Snapshot, d Decision) error` is a pure function over a fresh capture. It returns a named refusal reason for the first failed check:
        *   `not_last_block`: the matched block is not the last non-blank block;
        *   `not_at_cursor`: the cursor row is outside the block's rows or the row after;
        *   `not_unique`: the block text appears more than once on screen;
        *   `program_changed` or `project_changed`;
        *   `label_not_found`;
        *   `dont_ask_option`;
        *   `copy_mode`, `input_off`.
    *   `Send(d Decision) Result`:
        1.  Wait until no client viewing the pane has `client_activity` newer than 2 s.
        2.  Capture, then `Check`.
        3.  Build one tmux command list:

            ```text
            if-shell -F '#{&&:#{C:<anchor>},#{&&:#{!:#{pane_in_mode}},#{&&:#{!:#{pane_input_off}},#{!:#{@litty_paused}}}}}' '<send>' 'display-message -p litty-refused'
            ```

            *   `<anchor>` is the block's last line, escaped for tmux formats (`#`, `,`, `}` and `*`, `?`, `[` as fnmatch).
            *   `<send>` is `send-keys -t <pane> -l <text>` then `send-keys Enter` for `type`; `send-keys -t <pane> <keys>` for `keys` and `answer`; or `set-buffer` + `paste-buffer -p -d` for text with newlines.
        4.  After 300 ms, capture again.
            *   If the block is still last and unchanged, the result is `uncertain`, and a warning popup is shown.
            *   Otherwise the result is `sent`.
    *   The engine never resends.
    *   `Refused` and `uncertain` results always produce a warning popup with `target: last_used`: it opens at once, and the person is switched to the source pane when it closes (author's decision 5).

#### 13. `./internal/gate/gate_test.go` and `./fixtures/screens/` (Create)

*   **Type / Scope**: unit tests over screen snapshots.
*   **Proposed Changes**:
    *   Each case in `fixtures/screens/<case>.txt` has a sidecar `<case>.json` holding the cursor row, command, cwd, mode flags and the expected `Check` result.
    *   Required cases:
        *   a live Claude Code approval prompt (accept);
        *   the same prompt text inside a printed file above the input box (`not_last_block`);
        *   a prompt shown twice (`not_unique`);
        *   a stale prompt with the cursor elsewhere (`not_at_cursor`);
        *   a "Yes, and don't ask again" option without `allow_dont_ask` (`dont_ask_option`);
        *   copy mode (`copy_mode`);
        *   the command changed to `bash` (`program_changed`).
    *   An integration test, run only when `LITTY_TMUX_IT=1`, starts a private tmux server (`tmux -L litty-it`). It runs a shell script that prints a prompt and reads a line, then asserts that `Send` delivers exactly one answer. It also asserts that `Send` refuses after the script has cleared the prompt.

#### 14. `./internal/popup/popup.go` (Create)

*   **Type / Scope**: popups and the pending queue.
*   **Proposed Changes**:
    *   `Show(target, sourcePane, cmd []string)`.
        *   **`last_used`.** Pick the client with the largest `client_activity`, then run `display-popup -c <client> -w 100% -h 100% -E <cmd>` as a separate process.
        *   **`source`.** Append the popup to a pending list in memory keyed by window, set `@litty_attention 1` on that window, and ring the bell in the source pane with `run-shell -t <pane> "printf '\a'"`.
    *   `PopPending(window)` is called by `litty popup-pending` (from the `session-window-changed` and `client-attached` hooks).
        *   It shows queued popups for that window one at a time, then clears `@litty_attention`.
        *   The daemon serves this request through the `@litty_popup_request` option, which the hook sets and the daemon watches through a control-mode subscription.
    *   Warning popups run `litty view --warning <text>`. That ignores keys for 500 ms, closes only on Escape or q, and on exit runs `switch-client -t <pane>` and `select-pane -t <pane>`.

#### 15. `./internal/view/view.go` (Create)

*   **Type / Scope**: `litty view` viewer dispatch.
*   **Proposed Changes**:
    *   `Open(path, cwd)`:
        *   resolves a relative path against `cwd`;
        *   refuses anything that is not a regular file or folder, or that is larger than 10 MiB;
        *   picks a viewer by extension: `.md` → `glow -p`; `.diff`/`.patch` → `delta`; `.mmd` → `mermaid-ascii -f`; `.pdf` → `pdftotext -layout <f> - | less -R`; known source extensions → `bat --paging=always`; otherwise `less -R`.
        *   Folders are listed with `ls -la | less`.
    *   A missing viewer binary falls back to `less -R` and shows the name of the missing tool on the first line.
    *   The pipe for PDF is two `exec.Cmd` values connected with `io.Pipe`, not a shell.

#### 16. `./internal/run/run.go` (Create)

*   **Type / Scope**: programs started by rules.
*   **Proposed Changes**:
    *   `Start(argv, show, cwd)`:
        *   Arguments starting with `-` that came from `extract()` are refused.
        *   `popup` runs `display-popup -E -d <cwd> -- <argv>`.
        *   `background` creates the session `_litty` if it is missing (`new-session -d -s _litty`), sets `remain-on-exit on` for it, and runs `new-window -d -t _litty -c <cwd> -- <argv>`.
    *   `List()` returns windows of `_litty` with `#{pane_dead}` and `#{pane_dead_status}`. The `litty programs` popup prints them numbered, and entering a number opens that window in a full-size popup with `display-popup -E 'tmux attach -t _litty:<n>'`.

#### 17. `./internal/jev/jev.go` (Create)

*   **Type / Scope**: `llm()` backend.
*   **Proposed Changes**:
    *   `Ask(model, question, text string, threshold float64) (bool, error)` and `AskChoice(model, question string, options []string, text string, threshold float64) (string, error)`.
    *   **Request.** `POST https://api.typesafe.ai/v1/systemone` with header `Authorization: Bearer $TYPESAFE_API_KEY` and body:

        ```json
        {
          "model": "<model>",
          "state": "<redacted text>",
          "questions": {"q": {"type": "noul", "instructions": "<question>"}}
        }
        ```

        For `AskChoice`, the question is `{"type": "choice", "instructions": "<question>", "criteria": {"<option>": "<option>", ...}}`.

    *   **Answer.** Yes if `answers.q.noul >= threshold`. For a choice, return `answers.q.choice` if `answers.q.probabilities[choice] >= threshold`, otherwise `""`; a choice not among the given options is an error. A missing key, a non-number or a value outside 0 to 1 is an error.
    *   **Redaction.** Before sending, replace matches of these patterns with `[REDACTED]`:
        *   `AKIA[0-9A-Z]{16}`;
        *   `gh[pousr]_[A-Za-z0-9]{36,}`;
        *   `sk-[A-Za-z0-9-_]{20,}`;
        *   `-----BEGIN [A-Z ]*PRIVATE KEY-----` through the matching END line;
        *   `(?i)(password|passwd|secret|token)\s*[:=]\s*\S+`.

        If redaction changes any line that also matched the rule's deterministic part, abstain (return false, or `""` for a choice).
    *   **Caching and limits.** Answers are cached for 10 minutes by SHA-256 of model, question and redacted text. The in-flight limits come from the constants table.
    *   **Outages.** An error or timeout returns false (or `""`). One "Jev unavailable" popup with `target: last_used` is shown per outage, and another only after a success.
    *   Rate limits are not documented by TypeSafe. An HTTP 429 counts as an outage.
    *   `jev_test.go` uses `httptest.Server` to cover: a yes above the threshold, a no, a choice above and below the threshold, a choice outside the options, malformed JSON, a timeout, abstaining when redaction changes the text, and a cache hit.

#### 18. `./internal/audit/audit.go` (Create)

*   **Type / Scope**: audit log.
*   **Proposed Changes**:
    *   `Write(Entry)` appends one JSON line to `$XDG_STATE_HOME/litty/audit.jsonl` (`~/.local/state/litty/audit.jsonl` if the variable is unset), with file mode `0600`.
    *   Fields: `time`, `rule`, `pane`, `project`, `action`, `result` (`sent`, `uncertain`, `refused:<reason>`, `popup`, `started`), `screen_sha256`.
    *   There is no rotation. The README documents `logrotate` if the log grows.

#### 19. `./internal/daemon/daemon.go` (Create)

*   **Type / Scope**: wiring and lifecycle.
*   **Proposed Changes**:
    *   **Single instance.** Take an exclusive `flock` on `$XDG_RUNTIME_DIR/litty/<sha256 of tmux socket path>.lock` (`~/.local/state/litty/` if that variable is unset). If the lock is held, exit 0.
    *   **Sessions.** Open a control client for every session except `_litty`, and add or remove clients on `SessionsChanged`.
    *   **Panes.**
        *   Create a `screen` per pane, seeded from `capture-pane -e`.
        *   Ignore events for 5 s after a pane appears.
        *   On `Pause`, mark the pane "gap". On the next settle, reseed it from `capture-pane`, then send `Continue`.
    *   **Settling.** A settle timer per pane builds the event and calls `Engine.Eval`, then hands each decision to `gate`, `popup` or `run`. Every outcome is written to `audit`.
    *   **Status options.**
        *   `@litty_status` is set to `on`, `paused` or `rules-error` every 5 s; the status line shows it (file 21).
        *   `@litty_paused` is read in the gate's atomic check and before every evaluation.
    *   **Shutdown.** On SIGTERM, close the control clients, unset `@litty_status` and exit.

#### 20. `./contrib/litty.tmux` (Create)

*   **Type / Scope**: tmux configuration snippet.
*   **Proposed Changes**:

    ```text
    run-shell -b 'litty daemon'
    set-hook -ga session-window-changed 'run-shell -b "litty popup-pending"'
    set-hook -ga client-attached        'run-shell -b "litty popup-pending"'
    bind-key a switch-client -T litty
    bind-key -T litty p run-shell -b 'litty programs'
    bind-key -T litty s run-shell 'litty pause'
    bind-key -T litty r run-shell 'litty resume'
    ```

    *   **Keys.** prefix `a` opens a `litty` key table. Its keys are `p` (programs list), `s` (pause) and `r` (resume). prefix `L`, `P` and `U` are already bound in the author's configuration (resize, choose-buffer, update plugins), and `a` is free.
    *   **Attention marker.** No status format is changed. A `target: source` popup rings the bell in the source pane, so the window shows the bell flag `!`, which the author's theme already renders in blinking bold (`~/.tmux.conf.local` lines 202, 220 and 230–232). `@litty_attention` only tracks which windows have queued popups.
    *   **Restore.** The snippet does not overwrite the existing tmux-assistant-resurrect hooks at `tmux-assistant-resurrect.tmux:71-72`. The 5-second ignore window for new panes covers replayed contents.

#### 21. `/home/john/.tmux.conf.local` (Modify)

*   **Type / Scope**: user tmux theme configuration (oh-my-tmux). `~/.tmux.conf` itself is not edited, because oh-my-tmux regenerates status formats from this file.
*   **Proposed Changes**:
    *   Append `source-file ~/WorkSpace/litty/contrib/litty.tmux` at the end of the file.
    *   In `tmux_conf_theme_status_right` (line 279), add ` litty:#{?@litty_status,#{@litty_status},off} |` before `%R`. A dead engine then shows `litty:off`.

#### 22. `./packs/claude.rules`, `./packs/codex.rules`, `./packs/agy.rules`, `./packs/omp.rules` (Create)

*   **Type / Scope**: rule packs.
*   **Proposed Changes**:
    *   Each pack starts with no auto-approve rules. It contains:
        *   an `artifacts` rule for `/artifacts <path>`;
        *   an "approval waiting" rule that shows a `popup` with `target: source`;
        *   commented examples of `answer()` rules for that agent's approval prompt.
    *   Users copy what they want into `~/.config/litty/rules.rules`.
    *   Each pack has recorded screens under `fixtures/<agent>/<version>/`, in the same `.txt` plus `.json` format as file 13.

#### 23. `./internal/rules/packs_test.go` (Create)

*   **Type / Scope**: rule pack tests (`litty test` uses the same code).
*   **Proposed Changes**:
    *   For every `packs/*.rules` file and its fixtures, run `Engine.Eval` and `gate.Check` on each screen and assert the decision recorded in the sidecar `expect` field.
    *   This catches a pack that breaks when an agent changes its prompt text.

#### 24. `./README.md` (Create)

*   **Type / Scope**: user documentation.
*   **Proposed Changes**:
    *   Install: `go build -o ~/.local/bin/litty ./cmd/litty`, plus the `source-file` line.
    *   The rule format (copied from this design).
    *   The safety checks and their refusal reasons.
    *   Optional viewers.
    *   `TYPESAFE_API_KEY`.
    *   The audit log path.
    *   A per-agent `AGENTS.md`/`CLAUDE.md` line for the artifact convention: "To show a file to the user, print `/artifacts <path>` on its own line."

#### 25. `./FULL-SPEC.md` (Modify)

*   **Type / Scope**: superseded specification.
*   **Proposed Changes**: Add one line at the top: "Superseded by `docs/designs/<this design>.md`: the browser workspace was replaced by a tmux automation engine." The rest stays for reference, because the Jev data policy (10.2–10.3) is cited from it.

### Build order

Each phase ends with its tests passing.

1.  **Spike (decides the open questions).**
    *   Files 1, 3–7.
    *   Record the fixture streams, and confirm control-mode behaviour on tmux 3.5a:
        *   which sessions' output reaches a control client;
        *   whether `display-popup` blocks;
        *   `pause-after`;
        *   which program names npm-installed agents report.
    *   Update this design with the results.
2.  **Rules.** Files 8–11.
3.  **Gate.** Files 12–13, including the private-server integration test.
4.  **Daemon, audit, popups, viewers.** Files 14, 15, 18, 19, 20, 21 (the change to `~/.tmux.conf.local`). The engine now runs with popup-only rules.
5.  **Artifacts and packs.** Files 22–24.
6.  **Programs.** File 16.
7.  **Jev.** File 17.
8.  **Spec note.** File 25.

### Verification Plan

Run every test command from `/home/john/WorkSpace/litty` inside the scope the author's rules require, with temporary files on disk:

```text
TMPDIR=/home/john/.local/state/claude-tmp/litty \
systemd-run --user --scope -q -p TasksMax=512 -p MemoryMax=16G -- timeout 900 <command>
```

*   **Compilation/Build**: `go build ./...`
*   **Unit Tests**: `go test ./...`
*   **Static Analysis & Linting**: `go vet ./...`
*   **Test Coverage Requirement**: every refusal reason in `gate.Check` and every branch of `Engine.Eval` has a failing-first test. There is no percentage target.
*   **E2E/Integration**: `LITTY_TMUX_IT=1 go test ./internal/gate/ -run Integration` against a private `tmux -L litty-it` server.
*   **Manual acceptance**: run CUJs 1–5 by hand in the author's tmux with `rules.rules` set to the two example rules above. Then check that `audit.jsonl` has one line per action and no screen text.

--------------------------------------------------------------------------------

*Drafted with EGM*
