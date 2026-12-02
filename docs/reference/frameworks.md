# Frameworks

Which Zaslon controls line up with the OWASP Top 10 for LLM Applications 2025, the OWASP Agentic Security Initiative and the NIST AI Risk Management Framework, and where Zaslon does nothing. Zaslon is a guard on the tool calls of one coding agent. It is not an assessment, a certification or a complete answer to any of these lists. How far each control goes in a given setup is in the [protection matrix](guarantees.md).

## OWASP Top 10 for LLM Applications 2025

| Item | Zaslon controls | What Zaslon does not do |
|---|---|---|
| LLM01:2025 Prompt Injection | [Taint and trust tiers](../explanation/untrusted-content.md) gate risky calls after untrusted input. Hidden characters are made visible. `zaslon scan-text` reports injection signals. | It does not recognise an injection reliably. Text that no tool call carries, such as pasted text or `@file` content inlined by the host, never reaches a hook. |
| LLM02:2025 Sensitive Information Disclosure | Rules for credential paths, [redaction of tool output](../explanation/redaction.md), [session secret fingerprints](../explanation/session-secret-fingerprints.md) and [canary decoys](cli.md#canary). | It does not stop a secret that is split or transformed before it is sent, or a copy that the host keeps in its own telemetry. |
| LLM03:2025 Supply Chain | [MCP install checks and tool pins](mcp.md#pins-against-rug-pulls). Zaslon's own releases are signed, see [supply chain](../explanation/supply-chain.md). | It does not scan packages or models for malware and does not read MCP tool descriptions. |
| LLM04:2025 Data and Model Poisoning | Edits of the guard's files, `CLAUDE.md` and rules files are [protected paths](../explanation/threat-model.md#attack-classes). | Training data, fine-tuning and retrieval stores are outside what a tool call guard sees. |
| LLM05:2025 Improper Output Handling | Commands the model writes are parsed and judged before they run: destructive commands, remote code and obfuscated commands ask or deny. | It does not review code that the agent writes and a human runs later. |
| LLM06:2025 Excessive Agency | Ask by default for risky and unclear calls, [blast radius](../explanation/blast-radius.md) in the prompt, deny for the worst cases. `zaslon doctor` reports [bypass mode, wide allow rules and the host sandbox](cli.md#doctor). | It does not narrow the permissions that the host grants. Doctor reports them and changes nothing. |
| LLM07:2025 System Prompt Leakage | Secrets in tool inputs are denied, so a key in a prompt does not travel through an agent tool. | It does not keep a system prompt confidential. |
| LLM08:2025 Vector and Embedding Weaknesses | None. | Zaslon does not look at retrieval, embeddings or vector stores. |
| LLM09:2025 Misinformation | A `# reason:` comment is shown to the human and labelled unverified. | It does not judge whether what the agent says or writes is true. |
| LLM10:2025 Unbounded Consumption | None. | Zaslon sets no token, cost or rate limit. |

## OWASP Agentic Security Initiative

The initiative has two documents. The Top 10 for Agentic Applications (December 2025) names ASI01 to ASI10. The Agentic AI Threats and Mitigations guide (version 1.1, December 2025) names the threats T1 to T17.

### Top 10 for Agentic Applications

| Item | Zaslon controls | What Zaslon does not do |
|---|---|---|
| ASI01 Agent Goal Hijack | Taint after untrusted input, gating of exfiltration and destructive calls, hidden character handling. | It does not detect that a goal changed. It limits what a steered agent can do through tool calls. |
| ASI02 Tool Misuse | Rules over parsed commands, MCP tool classes and pins, secrets in tool inputs denied. | A tool that is allowed and used within its allowance is allowed. |
| ASI03 Identity & Privilege Abuse | Credential path rules, session secret fingerprints, canary decoys, protected paths for host settings. | Zaslon has no notion of agent identity and does not scope credentials. Scope them narrowly outside Zaslon. |
| ASI04 Agentic Supply Chain Vulnerabilities | MCP install checks for temporary paths, plain URLs and unknown registries, tool pins. | A tool description that changes after you trusted a server is not seen. |
| ASI05 Unexpected Code Execution | Remote code patterns such as piping a download into a shell, obfuscated and dynamic commands ask. `zaslon doctor` checks the host sandbox for its prerequisites and open escape hatches. | Code the agent wrote and then runs is only judged by its command line. Containing it is the job of the sandbox. |
| ASI06 Memory & Context Poisoning | Session taint, protected paths for `CLAUDE.md` and rules files, the first untrusted input marks the session. | Memory features of the host and content that is already in the session before the first call are not covered. |
| ASI07 Insecure Inter-Agent Communication | Taint is keyed by session, so a sub-agent does not start with a clean slate. | Zaslon does not authenticate or inspect messages between agents. |
| ASI08 Cascading Failures | Fail closed to the human, [blast radius](../explanation/blast-radius.md) numbers. | It does not stop an error that spreads through allowed calls. |
| ASI09 Human-Agent Trust Exploitation | Clear prompts, and a reason that is labelled unverified and never changes a verdict. | It cannot stop a person from answering yes to a clear prompt. |
| ASI10 Rogue Agents | [Audit log](cli.md#audit) with hash chain and anchors, deterministic rules that no model output changes. | It does not detect a misaligned agent. A process outside the hook path is not seen. |

### Threats and Mitigations guide

Zaslon has a control for these threats of the guide, and none for the others (T4 Resource Overload, T5 Cascading Hallucination Attacks, T7 Misaligned & Deceptive Behaviors, T9 Identity Spoofing & Impersonation, T12 Agent Communication Poisoning, T13 Rogue Agents in Multi-Agent Systems, T14 Human Attacks on Multi-Agent Systems, T16 Insecure Inter-Agent Protocol Abuse).

| Threat | Zaslon controls | What Zaslon does not do |
|---|---|---|
| T1 Memory Poisoning | Taint, protected paths for memory and rules files. | The memory of the host itself. |
| T2 Tool Misuse | Rules over parsed calls, MCP classes and pins. | Allowed use of an allowed tool. |
| T3 Privilege Compromise | Credential rules, fingerprints, canary decoys, doctor checks of permission mode and allow rules. | Granting fewer privileges to the agent. |
| T6 Intent Breaking & Goal Manipulation | Taint gating after untrusted input. | Detecting the changed intent. |
| T8 Repudiation & Untraceability | Hash-chained [audit log](cli.md#audit) with anchors. | A log cut after the newest anchor, see [the matrix](guarantees.md#audit-log-cut-tail-or-full-rewrite). |
| T10 Overwhelming HITL | Few, specific asks with a blast radius line, and `zaslon learn` and allow rules to cut repeat asks. | It cannot make a person read a prompt. |
| T11 Unexpected RCE and Code Attacks | Remote code and obfuscation rules, host sandbox checks. | Containing a process after it started. |
| T15 Human Manipulation | Reasons labelled unverified, content from untrusted sources never changes policy. | Social engineering of the person who answers. |
| T17 Supply Chain Compromise | MCP install checks and pins, signed releases of Zaslon. | Malware in packages the agent installs. |

## NIST AI Risk Management Framework

The AI RMF 1.0 (NIST AI 100-1, January 2023) has four functions, Govern, Map, Measure and Manage. The Generative AI Profile (NIST AI 600-1, July 2024) applies it to generative AI. The framework is for organisations that build or deploy AI systems. A guard for coding agents supports parts of Manage and Measure for one class of use, and leaves the rest to the organisation.

| Function | What Zaslon provides | What Zaslon does not do |
|---|---|---|
| Govern | Policy as reviewable files in layers, a [managed config file](policy.md#managed-config-file) that administrators pin, a public [threat model](../explanation/threat-model.md) and [list of gaps](../explanation/what-we-do-not-stop.md). | It defines no roles, accountability or risk appetite. |
| Map | The [threat model](../explanation/threat-model.md) names assets, adversaries, trust boundaries and attack classes of an agent that runs tools on a developer machine. | It does not map the wider context, impacts on people or the purpose of an AI system. |
| Measure | An [evaluation harness](evaluation.md) with a public corpus that measures protection, cost and time, [replay](cli.md#replay) of past sessions, [monitor mode](policy.md#monitor-mode) to measure a rule before enforcing it. | It measures the guard, not the model. The numbers describe the corpus and not your repositories. |
| Manage | Allow, ask and deny at run time, fail closed, an [audit log](cli.md#audit), [doctor checks](cli.md#doctor) of the host settings, and [protection stated per setup](guarantees.md). | It does not manage incidents, vendors or decommissioning, and it cannot act where no hook runs. |

## Verified on

2026-12-02. Item names and identifiers were read from the primary sources:

- OWASP Top 10 for LLM Applications 2025: <https://genai.owasp.org/llm-top-10/> (LLM01:2025 to LLM10:2025).
- OWASP Top 10 for Agentic Applications: <https://genai.owasp.org/2025/12/09/owasp-top-10-for-agentic-applications-the-benchmark-for-agentic-security-in-the-age-of-autonomous-ai/> (ASI01 to ASI10).
- OWASP Agentic AI Threats and Mitigations, version 1.1, December 2025: <https://genai.owasp.org/resource/agentic-ai-threats-and-mitigations/> (T1 to T17, read from the PDF).
- NIST AI Risk Management Framework: <https://www.nist.gov/itl/ai-risk-management-framework> (functions and document numbers).

The mapping is the judgement of this project. The frameworks change, so recheck the names before you cite a row.
