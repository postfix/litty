# litty

litty watches the panes of your tmux server and acts on them by rules you write. A rule reads the text on screen and then raises a popup, answers a prompt, types a reply, sends keys or starts a program. Its main use is the permission prompts and questions of coding agents (Claude Code, Codex, Agy, omp): you get a popup when one waits, and you can let a rule answer the ones you trust.

Nothing is approved by default. The packs that `litty install` copies only raise a popup when an agent asks for approval.

The design is in `docs/designs/tmux-automation-engine.md`.

## Install

Requirements: Go 1.27.4 (the `toolchain` line in `go.mod` fetches it) and tmux 3.5a.

1. Build the binary:

   ```sh
   go build -o ~/.local/bin/litty ./cmd/litty
   ```

2. Run `litty install`. It:
   - writes `~/.config/litty/litty.tmux` with the binary's absolute path;
   - copies the rule packs into `~/.config/litty/rules/`, only the files that are not there yet (a pack file you have edited is never overwritten; the output says `kept <file>`);
   - prints three edits to make in `~/.tmux.conf.local`: the `source-file` line, the status-line entries and the window flag.

3. Make those three edits, then reload tmux (`prefix r` in oh-my-tmux).

4. Point the `@plugin` lines for tmux-resurrect and tmux-assistant-resurrect at the `postfix/` forks of those plugins, then restore plugins with tpm. The forks carry the patches in `contrib/patches/`.

The daemon starts with tmux. Keys: `prefix a p` lists the programs rules started, `prefix a s` pauses every send, `prefix a r` resumes.

## Config file

`~/.config/litty/config`, mode 0600, one `key=value` per line, `#` starts a comment.

| Key | Meaning |
|---|---|
| `jev_model` | Pinned model ID. Required if any rule uses `llm` or `llm_choice`. |
| `jev_key_file` | Path to a mode-0600 file holding the TypeSafe API key. If unset, the key comes from `TYPESAFE_API_KEY`. |

## Rules

Rules live in `~/.config/litty/rules/*.rules`. Files load in name order; inside one file, rules run in file order unless `priority` says otherwise (higher first). After you edit a rule, run `litty reload`; it prints whether the new rules loaded.

A rule has a name, options in brackets, a condition in braces and one action:

```text
rule "git-status" [program: claude, prompt_rows: 9, footer_rows: 2, dry_run: true] {
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes")
```

The condition is a CEL expression over `new_lines`, `screen` and `pane` (`pane.command`, `pane.cwd`, `pane.project`, `pane.idle_seconds`). `has_keyword`, `matches`, `extract`, `llm` and `llm_choice` are available. The full grammar, every option and every function are in the design, section "Rule file format (complete)".

Options you will use most:

| Option | Meaning |
|---|---|
| `program` | The rule applies only where the pane's program has this name. Required for `type`, `keys` and `answer`. |
| `priority`, `cooldown`, `stop` | Order, minimum time between two actions in one pane, and whether a send stops lower rules. |
| `prompt_rows`, `footer_rows` | `answer`: how many rows above the options belong to the prompt, and how many non-blank rows may follow the options. |
| `option_line` | `answer`: the RE2 pattern for one option row. Groups `key` and `label` for menus with keys. For a menu without keys (omp), use groups `sel` (the marker of the selected row) and `label`: litty then sends Down or Up until the chosen option is selected, then Enter. |
| `cursor_line` | `type`: the cursor row must match this RE2 pattern. |
| `dry_run` | Write `would_<action>` to the audit log and act on nothing. |
| `allow_dont_ask` | Let `answer` choose an option that says "don't ask again", "always" or "this session". |

Actions:

| Action | Effect |
|---|---|
| `popup(text=…, target=…)` | Show a popup on the client you used last, or on the one viewing the pane (`"source"`). |
| `answer(label=…, key=…, confirm=…)` | Choose the option with this label. `confirm=true` sends Enter after the key, for menus where the key alone does not commit. |
| `type(text=…, enter=…)` | Type text into an empty input line. |
| `keys(keys=[…])` | Send keys from a short allowed list. |
| `run(argv=[…], show=…)` | Start a program. |

Every send goes through the gate: it captures the pane, re-checks the prompt and the pane's state, then sends in one atomic tmux command, then confirms that the prompt changed. When it refuses, a warning popup names the reason.

Refusal reasons, as they appear after `refused:` in the audit log:

| Reason | Meaning |
|---|---|
| `copy_mode`, `input_off`, `synchronized`, `paused` | The pane is in copy mode, has input off, is synchronized, or litty is paused. |
| `no_utf8` | A tmux client is not UTF-8. |
| `unknown_project`, `project_changed`, `program_changed` | The pane's folder or program is unknown or differs from the decision. |
| `rules_in_project` | The rules file lies inside the pane's project. |
| `litty_config` | The prompt names litty's own configuration. |
| `no_prompt`, `not_last`, `no_anchor`, `anchor_not_first`, `too_many_anchors`, `not_unique`, `condition_changed` | The screen no longer matches what the rule saw. |
| `label_not_found`, `label_ambiguous`, `bad_key`, `dont_ask_option`, `no_selection` | The label names no single option, the key is not usable, or the option is a "don't ask again" one. `no_selection`: a menu without keys shows no or several selected rows. |
| `input_not_empty`, `menu_open`, `empty_text`, `short_reply`, `control_chars` | `type` or `keys` found the input line unfit. |
| `llm_stale` | The model's answer was for an older screen. |
| `typing_timeout`, `atomic_check`, `capture_failed`, `send_failed` | You were typing for 30 s, the pane changed during the send, or tmux failed. |
| `dash_arg`, `option_arg` | A `run` argument taken from the screen starts with `-`, `+` or `@`. |

`uncertain` means the send ran but the prompt did not change.

### Rule packs

`packs/` holds one file per agent: `claude.rules`, `codex.rules`, `agy.rules`, `omp.rules`. Each has a live rule that raises a popup when the agent asks for approval, and commented examples (lines that start with `#| `) for `answer`, each with `dry_run: true`. To use an example, copy it to your own rules file, remove the `#| ` prefix, and narrow its condition (for example with `pane.project`). Watch the audit log for `would_answer`, then remove `dry_run`.

The packs target the modes in which the agent asks: Claude Code `--permission-mode default`, Codex `-a on-request`, Agy without auto mode, omp `--approval-mode=always-ask`. In auto modes the agent asks nothing.

Whether a key alone commits an answer, checked per agent: Claude Code, Codex and Agy commit on the digit key alone. omp has no option keys and treats any typed key as a denial, so its pack moves the selection and presses Enter.

### Testing rules

`litty test <rules file or folder> <fixture folder>` runs rules against recorded screens without touching tmux. A fixture is a screen `<name>.txt` and `<name>.json` with its pane facts and an `expect` line. `go test ./...` runs every pack over `fixtures/<agent>/<version>/`, so a pack that stops fitting an agent's screen fails the tests. Record new screens with `scripts/record-fixture.sh <agent> <case>`; it runs on its own tmux server and never on yours.

## Audit log

`~/.local/state/litty/audit.jsonl` holds one JSON line per action: time, rule, action, result and hashes of what the rule saw, never screen text. `~/.local/state/litty/daemon.log` holds daemon and popup messages. Neither file is rotated by litty. A `logrotate` entry (user mode, `copytruncate` so the open files keep working):

```text
/home/<you>/.local/state/litty/*.log /home/<you>/.local/state/litty/audit.jsonl {
    weekly
    rotate 8
    compress
    missingok
    copytruncate
}
```

Run it with `logrotate -s ~/.local/state/litty/logrotate.status <that file>`, for example from a systemd user timer.
