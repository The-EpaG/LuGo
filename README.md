# Lugo

Lugo is a lightweight CLI tool written in Go that runs plugins written in Lua. Simple, fast, and extensible — Lugo lets you plug custom logic into your workflows using Lua’s flexibility and Go’s performance.

## Build

```sh
go build -o lugo .
```

## Plugin directory

Plugins are installed in:

1. `$LUGO_PLUGIN_DIR` if set;
2. `$XDG_DATA_HOME/lugo/plugins` if `XDG_DATA_HOME` is set;
3. `~/.local/share/lugo/plugins` otherwise.

## Commands

| Command | Description |
| --- | --- |
| `lugo install <url> [ref]` | Install a plugin from a Git repository (branch or tag as `ref`) |
| `lugo list` | List installed plugins |
| `lugo update [plugins...]` | Check if newer plugin versions are available |
| `lugo upgrade [plugins...]` | Upgrade installed plugins that have a newer version |
| `lugo remove <name>` | Remove an installed plugin |
| `lugo [--debug] <command> [args...]` | Run the installed plugin that provides `<command>` |
| `go test ./...` | Run the test suite |

Git authentication: SSH URLs (`ssh://...` or `git@host:path`) use your SSH agent/keys; HTTP(S) repositories are accessed anonymously.

## Plugin manifest

Every plugin repository must contain a `manifest.json` at its root:

```json
{
    "name": "Lugo-BasePlugin",
    "version": "0.0.2",
    "command": "lbp"
}
```

- `name` (required): plugin name, also used as installation directory. Must not be empty or contain `/`, `\`, `.` or `..`.
- `version` (required): plugin version, used by `update` and `upgrade`.
- `command` (optional): command that runs the plugin; defaults to `name`.

## Writing a plugin

A plugin is a Git repository with `manifest.json` and `main.lua`. `main.lua` must define `Create(args)`:

```lua
function Create(args)
    LugoLog(LogLevels.INFO, "Hello from " .. (args[1] or "nowhere"))
    LugoLog(LogLevels.DEBUG, "Debug details")
    return 0
end
```

- `args`: 1-indexed table with the arguments passed after the plugin command.
- Return value: a number used as the process exit code (`0` = success); `nil` is treated as `0`.
- `LugoLog(level, message)`: `LogLevels.DEBUG` is printed only with `--debug`; `INFO` and `DEBUG` go to stdout, `ERROR` to stderr.
- `LogLevels`: `DEBUG`, `INFO`, `ERROR`.

See [Lugo-BasePlugin](../Lugo-BasePlugin) for a ready-to-use template.

## Architecture

- `cmd/`: Cobra commands and dynamic dispatch of plugin commands.
- `internal/plugin`: install, remove, list plugins and resolve the plugin directory.
- `internal/gitops`: clone/pull, update checks and upgrades via `go-git`.
- `internal/manifest`: parsing and validation of `manifest.json`.
- `internal/runtime`: Lua runtime (gopher-lua) and host API.
- `internal/ui`: console output.
