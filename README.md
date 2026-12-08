# litty

litty watches the panes of your tmux server and acts on them by rules you write. A rule reads the text a pane shows and then raises a popup, answers a menu prompt, types a reply, sends keys or starts a program. Its main use is the permission prompts and questions of coding agents (Claude Code, Codex, Antigravity CLI `agy`, omp): you get a popup when one waits, and you can let a rule answer the prompts you trust.

Nothing is approved by default. The rule packs that `litty install` copies only raise popups.

What litty does not do:

- It shows no files. The artifacts viewer (`/artifacts <path>` and a viewer popup) was removed by the author (design decision 25); a rule that uses the old `view(...)` action fails to load with `unknown action "view"`. Use tmux's own features to show files.
- It keeps no copies, versions or lists of the files agents write.
- It does not drive programs outside tmux.

**New here? Read [`docs/usage.md`](docs/usage.md)**: install, daily use, every command, writing and testing rules, Jev, logs and troubleshooting. [`examples/`](examples/README.md) has nine tested example rule files. This README is the reference.

The design, with every decision and its reason, is in [`docs/designs/tmux-automation-engine.md`](docs/designs/tmux-automation-engine.md). [`docs/README.md`](docs/README.md) lists the other documents.

## Requirements

- Linux. The macOS code paths (`ps` instead of `/proc`) exist and have unit tests with fake output, but litty has not run on a Mac.
- tmux 3.5a.
- Go: `go.mod` says `go 1.26` with `toolchain go1.27.4`, so any Go 1.26 or newer fetches and uses 1.27.4 to build.
- The install steps below assume [oh-my-tmux](https://github.com/gpakosz/.tmux) (`~/.tmux.conf.local`) and [tpm](https://github.com/tmux-plugins/tpm). Plain tmux works too: step 3 gives the lines for `~/.tmux.conf`.

## Install

1. Build the binary into a folder on your `PATH`, from the repository root:

   ```sh
   go build -o ~/.local/bin/litty ./cmd/litty
   ```

   The binary's absolute path may contain only `A-Z a-z 0-9 / . _ -`, because it is written unquoted into tmux commands. `litty install` refuses any other path.

2. Run `litty install`. It:
   - writes `~/.config/litty/litty.tmux` (mode 0600) with the binary's absolute path. It lives outside the repository, so an agent working in the repository cannot change what tmux runs;
   - copies the rule packs into `~/.config/litty/rules/` and prints `installed <file>` for each. A pack file that is already there is never overwritten, edited or not; the output says `kept <file> (already present)`. To get a newer pack, delete or rename your copy and run `litty install` again;
   - prints the three edits to make in `~/.tmux.conf.local`.

3. Make the three edits it printed. With the binary at `~/.local/bin/litty` they are (the printed text uses the absolute path):

   1. After the user-customizations section, directly above the `# -- tpm` block:

      ```text
      source-file -q ~/.config/litty/litty.tmux
      ```

   2. In `tmux_conf_theme_status_right`, replace `%R` with `#(/home/<you>/.local/bin/litty status) , %R`, and replace `#{pairing}` with:

      ```text
      #{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}
      ```

      The status shows `litty:on`, `litty:paused`, `litty:no-utf8` or `litty:off`. The changed pairing mark discounts the control client litty attaches to every session.

   3. At the end of `tmux_conf_theme_window_status_format` and of `tmux_conf_theme_window_status_current_format`, append:

      ```text
      #{?@litty_attention, ⚑,}
      ```

      A window gets `⚑` when a popup for one of its panes waits for you to look at it.

   With plain tmux and no oh-my-tmux, put these four lines at the end of `~/.tmux.conf` instead (they use tmux's default window-list format; the pairing mark is oh-my-tmux's, so there is nothing to change for it):

   ```text
   set -ga status-right ' #(/home/<you>/.local/bin/litty status)'
   set -g window-status-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
   set -g window-status-current-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
   source-file -q ~/.config/litty/litty.tmux
   ```

4. Reload tmux (`prefix r` in oh-my-tmux; in plain tmux restart the server, because `source-file` would append to `status-right` a second time). The snippet starts `litty daemon` in the background; one daemon runs per tmux server. Check with `litty status`.

5. If you use tmux-resurrect or tmux-assistant-resurrect, switch them to the patched forks (next section).

### tmux-resurrect and tmux-assistant-resurrect

The daemon attaches one control-mode client to every session. Two plugins misbehave with such clients:

- tmux-resurrect runs `switch-client` and similar commands without naming a client. tmux can resolve them to litty's control client, so a restore can put the wrong client on a session or kill session 0 under your terminal, and a save can record the wrong client state. The patch makes those commands name the most recently active real client (`-c` for `switch-client`, `-t` for the `display-message` calls that read the client's session).
- tmux-assistant-resurrect waits for an attached client before it restarts a restored agent. litty's control client counts as attached, so the wait ends too early. The patch counts only non-control clients.

The forks [`postfix/tmux-resurrect`](https://github.com/postfix/tmux-resurrect) and [`postfix/tmux-assistant-resurrect`](https://github.com/postfix/tmux-assistant-resurrect) are the only place these fixes live; litty itself does not include them.

Point the `@plugin` lines in `~/.tmux.conf.local` at the forks, then install with tpm (`prefix I`):

```text
set -g @plugin 'postfix/tmux-resurrect'
set -g @plugin 'postfix/tmux-assistant-resurrect'
```

Remove the upstream lines `set -g @plugin 'tmux-plugins/tmux-resurrect'` and `set -g @plugin 'timvw/tmux-assistant-resurrect'`. tpm then follows the forks' latest commits.

Each fork's README has an "About this fork" section listing its changes.

### Remove litty

1. Delete the `source-file` line and the status-line edits from your tmux config.
2. Stop the daemon. Its lock file holds its pid; the file is `/run/user/<uid>/litty/<sha256 of the tmux socket path>.lock` (`~/.local/state/litty/run/<sha256>.lock` when `/run/user/<uid>` does not exist). While `litty status` prints anything but `litty:off`, run this from inside tmux; it stops only this server's daemon:

   ```sh
   kill "$(cat /run/user/$(id -u)/litty/$(printf %s "$(tmux display -p '#{socket_path}')" | sha256sum | cut -d' ' -f1).lock)"
   ```

   The lock file stays after the daemon exits and keeps the old pid, so never `kill` from it when `litty status` prints `litty:off`.
3. Remove the keys the snippet bound, or restart the tmux server: `tmux unbind -T prefix a; tmux unbind -T litty p; tmux unbind -T litty s; tmux unbind -T litty r`. Reloading the config does not remove a key binding. The status line and the `⚑` mark disappear when the edited config is loaded again (a restart of the server for plain tmux, `prefix r` in oh-my-tmux).

tmux and the programs in it are unchanged.

## Keys

The snippet binds a key table under `prefix a`:

| Keys | Effect |
|---|---|
| `prefix a p` | Open a popup listing the programs that `run` rules started in the background; type a number to switch to one, `q` to quit. |
| `prefix a s` | Pause: every send is refused with `paused` (same as `litty pause`). |
| `prefix a r` | Resume sends (same as `litty resume`). |

## Commands

| Command | Effect | Exit code |
|---|---|---|
| `litty install` | Write the tmux snippet, copy missing rule packs, print the `~/.tmux.conf.local` edits. | 0, or 1 on an error |
| `litty status` | Print `litty:on`, `litty:paused`, `litty:no-utf8` (a client is not UTF-8, so sends are refused) or `litty:off` (no daemon or no tmux server). | 0 |
| `litty reload` | Ask the daemon to reload the rules and the config, and print its result: `ok`, or the load errors with file, line and column. On an error the old rules stay active. Prints `litty:off` if no daemon runs. | 0 on `ok`, else 1 |
| `litty pause`, `litty resume` | Set or clear the server-wide pause. | 0, or 1 on a tmux error |
| `litty test [--no-expect] <rules> <dir>` | Run rules against recorded screens without tmux (see Testing). | 0 if every fixture gives its `expect` (with `--no-expect`: if every rule loads), else 1 |
| `litty programs` | The list behind `prefix a p`. It needs the `LITTY_CLIENT` variable that the key binding sets; run elsewhere it prints `litty programs: LITTY_CLIENT is not set: start it from the litty key table`. | 0; 1 outside the popup |
| `litty daemon` | Run the engine. The tmux snippet starts it; you do not run it by hand. | |
| `litty help` | Print the usage. | 0 |

A wrong command or argument prints the usage and exits 2. `warn` and `run-exec` are internal: they are the bodies of litty's popups.

## Configuration file

`~/.config/litty/config` is optional. It must be owned by you with no group or other permission bits (mode 0600 or 0400), or litty refuses it. One `key=value` per line; a line that starts with `#` is a comment; any other key is an error.

| Key | Meaning |
|---|---|
| `jev_model` | The Jev model ID, pinned (for example `jev-1.14.0`). Required if any rule uses `llm` or `llm_choice` and does not set its own `model` option. |
| `jev_key_file` | Path to a file that holds only the TypeSafe API key, owned by you, mode exactly 0600. If unset, the key comes from the `TYPESAFE_API_KEY` environment variable. |

`litty reload` rereads the config together with the rules.

## Rules

For a step-by-step walk through writing, testing and changing rules, see [`docs/rules-guide.md`](docs/rules-guide.md). This section is the reference.

Rules live in `~/.config/litty/rules/*.rules`. litty loads no rules from anywhere else. Each file must be owned by you and not writable by group or others.

- Files load in name order. Inside a file, rules keep their order. `priority` overrides both: higher runs first, across all files.
- Rule names must be unique across all files.
- After you edit a rule, run `litty reload`. If any file has an error, nothing changes and the errors are printed.

### Format

```text
rule "<name>" [<option>: <value>, ...] {
  <condition: a CEL expression that gives true or false>
} -> <action>(<argument>=<CEL expression>, ...)
```

- The `[...]` options are optional. Values are a `"string"` (Go escapes, so a regex backslash is written `\\`), a number, a duration such as `30s` or `10m`, `true`/`false`, or a bare name.
- `#` starts a comment outside the condition and the arguments; inside them, CEL's `//` comments apply.
- One rule has exactly one action.

The condition sees these variables:

| Variable | Value |
|---|---|
| `new_lines` | The rows that changed since the last event, wrapped rows joined. Empty on an idle tick. |
| `screen` | The visible text of the pane, wrapped rows joined. |
| `pane.id`, `pane.session`, `pane.window` | tmux IDs (`%3`, `$1`, `@2`). |
| `pane.command` | The name of the pane's foreground program (`claude`, `codex`, `bash`). |
| `pane.cwd` | The program's current folder. |
| `pane.project` | The nearest folder at or above `pane.cwd` that holds `.git`, else `pane.cwd`. |
| `pane.idle_seconds` | Seconds since the pane last printed. A rule that reads it is also evaluated on the 5-second idle tick. The idle period ends when the visible text changes, not on a resize or repaint that leaves the text as it was. |

Functions, besides CEL's standard library and string extensions (`.trim()`, `.split()`, ...):

| Function | Result |
|---|---|
| `has_keyword(["phrase", ...])` | true if any phrase occurs in the rule's input, case-insensitive. A phrase edge that is a letter, digit or `_` must sit on a word boundary. |
| `matches("re")` | true if the RE2 pattern matches the rule's input. `^` and `$` match the start and end of the whole input unless the pattern starts with `(?m)`. |
| `extract("re")` | The text of the first capture group of the first match, or `""`. |
| `llm("question")` | Asks the Jev model a yes/no question about the redacted screen. true only if the model's probability of yes reaches `threshold` (default 0.95). |
| `llm_choice("question", ["a", "b", ...])` | Asks the model which option fits. Returns the option, or `""` unless the top option reaches `threshold` (default 0.90) and leads the runner-up by at least 0.20. |

The rule's input is `new_lines`, or `screen` with the option `input: screen`. `llm` and `llm_choice` need literal strings, are asked only when the rest of the condition cannot decide (put the cheap checks first with `&&`), and are not allowed in action arguments. The rows that `has_keyword`, `matches` and `extract` hit become the rule's anchor; see the gate checks below.

### Options

| Option | Default | Meaning |
|---|---|---|
| `program` | none | The rule applies only where `pane.command` equals this name. Required for `answer`, `type` and `keys`. |
| `priority` | 0 | Integer. Higher runs first. |
| `stop` | `true` | After this rule's action is sent, refused, uncertain, raised a popup or started a program, lower rules do not run for this event. `would_*` results never stop. |
| `cooldown` | 0 | Least time between two actions of this rule in one pane. A `type` or `keys` rule whose condition reads `pane.idle_seconds` but calls no `has_keyword`, `matches` or `extract` must set it: the agent's reply starts a new idle period, so without a cooldown the rule would answer its own reply. Loading it without one fails. |
| `input` | `new_lines` | `new_lines` or `screen`: what `has_keyword`, `matches` and `extract` read. |
| `dry_run` | `false` | Run the gate checks but act on nothing; the audit log gets `would_<action>` or `would_refuse:<reason>`. |
| `prompt_rows` | 6 | `answer`: how many rows above the first option row belong to the prompt. |
| `footer_rows` | 0 | `answer`: how many non-blank rows may follow the last option row. |
| `min_prompt_age` | 0 | Seconds, 0 to 30. The gate sends only once the prompt has been on screen this long, and re-checks as usual afterwards. For programs that ignore a key sent while their prompt is new (omp does for 1-2 s). |
| `option_line` | `^\W*(?P<key>\d)[.)]\s+(?P<label>.+?)[\s│\|]*$` | `answer`: RE2 pattern of one option row. Groups `key` and `label` for menus with keys. For a menu without keys, use groups `sel` (matches only on the selected row) and `label`. Blank rows, and rows indented deeper than the option (a description under it), may lie between option rows, at most `prompt_rows` of them. |
| `allow_dont_ask` | `false` | Let `answer` choose an option whose label says "don't ask", "always" or "this session". |
| `cursor_line` | none | RE2 pattern the cursor row must match. Required for `type`; optional for `keys`. Use it to require an empty input line. |
| `model` | `jev_model` | The Jev model for this rule's `llm` calls. |
| `threshold` | 0.95 / 0.90 | Probability an `llm` / `llm_choice` answer must reach. In (0, 1]. |

### Actions

| Action | Effect |
|---|---|
| `popup(text=…, target=…)` | Show a popup. `target="source"` (default) shows it on a client that is viewing the pane's window and marks the window with `⚑` until then; `target="last_used"` shows it on the client you used last. |
| `answer(label=…, key=…, confirm=…)` | Choose the menu option whose label equals `label` (case-insensitive). With keys: send the option's key, or `key` (one literal letter or digit) instead. `confirm=true` also sends Enter, for menus where the key alone does not commit. Without keys: send Down or Up until the option is selected, then Enter. |
| `type(text=…, enter=…)` | Paste `text` into the input line, then Enter unless `enter=false`. |
| `keys(keys=[…])` | Send keys from this list only: `C-c C-d C-z C-l C-u Escape Up Down Left Right PageUp PageDown Tab BTab`. The list must be literal. |
| `run(argv=[…], show=…)` | Start a program in the pane's folder, without a shell. `show="popup"` (default) runs it in a popup; `show="background"` runs it in a window of the hidden `_litty` session, listed by `prefix a p`. `argv[0]` must be a literal. |

`answer`, `type` and `keys` are sends: they go through the gate. `popup` and `run` do not write to any pane.

### Examples

These are examples to adapt, not rules from the packs. Start every new send rule with `dry_run: true`, watch the audit log, then remove `dry_run`.

Answer Claude Code's approval with "Yes", only in one project (`/home/me/src/app` stands for your project's root folder):

```text
rule "app-approve" [program: claude, prompt_rows: 9, footer_rows: 2, dry_run: true] {
  pane.project == "/home/me/src/app" &&
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes")
```

This exact rule, with the project of the recording, gives `would_answer` on the recorded Claude Code approval screen. Narrowing further by the command text also works (`&& matches("touch litty-probe")`). Every row a condition hits inside the prompt block becomes an anchor; a hit whose text also appears above the block, such as the command the agent echoed, is ignored as long as another hit stays first. A condition that hits only such an echo is refused with `anchor_not_first`.

A menu without keys (omp), from the omp pack. `sel` marks the selected row; litty moves the selection, then presses Enter:

```text
rule "omp-approve" [program: omp, prompt_rows: 6, footer_rows: 6, min_prompt_age: 3, dry_run: true,
    option_line: "^│ (?:(?P<sel>❯)|\\s) (?P<label>Approve(?: \\w+ for this session)?|Deny)\\s*│\\s*$"] {
  has_keyword(["Allow tool"])
} -> answer(label="Approve")
```

Type into Codex when it has been idle for 10 minutes with an empty input line. `input: screen` is needed because `new_lines` is empty on an idle tick:

```text
rule "codex-continue" [program: codex, input: screen, cooldown: 30m, dry_run: true,
    cursor_line: "^› ?(Ask Codex to do anything)?$"] {
  pane.project == "/home/me/src/app" && pane.idle_seconds >= 600
} -> type(text="continue with the next step of the plan")
```

A popup on the client you used last:

```text
rule "build-failed" {
  pane.command == "make" && has_keyword(["FAILED"])
} -> popup(text="make failed in " + pane.project, target="last_used")
```

Start a program. Arguments that are not literals come from the pane; one that starts with `-`, `+` or `@` is refused:

```text
rule "after-deploy" [cooldown: 1m] {
  pane.command == "bash" && matches("(?m)^deploy finished$")
} -> run(argv=["git", "-C", pane.cwd, "status"], show="popup")
```

Ask the model, combined with a deterministic check:

```text
rule "claude-stuck" [program: claude, input: screen, cooldown: 30m] {
  pane.idle_seconds >= 300 &&
  llm("Is the program stopped and waiting for the user to type something?")
} -> popup(text="Claude Code looks stuck")

rule "claude-question" [program: claude, input: screen] {
  has_keyword(["?"]) &&
  llm_choice("Which kind of prompt is on the screen?", ["tool approval", "question", "other"]) == "question"
} -> popup(text="Claude Code asks a question")
```

All of these compile; `litty test` checks them against your own recordings.

## Rule packs and agent modes

`litty install` copies one pack per agent: `claude.rules`, `codex.rules`, `agy.rules` and `omp.rules`. Each has one live rule that raises a popup (`target: source`) when the agent asks for approval, and commented examples for `answer`, each with `dry_run: true`. A line that starts with `#| ` is part of an example: copy it to your own rules file, remove the `#| ` prefix, narrow the condition (for example with `pane.project`), watch the audit log for `would_answer`, then remove `dry_run`. [`packs/README.md`](packs/README.md) lists the agent versions each pack was recorded against.

The packs only fire when the agent asks. In their default auto or approval-reviewer modes, the agents rarely show a prompt, so start each agent in the mode that asks:

| Agent | Program name | Start it with | Answer keys |
|---|---|---|---|
| Claude Code | `claude` | `claude --permission-mode default` | The digit key alone commits. |
| Codex CLI | `codex` | `codex -a on-request -c approvals_reviewer="user"` | The digit key alone commits. |
| Antigravity CLI | `agy` | ask mode: press shift+tab until the mode label is gone | The digit key alone commits. |
| omp | `omp` | `omp --approval-mode=always-ask` | No option keys, and any typed key denies; the pack moves the selection and presses Enter. |

Claude Code's "Yes, and always allow ..." and omp's "Approve ... for this session" are refused with `dont_ask_option` unless the rule sets `allow_dont_ask: true`.

## Safety model

Rules files are trusted code: they decide what gets typed into your programs. litty adds these checks around them.

**Loading.** Rules load only from `~/.config/litty/rules/`. A rules file that is not yours or is writable by group or others is refused, and so is a config file with any group or other permission bit.

**The gate.** Every send (`answer`, `type`, `keys`) goes through the gate:

1. If you typed in that pane within the last 2 seconds, it waits, up to 30 seconds.
2. It captures the pane and checks it (the reasons below). An `answer` must find the prompt block at the bottom of the screen: option rows at or above the cursor, at most `footer_rows` non-blank rows below them. The rule's condition is evaluated again over that block alone.
3. It sends in one atomic tmux `if-shell -F` command. Its condition checks, inside tmux, that the anchor rows (and, for a menu without keys, the selected row) are still on the same screen rows, the cursor row is unchanged, the pane is not in copy mode, has input on, is not synchronized, litty is not paused, and the pane's program and folder are unchanged. If any check fails, nothing is sent (`atomic_check`).
4. It captures again after 0.3, 1 and 2 seconds and reports `sent` once the prompt changed, else `uncertain`.

A refused or uncertain send raises a warning popup that names the rule, the pane and the reason. litty never resends.

**Limits on repetition.** One prompt gets one send: the answered prompt's rows are locked until they leave the screen. When litty arms a pane (starts acting on it), rows already on screen above the live region at the bottom are suppressed: a rule anchored on one of them does not fire until that row leaves the screen. More than 6 actions of one rule in one pane, or 30 actions in all, within a minute pause that rule for 10 minutes and raise a popup saying so.

**Refusals.** The reason appears after `refused:` in the audit log and in the warning popup, or after `would_refuse:` for a `dry_run` rule.

| Reason | Meaning |
|---|---|
| `copy_mode` | The pane is in copy mode. |
| `input_off` | The pane has input turned off. |
| `synchronized` | The pane's window has synchronized panes. |
| `paused` | litty is paused (`prefix a s`, `litty pause`). |
| `no_utf8` | A tmux client is not UTF-8. |
| `unknown_project` | The pane's folder or project could not be read. |
| `program_changed` | The pane's program is no longer the rule's `program`. |
| `project_changed` | The pane's project differs from the one the rule matched in. |
| `rules_in_project` | The rule's file lies inside the pane's project, so the agent there could have written it. |
| `litty_config` | The prompt names litty's own config folder (`~/.config/litty`) or `litty reload`. Approving it could change the rules that approve it. |
| `no_prompt` | `answer`: no option row at or above the cursor. |
| `not_last` | `answer`: more than `footer_rows` non-blank rows follow the menu. |
| `condition_changed` | The condition no longer holds on the fresh capture (for `answer`, on the prompt block alone). |
| `no_anchor` | `answer`: the condition hit no row inside the prompt block. |
| `too_many_anchors` | `answer`: the condition hit more than 8 rows of the block. |
| `anchor_not_first` | An anchor row's text also occurs earlier inside the block, or above it with no other anchor left, or the selected row's text occurs higher: tmux's atomic check could test the wrong row. |
| `not_unique` | `answer`: the same prompt block occurs twice on the screen. |
| `label_not_found` | No option has the rule's label. |
| `label_ambiguous` | Several options have the rule's label. |
| `bad_key` | The key is not one letter or digit, a `keys` key is not allowed, or a menu without keys was given `key`. |
| `no_selection` | A menu without keys shows no selected row, or several. |
| `dont_ask_option` | The chosen option says "don't ask", "always" or "this session", and the rule lacks `allow_dont_ask: true`. |
| `input_not_empty` | The cursor row does not match `cursor_line`. |
| `menu_open` | `type`: a menu is open (any loaded rule's `option_line` finds one). |
| `hit_below_cursor` | `type`, `keys`: the condition hit a row below the cursor row, which the send does not check. Match text on or above the cursor row. |
| `empty_text` | `type`: the text is empty or blank. |
| `short_reply` | `type`: the text is one or two letters or digits. Such replies answer menus; use `answer`. |
| `control_chars` | `type`: the text has a control character such as a newline or Escape. |
| `llm_stale` | The model answered about rows that have changed since. |
| `typing_timeout` | You kept typing in the pane for 30 seconds. |
| `atomic_check` | Something changed between the check and the send; tmux sent nothing. |
| `capture_failed` | tmux could not capture the pane. |
| `send_failed` | The tmux command failed. |
| `dash_arg` | `run`: an argument taken from the pane starts with `-`. |
| `option_arg` | `run`: an argument taken from the pane starts with `+` or `@`. |
| `run_failed` | `run`: the program could not be started. |
| `internal_error` | A panic while the decision ran. The daemon logged it with a stack trace in `daemon.log` and went on. Please report it. |
| `no_queue`, `queue_failed`, `no_starter`, `not_a_send` | Internal errors of the daemon: the popup queue or program starter was missing or failed, or an action reached the wrong handler. |

**Other results.** `sent`, `uncertain` (the send ran but the prompt did not change; check the pane), `popup` (`litty test` prints it as `queued`), `started` (a `run` program), `stale` (the rule waited for the model and its anchor row left the screen meanwhile), `expired` and `dropped` (a popup was not shown within 30 minutes, or the queue held more than 50), and `would_<action>` / `would_refuse:<reason>` for `dry_run` rules.

**Start with `dry_run`.** A `dry_run` rule runs every gate check against the live pane and writes what it would have done. Remove `dry_run` only when the audit log shows the rule picks the prompts you mean and no others.

**Keep auto-approval of file edits narrow.** `rules_in_project` stops a repository from approving its own agent, and `litty_config` stops a prompt that names the rules folder. But `~/.config/litty/rules` is writable by every program you run. An agent whose file edits a broad rule approves could write a catch-all rule elsewhere and reload it. This risk is accepted: a program running as you can already run `tmux send-keys` itself. Do not write rules that approve any file edit anywhere.

**Other accepted risks.**

- Loose patterns: `git status.*` also matches `git status; rm -rf x`. litty adds no allow-list; test with fixtures and `dry_run`.
- Prompt injection: the text `llm()` reads is controlled by the agent and by whatever it prints. Combine `llm()` with a deterministic condition before you let it drive a send.
- Wrapped rows: the gate works on unwrapped screen rows, so a pattern that spans an autowrapped row is refused with `condition_changed`. This fails safe.
- The remaining race: a program can redraw between tmux's atomic check and its keystroke delivery. The post-send captures report such a case as `uncertain`.

Screen text never enters a shell or tmux command string. It travels only in mode-0600 request files and on the stdin of `tmux load-buffer`. `run` never passes its folder through tmux.

## Jev (llm and llm_choice)

`llm` and `llm_choice` call TypeSafe's Jev model at `https://api.typesafe.ai/v1/systemone`.

Setup:

1. Put `jev_model=<pinned model ID>` in `~/.config/litty/config`, creating it with mode 0600 so a reload between the steps cannot fail on its mode:

   ```sh
   umask 077
   echo 'jev_model=<pinned model ID>' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config
   ```

2. Put the API key, and nothing else, in a file, and name it with `jev_key_file`:

   ```sh
   umask 077
   printf '%s' '<your key>' > ~/.config/litty/jev.key
   echo 'jev_key_file=/home/<you>/.config/litty/jev.key' >> ~/.config/litty/config
   chmod 600 ~/.config/litty/config ~/.config/litty/jev.key
   litty reload
   ```

   If you keep the key in a `.env` file that your shell sources, its variable name must be a valid shell name such as `JEV_KEY` (a name with `-` does not load), and you write `"$JEV_KEY"` into the key file instead of the literal key. The key file must not hold the `JEV_KEY=` prefix: litty reads the whole file as the key.

Prefer `jev_key_file` to `TYPESAFE_API_KEY`. The daemon is started by tmux's `run-shell`, so the environment fallback works only if the key is in tmux's global environment, where every program in every pane can read it. litty never logs the key and removes `TYPESAFE_API_KEY` from programs started by `run`.

What is sent: the pane's screen, redacted, cut to its last 16 KiB. Redaction replaces cloud and API keys, tokens, JWTs, bearer and basic credentials, passwords in URLs, private-key blocks, `name=value` pairs whose name says password, secret, token or key, the API key itself, and long high-entropy strings, also when a TUI wrapped them across rows.

When the model is not asked or its answer is not used, the condition counts as false (the rule abstains) and the audit log says why:

| Audit result | Meaning |
|---|---|
| `yes`, `no`, `<option>` | The answer. |
| `abstain:uncertain` | `llm_choice`: no option was clear enough. |
| `abstain:redaction` | Redaction changed a row the rest of the condition matched, so the model would not see what the rule saw. |
| `abstain:busy` | A call for this pane is in flight, or 2 calls in all. |
| `abstain:rate` | 6 calls for this pane and question within 10 minutes. |
| `error` | The call failed: no key, network, timeout (5 s), HTTP error or a malformed answer. |

On the first failure of an outage, a popup says `litty: Jev unavailable; llm() rules abstain`; it is not repeated until a call succeeds again. Identical requests are answered from a 10-minute cache.

## Audit log and daemon log

`~/.local/state/litty/audit.jsonl` gets one JSON line per action, written by the daemon. Fields:

| Field | Value |
|---|---|
| `time` | RFC 3339 time. |
| `rule` | Rule name. |
| `pane` | tmux pane ID. |
| `project` | `pane.project`. |
| `action` | `popup`, `answer`, `type`, `keys`, `run` or `llm`. |
| `result` | See the results above, or an `llm` result. |
| `screen_sha256` | SHA-256 of the screen the rule saw. Screen text is never written. |
| `model`, `request_sha256`, `latency_ms` | `llm` entries only: the model that answered, the request hash and the call time. |

`~/.local/state/litty/daemon.log` holds the daemon's and the popups' messages, including rules that fail at run time.

litty rotates neither file. A logrotate entry in user mode (`copytruncate` keeps the open files working):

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

## Things to know

- **Use `tmux attach -t <name>`.** The daemon attaches a control client to every session, including its own `_litty` session once a background `run` has used it. With every session attached, a plain `tmux attach` picks the most recently used session, which can be `_litty`. Closing the last window of `_litty` returns your client to your previous session.
- `_litty` shows in `choose-tree`, and tmux-resurrect saves and restores it.
- After a daemon crash, the `⚇` pairing mark ignores one real client until the daemon starts again.
- tmux-continuum is unaffected: litty's tmux child processes run as `litty-tmux`, so continuum does not count them as another tmux server.

## Testing

Unit tests, including every pack against every recorded screen of its agent:

```sh
go test ./...
```

Integration tests start a private tmux server; they never touch yours. They run only with `LITTY_TMUX_IT=1`, and `LITTY_TMUX_SOCKET` must name a private socket. Run one package at a time, each with its own socket, because packages that share a socket break each other's tests:

```sh
for p in tmux screen gate popup run daemon; do
  LITTY_TMUX_IT=1 LITTY_TMUX_SOCKET="-L litty-it-$p" go test -count=1 -run Integration ./internal/$p/ || break
done
LITTY_TMUX_IT=1 go test -count=1 ./scripts/
```

Tests keep their state under a fresh `LITTY_TEST_ROOT`, never your `~/.config/litty` or `~/.local/state/litty`. `LITTY_JEV_LIVE=1 go test -run TestLive ./internal/jev/` makes two real Jev calls with your configured key (model from `LITTY_JEV_MODEL`, default `jev-1.14.0`).

### Testing your rules

`litty test <rules file or folder> <fixture folder>` runs rules and the gate's checks against recorded screens, with no tmux and no model calls. It prints one line per fixture, `<fixture> <rule> <action> <result>` (`- - -` when no rule fired; for a live `popup` rule the result column says `queued`, meaning the popup would be put in the popup queue; the audit log and the results list above call the same event `popup`), and exits 1 if any differs from the fixture's `expect`. With `--no-expect` it prints the results, ignores `expect` and exits 1 only if a rule fails to load: use it for your own rules against the repository's recordings.

```sh
litty test ~/.config/litty/rules /path/to/litty/fixtures/claude
```

`litty test` skips the ownership and mode checks of rules files (the daemon keeps them), so a pack straight from a git checkout (often mode 0664) can be tested as it is. A fixture is a screen `<name>.txt` plus `<name>.json` with the pane facts, optional model answers and the `expect`. [`fixtures/README.md`](fixtures/README.md) describes the format.

To record new screens of an agent, see [`docs/usage.md`](docs/usage.md#record-a-fixture) and [`scripts/README.md`](scripts/README.md).

## Known limits

- **Blinking rows.** Claude Code's tool marker `●` blinks and omp shows an elapsed timer, above the prompt. A pane arms after 5 quiet seconds, or 15 seconds after it disarmed if rows above never go quiet. A blinking row has two texts and only the one on screen at arm time is suppressed, so the other shows up in `new_lines` on every blink. Do not write rules that match tool-marker rows.
- **Arming delay.** Because of that 15-second fallback, a prompt that appears right after a program starts can take up to 15 seconds to be acted on.
- **Layout.** `answer` assumes the prompt block ends at the cursor with at most `footer_rows` non-blank rows below the last option. An agent that draws differently is refused, not approved.
- **Agent upgrades.** Prompt wording and layout change between agent versions. Re-record fixtures after an upgrade; the pack tests fail when a pack stops fitting.
- **macOS** is untested.
- **Size.** About 100 panes (each has its own terminal emulator of roughly 1–2 MB).
