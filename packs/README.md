# packs

One rule pack per coding agent. `packs.go` embeds every `*.rules` file of this folder into the binary (`//go:embed *.rules`); `litty install` copies each one into `~/.config/litty/rules/` with mode 0600, skipping a file that already exists there.

| File | Program | Recorded against | Live rule | Commented examples |
|---|---|---|---|---|
| `claude.rules` | `claude` | Claude Code 2.1.337 | popup on "Do you want to proceed?" | `answer` Yes / No |
| `codex.rules` | `codex` | Codex CLI 0.174.0 | popup on "Would you like to run the following command?" | `answer` with an `option_line` that drops the trailing `(y)` |
| `agy.rules` | `agy` | Antigravity CLI 1.5.25 | popup on "Run this command?" | `answer` "Yes, run command" / "No, cancel" |
| `omp.rules` | `omp` | omp 19.4.8 and 19.4.3 | popup on "Allow tool" | key-less `answer` with `sel` and `label` groups and `min_prompt_age: 3` |

Rules of these files:

- The live rule of each pack only raises a popup. A pack never approves anything by default.
- Every `answer` example is commented with the prefix `#| ` and has `dry_run: true`. Removing the prefix must give a rule that loads.
- A `matches("...")` or `extract("...")` pattern sees the rule's whole input as one text: `^` and `$` match only its start and end unless the pattern starts with `(?m)`, for example `matches("(?m)^\\s*git status$")`.
- Each pack's header comment names the agent version it was recorded against and the agent's answer behavior (whether a key alone commits).

## How the packs are checked

`go test ./internal/fixture/` (part of `go test ./...`) checks, for each pack:

- its live rules give the `expect` of every fixture under `fixtures/<agent>/`;
- its `#| ` examples, uncommented, give `would_answer` on every recorded approval prompt and nothing on any other screen;
- the `cursor_line` it documents for typing matches the cursor row of the agent's recorded idle screen (omp has none).

## Change a pack

1. Record the agent's screens for the new version (see `scripts/README.md`); they go to `fixtures/<agent>/<version>/`.
2. Set each new fixture's `expect` (see `fixtures/README.md`).
3. Edit the pack and update its header's version line.
4. Run `go test ./internal/fixture/`. Done when it passes.

People who already ran `litty install` keep their old copy. They get the new pack only after deleting or renaming `~/.config/litty/rules/<agent>.rules` and running `litty install` again.
