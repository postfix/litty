# docs

| Document | Read it for |
|---|---|
| [`usage.md`](usage.md) | Running litty: daily use, commands with exit codes, config, rule packs, safety model, results and refusals, Jev, logs, uninstall, troubleshooting. |
| [`rules-guide.md`](rules-guide.md) | The rule language, writing a rule, testing it offline with `litty test` and live with `dry_run`, editing rules inside tmux. |
| [`designs/tmux-automation-engine.md`](designs/tmux-automation-engine.md) | The design: requirements, decisions with their reasons, rejected alternatives, the per-file technical plan and the test plan. It is the authority when the code and a README disagree. |
| [`designs/spike/tmux-probes.md`](designs/spike/tmux-probes.md) | Results of the tmux 3.5a probes the design depends on (control mode, `#{C:}`, popups). |
| [`designs/context/tmux-3.5a.1.txt`](designs/context/tmux-3.5a.1.txt) | The tmux 3.5a manual page, for format and command syntax. |

Install and development: [`../README.md`](../README.md). Folder contracts: [`examples/`](../examples/README.md), [`packs/`](../packs/README.md), [`fixtures/`](../fixtures/README.md), [`scripts/`](../scripts/README.md).

The two tmux plugins patched to ignore litty's control clients live in the forks `postfix/tmux-resurrect` and `postfix/tmux-assistant-resurrect`, not in this repository; each fork's README says what it changes.

The root files `design_draft.md`, `concepts_brief.md`, `goldfish_review_report.md` and `FULL-SPEC.md` are earlier drafts and reviews. `FULL-SPEC.md` describes a browser workspace that the tmux engine replaced; it is kept because the design cites its Jev data policy.
