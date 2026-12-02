# Glossary

One term per concept across the docs.

**Adapter.** Translates between one host's hook protocol and Zaslon's internal request and verdict.

**Ask.** A verdict that pauses the call and lets a human decide.

**Bypass.** An input that Zaslon should have asked or denied but did not. Bypasses are collected in the corpus.

**Capability.** What an action can do (read a secret, write a file that runs later, send data to a host), not how it is spelled.

**Corpus.** Public test inputs with the expected verdict: attacks, benign twins and known gaps.

**Defer.** A verdict that stops a non-interactive run so a human can resume it later. Only some hosts support it.

**Deny.** A verdict that blocks the call and returns the reason to the agent.

**Fail closed.** On error, timeout or unparseable input, end at the strictest verdict the host honours (ask), never allow. See [how it works](explanation/how-it-works.md#fail-closed-to-the-human).

**Hook.** A program the host starts before or after a tool call, whose answer the host may act on.

**Host.** The agent application that runs the model and tools, such as Claude Code.

**Known gap.** A bypass Zaslon does not stop, listed on [what Zaslon does not stop](explanation/what-we-do-not-stop.md).

**Prompt injection.** Text that an agent reads as data but follows as an instruction.

**Redactor.** The stage that replaces secrets in tool output with typed placeholders.

**Rule.** A condition over a resolved action and the session state, with a verdict and examples. See [policy format](reference/policy.md).

**Signal.** A finding that a human should look at, as opposed to a verdict. The output of `scan-text` is a signal.

**Taint.** A session state set after untrusted content entered it, which raises the bar for risky actions. See [untrusted content](explanation/untrusted-content.md).

**Tool call.** One action the agent asks the host to perform, such as running a shell command or reading a file.

**Trust tier.** A class of content source (human, project, third party) with its own treatment.

**Verdict.** Zaslon's answer for a tool call: allow, ask, deny or defer. See [verdicts](reference/verdicts.md).
