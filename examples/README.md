# examples

Nine rule files, one technique each, with the recorded screens that test them. Install, test and Jev instructions are in each file's header; the guide is [`../docs/usage.md`](../docs/usage.md).

| File | Technique | Agent |
|---|---|---|
| `01-answer-by-label.rules` | `answer` by option label, narrowed by the command text | Claude Code |
| `02-answer-menu-without-keys.rules` | `answer` with `sel` and `label` groups, `min_prompt_age: 3` | omp |
| `03-type-on-idle-pane.rules` | `type` after `idle_seconds`, with `cursor_line` | Claude Code |
| `04-keys-escape-stuck-dialog.rules` | `keys` Escape | Claude Code |
| `05-popup-on-approval.rules` | `popup` | Claude Code |
| `06-run-program.rules` | `run` in the background and in a popup | Claude Code |
| `07-jev-llm-yes-no.rules` | `llm()` gates an answer | Claude Code |
| `08-jev-llm-choice.rules` | `llm_choice()` selects the answer | Claude Code |
| `09-extract-into-action.rules` | `extract()` feeds a popup | Claude Code |

Rules of this folder:

- Every rule that sends (`answer`, `type`, `keys`) has `dry_run: true`.
- Every rule is narrowed with `pane.project == "/home/me/WorkSpace/my-project"`, the project of the fixtures. A condition does not expand `~`, so replace the path with your project's root before you install a file.
- A file's rule names are unique, and differ from the pack rules' names.

## fixtures/

`fixtures/<example>/<case>.txt` and `.json` follow the format in [`../fixtures/README.md`](../fixtures/README.md). Each example has a case where its rule fires and a case where it stays silent. For examples 07 and 08 the `llm` object of the `.json` holds the model's answer (`true`, `false`, `"safe"`, `"unsafe"`, `""`) or leaves the question out, so no model is called.

The screens are copies of the recordings in `../fixtures/<agent>/<version>/` with two changes: the recorded project path and user name replaced by `/home/me/WorkSpace/my-project` (`~/WorkSpace/my-project` on the screen) and `me@host`, and `idle_seconds` set where the rule reads it. One screen is also edited: `01-answer-by-label/approve-readonly.txt` shows `git status` where the recording shows `touch litty-probe.txt`. The `other-command` case of the same example is the unedited recording.

## Check

`go test ./examples/` loads each `.rules` file and requires that:

- every fixture of the example gives its `expect`, and every rule of the file fires on at least one fixture;
- every rule that sends is `dry_run`, and every rule is narrowed to the placeholder project;
- the header has the sections What it does, Agent, Install and Test.

The same check by hand: `litty test examples/<name>.rules examples/fixtures/<name>`.
