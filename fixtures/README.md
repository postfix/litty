# fixtures

Recorded screens that the tests and `litty test` run rules against.

| Folder | Holds | Used by |
|---|---|---|
| `<agent>/<version>/` (`claude`, `codex`, `agy`, `omp`) | Screens of real agents, recorded with `scripts/record-fixture.sh`. | `internal/fixture` tests run each pack in `packs/` over its agent's folder. |
| `_gate/` | Hand-written screens, one per gate check, and `_gate.rules`, whose rules each have their own program name so a fixture meets one rule. | `internal/gate` tests (`TestGateFixtures`). |
| `streams/` | Raw output streams `<agent>-<case>.bin`, with `.json` (`{"cols":…,"rows":…}`) and `.txt` (tmux's `capture-pane` of the final screen). | `internal/screen` tests: replaying the stream into litty's terminal emulator must give the `.txt` text. |

## Screen fixture format

A fixture is two files with the same name: `<name>.txt`, the screen rows as `capture-pane -p` prints them, and `<name>.json`:

| Field | Meaning |
|---|---|
| `cols`, `rows` | Pane size. |
| `cursor_row`, `cursor_col` | Cursor position, 0-based. |
| `command`, `cwd`, `project` | `pane.command`, `pane.cwd`, `pane.project`. |
| `session`, `window` | tmux IDs (default `$1`, `@1`). |
| `idle_seconds` | `pane.idle_seconds`. |
| `in_mode`, `input_off`, `synchronized`, `paused`, `no_utf8` | Pane and server state at send time, for the gate's refusals. |
| `new_lines` | The `new_lines` text; `""` means the whole screen. |
| `llm` | Optional model answers: question text to `true`/`false` (`llm`) or an option (`llm_choice`). A question with no answer here counts as no match. |
| `capture` | Optional: a different screen at send time (`screen_file`, `cursor_row`, `command`, `project`), to test refusals such as `condition_changed`. |
| `expect` | `{"rule": …, "action": …, "result": …}`: the first decision whose result is not `would_*`, else the first decision. `"-"` in all three means no rule fires. |

The `result` of a fixture is the gate's verdict with no effects: `sent`, `refused:<reason>`, `would_<action>`, `would_refuse:<reason>`, `queued` for a popup, `started` or `refused:dash_arg`/`refused:option_arg` for `run`.

## Regenerate

- Agent screens and streams: run `scripts/record-fixture.sh` (see `scripts/README.md`), then set `expect` in each new `.json`.
- `_gate/` cases: write the `.txt` and `.json` by hand, with a rule in `_gate.rules` if the case needs one.

Check: these pass, and `litty test` prints each fixture's expected line:

```sh
go test ./internal/fixture/ ./internal/gate/ ./internal/screen/
litty test packs/<agent>.rules fixtures/<agent>
```
