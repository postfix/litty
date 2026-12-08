# Writing and testing litty rules

This guide takes one rule from an empty file to a live rule that answers a prompt. It shows how to test rules offline and live, and how to change them while tmux runs. The reference for every option, action and refusal reason is the [README](../README.md#rules).

## 1. Create a rule

### Where rules live

- litty loads rules only from `~/.config/litty/rules/*.rules`. Other folders and other file extensions are ignored.
- Each file must be owned by you and not writable by group or others. Use mode 0600: `chmod 600 ~/.config/litty/rules/*.rules`. litty refuses a file with group or other write permission, and `litty reload` names that file.
- Keep rules outside the project the rule acts on. If the rule's file lies inside the pane's project folder (`pane.project`), every send is refused with `rules_in_project`. An agent working in that project could otherwise write rules that approve itself.
- Files load in name order, and rules keep their order inside a file. `priority: <n>` overrides both: higher runs first, across all files. By default (`stop: true`) a rule that acts stops the rules below it for that event, so put narrow rules above broad ones.
- Rule names must be unique across all files.

Put your own rules in a file of their own, for example `~/.config/litty/rules/mine.rules`. Leave the pack files (`claude.rules`, ...) as `litty install` wrote them.

### A first rule

This rule answers "Yes" to Claude Code's approval prompt, but only in one project, and only as a dry run:

```text
rule "app-approve" [program: claude, prompt_rows: 9, footer_rows: 2, dry_run: true] {
  pane.project == "/home/me/src/app" &&
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes")
```

- `/home/me/src/app` stands for your project's root: the nearest folder at or above the agent's folder that contains `.git`.
- `program: claude` limits the rule to panes whose foreground program is `claude`. `answer`, `type` and `keys` need it.
- `dry_run: true` makes litty run every check and log what it would do, without sending anything.

### Picking the layout options per agent

`answer` finds the prompt block at the bottom of the screen: option rows at or above the cursor, `prompt_rows` rows above the first option, and at most `footer_rows` non-blank rows below the last option. Too small a `prompt_rows` cuts off the row your condition matched (`no_anchor` or `condition_changed`). Too small a `footer_rows` gives `not_last`. Option rows may have description rows between them (Claude's question menu): blank rows and rows indented deeper than the option are part of the menu, at most `prompt_rows` between two options.

Start from the values the packs use. Each pack in [`packs/`](../packs/README.md) has them in its commented `#| ` examples:

| Agent | `prompt_rows` | `footer_rows` | `option_line` | Empty input line (`cursor_line`, for `type`) |
|---|---|---|---|---|
| Claude Code | 9 | 2 | default (digit keys) | `"^❯[ \\x{00A0}]*$"` |
| Codex | 13 | 1 | `"^\\W*(?P<key>\\d)[.)]\\s+(?P<label>.+?)(?: \\([a-z]+\\))?\\s*$"` (drops the trailing `(y)`) | `"^› ?(Ask Codex to do anything)?$"` |
| agy | 13 | 2 | default (digit keys) | `"^>$"` |
| omp | 6 | 6 | `"^│ (?:(?P<sel>❯)\|\\s) (?P<label>Approve(?: \\w+ for this session)?\|Deny)\\s*│\\s*$"` (no keys: `sel` marks the selected row) | none recorded |

In the omp pattern, `\|` stands for `|` (the table syntax needs the escape); copy the pattern from `packs/omp.rules`. The omp examples also set `min_prompt_age: 3`: omp ignores an Enter that arrives in the first 1-2 seconds after its approval box opens, so the gate waits until the box has been on screen 3 seconds. Use the option for any agent that ignores keys while its prompt is new.

For an agent or version not listed, record its screens (section 2) and count the rows in the `.txt` file.

### Patterns

- Option values are double-quoted Go strings, so each regex backslash is written twice: `"\\d"`, `"\\s"`.
- `matches("...")` and `extract("...")` see the rule's input as one text. `^` and `$` match only its start and end unless the pattern starts with `(?m)`: write `matches("(?m)^deploy finished$")`.
- `has_keyword([...])` needs no regex and ignores case. Prefer it where a fixed phrase is enough.

### Idle-only `type` and `keys` rules need a cooldown

A `type` or `keys` rule that reads `pane.idle_seconds` and no `has_keyword`, `matches` or `extract` has no row to anchor to. The agent's reply changes the screen and starts a new idle period, which would fire the rule again. litty refuses to load such a rule without `cooldown`: `rule "x": an idle-only type/keys rule needs a cooldown ...`. Add `cooldown: 2m` (or longer). A resize or repaint that leaves the visible text unchanged does not start a new idle period.

### Make the agent ask

The packs and your rules act only when the agent shows a prompt. In their default auto or reviewer modes the agents rarely ask. Start them in the mode that asks:

| Agent | Start it with |
|---|---|
| Claude Code | `claude --permission-mode default` |
| Codex | `codex -a on-request -c approvals_reviewer="user"` |
| agy | Press Shift+Tab until the mode label is gone. |
| omp | `omp --approval-mode=always-ask` |

## 2. Test offline

`litty test` runs rules and the gate's checks against recorded screens. It needs no tmux, sends nothing and asks no model.

```sh
litty test [--no-expect] <rules file or folder> <fixture folder>
```

The repository has recordings of each agent under `fixtures/<agent>/<version>/`. Test your rule against them:

```sh
litty test ~/.config/litty/rules/mine.rules /path/to/litty/fixtures/claude
```

Each fixture gives one line: `<fixture> <rule> <action> <result>`, or `- - -` when no rule fired. For the first rule above, with `pane.project` set to the recording's project (`/home/user/project`), `litty test <that file> fixtures/claude` prints this (captured from a run; the second line goes to stderr):

```text
2.1.337/approval-1 app-approve answer would_answer
litty test: 2.1.337/approval-1: want claude-approval-waiting popup queued
2.1.337/idle-1 - - -
2.1.337/long-answer-1 - - -
2.1.337/long-answer-2 - - -
2.1.337/question-1 - - -
2.1.337/trust-1 - - -
```

The exit code is 1 because the `want` line shows a difference from `expect`.

- `would_answer` is the result you want from a dry-run `answer` rule. `would_refuse:<reason>` names the check that failed (see the [refusal list](../README.md#safety-model)).
- `queued` is the result of a live `popup` rule in `litty test`: the popup would be put in the popup queue. The audit log and the README's results list call the same event `popup`; `litty test` sends nothing and shows no popup.
- The `want ...` line on stderr compares the outcome with the fixture's `expect`, which was written for the pack's rules. When you test your own rules against the repository's fixtures, add `--no-expect`: it prints the result column only and exits 0 unless a rule fails to load.
- The recordings have their own `pane.project` (in each `.json` file). A rule narrowed to your project does not fire on them. To check the rule's layout options, temporarily set the project in your rule to the one in the fixture's `.json`, or copy the fixture and edit its `project`.
- A file with errors stops the run. The message gives the file, line and column, for example `mine.rules:3:13: action "answer" has no argument "lable"`. An error inside a condition gives the rule's line and a position counted from the start of the condition: `rule "b" (line 1): ERROR: <input>:2:14: found no matching overload for 'has_keyword' applied to '(string)'`.

### Record your own fixture

From a terminal outside tmux or inside it (the script uses its own server):

```sh
cd /path/to/litty
AGENT_VERSION=2.1.400 scripts/record-fixture.sh claude approval
```

1. The script starts a private tmux server (socket `litty-rec`, your tmux.conf not loaded) with a 120x40 pane and attaches your terminal to it. Make your terminal at least that big.
2. Start the agent in the asking mode and bring it to the screen you want.
3. Press `Ctrl-b F` to save the screen as `fixtures/claude/2.1.400/approval-<n>.txt` and `.json`. Repeat for more screens.
4. Press `Ctrl-b d` to finish. The private server is killed. Do not type `exit` in the pane.
5. Edit each new `.json`: set `expect` to the outcome you want, for example `{"rule": "app-approve", "action": "answer", "result": "would_answer"}`, and check `cwd` and `project`.

The fixture format is in [`fixtures/README.md`](../fixtures/README.md), and the script's options are in [`scripts/README.md`](../scripts/README.md).

## 3. Test live

1. Save the rule with `dry_run: true` and run `litty reload`. It prints `ok`.
2. Watch the audit log in another pane:

   ```sh
   tail -f ~/.local/state/litty/audit.jsonl
   ```

   Each line is one action: `{"time":…,"rule":"app-approve","pane":"%3","project":"/home/me/src/app","action":"answer","result":"would_answer",…}`. Rules that fail while running (for example a CEL error on some screen) and reload errors go to `~/.local/state/litty/daemon.log`.
3. Make the agent show a new prompt. A prompt already on screen when you reload does not count; litty evaluates rules on changed rows.
4. Expect a short delay after the agent starts. litty disarms a pane when its program changes, and when the daemon starts. It arms the pane again after the rows above the prompt area have been quiet for 5 seconds, or 15 seconds after the disarm if they never go quiet (Claude Code's blinking `●` marker and omp's timer keep them busy). Until then no rule acts in that pane. Rows already on screen at arm time are not acted on.
5. Read the result:

   | Result | Meaning | Next step |
   |---|---|---|
   | `would_answer` (or `would_type`, `would_keys`) | Every check passed; a live rule would have sent. | Confirm it was the prompt you meant. |
   | `would_refuse:<reason>` | A dry-run rule matched, but a check failed. | Look up the reason in the [refusal list](../README.md#safety-model) and fix the options. |
   | `sent` | Live rule: sent, and the prompt changed. | |
   | `uncertain` | Live rule: sent, but the prompt did not change within 2 seconds. A warning popup says so. | Look at the pane. |
   | `refused:<reason>` | Live rule: nothing sent. A warning popup names the reason. | As for `would_refuse`. |
   | no line | The rule did not match. | Check `program`, the condition and the arming delay, and test the screen offline. |

6. When the log shows the rule picks exactly the prompts you mean, remove `dry_run: true` (or set it to `false`) and run `litty reload`.

## 4. Add or change rules while tmux runs

- Edit the file and run `litty reload`. It prints `ok` and exits 0, or prints every error with file, line and column and exits 1. On any error the daemon keeps the rule set it had: nothing from the edited files applies until all of them load. The errors also go to `daemon.log`.
- `litty reload` prints `litty:off` and exits 1 when no daemon runs.
- `litty status` prints `litty:on`, `litty:paused`, `litty:no-utf8` or `litty:off`; the status line shows the same.
- `litty pause` (`prefix a s`) stops every send at once: sends are refused with `paused`. `litty resume` (`prefix a r`) ends the pause. Popups and `run` rules continue while paused.

## 5. Edit rules inside tmux

Open the rules folder in a popup editor and reload when the editor exits:

```sh
tmux display-popup -E -w 90% -h 90% -d ~/.config/litty/rules "${EDITOR:-vi} mine.rules; ~/.local/bin/litty reload || read -r _"
```

The popup closes when the reload succeeds. When it fails, it stays open with the errors on screen until you press Enter.

To have a key for it, add this line to `~/.tmux.conf.local` below the `source-file -q ~/.config/litty/litty.tmux` line, which defines the `litty` key table, and reload tmux. Then `prefix a e` opens the editor on the rules folder. Use the binary's full path, because the popup's shell may not have `~/.local/bin` on its `PATH`:

```text
bind-key -T litty e display-popup -E -w 90% -h 90% -d ~/.config/litty/rules '${EDITOR:-vi} . ; ~/.local/bin/litty reload || read -r _'
```

This binding was checked on a private tmux 3.5a server with a stand-in editor. tmux expands `~` in `-d` when it reads the line. The popup ran the editor in the rules folder, then ran `litty reload`. The popup closed after a successful reload and waited for Enter after a failed one. `$EDITOR` comes from tmux's global environment, which is the environment tmux started with. If it is unset there, `vi` opens.

A split-pane workflow keeps the editor and the log side by side:

```sh
tmux split-window -h 'tail -f ~/.local/state/litty/audit.jsonl'
```

Edit in the left pane, run `litty reload` there after each save, and watch the right pane while you trigger the agent's prompt in a third pane or window.

## 6. Known issues while testing

- **Closing popups.** A rule's popup closes on any key. A warning popup (refusal, `uncertain`, rate cap, Jev outage) closes on Esc or q and then switches you to the pane it is about. Both ignore keys for the first half second, so a key you were typing when it opened does not close it. A `run` popup closes with Enter after the program exits. The `prefix a p` list closes at once on q or Esc.
