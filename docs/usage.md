# Using litty

This guide takes you from a fresh checkout to rules that run: install, daily use, writing and testing rules, Jev, logs, and what to do when a rule does not act. The [README](../README.md) is the reference for every rule option, action and refusal reason. [`rules-guide.md`](rules-guide.md) goes deeper on writing one rule.

Contents: [1 Install](#1-install) · [2 Daily use](#2-daily-use) · [3 Commands](#3-commands) · [4 Write rules](#4-write-rules) · [5 Examples](#5-examples) · [6 Test rules](#6-test-rules) · [7 Jev](#7-jev-llm-and-llm_choice) · [8 Logs and audit](#8-logs-and-audit) · [9 Pause, resume, uninstall](#9-pause-resume-uninstall) · [10 Troubleshooting](#10-troubleshooting)

## 1. Install

You need Linux, tmux 3.5a and Go 1.26 or newer ([README, Requirements](../README.md#requirements)). The steps assume [oh-my-tmux](https://github.com/gpakosz/.tmux) (`~/.tmux.conf.local`) and [tpm](https://github.com/tmux-plugins/tpm); plain tmux works too (see the end of this section).

1. Build the binary into a folder on your `PATH`, from the repository root:

   ```sh
   go build -o ~/.local/bin/litty ./cmd/litty
   ```

   The binary's absolute path may contain only `A-Z a-z 0-9 / . _ -`; `litty install` refuses any other path.

2. Run `litty install`. It writes `~/.config/litty/litty.tmux` (mode 0600), copies the four rule packs into `~/.config/litty/rules/` (`installed <file>`, or `kept <file> (already present)` for a file you already have; a file is never overwritten) and prints the tmux edits. The packs only raise popups; nothing is approved by default.

3. Make the three edits in `~/.tmux.conf.local` that `litty install` printed, with your binary's path:

   - above the `# -- tpm` block: `source-file -q ~/.config/litty/litty.tmux`;
   - in `tmux_conf_theme_status_right`: replace `%R` with `#(/home/<you>/.local/bin/litty status) , %R`, and `#{pairing}` with `#{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}`;
   - at the end of `tmux_conf_theme_window_status_format` and of `tmux_conf_theme_window_status_current_format`: `#{?@litty_attention, ⚑,}`.

4. Reload tmux (`prefix r` in oh-my-tmux). The snippet starts `litty daemon`, one per tmux server. Run `litty status`; it prints `litty:on`.

5. If you use tmux-resurrect or tmux-assistant-resurrect, switch both to the patched forks, or litty's control client can disturb restores. The README section [tmux-resurrect and tmux-assistant-resurrect](../README.md#tmux-resurrect-and-tmux-assistant-resurrect) says how to install them with tpm.

Without oh-my-tmux, put these four lines at the end of `~/.tmux.conf` instead of the three edits (they keep tmux's default window-list format; the pairing mark is oh-my-tmux's), and restart the tmux server, because reloading with `source-file` would append to `status-right` a second time:

```text
set -ga status-right ' #(/home/<you>/.local/bin/litty status)'
set -g window-status-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
set -g window-status-current-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
source-file -q ~/.config/litty/litty.tmux
```

## 2. Daily use

### Make the agent ask

Rules act on prompts. In their default auto modes the agents rarely ask, so start each agent in the mode that asks:

| Agent | Program | Start it with |
|---|---|---|
| Claude Code | `claude` | `claude --permission-mode default` |
| Codex | `codex` | `codex -a on-request -c approvals_reviewer="user"` |
| Antigravity CLI | `agy` | Press Shift+Tab until the mode label is gone. |
| omp | `omp` | `omp --approval-mode=always-ask` |

### What you see

| Mark | Where | Meaning |
|---|---|---|
| `litty:on` | status line | The daemon runs and sends are allowed. |
| `litty:paused` | status line | Every send is refused with `paused`. Popups and `run` rules still work. |
| `litty:no-utf8` | status line | A tmux client is not UTF-8, so sends are refused. |
| `litty:off` | status line | No daemon, or no tmux server. |
| `⚑` after a window name | window list | A popup for a pane of that window waits for you to look at it. |
| `⚇` | status line | oh-my-tmux's pairing mark: more than one client is attached to the session, not counting litty's control client. |

A popup closes on any key if a rule raised it. A warning popup (a refusal, `uncertain`, the rate cap, a Jev outage) closes on Esc or `q` and then switches you to the pane it is about. Both ignore keys for the first half second, so a key you were typing does not close them. The popup of a `run` rule closes with Enter after the program exits.

### Keys

The snippet binds a key table under `prefix a`:

| Keys | Effect |
|---|---|
| `prefix a p` | List the programs that `run` rules started in the background; type a number to switch to one, `q` to quit. |
| `prefix a s` | Pause (same as `litty pause`). |
| `prefix a r` | Resume (same as `litty resume`). |
| `prefix a e` | Not bound by litty. [`rules-guide.md`, section 5](rules-guide.md#5-edit-rules-inside-tmux) gives the line that binds it to an editor popup on the rules folder. |

Use `tmux attach -t <name>`. The daemon attaches a control client to every session, so a plain `tmux attach` can pick litty's hidden `_litty` session.

A pane is not acted on right after its program starts or after the daemon starts. litty arms it once the rows above the prompt area have been quiet for 5 seconds, or 15 seconds after it disarmed if they never go quiet. A prompt that was already on screen at that moment is not acted on.

## 3. Commands

Run `litty help` for the usage text. A wrong command or argument prints the usage and exits 2.

| Command | Effect | Exit code |
|---|---|---|
| `litty install` | Write the tmux snippet, copy missing rule packs, print the `~/.tmux.conf.local` edits. | 0; 1 on an error |
| `litty status` | Print `litty:on`, `litty:paused`, `litty:no-utf8` or `litty:off`. | 0 |
| `litty reload` | Ask the daemon to reload rules and config, and print `ok` or the load errors with file, line and column. On an error the old rules stay active. Prints `litty:off` when no daemon runs. | 0 on `ok`; 1 on errors, no daemon or no answer within 3 seconds |
| `litty pause` | Refuse every send (sets the tmux option `@litty_paused`). | 0; 1 on a tmux error |
| `litty resume` | End the pause. | 0; 1 on a tmux error |
| `litty test [--no-expect] <rules> <dir>` | Run rules against recorded screens, with no tmux and no model. `<rules>` is a file or a folder; `<dir>` holds fixtures. Prints `<fixture> <rule> <action> <result>` per fixture (`- - -`: no rule fired; `queued`: a live `popup` rule fired and its popup would be queued, which the audit log records as `popup`). | 0 when every fixture gives its `expect`; with `--no-expect`, 0 when every rule loads. Else 1. A missing path or a rule error: 1. Wrong arguments: 2. |
| `litty programs` | The list behind `prefix a p`. It needs the `LITTY_CLIENT` variable that the key binding sets. Run in an ordinary shell it prints `litty programs: LITTY_CLIENT is not set: start it from the litty key table`, then `press Enter`, and exits 1. | 0; 1 outside the popup |
| `litty daemon` | Run the engine. The tmux snippet starts it; do not run it by hand. | |
| `litty help` | Print the usage. | 0 |

`litty test` has one flag, `--no-expect`. The other commands take no flags. `warn` and `run-exec` are internal: they are the bodies of litty's popups.

## 4. Write rules

A rule file is plain text in `~/.config/litty/rules/*.rules`:

```text
rule "name" [option: value, ...] {
  <condition: CEL, true or false>
} -> action(argument=<CEL>, ...)
```

- litty loads only that folder. Each file must be yours and not writable by group or others: `chmod 600 ~/.config/litty/rules/*.rules`.
- Keep rules outside the project they act on, or every send is refused with `rules_in_project`.
- Put your own rules in your own file (`mine.rules`); leave the pack files as installed.
- Narrow every rule: by `program`, by `pane.project`, and by the text of the prompt or command. Put narrow rules before broad ones; a rule that acts stops the ones below it.
- Start every rule that sends (`answer`, `type`, `keys`) with `dry_run: true`. It runs every check and logs `would_answer`, `would_type` or `would_keys` without sending.

References: [Format, variables, functions, options and actions](../README.md#rules), [safety model and refusal list](../README.md#safety-model), and the walk-through [`rules-guide.md`](rules-guide.md) (per-agent `prompt_rows`, `footer_rows`, `option_line` and `cursor_line` values; live testing; reload).

## 5. Examples

[`examples/`](../examples/README.md) holds nine commented rule files, one technique each. Every send in them is `dry_run: true`, and every rule is narrowed to the placeholder project `/home/me/WorkSpace/my-project`. The path is written out because a condition does not expand `~`. Each file's header says what it does, which agent it is for, how to install it and how to test it. `go test ./examples/` runs every file against its fixtures.

| File | Technique |
|---|---|
| [`01-answer-by-label.rules`](../examples/01-answer-by-label.rules) | `answer` a Claude Code approval by option label, only for `git status`, `git diff` and `git log`. |
| [`02-answer-menu-without-keys.rules`](../examples/02-answer-menu-without-keys.rules) | `answer` omp's menu, which has no keys: `sel` and `label` groups, `min_prompt_age: 3`. |
| [`03-type-on-idle-pane.rules`](../examples/03-type-on-idle-pane.rules) | `type` a reply after 10 idle minutes: `idle_seconds`, `cursor_line`, `cooldown`. |
| [`04-keys-escape-stuck-dialog.rules`](../examples/04-keys-escape-stuck-dialog.rules) | `keys` Escape to a dialog that has been waiting 30 minutes. |
| [`05-popup-on-approval.rules`](../examples/05-popup-on-approval.rules) | `popup` when an agent waits for an approval. |
| [`06-run-program.rules`](../examples/06-run-program.rules) | `run` a program in the background (`notify-send`) and in a popup (`git status`). |
| [`07-jev-llm-yes-no.rules`](../examples/07-jev-llm-yes-no.rules) | `llm()`: a yes/no question about the screen gates an answer. |
| [`08-jev-llm-choice.rules`](../examples/08-jev-llm-choice.rules) | `llm_choice()`: the model's choice selects which of two answers applies. |
| [`09-extract-into-action.rules`](../examples/09-extract-into-action.rules) | `extract()` puts the command from the screen into a popup. |

To use one, copy it, edit the copy, then reload (test it first on the repository's file, which keeps the placeholder path; section 6):

```sh
cp examples/01-answer-by-label.rules ~/.config/litty/rules/
chmod 600 ~/.config/litty/rules/01-answer-by-label.rules
```

1. Edit the copy: replace `/home/me/WorkSpace/my-project` with your project's root (the folder that holds `.git`).
2. Run `litty reload`. It prints `ok`.
3. Trigger the prompt and read `~/.local/state/litty/audit.jsonl` (section 8). Rule names must be unique across all files, so install each example once.

Examples 07 and 08 also need Jev (section 7).

## 6. Test rules

### Offline: `litty test`

```sh
litty test <rules file or folder> <fixture folder>
litty test --no-expect <rules file or folder> <fixture folder>
```

The fixtures under `fixtures/<agent>/<version>/` are recorded agent screens; `examples/fixtures/<example>/` are the screens of the examples. A fixture is `<name>.txt` (the screen) and `<name>.json` (pane facts, optional model answers in `llm`, and `expect`). The format is in [`fixtures/README.md`](../fixtures/README.md).

Try an example and the shipped packs:

```sh
litty test examples/01-answer-by-label.rules examples/fixtures/01-answer-by-label
litty test packs fixtures/claude
```

The first prints:

```text
approve-readonly claude-approve-readonly answer would_answer
other-command - - -
```

- Your own rules against the repository's recordings: add `--no-expect`. The recordings' `expect` was written for the packs, and their `pane.project` is the recorded folder, so a rule narrowed to your project does not fire on them. Copy a fixture and change `project` (and `cwd`) in its `.json`, or set the rule's project to the recorded one while you test.
- Models are never called. A fixture's `llm` object maps the question text to the answer: `true` or `false` for `llm()`, an option string (or `""`) for `llm_choice()`. A question with no entry counts as no match, as if the model had abstained.
- `litty test` skips the ownership and mode checks of rule files; the daemon keeps them.
- A rule error stops the run and prints file, line and column, for example `mine.rules:3:13: action "answer" has no argument "lable"`.

### Record a fixture

```sh
cd /path/to/litty
AGENT_VERSION=2.1.400 scripts/record-fixture.sh claude approval
```

The script starts a private tmux server (socket `litty-rec`), 120x40, and attaches your terminal. Start the agent, reach the screen, press `Ctrl-b F` to save it as `fixtures/claude/2.1.400/approval-<n>.txt` and `.json`, and `Ctrl-b d` to finish. Then edit each new `.json`: set `expect` (`{"rule": …, "action": …, "result": …}`, or `"-"` in all three for no rule) and replace `cwd` and `project` if they hold personal paths. See [`scripts/README.md`](../scripts/README.md).

### Live

Save the rule with `dry_run: true`, run `litty reload`, make the agent show a new prompt (one already on screen at reload does not count), and read the audit log. When it shows the rule picks exactly the prompts you mean, remove `dry_run: true` and reload. [`rules-guide.md`, section 3](rules-guide.md#3-test-live) has the result table.

### The repository's tests

```sh
go test ./...
```

runs the unit tests, every pack against every recorded screen, and every example against its fixtures. The tmux integration tests need `LITTY_TMUX_IT=1` and a private socket; see [README, Testing](../README.md#testing).

## 7. Jev: `llm` and `llm_choice`

`llm("question")` and `llm_choice("question", ["a", "b"])` ask TypeSafe's Jev model about the screen. A rule that uses them needs a model name and an API key.

1. Pin the model in `~/.config/litty/config` with `jev_model=<model ID>`, or set the option `model` in the rule. Create the config file with mode 0600 in the same step, because litty refuses a config file with group or other permission bits, and a `litty reload` between the steps would fail:

   ```sh
   umask 077
   echo 'jev_model=<model ID>' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config
   ```

2. Put the key, and nothing else, in a file you own, mode exactly 0600, and name it in the config:

   ```sh
   umask 077
   printf '%s' '<your key>' > ~/.config/litty/jev.key
   echo 'jev_key_file=/home/<you>/.config/litty/jev.key' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config ~/.config/litty/jev.key
   litty reload
   ```

   Without `jev_key_file`, litty reads `TYPESAFE_API_KEY`, which works only if tmux's global environment holds it, where every program in every pane can read it. Prefer the file. The config file must be mode 0600 or 0400, and any other key in it is an error.

What is sent: the pane's screen, redacted, cut to its last 16 KiB. Redaction covers cloud and API keys, tokens, JWTs, credentials in URLs, private-key blocks, `name=value` pairs whose name says password, secret, token or key, and long high-entropy strings.

An `llm` answer counts only if the probability of yes reaches `threshold` (default 0.95). An `llm_choice` answer counts only if the top option reaches `threshold` (default 0.90) and leads the runner-up by 0.20. In every other case the rule abstains: its condition is false.

| Limit | Value |
|---|---|
| Call timeout | 5 seconds |
| Calls in flight | one per pane, two in all (`abstain:busy`) |
| Rate cap | 6 calls for one pane and question in 10 minutes (`abstain:rate`) |
| Cache | identical requests are answered from a 10-minute cache |
| Outage | on the first failure a popup says `litty: Jev unavailable; llm() rules abstain`; it repeats only after a call succeeded again |

The text the model reads is controlled by the agent and by whatever it prints. Put the deterministic checks (`program`, `pane.project`, keyword, command text) in front of `llm()` with `&&`: they run first, and the model is asked only when they already match. The audit log records `llm` entries with the model, a request hash and the latency, never the screen text. Each result is listed in [README, Jev](../README.md#jev-llm-and-llm_choice).

There is no live model call in `litty test` or in `go test ./...`. `LITTY_JEV_LIVE=1 go test -run TestLive ./internal/jev/` makes two real calls with your configured key.

## 8. Logs and audit

| File | Content |
|---|---|
| `~/.local/state/litty/audit.jsonl` | One JSON line per action: `time`, `rule`, `pane`, `project`, `action` (`popup`, `answer`, `type`, `keys`, `run`, `llm`), `result`, `screen_sha256` (the screen text is never written), and for `llm` entries `model`, `request_sha256`, `latency_ms`. |
| `~/.local/state/litty/daemon.log` | Messages of the daemon and the popups: rules that fail while running, and reload errors. |

Watch the audit log while you test:

```sh
tail -f ~/.local/state/litty/audit.jsonl
```

litty rotates neither file. [README, Audit log and daemon log](../README.md#audit-log-and-daemon-log) has a logrotate entry (`copytruncate`). Runtime files (lock, request and run files) are under `/run/user/<uid>/litty/`, or `~/.local/state/litty/run/` when that folder does not exist.

## 9. Pause, resume, uninstall

- `litty pause` or `prefix a s` stops every send at once. Each send is refused with `paused` until `litty resume` or `prefix a r`. Popups and `run` rules go on.
- `litty reload` applies edited rules and config without a restart. If any file has an error, nothing changes.
- To remove litty:
  1. Delete the `source-file` line and the status-line edits from your tmux config.
  2. Stop the daemon. Its lock file holds its pid: `/run/user/<uid>/litty/<sha256 of the tmux socket path>.lock` (`~/.local/state/litty/run/<sha256>.lock` when `/run/user/<uid>` does not exist). While `litty status` prints anything but `litty:off`, run this from inside tmux; it stops only this server's daemon:

     ```sh
     kill "$(cat /run/user/$(id -u)/litty/$(printf %s "$(tmux display -p '#{socket_path}')" | sha256sum | cut -d' ' -f1).lock)"
     ```

     The lock file stays after the daemon exits and keeps the old pid, so do not `kill` from it when `litty status` prints `litty:off`.
  3. Remove the keys, or restart the tmux server: `tmux unbind -T prefix a; tmux unbind -T litty p; tmux unbind -T litty s; tmux unbind -T litty r`. Reloading the config does not remove a key binding.

  tmux and the programs in it are unchanged. `~/.config/litty` and `~/.local/state/litty` stay until you delete them.

## 10. Troubleshooting

The result column of the audit log (or the warning popup) names what happened: `refused:<reason>` for a live rule, `would_refuse:<reason>` for a `dry_run` rule. No line means the rule did not match. The full list of reasons is in [README, Safety model](../README.md#safety-model).

| Result or symptom | What it means | What to do |
|---|---|---|
| `anchor_not_first` | The text the rule matched also occurs earlier in the prompt block (often the command the agent echoed above its prompt), so tmux's atomic check could test the wrong row. | Match text that occurs once in the block: the prompt line itself, or the command row inside the prompt box. Add a second `has_keyword` or `matches` that hits the box. |
| `no_anchor` | The condition hit no row inside the prompt block. | Raise `prompt_rows` so the block includes the row the condition matched. |
| `label_not_found` | No option has the rule's `label`. | Compare the label with the option rows (labels are case-insensitive but must match whole). If the agent's rows carry extra text such as `(y)`, change `option_line` to leave it out. Test with `litty test` on a recording. |
| `label_ambiguous` | Several options have that label. | Use a longer label that is unique. |
| `input_not_empty` | The cursor row does not match `cursor_line`. | The input line holds text, or the pattern is wrong. Check the pattern against the row the cursor is on in a recording (`cursor_row` in the fixture `.json`). Claude's empty row is `❯` plus a no-break space: `"^❯[ \\x{00A0}]*$"`. |
| `condition_changed` | The condition no longer held on the fresh capture (for `answer`, on the prompt block alone). Also happens when a pattern spans a wrapped row. | Make the pattern fit one screen row, and raise `prompt_rows` if the matched row is above the block. |
| `llm_stale` | The model answered about rows that have changed since. | Nothing was sent. Wait for the next prompt. If it repeats, the screen redraws often: match a stable row. |
| `rules_in_project` | The rule file lies inside the pane's project, so the agent there could have written it. | Move the file to `~/.config/litty/rules/`. |
| `uncertain` | The send ran, but the prompt did not change within 2 seconds. A warning popup says so. litty never resends. | Look at the pane. If the key did not take, the agent may ignore keys while its prompt is new: set `min_prompt_age`. For a menu where the key alone does not commit, use `confirm=true`. |
| `hit_below_cursor` | `type` or `keys`: the condition matched a row below the cursor row, which the send does not check. | Match text that is on or above the cursor row. In a dialog with its hint line under the cursor ("Esc to cancel"), use the question text instead. |
| `internal_error` | A panic while the decision ran; the daemon logged it and went on. | Read the stack trace in `daemon.log` and report it. |
| `not_last` | More than `footer_rows` non-blank rows follow the menu. | Raise `footer_rows`. |
| `dont_ask_option` | The chosen option says "don't ask", "always" or "this session". | Choose another option, or set `allow_dont_ask: true` knowing what it permits. |
| `paused` | litty is paused. | `litty resume`. |
| `litty:off` | No daemon, or no tmux server. | Check that the `source-file` line is in your tmux config and reload tmux; run `litty status`. |
| `litty reload` prints errors | A rules or config file has an error, or its mode is wrong. The old rules stay active. | Fix the file named in the message (`chmod 600` for a mode error) and reload again. Errors are also in `daemon.log`. |
| A rule never fires | The pane is not armed yet, the prompt was already on screen, the agent is not in the mode that asks, or the condition does not match. | Wait up to 15 seconds after the agent starts; start the agent in the asking mode (section 2); test the condition offline against a recorded screen with `litty test`. |
| `would_answer` in the log, but nothing was sent | The rule still has `dry_run: true`. | Remove it and reload. |

When a refusal is not in this table, look it up in the README's refusal list; each reason names the check that failed.
