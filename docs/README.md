# docs

| Document | Read it for |
|---|---|
| [`../README.md`](../README.md) | Installing and using litty: rules, packs, safety checks, Jev, logs, testing. |
| [`rules-guide.md`](rules-guide.md) | Writing a rule, testing it offline with `litty test` and live with `dry_run`, reloading, editing rules in a tmux popup, and known issues while testing. |
| [`designs/tmux-automation-engine.md`](designs/tmux-automation-engine.md) | The design: requirements, decisions with their reasons, rejected alternatives, the per-file technical plan and the test plan. It is the authority when the code and a README disagree. |
| [`designs/spike/tmux-probes.md`](designs/spike/tmux-probes.md) | Results of the tmux 3.5a probes the design depends on (control mode, `#{C:}`, popups). |
| [`designs/context/tmux-3.5a.1.txt`](designs/context/tmux-3.5a.1.txt) | The tmux 3.5a manual page, as a reference for format and command syntax. |

`deps/` holds the git submodules `tmux-resurrect` (fork `postfix/tmux-resurrect`, pinned at `f40133e`) and `tmux-assistant-resurrect` (fork `postfix/tmux-assistant-resurrect`, pinned at `aff1563`): the two tmux plugins patched to ignore litty's control clients. Fetch them with `git clone --recurse-submodules` or `git submodule update --init`. The main README's install section says how to use them; [`contrib/patches/`](../contrib/patches/README.md) holds the same changes as diffs against upstream. `deps/` has no README of its own, because a file there would belong to the submodule's repository.

Folder contracts: [`packs/`](../packs/README.md), [`fixtures/`](../fixtures/README.md), [`scripts/`](../scripts/README.md), [`contrib/patches/`](../contrib/patches/README.md).

The files at the repository root `design_draft.md`, `concepts_brief.md`, `goldfish_review_report.md` and `FULL-SPEC.md` are earlier drafts and reviews. `FULL-SPEC.md` describes a browser workspace that the tmux engine replaced; it is kept because the design cites its Jev data policy.
