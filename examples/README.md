# examples

Ten rule files, one technique each, with the recorded screens that test them. Each file's header says how to install and test it; the guide is [`../docs/rules-guide.md`](../docs/rules-guide.md#example-files).

| File | Technique | Agent |
|---|---|---|
| [`01-answer-by-label.rules`](01-answer-by-label.rules) | `answer` an approval by option label, only for `git status`, `git diff` and `git log` | Claude Code |
| [`02-answer-menu-without-keys.rules`](02-answer-menu-without-keys.rules) | `answer` a menu without keys: `sel` and `label` groups, `min_prompt_age: 3` | omp |
| [`03-type-on-idle-pane.rules`](03-type-on-idle-pane.rules) | `type` a reply after 10 idle minutes: `idle_seconds`, `cursor_line`, `cooldown` | Claude Code |
| [`04-keys-escape-stuck-dialog.rules`](04-keys-escape-stuck-dialog.rules) | `keys` Escape to a dialog that has waited 30 minutes | Claude Code |
| [`05-popup-on-approval.rules`](05-popup-on-approval.rules) | `popup` when an agent waits for an approval | Claude Code |
| [`06-run-program.rules`](06-run-program.rules) | `run` in the background (`notify-send`) and in a popup (`git status`) | Claude Code |
| [`07-jev-llm-yes-no.rules`](07-jev-llm-yes-no.rules) | `llm()`: a yes/no question about the screen gates an answer | Claude Code |
| [`08-jev-llm-choice.rules`](08-jev-llm-choice.rules) | `llm_choice()`: the model's choice selects which of two answers applies | Claude Code |
| [`09-extract-into-action.rules`](09-extract-into-action.rules) | `extract()` puts the command from the screen into a popup | Claude Code |
| [`10-global-popup.rules`](10-global-popup.rules) | `popup` on a sudo password or ssh passphrase prompt in every pane: no `program` option, no `pane.project` test ([rule scope](../docs/rules-guide.md#rule-scope)) | any program |

Rules:

- Every rule that sends (`answer`, `type`, `keys`) has `dry_run: true`.
- Every rule except example 10's (whose header says `# Scope: every pane`) is narrowed with `pane.project == "/home/me/WorkSpace/my-project"`, the project of the fixtures. A condition does not expand `~`, so replace the path with your project's root before you install a file.
- A file's rule names are unique, and differ from the pack rules' names.

## fixtures/

`fixtures/<example>/<case>.txt` and `.json` follow the format in [`../fixtures/README.md`](../fixtures/README.md). Each example has a case where its rule fires and a case where it stays silent. For examples 07 and 08 the `llm` object of the `.json` holds the model's answer (`true`, `false`, `"safe"`, `"unsafe"`, `""`) or leaves the question out, so no model is called.

The screens are copies of the recordings in `../fixtures/<agent>/<version>/` with two changes: the recorded project path and user name replaced by `/home/me/WorkSpace/my-project` (`~/WorkSpace/my-project` on the screen) and `me@host`, and `idle_seconds` set where the rule reads it. One screen is also edited: `01-answer-by-label/approve-readonly.txt` shows `git status` where the recording shows `touch litty-probe.txt`. The `other-command` case of the same example is the unedited recording.

## Check

`go test ./examples/` loads each `.rules` file and requires that:

- every fixture of the example gives its `expect`, and every rule of the file fires on at least one fixture;
- every rule that sends is `dry_run`, and every rule is narrowed to the placeholder project;
- the header has the sections What it does, Agent, Install and Test.

The same check by hand:

```sh
litty test examples/<name>.rules examples/fixtures/<name>
```
