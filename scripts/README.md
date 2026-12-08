# scripts

| File | Purpose |
|---|---|
| `record-fixture.sh` | Record an agent's screens and output stream as test fixtures, on a private tmux server. |
| `record_fixture_test.go` | Tests of the script: argument checks and JSON escaping with a fake tmux, and with `LITTY_TMUX_IT=1` a full recording on a private server. |

## record-fixture.sh

```sh
AGENT_VERSION=<version> scripts/record-fixture.sh <agent> <case> [cols rows]
```

- `<agent>`: the folder name under `fixtures/`, normally the program name (`claude`, `codex`, `agy`, `omp`).
- `<case>`: what the recording shows, for example `approval`, `question`, `idle`, `long-answer`.
- `cols rows`: the pane size, default `120 40`, at least `20 5`. Make your terminal at least that big.
- `AGENT_VERSION`: the agent's version, used as the fixture folder name. Default `unknown`.

Agent, case and version must match `[A-Za-z0-9._-]+`. The repository path may contain only `[A-Za-z0-9/._-]`.

What it does:

1. Starts `tmux -L litty-rec -f /dev/null` (your tmux server and tmux.conf are not used) with one session of exactly `cols` x `rows`, and refuses to start if a server already runs on that socket.
2. Pipes the pane's output to `fixtures/streams/<agent>-<case>.bin` and writes the size to `fixtures/streams/<agent>-<case>.json`.
3. Attaches your terminal. Start the agent in the pane by hand and bring it to the screen you want.
4. `Ctrl-b F` saves the current screen as `fixtures/<agent>/<version>/<case>-<n>.txt` and `.json` (`n` counts up from 1). Save as many as you need.
5. `Ctrl-b d` (detach) finishes: the final screen goes to `fixtures/streams/<agent>-<case>.txt` and the private server is killed. Do not type `exit` in the pane; detach instead.

After recording, edit each new `.json`: its `expect` is `{"rule": "-", "action": "-", "result": "-"}` until you set it (see `fixtures/README.md`). The recorded `cwd` and `project` are your real folder; replace them if they hold personal paths.

Test hooks: `LITTY_REC_ROOT` (output root, default the repository), `LITTY_REC_SOCKET` (default `litty-rec`), `LITTY_REC_DRIVER` (a shell command run instead of attaching, with `$PANE` and `$REC_SNAP_CMD` set).

Check (with `LITTY_TMUX_IT=1` it also records on a private server):

```sh
go test ./scripts/
```
