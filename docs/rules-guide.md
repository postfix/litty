# Writing and testing litty rules

The rule language, and how to take a rule from an empty file to a live rule. Results and refusal reasons are in [usage.md, Results and refusals](usage.md#6-results-and-refusals).

Contents: [1 Where rules live](#1-where-rules-live) ([scope](#rule-scope)) · [2 Rule language](#2-rule-language) · [3 A first rule](#3-a-first-rule) · [4 Examples](#4-examples) · [5 Test offline](#5-test-offline) · [6 Test live](#6-test-live) · [7 Edit rules inside tmux](#7-edit-rules-inside-tmux)

## 1. Where rules live

- litty loads rules only from `~/.config/litty/rules/*.rules`. Other folders and other file extensions are ignored.
- Each file must be owned by you and not writable by group or others: `chmod 600 ~/.config/litty/rules/*.rules`. `litty reload` names a refused file.
- Keep rules outside the project they act on. If the rule's file lies inside the pane's project (`pane.project`), every send is refused with `rules_in_project`, because an agent working there could write rules that approve itself.
- Put your own rules in a file of their own, for example `~/.config/litty/rules/mine.rules`. Leave the pack files (`claude.rules`, ...) as `litty install` wrote them.
- Files load in name order, and rules keep their order inside a file. `priority` overrides both: higher runs first, across all files. A rule that acts stops the rules below it (`stop`), so put narrow rules above broad ones.
- Rule names must be unique across all files.
- After an edit, run `litty reload`. If any file has an error, nothing changes and the errors are printed.

### Rule scope

litty watches every pane of every session except its own `_litty` session, and checks each rule against every pane; `program` and `pane.project` only narrow it.

| Scope | Rule header and condition | Example |
|---|---|---|
| One project | `rule "x" [program: claude] { pane.project == "/home/me/project" && has_keyword([...]) } -> ...` | [example 01](../examples/01-answer-by-label.rules) |
| One program, every project | `rule "x" [program: claude] { has_keyword([...]) } -> ...` | `claude-approval-waiting` in [`packs/claude.rules`](../packs/claude.rules) |
| Every pane of every session, any program | `rule "x" { has_keyword([...]) } -> popup(...)`: no `program` option and no `pane.project` test | [example 10](../examples/10-global-popup.rules) |

- The last row works only for `popup` and `run`. A rule whose action is `answer`, `type` or `keys` must set `program`, or it fails to load with `action <action> requires the option program`.
- `pane.project` is the nearest folder holding `.git`, else the pane's folder itself, so a pane outside any repository still has a project. A send is refused with `unknown_project` only when the pane's folder or project cannot be read; `popup` and `run` do not check it.

## 2. Rule language

```ruby
rule "<name>" [<option>: <value>, ...] {
  <condition: a CEL expression that gives true or false>
} -> <action>(<argument>=<CEL expression>, ...)
```

- The `[...]` options are optional. A value is a `"string"` (Go escapes, so a regex backslash is written `\\`), a number, a duration such as `30s` or `10m`, `true`/`false`, or a bare name.
- `#` starts a comment outside the condition and the arguments; inside them, CEL's `//` comments apply.
- One rule has exactly one action.

### Variables

| Variable | Value |
|---|---|
| `new_lines` | The rows that changed since the last event, wrapped rows joined. Empty on an idle tick. |
| `screen` | The visible text of the pane, wrapped rows joined. |
| `pane.id`, `pane.session`, `pane.window` | tmux IDs (`%3`, `$1`, `@2`). |
| `pane.command` | The name of the pane's foreground program (`claude`, `codex`, `bash`). |
| `pane.cwd` | The program's current folder. |
| `pane.project` | The nearest folder at or above `pane.cwd` that holds `.git`, else `pane.cwd`. |
| `pane.idle_seconds` | Seconds since the pane last printed. A rule that reads it is also evaluated on the 5-second idle tick. The idle period ends when the visible text changes, not on a resize or repaint that leaves the text as it was. |

### Functions

Besides CEL's standard library and string extensions (`.trim()`, `.split()`, ...):

| Function | Result |
|---|---|
| `has_keyword(["phrase", ...])` | true if any phrase occurs in the rule's input, case-insensitive. A phrase edge that is a letter, digit or `_` must sit on a word boundary. Needs no regex; prefer it where a fixed phrase is enough. |
| `matches("re")` | true if the RE2 pattern matches the rule's input. |
| `extract("re")` | The text of the first capture group of the first match, or `""`. |
| `llm("question")` | Asks the Jev model a yes/no question about the redacted screen ([usage.md, Jev](usage.md#7-jev-llm-and-llm_choice)). |
| `llm_choice("question", ["a", "b", ...])` | Asks the model which option fits; returns the option or `""`. |

- The rule's input is `new_lines`, or `screen` with `input: screen`.
- `matches` and `extract` see the input as one text: `^` and `$` match only its start and end unless the pattern starts with `(?m)`, for example `matches("(?m)^deploy finished$")`.
- The rows that `has_keyword`, `matches` and `extract` hit become the rule's anchor ([usage.md, Safety model](usage.md#5-safety-model)).
- `llm` and `llm_choice` need literal strings, are not allowed in action arguments, and are asked only when the rest of the condition cannot decide: put the cheap checks first with `&&`.

### Options

| Option | Default | Meaning |
|---|---|---|
| `program` | none | The rule applies only where `pane.command` equals this name. Required for `answer`, `type` and `keys`. |
| `priority` | 0 | Integer. Higher runs first. |
| `stop` | `true` | After this rule's action is sent, refused, uncertain, raised a popup or started a program, lower rules do not run for this event. `would_*` results never stop. |
| `cooldown` | 0 | Least time between two actions of this rule in one pane. Required for an idle-only `type` or `keys` rule ([below](#idle-only-type-and-keys-rules-need-a-cooldown)). |
| `input` | `new_lines` | `new_lines` or `screen`: what `has_keyword`, `matches` and `extract` read. |
| `dry_run` | `false` | Run the gate checks but act on nothing; the audit log gets `would_<action>` or `would_refuse:<reason>`. |
| `prompt_rows` | 6 | `answer`: how many rows above the first option row belong to the prompt. |
| `footer_rows` | 0 | `answer`: how many non-blank rows may follow the last option row. |
| `min_prompt_age` | 0 | Seconds, 0 to 30. The gate sends only once the prompt has been on screen this long, and re-checks as usual afterwards. For programs that ignore a key sent while their prompt is new. |
| `option_line` | `^\W*(?P<key>\d)[.)]\s+(?P<label>.+?)[\s│\|]*$` | `answer`: RE2 pattern of one option row. Groups `key` and `label` for menus with keys. For a menu without keys, groups `sel` (matches only on the selected row) and `label`. Blank rows, and rows indented deeper than the option (a description under it), may lie between option rows, at most `prompt_rows` of them. |
| `allow_dont_ask` | `false` | Let `answer` choose an option whose label says "don't ask", "always" or "this session". |
| `cursor_line` | none | RE2 pattern the cursor row must match. Required for `type`; optional for `keys`. Use it to require an empty input line. |
| `model` | `jev_model` | The Jev model for this rule's `llm` calls. |
| `threshold` | 0.95 / 0.90 | Probability an `llm` / `llm_choice` answer must reach. In (0, 1]. |

### Actions

`answer`, `type` and `keys` are sends: they go through the gate. `popup` and `run` write to no pane.

| Action | Effect |
|---|---|
| `popup(text=…, target=…)` | Show a popup. `target="source"` (default) shows it on a client that is viewing the pane's window and marks the window with `⚑` until then; `target="last_used"` shows it on the client you used last. |
| `answer(label=…, key=…, confirm=…)` | Choose the menu option whose label equals `label` (case-insensitive). With keys: send the option's key, or `key` (one literal letter or digit) instead. `confirm=true` also sends Enter, for menus where the key alone does not commit. Without keys: send Down or Up until the option is selected, then Enter. |
| `type(text=…, enter=…)` | Paste `text` into the input line, then Enter unless `enter=false`. |
| `keys(keys=[…])` | Send keys from this list only: `C-c C-d C-z C-l C-u Escape Up Down Left Right PageUp PageDown Tab BTab`. The list must be literal. |
| `run(argv=[…], show=…)` | Start a program in the pane's folder, without a shell. `show="popup"` (default) runs it in a popup; `show="background"` runs it in a window of the hidden `_litty` session, listed by `prefix a p`. `argv[0]` must be a literal. Arguments that are not literals come from the pane; one that starts with `-`, `+` or `@` is refused. |

### Idle-only `type` and `keys` rules need a cooldown

A `type` or `keys` rule that reads `pane.idle_seconds` and calls no `has_keyword`, `matches` or `extract` has no row to anchor to. The agent's reply starts a new idle period, which would fire the rule again. litty refuses to load such a rule without `cooldown`: `rule "x": an idle-only type/keys rule needs a cooldown ...`. Add `cooldown: 2m` or longer.

## 3. A first rule

This rule answers "Yes" to Claude Code's approval prompt, only in one project, and only as a dry run. `/home/me/src/app` stands for your project's root, the nearest folder at or above the agent's folder that holds `.git`; a condition does not expand `~`.

```ruby
rule "app-approve" [program: claude, prompt_rows: 9, footer_rows: 2, dry_run: true] {
  pane.project == "/home/me/src/app" &&
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes")
```

With the recording's project, it gives `would_answer` on the recorded Claude Code approval screen. To narrow it by command text, add `&& matches("touch litty-probe")`.

1. Save it in `~/.config/litty/rules/mine.rules`.
2. Pick the layout options for your agent (next section).
3. Test it offline ([section 5](#5-test-offline)), then live ([section 6](#6-test-live)).
4. Narrow it: by `program`, by `pane.project`, and by the text of the prompt or command.

### Layout options per agent

`answer` finds the prompt block at the bottom of the screen: option rows at or above the cursor, `prompt_rows` rows above the first option, and at most `footer_rows` non-blank rows below the last option. Too small a `prompt_rows` cuts off the row your condition matched (`no_anchor` or `condition_changed`); too small a `footer_rows` gives `not_last`.

Start from the values in the packs' commented `#| ` examples ([`packs/`](../packs/README.md)):

| Agent | `prompt_rows` | `footer_rows` | `option_line` | Empty input line (`cursor_line`, for `type`) |
|---|---|---|---|---|
| Claude Code | 9 | 2 | default (digit keys) | `"^❯[ \\x{00A0}]*$"` |
| Codex | 13 | 1 | `"^\\W*(?P<key>\\d)[.)]\\s+(?P<label>.+?)(?: \\([a-z]+\\))?\\s*$"` (drops the trailing `(y)`) | `"^› ?(Ask Codex to do anything)?$"` |
| agy | 13 | 2 | default (digit keys) | `"^>$"` |
| omp | 6 | 6 | `"^│ (?:(?P<sel>❯)\|\\s) (?P<label>Approve(?: \\w+ for this session)?\|Deny)\\s*│\\s*$"` (no keys: `sel` marks the selected row) | none recorded |

In the omp pattern, `\|` stands for `|` (the table needs the escape); copy the pattern from `packs/omp.rules`. The omp examples also set `min_prompt_age: 3`: omp ignores an Enter that arrives in the first 1-2 seconds after its approval box opens. For an agent or version not listed, [record its screens](#record-a-fixture) and count the rows in the `.txt` file.

## 4. Examples

These rules compile; adapt them, then test them against your own recordings. Start every send rule with `dry_run: true`. More techniques (key-less menus, `keys`, `run`, `extract`) are in the [example files](#example-files).

Type into Codex after 10 idle minutes with an empty input line. `input: screen` is needed because `new_lines` is empty on an idle tick:

```ruby
rule "codex-continue" [program: codex, input: screen, cooldown: 30m, dry_run: true,
    cursor_line: "^› ?(Ask Codex to do anything)?$"] {
  pane.project == "/home/me/src/app" && pane.idle_seconds >= 600
} -> type(text="continue with the next step of the plan")
```

Ask the model, combined with a deterministic check:

```ruby
rule "claude-stuck" [program: claude, input: screen, cooldown: 30m] {
  pane.idle_seconds >= 300 &&
  llm("Is the program stopped and waiting for the user to type something?")
} -> popup(text="Claude Code looks stuck")

rule "claude-question" [program: claude, input: screen] {
  has_keyword(["?"]) &&
  llm_choice("Which kind of prompt is on the screen?", ["tool approval", "question", "other"]) == "question"
} -> popup(text="Claude Code asks a question")
```

### Example files

[`examples/`](../examples/README.md) holds tested rule files, one technique each, with recorded screens; its README lists them. Every send in them is `dry_run: true`, and every rule is narrowed to the placeholder project `/home/me/WorkSpace/my-project`. Each file's header gives its install and test steps: test the repository's file first, replace the placeholder path in your copy, and install each example once, because rule names must be unique across all files. Examples 07 and 08 need [Jev](usage.md#7-jev-llm-and-llm_choice).

## 5. Test offline

`litty test` runs rules and the gate's checks against recorded screens. It needs no tmux, sends nothing and asks no model. It skips the ownership and mode checks of rule files (the daemon keeps them), so a pack straight from a git checkout (often mode 0664) can be tested as it is.

```sh
litty test [--no-expect] <rules file or folder> <fixture folder>
```

Fixtures: `fixtures/<agent>/<version>/` holds recorded agent screens, `examples/fixtures/<example>/` the screens of the examples. A fixture is `<name>.txt` (the screen) and `<name>.json` (pane facts, optional model answers in `llm`, and `expect`); the format is in [`fixtures/README.md`](../fixtures/README.md).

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

Each fixture gives one line, `<fixture> <rule> <action> <result>`, or `- - -` when no rule fired. The exit code is 1 if any fixture differs from its `expect`; a `want ...` line on stderr shows the difference. For the [first rule](#3-a-first-rule) with `pane.project` set to the recording's project (`/home/user/project`), `litty test <that file> fixtures/claude` prints (captured from a run; the second line is stderr):

```text
2.1.337/approval-1 app-approve answer would_answer
litty test: 2.1.337/approval-1: want claude-approval-waiting popup queued
2.1.337/idle-1 - - -
2.1.337/long-answer-1 - - -
2.1.337/long-answer-2 - - -
2.1.337/question-1 - - -
2.1.337/trust-1 - - -
```

- `would_answer` is the result you want from a dry-run `answer` rule. `would_refuse:<reason>` names the check that failed ([refusals](usage.md#refusals)).
- `queued` is the result of a live `popup` rule: the popup would be put in the popup queue. The audit log calls the same event `popup`.
- The repository's fixtures have `expect` values written for the packs. For your own rules, add `--no-expect`: it prints the results, ignores `expect`, and exits 0 unless a rule fails to load. For example:

  ```sh
  litty test --no-expect ~/.config/litty/rules/mine.rules /path/to/litty/fixtures/claude
  ```

- The recordings have their own `pane.project`, so a rule narrowed to your project does not fire on them. To check its layout options, set the rule's project to the one in the fixture's `.json` while you test, or copy the fixture and edit its `project` (and `cwd`).
- Models are never called. A fixture's `llm` object maps the question text to the answer: `true` or `false` for `llm()`, an option string (or `""`) for `llm_choice()`. A question with no entry counts as no match, as if the model had abstained.
- A file with errors stops the run, with file, line and column, for example `mine.rules:3:13: action "answer" has no argument "lable"`. An error inside a condition gives the rule's line and a position counted from the start of the condition: `rule "b" (line 1): ERROR: <input>:2:14: found no matching overload for 'has_keyword' applied to '(string)'`.

### Record a fixture

Run from a terminal inside or outside tmux; the script uses its own server.

```sh
cd /path/to/litty
AGENT_VERSION=2.1.400 scripts/record-fixture.sh claude approval
```

1. The script starts a private tmux server (socket `litty-rec`, your tmux.conf not loaded) with a 120x40 pane and attaches your terminal. Make your terminal at least that big.
2. Start the agent in the [asking mode](usage.md#make-the-agent-ask) and bring it to the screen you want.
3. Press `Ctrl-b F` to save the screen as `fixtures/claude/2.1.400/approval-<n>.txt` and `.json`. Repeat for more screens.
4. Press `Ctrl-b d` to finish; the private server is killed. Detach instead of typing `exit` in the pane.
5. Edit each new `.json`: set `expect`, for example `{"rule": "app-approve", "action": "answer", "result": "would_answer"}` (`"-"` in all three for no rule), and replace `cwd` and `project` if they hold personal paths.

The script's options are in [`scripts/README.md`](../scripts/README.md).

## 6. Test live

1. Save the rule with `dry_run: true` and run `litty reload`. It prints `ok`.
2. Watch the audit log in another pane:

   ```sh
   tail -f ~/.local/state/litty/audit.jsonl
   ```

   Each line is one action, for example:

   ```text
   {"time":…,"rule":"app-approve","pane":"%3","project":"/home/me/src/app","action":"answer","result":"would_answer",…}
   ```

   Rules that fail while running (for example a CEL error on some screen) and reload errors go to `~/.local/state/litty/daemon.log`.
3. Make the agent show a new prompt. A prompt already on screen when you reload does not count; litty evaluates rules on changed rows.
4. Allow for the arming delay: after the agent starts, no rule acts in its pane for 5 to 15 seconds (Claude Code's blinking `●` marker and omp's timer keep the rows busy; [usage.md, Sessions and arming](usage.md#sessions-and-arming)).
5. Read the result:

   | Result | Meaning | Next step |
   |---|---|---|
   | `would_answer` (or `would_type`, `would_keys`) | Every check passed; a live rule would have sent. | Confirm it was the prompt you meant. |
   | `would_refuse:<reason>` | The rule matched, but a check failed. | Look up the reason in the [refusals](usage.md#refusals) and fix the options. |
   | `sent` | Live rule: sent, and the prompt changed. | |
   | `uncertain` | Live rule: sent, but the prompt did not change within 2 seconds. A warning popup says so. | Look at the pane. |
   | `refused:<reason>` | Live rule: nothing sent. A warning popup names the reason. | As for `would_refuse`. |
   | no line | The rule did not match. | Check `program`, the condition and the arming delay, and test the screen offline. |

6. When the log shows the rule picks exactly the prompts you mean and no others, remove `dry_run: true` (or set it to `false`) and run `litty reload`.

## 7. Edit rules inside tmux

Open the rules folder in a popup editor and reload when the editor exits:

```sh
tmux display-popup -E -w 90% -h 90% -d ~/.config/litty/rules "${EDITOR:-vi} mine.rules; ~/.local/bin/litty reload || read -r _"
```

The popup closes when the reload succeeds. When it fails, it stays open with the errors until you press Enter.

To bind it to `prefix a e`, add this line to `~/.tmux.conf.local` below the `source-file -q ~/.config/litty/litty.tmux` line (which defines the `litty` key table) and reload tmux. Use the binary's full path, because the popup's shell may not have `~/.local/bin` on its `PATH`:

```tmux
bind-key -T litty e display-popup -E -w 90% -h 90% -d ~/.config/litty/rules '${EDITOR:-vi} . ; ~/.local/bin/litty reload || read -r _'
```

This binding was checked on a private tmux 3.5a server with a stand-in editor. tmux expands `~` in `-d` when it reads the line. `$EDITOR` comes from tmux's global environment, the environment tmux started with; if it is unset there, `vi` opens.

To keep the editor and the log side by side, open the log in a split, run `litty reload` in the editor pane after each save, and trigger the agent's prompt in a third pane or window:

```sh
tmux split-window -h 'tail -f ~/.local/state/litty/audit.jsonl'
```
