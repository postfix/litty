# contrib/patches

Patches for two tmux plugins that misbehave while litty runs. The litty daemon attaches one control-mode client to every tmux session; these plugins do not expect such clients.

| File | Plugin | Problem it fixes |
|---|---|---|
| `tmux-resurrect.patch` | tmux-resurrect | `save.sh`, `restore.sh` and `process_restore_helpers.sh` run `switch-client` and related commands without `-c`. tmux can resolve them to litty's control client: a restore then puts the wrong client on a session or kills session 0 under your terminal, and a save records the wrong client state. The patch adds `real_client()` to `helpers.sh` (the most recently active non-control client) and passes it with `-c`. |
| `tmux-assistant-resurrect.patch` | tmux-assistant-resurrect | `restore-assistant-sessions.sh` waits for an attached client before it restarts a restored agent. litty's control client counts, so the wait ends at once. The patch counts only non-control clients (`list-clients -f '#{?client_control_mode,0,1}'`). |

## Relation to `deps/`

The same changes live in the forks `postfix/tmux-resurrect` and `postfix/tmux-assistant-resurrect`, which this repository pins as git submodules: `deps/tmux-resurrect` (commit `f40133e`) and `deps/tmux-assistant-resurrect` (commit `aff1563`). The patches here are those changes as diffs, for anyone who applies them to the upstream plugins (`tmux-plugins/tmux-resurrect`, `timvw/tmux-assistant-resurrect`). `deps/` has no README of its own because a file there would belong to the submodule's repository.

## Use

Recommended: point the `@plugin` lines in `~/.tmux.conf.local` at the forks and install with tpm (the main README also describes loading the pinned `deps/` copies with `run-shell`):

```text
set -g @plugin 'postfix/tmux-resurrect'
set -g @plugin 'postfix/tmux-assistant-resurrect'
```

To patch the upstream plugins instead, run from the litty repository root (tpm's default plugin folder shown):

```sh
git -C ~/.tmux/plugins/tmux-resurrect apply "$PWD/contrib/patches/tmux-resurrect.patch"
git -C ~/.tmux/plugins/tmux-assistant-resurrect apply "$PWD/contrib/patches/tmux-assistant-resurrect.patch"
```

`git apply` exits 0 when the patch applied. It fails without changing anything if the plugin's files moved on; then update the patch against the new plugin version. A tpm plugin update overwrites the patched files, so apply the patches again after each update.

## Regenerate

Make the change in a checkout of the plugin, then write the diff here with paths relative to the plugin root (`a/scripts/...`, `b/scripts/...`):

```sh
git -C <plugin checkout> diff > contrib/patches/<plugin>.patch
```

Keep the forks, the `deps/` submodule commits and these files in step: a change to one goes to the others. After pushing a fork change, move the submodule with `git -C deps/<plugin> pull` and commit the new `deps/<plugin>` commit in this repository; `git submodule status` shows the pinned commit.
