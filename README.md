# litty

litty watches the panes of your tmux server and acts on them by rules you write. A rule reads the text a pane shows, then raises a popup, answers a menu prompt, types a reply, sends keys or starts a program. Its main use is the permission prompts and questions of coding agents (Claude Code, Codex, Antigravity CLI `agy`, omp): you get a popup when one waits, and a rule can answer the prompts you trust.

Nothing is approved by default: the rule packs that `litty install` copies only raise popups.

litty does not:

- show files. The artifacts viewer (`/artifacts <path>` and a viewer popup) was removed (design decision 25); a rule that uses the old `view(...)` action fails to load with `unknown action "view"`. Use tmux's own features to show files.
- keep copies, versions or lists of the files agents write.
- drive programs outside tmux.

Contents: [Requirements](#requirements) · [Install](#install) · [Documentation](#documentation) · [Development](#development)

## Requirements

- Linux. The macOS code paths (`ps` instead of `/proc`) have unit tests with fake output, but litty has not run on a Mac.
- tmux 3.5a.
- Go 1.26 or newer. `go.mod` says `go 1.26` with `toolchain go1.27.4`, so Go fetches 1.27.4 to build.
- The steps below assume [oh-my-tmux](https://github.com/gpakosz/.tmux) (`~/.tmux.conf.local`) and [tpm](https://github.com/tmux-plugins/tpm). For plain tmux, see [Plain tmux](#plain-tmux).

## Install

1. From the repository root, build the binary into a folder on your `PATH`:

   ```sh
   go build -o ~/.local/bin/litty ./cmd/litty
   ```

   The binary's absolute path may contain only `A-Z a-z 0-9 / . _ -`, because it is written unquoted into tmux commands; `litty install` refuses any other path.

2. Run `litty install`. It:
   - writes `~/.config/litty/litty.tmux` (mode 0600) with the binary's absolute path. The file lives outside the repository, so an agent working in the repository cannot change what tmux runs;
   - copies the four rule packs into `~/.config/litty/rules/` and prints `installed <file>` for each. A file already there is never overwritten, edited or not: the output says `kept <file> (already present)`. To get a newer pack, delete or rename your copy and run `litty install` again;
   - prints the three edits for `~/.tmux.conf.local`.

3. Make the three edits it printed. The printed text uses your binary's absolute path; here it is `/home/<you>/.local/bin/litty`.
   1. Directly above the `# -- tpm` block, after the user-customizations section:

      ```tmux
      source-file -q ~/.config/litty/litty.tmux
      ```

   2. In `tmux_conf_theme_status_right`, replace `%R` with `#(/home/<you>/.local/bin/litty status) , %R`, and replace `#{pairing}` with the text below. The changed pairing mark `⚇` discounts the control client litty attaches to every session.

      ```tmux
      #{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}
      ```

   3. At the end of `tmux_conf_theme_window_status_format` and of `tmux_conf_theme_window_status_current_format`, append the text below. A window gets `⚑` while a popup for one of its panes waits for you.

      ```tmux
      #{?@litty_attention, ⚑,}
      ```

4. Reload tmux with `prefix r`. The snippet starts `litty daemon` in the background, one per tmux server.
5. Run `litty status`. Done when it prints `litty:on`.
6. If you use tmux-resurrect or tmux-assistant-resurrect, switch them to the patched forks ([next section](#tmux-resurrect-and-tmux-assistant-resurrect)).

Next: [docs/usage.md](docs/usage.md) for daily use, and [docs/rules-guide.md](docs/rules-guide.md) to write your first rule.

### Plain tmux

Without oh-my-tmux, replace step 3 with these four lines at the end of `~/.tmux.conf`. They use tmux's default window-list format; the pairing mark is oh-my-tmux's, so it needs no change.

```tmux
set -ga status-right ' #(/home/<you>/.local/bin/litty status)'
set -g window-status-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
set -g window-status-current-format '#I:#W#{?window_flags,#{window_flags}, }#{?@litty_attention, ⚑,}'
source-file -q ~/.config/litty/litty.tmux
```

In step 4, restart the tmux server instead of reloading: `source-file` would append to `status-right` a second time.

### tmux-resurrect and tmux-assistant-resurrect

The daemon attaches one control-mode client to every session, which two plugins mishandle:

- tmux-resurrect runs `switch-client` and similar commands without naming a client. tmux can resolve them to litty's control client, so a restore can put the wrong client on a session or kill session 0 under your terminal, and a save can record the wrong client state. The fork names the most recently active real client (`-c` for `switch-client`, `-t` for the `display-message` calls that read the client's session).
- tmux-assistant-resurrect waits for an attached client before it restarts a restored agent. litty's control client counts as attached, so the wait ends too early. The fork counts only non-control clients.

The fixes live only in the forks [`postfix/tmux-resurrect`](https://github.com/postfix/tmux-resurrect) and [`postfix/tmux-assistant-resurrect`](https://github.com/postfix/tmux-assistant-resurrect); each fork's README lists its changes under "About this fork".

1. In `~/.tmux.conf.local`, remove `set -g @plugin 'tmux-plugins/tmux-resurrect'` and `set -g @plugin 'timvw/tmux-assistant-resurrect'`, and add:

   ```tmux
   set -g @plugin 'postfix/tmux-resurrect'
   set -g @plugin 'postfix/tmux-assistant-resurrect'
   ```

2. Install with tpm (`prefix I`). tpm then follows the forks' latest commits.

## Documentation

| Document | Read it for |
|---|---|
| [docs/usage.md](docs/usage.md) | Daily use, commands, config, rule packs, the safety model, results and refusals, Jev, logs, uninstall, troubleshooting. |
| [docs/rules-guide.md](docs/rules-guide.md) | The rule language, [rule scope](docs/rules-guide.md#rule-scope) (one project, one program, every pane), writing a rule, testing it offline and live, editing rules inside tmux. |
| [examples/](examples/README.md) | Tested example rule files, one technique each. |
| [docs/README.md](docs/README.md) | The design and the other documents. |

## Development

```sh
go test ./...
```

This runs the unit tests, every pack against every recorded screen of its agent, and every example against its fixtures. Tests keep their state under a fresh `LITTY_TEST_ROOT`, never your `~/.config/litty` or `~/.local/state/litty`.

Integration tests start a private tmux server and never touch yours. They run only with `LITTY_TMUX_IT=1`, and `LITTY_TMUX_SOCKET` must name a private socket. Packages that share a socket break each other's tests, so run one package at a time, each with its own socket:

```sh
for p in tmux screen gate popup run daemon; do
  LITTY_TMUX_IT=1 LITTY_TMUX_SOCKET="-L litty-it-$p" go test -count=1 -run Integration ./internal/$p/ || break
done
LITTY_TMUX_IT=1 go test -count=1 ./scripts/
```

`LITTY_JEV_LIVE=1 go test -run TestLive ./internal/jev/` makes two real Jev calls with your configured key (model from `LITTY_JEV_MODEL`, default `jev-1.14.0`).

To record new agent screens as fixtures, see [docs/rules-guide.md](docs/rules-guide.md#record-a-fixture) and [scripts/README.md](scripts/README.md).
