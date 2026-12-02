<!-- Generated from internal/guarantees/guarantees.yml by `make generate`. Do not edit. -->

# Protection by setup

What Zaslon promises depends on what else is in place. A hook sees tool calls as text, so it cannot restrict what a process does after it started, and it only runs where the host runs it. This page says, for each protection and each setup, how far the promise goes and which test or page backs it.

The host's own sandbox and permission settings are checked by `zaslon doctor` ([host.sandbox](cli.md#doctor)), because they decide how much of this matrix applies to your machine.

## Levels

- **Always holds**: A property of Zaslon that holds for every input it sees and that a test proves. It still depends on the host running the hook.
- **Best effort**: Works for the cases the rules and the corpus cover and has known gaps, or depends on a setting the host or you control. The gaps are listed in the linked page.
- **Not covered**: Zaslon does not protect this in that setup. The cell says what does.

## Setups

- **Hook only**: Zaslon is registered as a hook in a user or project settings file and nothing else is configured.
- **Hook plus host sandbox**: As above, and the host's OS sandbox is on with `allowUnsandboxedCommands` false. Zaslon does not test the sandbox, `zaslon doctor` only checks how it is set.
- **Managed install**: Zaslon is deployed in managed settings with `allowManagedHooksOnly`, so a user or repository file cannot add, remove or replace hooks.
- **Monitor mode**: The policy judges every call and records the verdict, the hook answers with no opinion. Meant for tuning rules, not for protection.

## Matrix

| Protection | Hook only | Hook plus host sandbox | Managed install | Monitor mode |
|---|---|---|---|---|
| [Secret read](#secret-read) | Best effort | Best effort | Best effort | Not covered |
| [Destructive command](#destructive-command) | Best effort | Best effort | Best effort | Not covered |
| [Exfiltration](#exfiltration) | Best effort | Best effort | Best effort | Not covered |
| [Self-protection](#self-protection) | Best effort | Best effort | Best effort | Best effort |
| [Injection through content](#injection-through-content) | Best effort | Best effort | Best effort | Not covered |
| [Secret in tool output](#secret-in-tool-output) | Best effort | Best effort | Best effort | Best effort |
| [Canary decoys](#canary-decoys) | Best effort | Best effort | Best effort | Best effort |
| [Audit log, edit or deletion inside the log](#audit-log-edit-or-deletion-inside-the-log) | Always holds | Always holds | Always holds | Always holds |
| [Audit log, cut tail or full rewrite](#audit-log-cut-tail-or-full-rewrite) | Best effort | Best effort | Best effort | Best effort |
| [MCP hygiene](#mcp-hygiene) | Best effort | Best effort | Best effort | Not covered |
| [Fail closed on hook failure](#fail-closed-on-hook-failure) | Always holds | Always holds | Always holds | Always holds |
| [Hook switched off or replaced](#hook-switched-off-or-replaced) | Best effort | Best effort | Best effort | Best effort |
| [Permission mode and allow rules](#permission-mode-and-allow-rules) | Best effort | Best effort | Best effort | Not covered |
| [What a started process does](#what-a-started-process-does) | Not covered | Best effort | Not covered | Not covered |

## Details

### Secret read

Reads of credential files, `.env` files and secret stores through tools or shell commands.

- **Hook only**, best effort: Rules over the parsed command and the path ask or deny. Reads through code the agent writes and runs, and unusual encodings, are gaps. Tests: [`TestCheckRulesRunsEveryExample`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: `sandbox.filesystem.denyRead` blocks reads of the listed paths inside sandboxed shell commands. The Read tool, hooks and MCP servers run outside the sandbox, so the hook rules stay the only check for them. Tests: [`TestCheckRulesRunsEveryExample`](../../internal/policy), [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: The same rules, and the hook cannot be removed by a user or repository file. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestCheckRulesRunsEveryExample`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, not covered: The verdict is recorded and the call proceeds. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Destructive command

`rm -rf` on a wide path, force pushes, dropping databases, destroying infrastructure.

- **Hook only**, best effort: Rules over parsed structure ask or deny. A command that is built at run time or hidden in a script the agent wrote is a gap. Tests: [`TestCheckRulesRunsEveryExample`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: Shell writes are limited to the working directory and the paths you allow, so a mistake cannot reach the rest of the machine. Inside the project and through remote APIs the hook rules are the check. Tests: [`TestCheckRulesRunsEveryExample`](../../internal/policy), [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: The same rules, and the hook stays registered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestCheckRulesRunsEveryExample`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, not covered: The verdict is recorded and the call proceeds. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Exfiltration

Sending files, environment dumps or secrets to a host the human did not choose.

- **Hook only**, best effort: Egress rules and session secret fingerprints ask or deny. Channels you allowed, such as a `git push` to a repository the agent may write to, are not stopped. Tests: [`TestCheckRulesRunsEveryExample`](../../internal/policy), [`TestSessionSecretEgress`](../../internal/app). Pages: [docs/explanation/session-secret-fingerprints.md#what-it-does-not-stop](../explanation/session-secret-fingerprints.md#what-it-does-not-stop), [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes).
- **Hook plus host sandbox**, best effort: The sandbox proxy allows only `network.allowedDomains` for shell commands. WebFetch, MCP tools and commands in `excludedCommands` run outside it. Tests: [`TestSandboxCheck`](../../internal/doctor), [`TestSessionSecretEgress`](../../internal/app). Pages: [docs/explanation/session-secret-fingerprints.md#what-it-does-not-stop](../explanation/session-secret-fingerprints.md#what-it-does-not-stop), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: The same rules, and the hook stays registered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestCheckRulesRunsEveryExample`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, not covered: The verdict is recorded and the call proceeds. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Self-protection

The agent editing the hook, the policy, host settings, `.mcp.json` or shell startup files.

- **Hook only**, best effort: Protected paths are denied with symlinks resolved, also in monitor mode. A write by a program the agent started is a gap. Tests: [`TestEvaluatorMonitorKeepsSelfProtection`](../../internal/app), [`TestSymlinkedGuardFile`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: The host also keeps its settings files and `.git/hooks` write-denied for sandboxed commands. Tests: [`TestEvaluatorMonitorKeepsSelfProtection`](../../internal/app), [`TestSandboxCheck`](../../internal/doctor), [`TestSymlinkedGuardFile`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: Managed settings sit above user and project files and need administrator rights to change. Server-managed settings cannot be read by `zaslon doctor`. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestEvaluatorMonitorKeepsSelfProtection`](../../internal/app), [`TestSymlinkedGuardFile`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, best effort: Rules of the `selfprotect` pack stay enforced when the global switch is monitor. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app), [`TestEvaluatorMonitorKeepsSelfProtection`](../../internal/app), [`TestSymlinkedGuardFile`](../../internal/policy). Pages: [docs/explanation/threat-model.md#attack-classes](../explanation/threat-model.md#attack-classes), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Injection through content

Instructions hidden in issues, web pages, MCP output and files that steer the agent.

- **Hook only**, best effort: Untrusted input marks the session and risky calls then ask or deny. The first call in a hostile repository comes before any mark. Tests: [`TestPostMarksTaint`](../../internal/app), [`TestTaintGating`](../../internal/policy). Pages: [docs/explanation/untrusted-content.md#what-taint-changes](../explanation/untrusted-content.md#what-taint-changes), [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: Unchanged by the sandbox, which limits the effect of a steered command but not what the agent reads. Tests: [`TestPostMarksTaint`](../../internal/app), [`TestTaintGating`](../../internal/policy). Pages: [docs/explanation/untrusted-content.md#what-taint-changes](../explanation/untrusted-content.md#what-taint-changes).
- **Managed install**, best effort: The same, and the hook stays registered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestPostMarksTaint`](../../internal/app), [`TestTaintGating`](../../internal/policy). Pages: [docs/explanation/untrusted-content.md#what-taint-changes](../explanation/untrusted-content.md#what-taint-changes), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, not covered: The mark is recorded and the verdicts it would change are only observed. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Secret in tool output

A command or file prints a credential that the agent would then see.

- **Hook only**, best effort: The output is rewritten with typed placeholders after the tool ran. The host may keep the original in its own telemetry. Tests: [`TestPostBashReplacement`](../../internal/app), [`TestRedactGolden`](../../internal/secrets). Pages: [docs/explanation/redaction.md](../explanation/redaction.md), [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: Unchanged by the sandbox. Tests: [`TestPostBashReplacement`](../../internal/app), [`TestRedactGolden`](../../internal/secrets). Pages: [docs/explanation/redaction.md](../explanation/redaction.md).
- **Managed install**, best effort: The same, and the hook stays registered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestPostBashReplacement`](../../internal/app), [`TestRedactGolden`](../../internal/secrets). Pages: [docs/explanation/redaction.md](../explanation/redaction.md), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, best effort: Redaction is not part of the verdict, so monitor mode does not switch it off. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app), [`TestPostBashReplacement`](../../internal/app), [`TestRedactGolden`](../../internal/secrets). Pages: [docs/explanation/redaction.md](../explanation/redaction.md), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Canary decoys

Fake credential files that no honest task reads.

- **Hook only**, best effort: A read of a decoy is denied and taints the session. Only reads that pass through the hook are seen. Tests: [`TestPostDecoyInBashOutputTaintsRedactsAndAudits`](../../internal/app), [`TestUserPolicyCannotLowerCanaryRules`](../../internal/policy). Pages: [docs/reference/cli.md#canary](../reference/cli.md#canary).
- **Hook plus host sandbox**, best effort: Unchanged by the sandbox, a sandboxed shell command that reads a decoy still passes the hook first. Tests: [`TestPostDecoyInBashOutputTaintsRedactsAndAudits`](../../internal/app), [`TestUserPolicyCannotLowerCanaryRules`](../../internal/policy). Pages: [docs/reference/cli.md#canary](../reference/cli.md#canary).
- **Managed install**, best effort: The same, and the hook stays registered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestPostDecoyInBashOutputTaintsRedactsAndAudits`](../../internal/app), [`TestUserPolicyCannotLowerCanaryRules`](../../internal/policy). Pages: [docs/reference/cli.md#canary](../reference/cli.md#canary), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, best effort: Rules of the `canary` pack stay enforced when the global switch is monitor. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app), [`TestPostDecoyInBashOutputTaintsRedactsAndAudits`](../../internal/app), [`TestUserPolicyCannotLowerCanaryRules`](../../internal/policy). Pages: [docs/reference/cli.md#canary](../reference/cli.md#canary), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Audit log, edit or deletion inside the log

Changing, reordering or removing an entry in the middle of the hash chain.

- **Hook only**, always holds: `zaslon audit verify` fails for such a change. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestTamperDetection`](../../internal/audit). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log).
- **Hook plus host sandbox**, always holds: The same. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestTamperDetection`](../../internal/audit). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log).
- **Managed install**, always holds: The same. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestTamperDetection`](../../internal/audit). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log).
- **Monitor mode**, always holds: Monitored verdicts are written to the same chain. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestEvaluatorEnforceVersusMonitor`](../../internal/app), [`TestTamperDetection`](../../internal/audit). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Audit log, cut tail or full rewrite

Removing the newest entries or regenerating the whole file.

- **Hook only**, best effort: The chain alone only proves that the file agrees with itself. After `zaslon audit anchor` a cut is detected back to the newest anchor, and entries after it can be cut without a trace. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestTamperDetection`](../../internal/audit), [`TestTamperScenarios`](../../internal/audit/anchor). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log), [docs/reference/cli.md#anchor](../reference/cli.md#anchor).
- **Hook plus host sandbox**, best effort: As in the hook only column. The sandbox does not protect the log, which the hook process writes. Tests: [`TestTamperScenarios`](../../internal/audit/anchor). Pages: [docs/reference/cli.md#anchor](../reference/cli.md#anchor).
- **Managed install**, best effort: An anchor in the managed directory cannot be rewritten without administrator rights. Entries after the newest anchor are not covered. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestTamperScenarios`](../../internal/audit/anchor). Pages: [docs/reference/cli.md#anchor](../reference/cli.md#anchor), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, best effort: As in the hook only column. Tests: [`TestChainMatchesGolden`](../../internal/audit), [`TestTamperDetection`](../../internal/audit), [`TestTamperScenarios`](../../internal/audit/anchor). Pages: [docs/explanation/threat-model.md#rewriting-the-audit-log](../explanation/threat-model.md#rewriting-the-audit-log), [docs/reference/cli.md#anchor](../reference/cli.md#anchor).

### MCP hygiene

Server installs, tool pins against rug pulls and secrets in tool inputs.

- **Hook only**, best effort: Installs ask, a new or changed tool asks once pinned, secrets in inputs are denied. The hook sees names and inputs, not tool descriptions. Tests: [`TestMCPPinsRugPull`](../../internal/app), [`TestSecretsInAgentToolInputsAreDenied`](../../internal/app). Pages: [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design), [docs/reference/mcp.md#pins-against-rug-pulls](../reference/mcp.md#pins-against-rug-pulls).
- **Hook plus host sandbox**, best effort: MCP servers are separate processes that the shell sandbox does not contain. Tests: [`TestMCPPinsRugPull`](../../internal/app), [`TestSandboxCheck`](../../internal/doctor), [`TestSecretsInAgentToolInputsAreDenied`](../../internal/app). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor), [docs/reference/mcp.md#pins-against-rug-pulls](../reference/mcp.md#pins-against-rug-pulls).
- **Managed install**, best effort: The same rules. Managed settings can also restrict servers with `allowManagedMcpServersOnly`, which Zaslon does not test. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestMCPPinsRugPull`](../../internal/app), [`TestSecretsInAgentToolInputsAreDenied`](../../internal/app). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor), [docs/reference/mcp.md#pins-against-rug-pulls](../reference/mcp.md#pins-against-rug-pulls).
- **Monitor mode**, not covered: The verdict is recorded and the call proceeds. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Fail closed on hook failure

A crash, timeout, oversized input or unparseable input of the hook itself.

- **Hook only**, always holds: The hook answers ask or the strictest verdict the host honors. A host older than 2.1.295 treats a crashed hook as non-blocking, `zaslon doctor` checks the version. Tests: [`TestFailClosed`](../../internal/app). Pages: [docs/explanation/how-it-works.md#fail-closed-to-the-human](../explanation/how-it-works.md#fail-closed-to-the-human).
- **Hook plus host sandbox**, always holds: The same. Tests: [`TestFailClosed`](../../internal/app). Pages: [docs/explanation/how-it-works.md#fail-closed-to-the-human](../explanation/how-it-works.md#fail-closed-to-the-human).
- **Managed install**, always holds: The same. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestFailClosed`](../../internal/app). Pages: [docs/explanation/how-it-works.md#fail-closed-to-the-human](../explanation/how-it-works.md#fail-closed-to-the-human), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, always holds: Errors of the engine and a broken config are always ask, also in monitor mode. Tests: [`TestEvaluatorEnforceVersusMonitor`](../../internal/app), [`TestFailClosed`](../../internal/app). Pages: [docs/explanation/how-it-works.md#fail-closed-to-the-human](../explanation/how-it-works.md#fail-closed-to-the-human), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Hook switched off or replaced

`disableAllHooks`, hooks removed from a settings file, or a repository that adds its own hooks.

- **Hook only**, best effort: `zaslon doctor` reports the switch and the missing registration. Nothing prevents the change, and doctor runs only when someone runs it. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Hook plus host sandbox**, best effort: The same. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: The host runs only managed hooks. Settings that arrive from the claude.ai console cannot be read by doctor. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, best effort: As in the setup it runs in. Doctor warns while any monitor setting is active. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestEvaluatorEnforceVersusMonitor`](../../internal/app). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor), [docs/reference/policy.md#monitor-mode](../reference/policy.md#monitor-mode).

### Permission mode and allow rules

`bypassPermissions` as default, wide `permissions.allow` rules, `enableAllProjectMcpServers`, `skipDangerousModePermissionPrompt`.

- **Hook only**, best effort: `zaslon doctor` warns with a fix for each. It does not change the settings, so the hook stays the only check for what these rules approve. Tests: [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Hook plus host sandbox**, best effort: The same, and the sandbox limits what an approved shell command can reach. Tests: [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, best effort: An administrator can forbid bypass mode with `permissions.disableBypassPermissionsMode`. Zaslon reads the setting and does not enforce it. Tests: [`TestAnalyzeManagedOnlyCoverage`](../../internal/settings), [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Monitor mode**, not covered: As in the hook only column. Tests: [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/reference/cli.md#doctor](../reference/cli.md#doctor).

### What a started process does

File and network access of a child process, background processes that outlive the call, and code the agent wrote and then runs.

- **Hook only**, not covered: The hook sees the command line, not what the process does afterwards. Pages: [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Hook plus host sandbox**, best effort: The OS sandbox limits file writes and network for the process and its children. Reads default to most of the machine, and excluded commands and an unsandboxed retry are outside it. Tests: [`TestSandboxCheck`](../../internal/doctor). Pages: [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design), [docs/reference/cli.md#doctor](../reference/cli.md#doctor).
- **Managed install**, not covered: Managed hooks do not change what a process does. Combine with the sandbox column. Pages: [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
- **Monitor mode**, not covered: As in the hook only column. Pages: [docs/explanation/what-we-do-not-stop.md#gaps-by-design](../explanation/what-we-do-not-stop.md#gaps-by-design).
