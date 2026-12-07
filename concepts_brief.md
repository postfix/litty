# tmux Console Automation Engine

* **Author:** OKF Workspace
* **Date:** 2026-12-06

> **Status.** All decisions below were confirmed by the author in the main chat. No open questions remain.

## Overview

A general-purpose, screen-based hook layer for all coding agents (Claude Code, Codex, Agy, Oh-my-pi) and any other console program running inside tmux, on Linux and macOS.

The engine reads the text each tmux pane streams. Ordered rules, written in CEL (Common Expression Language), match keywords in that text and choose an action:

1. type text or a prompt into the pane;
2. answer a question or press an approve key at a program's prompt;
3. start a configured program;
4. show a popup: a warning (then switch to the pane), or an artifact viewer.

Answering questions and approvals automatically is a core purpose. The engine uses no agent-specific hook systems (such as Claude Code hooks or Codex `permission_request`). It works only from what programs show on screen, through tmux.

**Artifacts stay with the program.** When a program wants a person to look at a file or folder, it prints a request line with the path, for example `/artifacts docs/plan.md`, as in agy's `/artifacts` command. An ordinary rule matches that line, takes the path, and opens a full-screen tmux popup with a viewer chosen by file type: glow, bat, delta, mermaid-ascii, pdftotext, or `less`. A folder path opens a listing to pick from.

The motivating case is showing an artifact from Codex or Claude Code without filling the agent's context window. The agent prints only the path, so the file's contents never pass through the agent. The engine stores nothing about artifacts.

**Knowledge stays in rule files.** Each program's details, such as how its approval prompt looks, which key approves, and how it asks to show an artifact, live in rule files. The engine contains no per-program code.

tmux already provides the terminals, layout, detach and reattach, scrollback, attention highlighting in the window list, and save and restore (tmux-resurrect). The engine adds only rules, guarded keystrokes, popups, and programs started by rules.

This replaces the earlier browser-based design in `FULL-SPEC.md`.

## Analysis

Seven independent reviewers examined the concept, each through a different lens: design risk, technical accuracy against this machine, scope, comprehension, implementation readiness, structure, and contradictions. All seven agree that it is buildable, and that its safety promise is weaker than it first reads.

Native agent hooks are excluded, so the screen checks below carry the whole safety case.

**Known limit, to state in the spec.** A screen rule reacts to what a program has already drawn. It cannot block a tool that runs without first showing a prompt, and it cannot see structured tool input such as the exact tool name and arguments. Safety on prompts rests on findings 1–6, on how precisely each rule is written (finding 3), and on per-agent rule packs with recorded fixtures (finding 12).

### Blockers: the safety gate

**1. Every keystroke must pass the gate, including typed prompts.** Typed text ends with Enter. If an approval prompt appeared between the rule's match and the send, Enter approves it; in Claude Code the default option is "1. Yes". Typed text can also merge with a half-written human draft and submit it.

- Resolution: exactly one function in the engine sends keys to a pane, with the gate in front of it. Each action kind declares the screen state it expects. Typing text expects an empty input line and no approval box.

**2. "The matched text is still on screen" does not prove a live prompt.** The check also passes on:

- a README, log or diff the program prints;
- pane contents that tmux-resurrect replays;
- a shell left behind after the agent exited;
- options reordered by an agent update.

The engine itself must check, and no rule can turn these checks off:

- the prompt block is the last block on screen and touches the cursor row;
- it appears exactly once;
- the pane's running program matches the program the rule declares (a key-sending rule without one cannot be saved);
- keys are chosen by option label, not by number;
- "don't ask again" options are refused unless a rule explicitly allows them;
- panes are ignored for a few seconds after they are created or restored.

**3. What gets approved is decided by the rule, not by the engine (author's decision 13).** There is no separate engine allow-list. A rule's CEL condition matches keywords, several words or regular expressions, and its action types the approve key or text into the console. The engine adds only the live-prompt checks from finding 2.

- Consequence for rule authors: a loose pattern such as `git status.*` also matches `git status; rm -rf ~`, and a TUI may cut a long command with "…". Rule packs should anchor their patterns and test them against recorded fixtures (finding 12).

**4. The text that rules evaluate needs a definition.** tmux's raw stream is bytes split at arbitrary points. Codex redraws only changed screen cells and Claude Code redraws regions, so a prompt or an `/artifacts <path>` line can arrive in pieces. Spinners keep the stream busy, so "wait until quiet" never fires.

- Resolution (decision 4): feed each pane's stream into a passive terminal emulator in the engine. Rules see the changed lines plus the current screen as plain text. A gap in the stream means no match.

**5. One prompt can trigger several actions, and the engine can trigger itself.** Redraws repeat prompts and artifact requests. Text the engine types echoes back, so a rule that types "continue" can loop overnight and use up a usage quota.

- Resolution:
  - at most one action per prompt occurrence;
  - a post-send check, after which a send is marked "uncertain" and never resent;
  - the engine ignores its own echoed input;
  - rate caps per rule, per pane and globally.

**6. Switching to the pane after a warning can itself cause an approval.** The user's next "y", "1" or Enter, typed elsewhere, lands in the prompt the engine just refused.

- Resolution:
  - the popup captures keyboard input and ignores keys for about half a second;
  - it closes only on Escape or q;
  - the switch happens after it closes;
  - the window's attention flag is set immediately.

### Major findings

**7. tmux behaviour to verify before building.** These were recalled from memory, not tested:

- control-mode output arrives only for the control client's own session, so the engine needs one control client per session;
- `display-popup` may block the command queue that issued it, so popups are launched from a separate tmux process;
- tmux may disconnect a control client that falls behind;
- a program can print a line that looks like a control-mode `%end` and forge the end of a reply block;
- tmux must run in UTF-8 mode, or every approval check fails silently.

**8. Narrow the check-then-send race inside tmux.** One `if-shell -F` command list checks the following and then sends the keys. tmux runs it without processing pane output in between:

- the pane is not in copy mode;
- input to the pane is not disabled;
- a fixed text anchor from the rule is present;
- the pause switch is off;
- the pane still runs the program and folder the rule matched.

The spec must state the remaining race: keys can still arrive before the program has drawn its next state.

**9. Keys can land in the wrong place.** Copy mode, disabled input and synchronized panes can redirect or drop keys. All three go into the guard from finding 8.

**10. Rule format (author's decision 14).** Rules live in a `.rules` file using this shape, where the body in braces is a CEL expression:

```
rule "ci-build-stuck" [priority: 50] {
  pane.command in ["cargo", "npm", "go", "docker"]
  && !has_keyword(["Successfully built", "PASS"])
  && (pane.idle_seconds > 300 || llm("Is this build hung waiting for an interactive prompt?"))
} -> tmux_send_keys(payload="C-c")
```

- Header: a name plus options such as `priority` and `cooldown`. Rules with equal priority run in file order.
- Body: CEL with engine functions `has_keyword([...])`, `matches("regex")`, `llm("question")`, and pane fields (`pane.session`, `pane.command`, `pane.idle_seconds`, ...).
- Action: one call such as `tmux_send_keys(...)`, `tmux_notify(...)`, or an artifact popup.

Consequences found when checking the author's example rules:

- **Parsing.** The `rule ... { } -> action(...)` wrapper is not CEL, so the engine needs a small parser for it. Counting brace depth must skip string literals; otherwise a pattern such as `matches("a}")` ends the body early.
- **`llm()` cost.** CEL may evaluate both sides of `||`. In `(deterministic part) || llm(...)` the model would be asked about every output change in every pane where the deterministic part is false. The engine should call `llm()` only when the rest of the condition already passed, cache answers per screen content, and rate-limit calls.
- **`llm()` and secrets.** A rule that asks the model "is a credential exposed here?" sends that credential to the model provider. Text sent to `llm()` must be redacted first, or go only to a local model.
- **Which text.** `has_keyword` and `matches` need one defined input: the newly drawn lines, or the whole current screen. Example: `!has_keyword(["PASS"])` gives different answers on the two.
- **Targets.** `target="ops:0.1"` uses window and pane numbers, which change (`renumber-windows on`). Targets should name a program and project (decision 15), or default to the pane that triggered the rule.
- **Redaction.** tmux cannot remove text already shown or kept in scrollback. A "redact" action can only clear the pane's history and warn.
- **Key-sending actions** such as `tmux_send_keys` still pass the engine's live-prompt gate (findings 1, 2 and 8).
- A CEL error counts as no match. Rules are reloaded only by an explicit command, and a bad file leaves the last good set active.

**11. Where a popup appears is a rule option (author's decision 16).** A popup action can target:

- **the last-used client**, shown at once over whatever window you are looking at; or
- **the window that fired the rule**: the window is flagged in the status line, and the popup opens when you switch to that window. The engine shows it from a tmux hook that runs on window switch.

With no client attached, the popup waits and opens when a client attaches.

**12. Program knowledge lives in rule packs.** Each agent gets a rule pack with recorded screen fixtures, named by agent version. An unknown prompt layout fails closed. These packs are what make the hook universal, and keeping them current is the main ongoing cost.

The artifact convention is one pack entry per agent: an AGENTS.md or CLAUDE.md line such as "to show a file to the user, print `/artifacts <path>`", plus the matching rule. The agent must print the line as plain text in its reply. If it ran `cat` or `glow` instead, the file would enter its context.

**13. Programs started by rules (author's decision 18).** There is no separate "job" concept. A rule action starts a program, and you see it one of two ways:

- run inside a popup, so its output is on screen directly; or
- run in the background, and a hotkey opens a popup listing the programs rules have started and their state, from which you can open one.

Text taken from the screen goes into the program only as separate literal arguments, with no shell, and is refused if it starts with "-".

**14. Trust boundary.** Any process in a pane can run `tmux send-keys` itself. The engine's guarantee covers only its own rules. Keep the rules file outside every agent's writable folders.

**15. Artifact viewer details.**

- `pdftotext -layout <file> - | less -R` (without `-`, pdftotext writes a `.txt` file next to the PDF).
- Set `BAT_PAGER` and `DELTA_PAGER` to `less -R`, and use `glow -p`.
- Debian names: `bat` installs as `batcat`, and delta comes from the `git-delta` package.
- glow does not render Mermaid blocks inside Markdown.
- Relative paths resolve against the pane's current folder.
- Open only regular files under a size cap.
- Not yet installed here: glow, bat, delta and mermaid-ascii.

**16. Lifecycle and visibility.**

- One engine per tmux server, enforced with a lock file and started from `tmux.conf`.
- A heartbeat in the status line.
- An audit log of every send and refusal.
- New rules start in dry-run mode, and rules can be tested against recorded fixtures.

**17. Save and restore is already solved.** `tmux-assistant-resurrect` is installed and resumes agent conversations. It sets `@resurrect-hook-post-save-all` and `@resurrect-hook-post-restore-all` (`tmux-assistant-resurrect.tmux:71-72`), so the engine must chain onto those options, not replace them. The engine also pauses during a restore.

**18. Rule scope is per project: the running program plus its directory (author's decision 15).** A rule applies to panes where a given program runs in a given project directory, for example Claude Code in `/home/john/WorkSpace/litty`. Scope is written as an ordinary condition in the rule body, so no separate scope mechanism is needed:

```
pane.command == "claude" && pane.project == "/home/john/WorkSpace/litty"
```

- A rule without such a condition applies to all panes.
- The engine provides `pane.command` (the running program) and `pane.cwd`. `pane.project` is the git root above the pane's folder, or the folder itself outside a repository, so a pane in a subfolder still matches.
- This replaces scope by window name: window names, their uniqueness and renaming no longer matter. tmux-resurrect restores each pane's folder and program, so per-project rules reconnect after a restore without extra work.
- Two panes running the same program in the same project both match the rule.
- To verify in the spike (P0): tmux reports `node` instead of the agent's name for agents installed through npm, so `pane.command` may need to come from the pane's process tree.

### Contradictions and how they resolve

| Improves | Worsens | Resolution | Remaining cost |
|---|---|---|---|
| One screen hook for all agents, no native hooks | Certainty; no blocking before a tool runs | Accept the reactive limit. Put certainty into the gate, precise rule patterns and per-agent fixtures. | Rule-pack upkeep per agent version |
| Answers fast | Checks safely | Settle, verify, one atomic tmux check-and-send, then a post-send check | Delay; spinner noise causes refusals |
| Triggers on the stream | Readable text | Emulator fed by the stream; the screen re-read stays the authority for sending | Memory per pane |
| Runs unattended | Popups need a client | Flag and bell now, popup on attach | Stale popups must be dropped |
| Show the agent's artifact to a person | Agent's context window | The agent prints only the path; the popup shows the content | One AGENTS.md or CLAUDE.md line per agent |
| Scope rules to one project | Window names are unstable | Scope by running program plus project directory, written as a rule condition | Agents installed through npm may need a process-tree lookup |

### Ideal final result

One Go program per tmux server is the screen-based hook layer for every coding agent and console program. Each action leaves through one of two doors:

- **Guarded send:** verify the live prompt, one atomic tmux check-and-send, then confirm the prompt changed.
- **Popup:** a modal warning (switch after it closes), or an artifact opened by a rule.

Programs own their artifacts. tmux and its plugins own processes, layout, restore and attention. The engine keeps only a rule file and an audit log. If it dies, nothing is approved and nothing is lost.

## Goals vs. Non-Goals

* **In-Scope Goals:**
  * A screen-based universal hook for all coding agents and console programs: CEL rules on pane output, applying to all panes or to one program in one project.
  * Typing text, answering questions and pressing approve keys through one guarded send path.
  * A warning popup and pane switch when a check fails.
  * Programs started by rules, visible in a popup or through a hotkey list.
  * Artifact popups opened by rules from a path the program prints.
  * Linux and macOS.
* **Out-of-Scope Non-Goals:**
  * Agent-specific hook systems (Claude Code, Codex, Antigravity) and Orca.
  * Any engine-side artifact store, list, CLI or metadata.
  * A browser UI.
  * Windows.
  * Inline images and sixel.
  * The engine's own save and restore.
  * Per-program code inside the engine.
  * Protection against processes inside panes that call tmux themselves.

## Alternatives Weighed

* **Browser workspace with a web terminal (FULL-SPEC.md):** rejected by the author. It rebuilds what tmux provides and adds a web server to secure. Windows, its other advantage, is not needed.
* **A full-screen TUI with its own terminal emulators inside tmux:** rejected. It means rebuilding tmux inside tmux, with display and keyboard bugs.
* **An Outlook-style rule form editor:** rejected by the author in favour of CEL.
* **Automation that never answers questions or approvals (FULL-SPEC.md lines 45, 540, 650, 668, 706):** rejected by the author. Answering is a core purpose.
* **Rules that evaluate only screen snapshots:** rejected by the author (decision 4).
* **Using agent-specific hooks (Claude Code PreToolUse/PermissionRequest, Codex `permission_request`) as an extra or safer channel:** proposed by the reviewers and rejected by the author. The engine is screen-only and universal.
* **An engine-side artifact store** (stored copies or versions, a per-session list, an `artifact add` command, "missing" markers): rejected by the author. The program owns its artifacts.
* **Kitty-protocol viewers:** rejected because the terminal is GNOME Terminal, not kitty.
* **Scoping rules by tmux window name (with enforced unique names):** replaced by the author with per-project scope (decision 15), which needs no renaming.

## Key Decisions & Staging for Next Steps

### Decisions made by the author

1. A pure TUI in tmux, Linux and macOS only.
2. Rules are written in CEL.
3. Answering questions and pressing approve keys is a core purpose.
4. Rules trigger on streamed output text. The screen re-read is only the safety check before sending keys.
5. If the approval check fails, show a warning popup and switch to the pane; the human answers there.
6. Artifacts are handled by rules; versions are the program's problem.
7. Save and restore uses tmux-resurrect; attention uses tmux's window list.
8. A rule applies either to all panes or to a narrower scope.
9. *(replaced by 15)* One-tab scope by window name.
10. *(replaced by 25)* The program owns its artifacts. It asks to show one by printing a request with a path (for example `/artifacts <path>`), and one rule opens the popup. The engine stores nothing. Motivating case: Codex or Claude Code showing an artifact without filling its context window.
11. The rule set is a universal hook for all coding agents. Agent hooks are only an analogy for what the rules do.
12. No agent-specific hooks: the engine is screen-only and never touches coding-agent hooks.
13. Matching and approval belong to rules: CEL conditions with keywords or regular expressions decide, and the action types into the console. The engine has no allow-list of its own.
14. Rule format: `rule "name" [options] { CEL } -> action(...)` in a `.rules` file, with `has_keyword`, `matches` and `llm()` functions (author's example).
15. Per-project scope: a rule binds to a running program in its project directory (for example Claude Code in one project), written as a condition in the rule body.
16. A popup action targets the last-used client, or the window that fired the rule (it opens when you switch there).
17. If a person typed in the target pane in the last few seconds, the engine waits until typing stops, re-checks the screen, then acts.
18. No "job" concept: a rule action starts a program, shown in a popup or listed in a hotkey popup.
19. The audit log stores time, rule, pane, action, reason and a hash of the screen, never screen text.
20. `llm()` is configurable per rule and defaults to Jev: a yes/no or choice question about a redacted screen excerpt, answered with probabilities that must pass a threshold. The old spec's Jev data policy carries over (FULL-SPEC.md 10.2–10.3, OBS-04 to OBS-07): send only redacted text, abstain if redaction removes the deciding text, and fall back to deterministic rules on outage.
21. *(drafting, 2026-12-06)* The engine is written in Go, with `cel-go` for rules and a Go terminal emulator (`charmbracelet/x/vt`, `vt10x` as fallback).
22. *(drafting, 2026-12-06)* Pane output reaches the engine through tmux control mode (one control client per session), not `pipe-pane` or `capture-pane` polling.
23. *(user, 2026-12-07)* `Tab` and `BTab` stay in the `keys` set; rules decide whether to send them (decision 13).
24. *(user, 2026-12-07)* The design was accepted at the review cap after 5 rounds; the build starts with the spike.
25. *(user, 2026-12-07)* No artifacts view feature: litty does not show files (`/artifacts <path>`, `litty view`). The author uses tmux's own features for that. Replaces decision 10 and the brief's artifact goal.

### Settled from the record

* The gate covers every keystroke action (decision 3 plus "no rule can disable").
* The text a rule's approval depends on is re-checked on the captured screen before sending (decision 4).
* With no client attached, a warning stays pending with a flag and bell, and the popup shows on attach (decisions 5 and 7).
* Prompts already on screen when the engine starts trigger nothing (decision 4).
* A CEL error counts as no match.
* The engine watches every session (decision 8).
* Conversation restore stays with tmux-assistant-resurrect (decision 7).

### Open questions for the author

None. The status-line marker question is settled by decision 16: the window that fired a rule is flagged in the status line.

### Proposed build order

Each phase is done when its check passes.

* **P0. Spike, no product code.** Record the raw stream and screen captures for every target agent during approvals, questions and `/artifacts` lines, and answer each question in finding 7.
  * Done when: the recordings are saved as fixtures and every question in finding 7 has an answer.
* **P1. Observe-only engine.**
  * Done when: one real prompt gives exactly one "would send" line, and redraws give none.
* **P2. Warning popups.**
* **P3. Guarded approve.**
  * Done when: a prompt is approved exactly once, and no key is sent on a changed command, a printed (not live) prompt, renumbered options, copy mode or pause.
* **P4. Typed text** through the same gate.
* **P5. Programs started by rules**, with the hotkey list popup.
* **P6. Artifact rule.**
  * Done when: Codex or Claude Code printing `/artifacts <path>` opens exactly one popup, a folder path opens a listing, and no file content reaches the agent.
* **P7. Rule packs** per agent, with fixtures.
* **P8. Lifecycle hardening.**
