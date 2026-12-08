# Using litty

The reference for running litty once it is installed ([README, Install](../README.md#install)). Writing and testing rules, and which panes a rule applies to: [`rules-guide.md`](rules-guide.md) ([rule scope](rules-guide.md#rule-scope)).

Contents: [1 Daily use](#1-daily-use) · [2 Commands](#2-commands) · [3 Configuration file](#3-configuration-file) · [4 Rule packs](#4-rule-packs) · [5 Safety model](#5-safety-model) · [6 Results and refusals](#6-results-and-refusals) · [7 Jev](#7-jev-llm-and-llm_choice) · [8 Logs](#8-logs) · [9 Pause, resume, uninstall](#9-pause-resume-uninstall) · [10 Known limits](#10-known-limits) · [11 Troubleshooting](#11-troubleshooting)

## 1. Daily use

### Make the agent ask

Rules act only on prompts. In their default auto or approval-reviewer modes the agents rarely ask, so start each one in the mode that asks:

| Agent | Program | Start it with | Answer keys |
|---|---|---|---|
| Claude Code | `claude` | `claude --permission-mode default` | The digit key alone commits. |
| Codex CLI | `codex` | `codex -a on-request -c approvals_reviewer="user"` | The digit key alone commits. |
| Antigravity CLI | `agy` | Press Shift+Tab until the mode label is gone (ask mode). | The digit key alone commits. |
| omp | `omp` | `omp --approval-mode=always-ask` | No option keys, and any typed key denies; the pack moves the selection and presses Enter. |

### What you see

| Mark | Where | Meaning |
|---|---|---|
| `litty:on` | status line | The daemon runs and sends are allowed. |
| `litty:paused` | status line | Every send is refused with `paused`. Popups and `run` rules still work. |
| `litty:no-utf8` | status line | A tmux client is not UTF-8, so sends are refused. |
| `litty:off` | status line | No daemon, or no tmux server. |
| `⚑` after a window name | window list | A popup for a pane of that window waits for you to look at it. |
| `⚇` | status line | oh-my-tmux's pairing mark: more than one client is attached to the session, not counting litty's control client. After a daemon crash it ignores one real client until the daemon starts again. |

Popups:

- A rule's popup closes on any key.
- A warning popup (a refusal, `uncertain`, the rate cap, a Jev outage) closes on Esc or `q`, then switches you to the pane it is about.
- Both ignore keys for the first half second, so a key you were typing does not close them.
- A `run` rule's popup closes with Enter after the program exits.
- The `prefix a p` list closes at once on `q` or Esc.

### Keys

The snippet binds a key table under `prefix a`:

| Keys | Effect |
|---|---|
| `prefix a p` | List the programs that `run` rules started in the background; type a number to switch to one, `q` to quit. |
| `prefix a s` | Pause: every send is refused with `paused` (same as `litty pause`). |
| `prefix a r` | Resume sends (same as `litty resume`). |
| `prefix a e` | Not bound by litty. [`rules-guide.md`, section 7](rules-guide.md#7-edit-rules-inside-tmux) gives the line that binds it to an editor popup on the rules folder. |

### Sessions and arming

- Attach with `tmux attach -t <name>`. The daemon attaches a control client to every session, including its own `_litty` session once a background `run` has used it. With every session attached, a plain `tmux attach` picks the most recently used session, which can be `_litty`. Closing the last window of `_litty` returns your client to your previous session.
- `_litty` shows in `choose-tree`, and tmux-resurrect saves and restores it.
- tmux-continuum is unaffected: litty's tmux child processes run as `litty-tmux`, so continuum does not count them as another tmux server.
- litty disarms a pane when its program changes and when the daemon starts. It arms the pane again once the rows above the prompt area have been quiet for 5 seconds, or 15 seconds after the disarm if they never go quiet. Until then no rule acts in that pane, and rows already on screen at arm time are not acted on.

## 2. Commands

Run `litty help` for the usage text. A wrong command or argument prints the usage and exits 2. `litty test` has one flag, `--no-expect`; the other commands take none. `warn` and `run-exec` are internal: they are the bodies of litty's popups.

| Command | Effect | Exit code |
|---|---|---|
| `litty install` | Write the tmux snippet, copy missing rule packs, print the `~/.tmux.conf.local` edits. | 0; 1 on an error |
| `litty status` | Print `litty:on`, `litty:paused`, `litty:no-utf8` or `litty:off`. | 0 |
| `litty reload` | Ask the daemon to reload rules and config; print `ok`, or the load errors with file, line and column. On any error the daemon keeps its old rule set, and the errors also go to `daemon.log`. Prints `litty:off` when no daemon runs. | 0 on `ok`; 1 on errors, no daemon or no answer within 3 seconds |
| `litty pause` | Refuse every send (sets the tmux option `@litty_paused`). | 0; 1 on a tmux error |
| `litty resume` | End the pause. | 0; 1 on a tmux error |
| `litty test [--no-expect] <rules> <dir>` | Run rules against recorded screens, with no tmux and no model ([rules-guide, Test offline](rules-guide.md#5-test-offline)). | 0 when every fixture gives its `expect`; with `--no-expect`, 0 when every rule loads. Else 1 (also a missing path or a rule error). Wrong arguments: 2. |
| `litty programs` | The list behind `prefix a p`. It needs the `LITTY_CLIENT` variable that the key binding sets; in an ordinary shell it prints `litty programs: LITTY_CLIENT is not set: start it from the litty key table`, then `press Enter`. | 0; 1 outside the popup |
| `litty daemon` | Run the engine. The tmux snippet starts it; do not run it by hand. | |
| `litty help` | Print the usage. | 0 |

## 3. Configuration file

`~/.config/litty/config` is optional. It must be owned by you with no group or other permission bits (mode 0600 or 0400), or litty refuses it. One `key=value` per line; a line that starts with `#` is a comment; any other key is an error. `litty reload` rereads it together with the rules.

| Key | Meaning |
|---|---|
| `jev_model` | The pinned Jev model ID (for example `jev-1.14.0`). Required if any rule uses `llm` or `llm_choice` without its own `model` option. |
| `jev_key_file` | Path to a file that holds only the TypeSafe API key, owned by you, mode exactly 0600. If unset, the key comes from the `TYPESAFE_API_KEY` environment variable. |

## 4. Rule packs

`litty install` copies one pack per agent: `claude.rules`, `codex.rules`, `agy.rules` and `omp.rules`. Each has one live rule that raises a popup (`target: source`) when the agent asks for approval, and commented `answer` examples, each with `dry_run: true`. [`packs/README.md`](../packs/README.md) lists the agent version each pack was recorded against.

To use a pack example:

1. Copy its lines (those starting with `#| `) to your own rules file and remove the `#| ` prefix.
2. Narrow the condition, for example with `pane.project`.
3. Run `litty reload` and watch the audit log for `would_answer`.
4. Remove `dry_run` only when the log shows the rule picks the prompts you mean and no others.

Claude Code's "Yes, and always allow ..." and omp's "Approve ... for this session" are refused with `dont_ask_option` unless the rule sets `allow_dont_ask: true`.

## 5. Safety model

Rules files are trusted code: they decide what gets typed into your programs. litty adds these checks around them.

**Loading.** Rules load only from `~/.config/litty/rules/`. A rules file that is not yours or is writable by group or others is refused, and so is a config file with any group or other permission bit.

**The gate.** Every send (`answer`, `type`, `keys`) goes through the gate. `popup` and `run` write to no pane.

1. If you typed in that pane within the last 2 seconds, it waits, up to 30 seconds.
2. It captures the pane and checks it ([refusals](#refusals)). An `answer` must find the prompt block at the bottom of the screen: option rows at or above the cursor, at most `footer_rows` non-blank rows below them. The rule's condition is evaluated again over that block alone.
3. It sends in one atomic tmux `if-shell -F` command. Inside tmux, its condition checks that the anchor rows (and, for a menu without keys, the selected row) are still on the same screen rows, the cursor row is unchanged, the pane is not in copy mode, has input on, is not synchronized, litty is not paused, and the pane's program and folder are unchanged. If any check fails, nothing is sent (`atomic_check`).
4. It captures again after 0.3, 1 and 2 seconds and reports `sent` once the prompt changed, else `uncertain`.

A refused or uncertain send raises a warning popup that names the rule, the pane and the reason. litty never resends.

**Anchors.** The rows that `has_keyword`, `matches` and `extract` hit become the rule's anchor. Every row a condition hits inside the prompt block is an anchor; a hit whose text also appears above the block, such as the command the agent echoed, is ignored as long as another hit stays first. A condition that hits only such an echo is refused with `anchor_not_first`.

**Limits on repetition.**

- One prompt gets one send: the answered prompt's rows are locked until they leave the screen.
- When litty arms a pane, rows already on screen above the live region at the bottom are suppressed: a rule anchored on one of them does not fire until that row leaves the screen.
- More than 6 actions of one rule in one pane, or 30 actions in all, within a minute pause that rule for 10 minutes and raise a popup saying so.

**Start with `dry_run`.** A `dry_run` rule runs every gate check against the live pane and writes what it would have done. Remove `dry_run` only when the audit log shows the rule picks the prompts you mean and no others.

**Keep auto-approval of file edits narrow.** `rules_in_project` stops a repository from approving its own agent, and `litty_config` stops a prompt that names the rules folder. But `~/.config/litty/rules` is writable by every program you run: an agent whose file edits a broad rule approves could write a catch-all rule there and reload it. This risk is accepted, because a program running as you can already run `tmux send-keys` itself. Write no rule that approves any file edit anywhere.

**Other accepted risks.**

- Loose patterns: `git status.*` also matches `git status; rm -rf x`. litty adds no allow-list; test with fixtures and `dry_run`.
- Prompt injection: the text `llm()` reads is controlled by the agent and by whatever it prints. Combine `llm()` with a deterministic condition before you let it drive a send.
- Wrapped rows: the gate works on unwrapped screen rows, so a pattern that spans an autowrapped row is refused with `condition_changed`. This fails safe.
- The remaining race: a program can redraw between tmux's atomic check and its keystroke delivery. The post-send captures report such a case as `uncertain`.

Screen text never enters a shell or tmux command string. It travels only in mode-0600 request files and on the stdin of `tmux load-buffer`. `run` never passes its folder through tmux.

## 6. Results and refusals

The audit log's `result` field and the warning popups use these values.

| Result | Meaning |
|---|---|
| `sent` | Sent, and the prompt changed. |
| `uncertain` | The send ran but the prompt did not change within 2 seconds; check the pane. |
| `refused:<reason>` | Nothing sent; see [Refusals](#refusals). |
| `would_<action>`, `would_refuse:<reason>` | What a `dry_run` rule would have done. `would_*` results never stop lower rules. |
| `popup` | A popup was queued (`litty test` prints it as `queued`). |
| `started` | A `run` program started. |
| `stale` | The rule waited for the model and its anchor row left the screen meanwhile. |
| `expired`, `dropped` | A popup was not shown within 30 minutes, or the queue held more than 50. |

The `llm` results are in [section 7](#7-jev-llm-and-llm_choice).

### Refusals

The reason follows `refused:`, or `would_refuse:` for a `dry_run` rule.

| Reason | Meaning | What to do |
|---|---|---|
| `copy_mode` | The pane is in copy mode. | |
| `input_off` | The pane has input turned off. | |
| `synchronized` | The pane's window has synchronized panes. | |
| `paused` | litty is paused (`prefix a s`, `litty pause`). | `litty resume`. |
| `no_utf8` | A tmux client is not UTF-8. | |
| `unknown_project` | The pane's folder or project could not be read. | |
| `program_changed` | The pane's program is no longer the rule's `program`. | |
| `project_changed` | The pane's project differs from the one the rule matched in. | |
| `rules_in_project` | The rule's file lies inside the pane's project, so the agent there could have written it. | Move the file to `~/.config/litty/rules/`. |
| `litty_config` | The prompt names litty's config folder (`~/.config/litty`) or `litty reload`. Approving it could change the rules that approve it. | |
| `no_prompt` | `answer`: no option row at or above the cursor. | |
| `not_last` | `answer`: more than `footer_rows` non-blank rows follow the menu. | Raise `footer_rows`. |
| `condition_changed` | The condition no longer holds on the fresh capture (for `answer`, on the prompt block alone). Also when a pattern spans a wrapped row. | Make the pattern fit one screen row; raise `prompt_rows` if the matched row is above the block. |
| `no_anchor` | `answer`: the condition hit no row inside the prompt block. | Raise `prompt_rows` so the block includes the matched row. |
| `too_many_anchors` | `answer`: the condition hit more than 8 rows of the block. | |
| `anchor_not_first` | An anchor row's text also occurs earlier inside the block, or above it with no other anchor left, or the selected row's text occurs higher: tmux's atomic check could test the wrong row. Often the match is the command the agent echoed above its prompt. | Match text that occurs once in the block: the prompt line, or the command row inside the prompt box. Add a second `has_keyword` or `matches` that hits the box. |
| `not_unique` | `answer`: the same prompt block occurs twice on the screen. | |
| `label_not_found` | No option has the rule's label. | Labels are case-insensitive but must match whole. If the rows carry extra text such as `(y)`, change `option_line` to leave it out. Test with `litty test` on a recording. |
| `label_ambiguous` | Several options have the rule's label. | Use a longer, unique label. |
| `bad_key` | The key is not one letter or digit, a `keys` key is not allowed, or a menu without keys was given `key`. | |
| `no_selection` | A menu without keys shows no selected row, or several. | |
| `dont_ask_option` | The chosen option says "don't ask", "always" or "this session", and the rule lacks `allow_dont_ask: true`. | Choose another option, or set `allow_dont_ask: true` knowing what it permits. |
| `input_not_empty` | The cursor row does not match `cursor_line`. | The input line holds text, or the pattern is wrong. Check it against the cursor row of a recording (`cursor_row` in the fixture `.json`). Claude's empty row is `❯` plus a no-break space: `"^❯[ \\x{00A0}]*$"`. |
| `menu_open` | `type`: a menu is open (any loaded rule's `option_line` finds one). | |
| `hit_below_cursor` | `type`, `keys`: the condition hit a row below the cursor row, which the send does not check. | Match text on or above the cursor row. In a dialog with a hint line under the cursor ("Esc to cancel"), match the question text. |
| `empty_text` | `type`: the text is empty or blank. | |
| `short_reply` | `type`: the text is one or two letters or digits. Such replies answer menus. | Use `answer`. |
| `control_chars` | `type`: the text has a control character such as a newline or Escape. | |
| `llm_stale` | The model answered about rows that have changed since. Nothing was sent. | Wait for the next prompt. If it repeats, the screen redraws often: match a stable row. |
| `typing_timeout` | You kept typing in the pane for 30 seconds. | |
| `atomic_check` | Something changed between the check and the send; tmux sent nothing. | |
| `capture_failed` | tmux could not capture the pane. | |
| `send_failed` | The tmux command failed. | |
| `dash_arg` | `run`: an argument taken from the pane starts with `-`. | |
| `option_arg` | `run`: an argument taken from the pane starts with `+` or `@`. | |
| `run_failed` | `run`: the program could not be started. | |
| `internal_error` | A panic while the decision ran; the daemon logged it with a stack trace in `daemon.log` and went on. | Report it with the stack trace. |
| `no_queue`, `queue_failed`, `no_starter`, `not_a_send` | Internal errors of the daemon: the popup queue or program starter was missing or failed, or an action reached the wrong handler. | |

## 7. Jev: `llm` and `llm_choice`

`llm("question")` and `llm_choice("question", ["a", "b"])` ask TypeSafe's Jev model at `https://api.typesafe.ai/v1/systemone` about the screen. A rule that uses them needs a model ID and an API key.

1. Pin the model with `jev_model=<model ID>` in `~/.config/litty/config`, or set the rule's `model` option. Create the file with mode 0600 in the same step, so a `litty reload` between the steps cannot fail on its mode:

   ```sh
   umask 077
   echo 'jev_model=<model ID>' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config
   ```

2. Put the key, and nothing else, in a file you own, mode exactly 0600, and name it with `jev_key_file`:

   ```sh
   umask 077
   printf '%s' '<your key>' > ~/.config/litty/jev.key
   echo 'jev_key_file=/home/<you>/.config/litty/jev.key' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config ~/.config/litty/jev.key
   litty reload
   ```

   If your key is in a `.env` file that your shell sources, its variable name must be a valid shell name such as `JEV_KEY` (a name with `-` does not load); write `"$JEV_KEY"` in place of `'<your key>'`. The key file must not hold the `JEV_KEY=` prefix: litty reads the whole file as the key.

Prefer `jev_key_file` to `TYPESAFE_API_KEY`. The daemon is started by tmux's `run-shell`, so the environment fallback works only if the key is in tmux's global environment, where every program in every pane can read it. litty never logs the key and removes `TYPESAFE_API_KEY` from programs started by `run`.

**What is sent.** The pane's screen, redacted, cut to its last 16 KiB. Redaction replaces cloud and API keys, tokens, JWTs, bearer and basic credentials, passwords in URLs, private-key blocks, `name=value` pairs whose name says password, secret, token or key, the API key itself, and long high-entropy strings, also when a TUI wrapped them across rows.

**When an answer counts.** `llm` is true only if the probability of yes reaches `threshold` (default 0.95). `llm_choice` returns the top option only if it reaches `threshold` (default 0.90) and leads the runner-up by at least 0.20, else `""`. In every other case, and when the model is not asked, the condition is false (the rule abstains).

Put the deterministic checks (`program`, `pane.project`, keyword, command text) before `llm()` with `&&`: the model is asked only when the rest of the condition cannot decide.

| Limit | Value |
|---|---|
| Call timeout | 5 seconds |
| Calls in flight | one per pane, two in all |
| Rate cap | 6 calls for one pane and question in 10 minutes |
| Cache | identical requests are answered from a 10-minute cache |
| Outage | on the first failure a popup says `litty: Jev unavailable; llm() rules abstain`; it repeats only after a call succeeded again |

The audit log records each call:

| Audit result | Meaning |
|---|---|
| `yes`, `no`, `<option>` | The answer. |
| `abstain:uncertain` | `llm_choice`: no option was clear enough. |
| `abstain:redaction` | Redaction changed a row the rest of the condition matched, so the model would not see what the rule saw. |
| `abstain:busy` | A call for this pane is in flight, or 2 calls in all. |
| `abstain:rate` | 6 calls for this pane and question within 10 minutes. |
| `error` | The call failed: no key, network, timeout, HTTP error or a malformed answer. |

`litty test` and `go test ./...` make no model calls; see [README, Development](../README.md#development) for the live test.

## 8. Logs

| File | Content |
|---|---|
| `~/.local/state/litty/audit.jsonl` | One JSON line per action, written by the daemon (fields below). |
| `~/.local/state/litty/daemon.log` | Messages of the daemon and the popups: rules that fail while running, and reload errors. |

Watch the audit log while you test:

```sh
tail -f ~/.local/state/litty/audit.jsonl
```

| Field | Value |
|---|---|
| `time` | RFC 3339 time. |
| `rule` | Rule name. |
| `pane` | tmux pane ID. |
| `project` | `pane.project`. |
| `action` | `popup`, `answer`, `type`, `keys`, `run` or `llm`. |
| `result` | See [section 6](#6-results-and-refusals) and [section 7](#7-jev-llm-and-llm_choice). |
| `screen_sha256` | SHA-256 of the screen the rule saw. Screen text is never written. |
| `model`, `request_sha256`, `latency_ms` | `llm` entries only: the model that answered, the request hash and the call time. |

litty rotates neither file. A user-mode logrotate entry (`copytruncate` keeps the open files working):

```text
/home/<you>/.local/state/litty/daemon.log /home/<you>/.local/state/litty/audit.jsonl {
    weekly
    rotate 8
    compress
    missingok
    copytruncate
}
```

Run it with `logrotate -s ~/.local/state/litty/logrotate.status <that file>`, for example from a systemd user timer.

Runtime files (the lock, popup requests, run files) are under `/run/user/<uid>/litty/`, or `~/.local/state/litty/run/` when that folder does not exist.

## 9. Pause, resume, uninstall

- `litty pause` or `prefix a s` stops every send at once: each is refused with `paused` until `litty resume` or `prefix a r`. Popups and `run` rules go on.

To remove litty:

1. Delete the `source-file` line and the status-line edits from your tmux config.
2. Stop the daemon. Its lock file holds its pid: `/run/user/<uid>/litty/<sha256 of the tmux socket path>.lock` (`~/.local/state/litty/run/<sha256>.lock` when `/run/user/<uid>` does not exist). The lock file stays after the daemon exits and keeps the old pid, so run this only while `litty status` prints something other than `litty:off`, from inside tmux; it stops only this server's daemon:

   ```sh
   kill "$(cat /run/user/$(id -u)/litty/$(printf %s "$(tmux display -p '#{socket_path}')" | sha256sum | cut -d' ' -f1).lock)"
   ```

3. Remove the keys the snippet bound, or restart the tmux server; reloading the config does not remove a key binding:

   ```sh
   tmux unbind -T prefix a; tmux unbind -T litty p; tmux unbind -T litty s; tmux unbind -T litty r
   ```

4. Load the edited config (`prefix r` in oh-my-tmux, a server restart for plain tmux). The status mark and `⚑` disappear.

tmux and the programs in it are unchanged. `~/.config/litty` and `~/.local/state/litty` stay until you delete them.

## 10. Known limits

- **Blinking rows.** Claude Code's tool marker `●` blinks, and omp shows an elapsed timer, above the prompt. A blinking row has two texts and only the one on screen at arm time is suppressed, so the other shows up in `new_lines` on every blink. Write no rules that match tool-marker rows.
- **Arming delay.** Because of the 15-second arming fallback, a prompt that appears right after a program starts can take up to 15 seconds to be acted on.
- **Layout.** `answer` assumes the prompt block ends at the cursor with at most `footer_rows` non-blank rows below the last option. An agent that draws differently is refused, not approved.
- **Agent upgrades.** Prompt wording and layout change between agent versions. Re-record fixtures after an upgrade; the pack tests fail when a pack stops fitting.
- **macOS** is untested.
- **Size.** About 100 panes (each has its own terminal emulator of roughly 1–2 MB).

## 11. Troubleshooting

Read the `result` of the rule's line in the audit log, or the warning popup. A refusal reason is explained in [Refusals](#refusals), with what to do.

| Symptom | Cause | What to do |
|---|---|---|
| No line for the rule | The pane is not armed yet, the prompt was already on screen, the agent is not in the mode that asks, or the condition does not match. | Wait up to 15 seconds after the agent starts; start the agent in the [asking mode](#make-the-agent-ask); test the condition offline with `litty test`. |
| `would_answer`, but nothing was sent | The rule still has `dry_run: true`. | Remove it and reload. |
| `uncertain` | The send ran, but the prompt did not change within 2 seconds. | Look at the pane. If the key did not take, the agent may ignore keys while its prompt is new: set `min_prompt_age`. For a menu where the key alone does not commit, use `confirm=true`. |
| `litty:off` | No daemon, or no tmux server. | Check that the `source-file` line is in your tmux config, reload tmux and run `litty status`. |
| `litty reload` prints errors | A rules or config file has an error, or its mode is wrong. The old rules stay active. | Fix the named file (`chmod 600` for a mode error) and reload. The errors are also in `daemon.log`. |
