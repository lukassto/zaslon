# Platforms

Which operating systems Zaslon supports, how each one is tested, and where the guard is weaker. The release archives cover Linux, macOS and Windows on amd64 and arm64.

## What is tested where

| Check | Linux | macOS | Windows |
|---|---|---|---|
| Build, `go vet`, unit tests | yes | yes | yes |
| Race detector | yes | yes | no |
| Binary smoke test: `zaslon version`, `zaslon doctor`, `zaslon try` | yes | yes | yes |
| Installer script, end to end `init` on a terminal in a container | yes | no | no |
| Policy golden cases and fuzz seeds | yes | yes | yes |

The race detector needs cgo and a C compiler, which the Windows runner does not promise. The platform specific code (terminal, console echo, file modes) sits behind small interfaces and the logic is unit tested with fakes on every system, the real console calls are only exercised on a real Windows machine.

## Windows tests

The Windows leg of the test matrix runs these on a real Windows runner:

- `go build ./...`, `go vet ./...` and `go test ./...` without the race detector.
- The end to end tests that start the built binary: the hook (`hook pre`, `hook post`), `explain`, `config`, `taint`, `canary`, `audit`, `allow`, `learn`, `improve`, `replay`, MCP pinning, session provenance and the upgrade check. The test starts the binary without a console (the process creation flag `DETACHED_PROCESS`), so a command that asks for a confirmation fails with "no console" instead of waiting for a person. The tests write `hook.timeout: 30s` to the config on Windows, because a cold start of the binary on a runner can exceed the default two seconds.
- The smoke commands `zaslon version`, `zaslon doctor` (any exit code up to 2, no panic) and `zaslon try`.
- The path normaliser (`internal/slashpath`) and the call builder with Windows inputs: drive letters, backslashes, `\\?\` and UNC prefixes, `~` expansion with a Windows home. These cases also run on Linux and macOS, because the normaliser does not look at the host.
- The conversion from the slash form the policy works in to native paths, for the decoy path check and for the git probes (`status`, `rev-list`). The converters also run on Linux and macOS with Windows inputs.
- The audit log with its torn line repair and the file locks, which behave differently on Windows (a handle opened for append cannot truncate, and a lock file that is being deleted answers "access denied").

These do not run on Windows. A skipped test names its reason in the skip message:

- A person at a real console. No test on any system does that, so `zaslon allow`, `init` and `audit keygen` are tested with a fake terminal and with a binary that has no console, and the real `CONIN$` and `CONOUT$` calls are not exercised.
- The `init`, `uninstall` and managed settings tests of `internal/cli`. Their harness fakes a Linux platform, whose mode bit checks fail on NTFS. The Windows behaviour of the installer (exec form hook, no mode checks) is covered by the settings and doctor tests that fake a Windows platform, and these run on every system.
- Tests that lay out a POSIX file system: fixtures at `/p`, `/opt` or `/work`, the canary store, the settings installer plan, the doctor host checks and self test, the replay transcript discovery, the `try` sandbox, the rules store and the redirect rewrite (it builds `mv` and `mkdir` for a POSIX shell).
- Tests that need POSIX permission bits, symbolic links or `/bin/sh`, among them the permission checks of `zaslon update`.
- Timing ratios of the fingerprint search, because the Windows clock is too coarse for them.
- The tools under `internal/agentrun`, `internal/eval/zaslonguard` and `scripts/agentrun`: the tests that start a sandbox, a process group or a fake agent script (`check`, `hookcmd`, `orchestrate`, `sandbox`, the fixture builder and `resolveClaude`). The agent run tool drives Claude Code through process groups and needs a unix system, so on Windows it reports that and the tests skip. Their other tests run on Windows.
- `TestBlastRadiusOfGitDiscard`: the blast radius line of a git discard (the number of files a reset would lose) is not verified on Windows. The verdict never depends on that line, and a failed measurement drops it silently.
- `TestOSFS` of `internal/policy` skips the symbolic link assertion, because links are not resolved on Windows. It checks that the call fails instead.

## Windows

- **Hook command.** `zaslon init` writes the hook in exec form (`command` is the binary, `args` are `hook` and `pre` or `post`). Claude Code starts a shell-form hook through Git Bash, or through PowerShell when Git Bash is missing, and no quoting suits both. Exec form uses no shell.
- **Paths.** The policy reads `C:\Users\me\.ssh`, `C:/Users/me/.ssh`, `\\?\C:\...` and UNC paths like `\\host\share\x` as the same slash form (`/c/Users/me/.ssh`, `/unc/host/share/x`). Matching ignores case. The home directory comes from `USERPROFILE` when `HOME` is not set. `%VAR%` expansion inside a command is not understood.
- **Symbolic links and junctions** are not resolved on Windows, so a junction into a protected folder is judged by the path it is reached through.
- **File modes.** Windows has no permission bits that mean who can write. `zaslon doctor` does not check modes there. It treats a file ending in `.exe` as executable and tells you to check the folder access control list yourself. Zaslon cannot see access control lists.
- **Confirmation prompts and secrets** are read from the console (`CONIN$` and `CONOUT$`), never from stdin. Without a console, for example in a service, the command refuses and changes nothing. The secret prompt switches the console echo off.
- **Managed settings** live in `C:\Program Files\ClaudeCode`, the state directory is below `%LOCALAPPDATA%`.
- **Updates** rename the running binary aside and move the new one into place, because Windows does not allow overwriting a running executable. The old file is kept as the backup and removed by the next update.

## macOS and Linux

The checks use POSIX file modes. The state and trust files are created with mode 0600 and directories with 0700. The managed directories are `/Library/Application Support/ClaudeCode` on macOS and `/etc/claude-code` on Linux, see [compatibility](compatibility.md).

## Limits

- The Windows legs of the test matrix are the only tests on a real Windows system. Behaviour beyond them (Git Bash on unusual setups, antivirus holding the binary during an update, network drives) is not tested.
- The shell parser understands POSIX shell syntax. The command strings of `powershell -Command`, `pwsh -c` and `cmd /c` inside a command are read with their own grammar, see [Windows shells](policy.md#windows-shells). The input of the host's PowerShell tool is parsed as a POSIX command line, so PowerShell only syntax there can be missed, see [what we do not stop](../explanation/what-we-do-not-stop.md).
- Case folding is a guess by operating system. A case sensitive directory on Windows or macOS is still matched without case, which can only make the guard stricter.
