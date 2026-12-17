# LuGo

[![CI](https://github.com/The-EpaG/LuGo/actions/workflows/ci.yml/badge.svg)](https://github.com/The-EpaG/LuGo/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/The-EpaG/LuGo)](https://github.com/The-EpaG/LuGo/blob/main/go.mod)
[![Version](https://img.shields.io/github/v/tag/The-EpaG/LuGo?sort=semver)](https://github.com/The-EpaG/LuGo/tags)
[![License](https://img.shields.io/github/license/The-EpaG/LuGo)](https://github.com/The-EpaG/LuGo/blob/main/LICENSE)
[![Wiki](https://img.shields.io/badge/docs-wiki-blue)](https://github.com/The-EpaG/LuGo/wiki)

**LuGo** (short for **Lua-Go**) is a lightweight CLI tool written in Go that installs and runs plugins written in Lua inside a bubblewrap sandbox. Simple, fast, and extensible — LuGo lets you plug custom logic into your workflows using Lua’s flexibility and Go’s performance, without giving plugins access to your files or network unless you allow it. The CLI command is `lugo`.

Full documentation is available in the [LuGo wiki](https://github.com/The-EpaG/LuGo/wiki).

## Build

```sh
go build -o lugo .
./lugo --version
```

The version is stored in `cmd/version.txt` (currently `1.0.2`) and embedded in the binary. Release builds can override it:

```sh
go build -ldflags "-X github.com/The-EpaG/LuGo/cmd.appVersion=1.2.3" -o lugo .
```

## CI

GitHub Actions runs `go vet`, `go test` and `go build` on push to `main` and on pull requests to `main`. On push to `main`, after the tests pass, the `tag` job reads `cmd/version.txt`, creates and pushes the tag `v<version>`; only if that push succeeds it also force-updates the moving `stable` tag to the same commit. If `v<version>` already exists the job fails and `stable` is not touched (bump `cmd/version.txt` before releasing).

## Development container

Build, test and manual checks can run inside an ephemeral Docker container that mounts only this repository at `/src` (host home and plugin directories are not mounted):

```sh
./scripts/dev.sh test    # go test ./...
./scripts/dev.sh vet     # go vet ./...
./scripts/dev.sh build   # go build
./scripts/dev.sh shell   # interactive shell
./scripts/dev.sh image   # rebuild the image
```

The image is defined in `Containerfile` (Go 1.25, git, bubblewrap).

## Plugin directory

Plugins are installed in:

1. `$LUGO_PLUGIN_DIR` if set;
2. `$XDG_DATA_HOME/lugo/plugins` if `XDG_DATA_HOME` is set;
3. `~/.local/share/lugo/plugins` otherwise.

Each plugin also has a private writable data directory (`~/.local/share/lugo/data/<plugin>` or `$XDG_DATA_HOME/lugo/data/<plugin>`), mounted as `/data` inside the sandbox.

Permission approvals are stored in `~/.config/lugo/approvals.json` (or `$XDG_CONFIG_HOME/lugo/approvals.json`).

## Commands

| Command | Description |
| --- | --- |
| `lugo install <url> [--version <tag>] [--pre] [--yes]` | Install a plugin from a Git repository at a semver tag |
| `lugo install --local <path> [--yes]` | Development install: symlink a local plugin directory |
| `lugo new <name> [dir] [--template <url>]` | Create a new plugin from the Lugo-BasePlugin template (demo permissions are not copied) |
| `lugo list` | List installed plugins (with description and `[local: /path]` marker) |
| `lugo update [--pre] [plugins...]` | Check for newer semver tags on the remote |
| `lugo upgrade [--pre] [--yes] [plugins...]` | Upgrade installed plugins to the latest tag (with backup/rollback) |
| `lugo remove <name> [--yes] [--keep-data]` | Remove plugin/symlink, data directory and permission approvals |
| `lugo [flags] <command> [args...]` | Run the installed plugin providing `<command>` inside the sandbox |
| `lugo --version` | Print version/build info |

### Tags and versions

`lugo install` works with semver tags (`v1.2.3` or `1.2.3`). By default LuGo installs the moving `stable` tag when present (falling back to the latest stable semver tag), `--pre` includes prerelease tags and `--version <tag>` selects a specific one (`--version stable` prefers the `stable` tag). Repositories without tags are rejected. The `version` field in `manifest.json` must match the tag version, otherwise installation fails.

`update` and `upgrade` compare the installed version with the latest remote semver tag and check out the target tag. Local development installs are skipped (or rejected if requested explicitly).

### Local development install

`lugo install --local <path>` creates a symlink in the plugin directory pointing to your local plugin sources, so edits apply immediately. LuGo prints a warning that this is for development only. `lugo remove` on a local install removes only the symlink, never the sources.

Git authentication: SSH URLs (`ssh://...` or `git@host:path`) use your SSH agent/keys; HTTP(S) repositories are accessed anonymously.

## Plugin manifest

Every plugin repository must contain a `manifest.json` at its root:

```json
{
    "name": "Lugo-BasePlugin",
    "version": "1.0.0",
    "command": "lbp",
    "description": "Example plugin that simulates a backup",
    "author": "The-EpaG",
    "permissions": {
        "folders": [
            { "path": "/etc/alsa", "mode": "read" },
            { "path": "~/.config/pulse", "mode": "read-write" }
        ],
        "commands": ["ffmpeg", "pactl"],
        "network": false
    }
}
```

- `name` (required): plugin name, also used as installation directory. Must not be empty or contain `/`, `\`, `.` or `..`.
- `version` (required): semver version; must match the installed Git tag.
- `command` (optional): command that runs the plugin; defaults to `name`.
- `description` (optional): shown by `lugo list`.
- `author` (optional): available to the plugin via `LugoManifest()`.
- `permissions` (optional):
  - `folders`: host folders always visible to the plugin, with `mode` `read` or `read-write`. Paths must be absolute or start with `~` or `$HOME`. Folders declared in the manifest that do not exist at runtime are skipped with a warning.
  - `commands`: commands the plugin may execute without asking at runtime.
  - `network`: whether the plugin gets network access.

## Permissions and sandbox

When installing a plugin, LuGo shows the requested permissions (with resolved paths) and asks for approval; `--yes` approves without asking (useful for scripts/tests). Without a terminal and without `--yes`, confirmation fails with an error. If an upgrade changes the permissions, `lugo upgrade` shows a diff and asks again before touching the filesystem. For local installs, if the manifest permissions change, the next run asks again.

Plugins run inside [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`):

- read-only: `/usr`, `/bin`, `/lib`, `/lib64`, `/sbin`, `/etc/ld.so.cache`, resolver files (`/etc/resolv.conf`, `/etc/hosts`, `/etc/nsswitch.conf`, `/etc/host.conf`, `/etc/protocols`, `/etc/services`), `/etc/ssl`, `/etc/ca-certificates`, `/etc/pki` (when present), the plugin source directory and manifest folders with `mode: read`;
- read-write: `/data` (the plugin data directory), manifest folders with `mode: read-write`, and folders granted at launch;
- private tmpfs `/tmp`, minimal `/dev` and `/proc`;
- all namespaces unshared (`--unshare-all --die-with-parent --new-session`); network is available only if the approved manifest grants it or `--net` is passed;
- environment cleared and set to `PATH`, `HOME=/data`, `LUGO_DATA=/data`, `TMPDIR=/tmp`.

If `bwrap` is not installed, LuGo refuses to run the plugin (fail-closed). `--no-sandbox` explicitly skips bubblewrap (not recommended).

### Global flags (before the plugin command)

| Flag | Description |
| --- | --- |
| `--read DIR` | Grant read-only access to a host folder (repeatable, mounted at the same absolute path) |
| `--write DIR` | Grant read-write access to a host folder (repeatable, overrides `--read` on the same folder) |
| `--net` | Grant full network access to the plugin process |
| `--no-sandbox` | Run without bubblewrap (not recommended) |
| `--debug` | Show `LugoLog(DEBUG, ...)` messages |

Without `--read`/`--write`, a plugin can only see its own source directory (read-only), `/data` (read-write) and the approved manifest folders.

## Writing a plugin

A plugin is a Git repository with `manifest.json` and `main.lua`. `main.lua` must define a global `Commands` table mapping subcommand names to functions:

```lua
local function version(args)
    local info = LugoManifest()
    LugoLog(LogLevels.INFO, info.name .. " " .. info.version)
    return 0
end

local function greet(args)
    local code, out, err = LugoExec("echo", { "hello", args[1] or "world" })
    LugoLog(LogLevels.INFO, "echo exited with " .. code .. ": " .. out)
    return 0
end

Commands = {
    version = version,
    greet = greet,
}
```

When running `lugo <command> ...`, LuGo uses the first argument as the subcommand: `lugo myplugin greet Bob` calls `Commands.greet` with the table `{"Bob"}`. If the subcommand is missing or not present in `Commands`, LuGo exits with an error suggesting `lugo <command> help`; there is no default subcommand.

- `args`: 1-indexed table with the arguments passed after the subcommand.
- Return value: a number used as the process exit code (`0` = success); `nil` is treated as `0`.
- `LugoLog(level, message)`: `LogLevels.DEBUG` is printed only with `--debug`; `INFO` and `DEBUG` go to stdout, `ERROR` to stderr.
- `LogLevels`: `DEBUG`, `INFO`, `ERROR`.
- `LugoManifest()` returns a copy of the metadata read from the plugin's `manifest.json` (with folder paths already resolved): `name`, `version`, `command`, `description`, `author`, and `folders` (array of `{ path = ..., mode = ... }`). Modifying the returned table does not affect the manifest, and the plugin source directory is mounted read-only so a plugin cannot modify itself.
- `LugoExec(command, argsTable)` returns `exitCode, stdout, stderr` and executes the command inside the sandbox. Commands declared in the approved manifest run without asking; any other command triggers a runtime prompt `[y]es/[n]o/[a]lways` from the parent LuGo process. "Always" is remembered in `approvals.json`; "yes" applies to that single invocation. Command names are restricted to letters, digits and `. _ + -`.
- Lua standard libraries `os.execute` and `io.popen` are removed and the `debug` library is not loaded. Other `io`/`os` file access is confined by the sandbox mounts.

See [Lugo-BasePlugin](../Lugo-BasePlugin) for a ready-to-use template.

## Architecture

- `cmd/`: Cobra commands, dynamic plugin dispatch, prompts, permissions flows, sandbox execution.
- `internal/plugin`: install, local install, remove, list plugins and XDG paths.
- `internal/gitops`: clone at tag, tag listing, checkout, update checks, backup/rollback upgrades.
- `internal/manifest`: parsing and validation of `manifest.json` and permissions, canonical fingerprints and diffs.
- `internal/approvals`: persistent per-plugin permission approvals and always-allowed commands.
- `internal/sandbox`: bubblewrap argument generation.
- `internal/runtime`: Lua runtime (gopher-lua) with restricted libraries and `LugoLog`/`LugoExec`.
- `internal/version`: semver tag parsing and selection.
- `internal/ui`: console output.
