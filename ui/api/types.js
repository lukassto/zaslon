/**
 * The shapes the pages read. The wire shapes are the dashboard API contract (`ui/contract/api.v1.schema.json`) and
 * are typed here as `Wire*`; everything else is a view model that `contract.js` derives from them, so a page never
 * sees a wire field it did not ask for and a change of the contract is a change in one adapter.
 */

/** @typedef {'allow' | 'ask' | 'deny'} Verdict */

/**
 * @typedef {object} WireEvent
 * @property {string} id
 * @property {string} time
 * @property {string} session
 * @property {string} event
 * @property {string} tool
 * @property {'allow' | 'ask' | 'deny' | 'defer' | ''} verdict
 * @property {string} rule
 * @property {boolean} monitored
 * @property {string} reason
 * @property {string} input_sha256
 * @property {string} preview
 * @property {string} shape
 * @property {string} host
 * @property {string} project
 * @property {boolean} tainted
 * @property {string} approval
 * @property {string} confirmed_by
 * @property {string} tool_use
 * @property {'' | 'rule' | 'human_yes' | 'human_no' | 'approval' | 'learned' | 'release' | 'tool_class' | 'monitor' | 'ui' | 'cli'} decided_by
 * @property {'' | 'ran' | 'stopped'} outcome
 */

/** @typedef {{ value: string, count: number }} WireCount */
/** @typedef {{ state: 'ready' | 'building' | 'stale' | 'error', entries: number, indexed_until: string | null, chain_ok: boolean | null, message: string }} WireIndex */

/**
 * @typedef {object} WireApproval
 * @property {string} id
 * @property {'typed' | 'learned' | 'release'} kind
 * @property {{ kind: string, value: string }} scope
 * @property {string} shape
 * @property {string} project
 * @property {string} created
 * @property {string} expires
 * @property {number} seconds_left
 * @property {boolean} active
 * @property {boolean} in_force
 * @property {string} suggestion
 * @property {{ scope: 'dir' | 'session', dir: string, session: string, subagents: boolean } | null} release
 * @property {number} lowered Calls it lowered, from the audit log.
 * @property {'' | 'ui' | 'cli'} by Who confirmed its creation.
 */

/**
 * @typedef {object} WireHistory
 * @property {string} id
 * @property {'typed' | 'learned' | 'release'} kind
 * @property {string} title
 * @property {string} project
 * @property {'expired' | 'revoked' | 'ended'} state
 * @property {number} lowered
 * @property {'' | 'ui' | 'cli'} by
 * @property {string} created
 * @property {string} ended
 */

/**
 * @typedef {object} WireNeed
 * @property {string} id
 * @property {'learn_suggestion' | 'tool_classification' | 'probation_result' | 'release_expiring' | 'taint' | 'health'} kind
 * @property {'info' | 'warn' | 'critical'} severity
 * @property {string} title
 * @property {string} detail
 * @property {string} project
 * @property {string} created
 * @property {{ type: string, id: string }} ref
 * @property {readonly ('approve' | 'dismiss' | 'later' | 'open' | 'revoke' | 'review')[]} actions
 * @property {string | null} snoozed_until
 * @property {readonly { label: string, value: string }[]} evidence
 * @property {string} sample The command shape or scope the card is about, empty when it has none.
 * @property {string} rule The rule that decided the calls behind the card.
 * @property {string} approve What the Approve button does, empty when the card only opens a page.
 * @property {string} dismiss What the Dismiss button does.
 * @property {string} loosens Set when approving lowers protection.
 */

/**
 * @typedef {object} WireSuggestion
 * @property {string} id
 * @property {string} rule
 * @property {string} shape
 * @property {string} project
 * @property {number} runs
 * @property {number} distinct_days
 * @property {string} last_seen
 * @property {number} suggested_lifetime_seconds
 * @property {{ text: string }} why_suggested
 * @property {string} classify The class that accepting gives to an unlisted tool, empty for an approval.
 */

/**
 * @typedef {object} WireSession
 * @property {string} id
 * @property {string} first
 * @property {string} last
 * @property {number} calls
 * @property {number} allow
 * @property {number} ask
 * @property {number} deny
 * @property {boolean} tainted
 * @property {readonly string[]} projects
 * @property {readonly string[]} hosts
 * @property {string} taint_source
 * @property {string} taint_at The first tainted call, empty for a clean session.
 * @property {readonly string[]} subagent_types
 * @property {number} ran
 * @property {number} stopped
 */

/**
 * @typedef {object} SessionInfo
 * @property {string} version
 * @property {boolean} read_only
 * @property {boolean} changes_enabled
 * @property {string | null} grace_expires
 * @property {string} started
 * @property {number} idle_timeout_seconds
 * @property {WireIndex} index
 * @property {string} origin
 */

/**
 * @typedef {object} Health
 * @property {readonly { id: string, status: 'ok' | 'warn' | 'fail', message: string, fix: string, fix_note: string }[]} checks
 * @property {{ ok: number, warn: number, fail: number }} summary
 * @property {{ samples: number, p50_ms: number | null, p95_ms: number | null }} latency
 */

/**
 * @typedef {object} Overview
 * @property {{ calls: number, allow: number, ask: number, deny: number, monitored: number }} totals
 * @property {readonly { day: string, allow: number, ask: number, deny: number }[]} series
 * @property {Record<'rules' | 'tools' | 'projects' | 'verdicts' | 'decided_by', { total: number, buckets: readonly { key: string, count: number, share: number, other: boolean }[] }>} breakdowns
 * @property {number} sessions
 * @property {number} tainted_sessions
 */

/**
 * One audit event as the lists show it.
 * @typedef {object} Entry
 * @property {string} id
 * @property {number} ts Epoch ms.
 * @property {string} session
 * @property {string} host The host program, for example `claude-code`.
 * @property {string} tool
 * @property {string} event `pre` for a decision.
 * @property {string} cmd The redacted preview, or the shape when there is none.
 * @property {string} rule
 * @property {Verdict} verdict A deferred decision shows as an ask.
 * @property {boolean} deferred
 * @property {boolean} monitored
 * @property {boolean} tainted
 * @property {string} project
 * @property {string} approval Id of the approval that lowered an ask, empty when none.
 * @property {string} confirmedBy
 * @property {string} reason
 * @property {string} toolUse
 * @property {string} inputHash
 * @property {WireEvent['decided_by']} [decidedBy] Who decided, as the server derived it from the log.
 * @property {WireEvent['outcome']} [outcome] Whether the call ran or was stopped, as the server derived it.
 */

/**
 * @typedef {object} Session
 * @property {string} id
 * @property {number} first
 * @property {number} last
 * @property {boolean} live A call in the last ten minutes.
 * @property {boolean} tainted
 * @property {readonly string[]} projects
 * @property {readonly string[]} hosts
 * @property {number | null} taintAt When the first tainted call happened, null for a clean session.
 * @property {{ calls: number, asks: number, denies: number }} stats
 */

/**
 * @typedef {object} Release
 * @property {string} id
 * @property {string} title
 * @property {number} createdAt
 * @property {number} expiresAt
 */

/**
 * The outcome of trying a command against the rules, also used to explain an event.
 * @typedef {object} Evaluation
 * @property {Verdict} verdict
 * @property {string} rule The winning rule, empty when none matched.
 * @property {string} reason
 * @property {readonly { name: string, verdict: Verdict | '', rule: string, decided: boolean }[]} layers
 * @property {{ start: number, end: number } | null} span The part of the command the rule matched.
 */

/**
 * @typedef {object} Explanation
 * @property {Entry} entry
 * @property {Session | null} session
 * @property {string} ruleSummary
 * @property {string} reasonText
 * @property {boolean | null} ranAfterAsk
 * @property {WireApproval | null} approval
 * @property {Evaluation | null} evaluation
 * @property {readonly Entry[]} related
 */

/**
 * A decision that can wait (the Needs-you stack).
 * @typedef {object} Need
 * @property {string} id
 * @property {WireNeed['kind']} kind
 * @property {'probation' | 'taint' | 'learn' | 'toolclass' | 'expiring' | 'health'} type Card style.
 * @property {string} kicker
 * @property {string} title
 * @property {readonly (readonly [string, string])[]} evidence
 * @property {string} [sample] The command shape behind the card.
 * @property {string} approve What Approve does.
 * @property {string} dismiss What Dismiss does.
 * @property {string | null} loosens
 * @property {readonly ('approve' | 'dismiss' | 'later' | 'open')[]} actions
 * @property {{ type: string, id: string }} ref
 * @property {Entry | null} subject An entry for the console, when the card has a command.
 */

/**
 * @typedef {object} AuditQuery
 * @property {number} rangeMs
 * @property {string} [q]
 * @property {Record<string, readonly string[]>} [filters] Facet id to the selected values; one value per facet is sent to the server.
 * @property {number} [limit]
 * @property {string} [cursor]
 * @property {AbortSignal} [signal] Cancels the request, for a list that starts over while an older answer is on its way.
 */

/**
 * @typedef {object} AuditResult
 * @property {readonly Entry[]} rows Newest first.
 * @property {number} total Rows that match, not only the returned ones.
 * @property {Record<string, Record<string, number>>} facets Facet id to value to count.
 * @property {string} next Cursor of the next page, empty on the last one.
 * @property {WireIndex} index
 * @property {readonly { time: string, allow: number, ask: number, deny: number }[]} series Verdicts per clock hour of the whole selection, oldest first; hours without a call are missing.
 */

/**
 * @typedef {object} SessionPage
 * @property {readonly Session[]} rows Most recently active first.
 * @property {number} total Sessions that exist, not only the returned ones.
 * @property {string} next Cursor of the next page, empty on the last one.
 */

/**
 * @typedef {object} ExportFile
 * @property {string} text The file as the server wrote it.
 * @property {string} filename
 * @property {number} total Rows that match the filters.
 * @property {number} rows Rows the file holds.
 * @property {boolean} truncated True when the server's cap cut off the oldest rows.
 */

/**
 * @typedef {object} LaneSession
 * @property {Session} session
 * @property {readonly (Pick<Entry, 'id' | 'ts' | 'verdict' | 'cmd'> & { outcome?: string | null, sub?: string })[]} ticks
 * @property {readonly { id: string, title: string, from: number, to: number }[]} releases
 * @property {number | null} [taintAt] When the session was tainted, when the server says.
 */

/**
 * @typedef {object} SessionDetail
 * @property {Session} session
 * @property {Release | null} release
 * @property {readonly Entry[]} recent
 * @property {readonly { tool: string, count: number, ask: number, deny: number }[]} tools
 * @property {boolean} truncated
 */

/**
 * @typedef {object} SearchGroup
 * @property {string} key Rule id or session id.
 * @property {{ id: string, verdict: Verdict, source: string, summary: string } | null} rule
 * @property {Session | null} session
 * @property {readonly { term: string, via: string }[]} matched The words that matched the rule: typed ones, and synonyms with the word they stand for (`via`). Empty for a session.
 * @property {number} count
 * @property {readonly Entry[]} entries A few examples.
 */

/**
 * @typedef {object} SearchResult
 * @property {number} rules Rules that the words match, not only the ones on this page.
 * @property {readonly SearchGroup[]} groups
 * @property {string} next Cursor of the next page of groups, empty on the last one.
 * @property {number} total Groups that match, not only the returned ones.
 */

/**
 * Everything the command palette ranks locally.
 * @typedef {object} PaletteData
 * @property {readonly { id: string, verdict: Verdict, source: string, summary: string, tags: readonly string[] }[]} rules
 * @property {readonly { id: string, host: string, cwd: string }[]} sessions
 * @property {readonly { id: string, cmd: string, verdict: Verdict }[]} recent
 * @property {readonly Pick<Entry, 'cmd' | 'rule' | 'session'>[]} entries Compact recent entries for grouped audit hits.
 * @property {Readonly<Record<string, readonly string[]>>} synonyms
 */

/**
 * @typedef {object} WriteResult
 * @property {boolean} ok
 * @property {string} [error] Plain sentence for the user.
 * @property {string | null} [graceExpires] A new end of the remembered confirmation.
 */

export {};
