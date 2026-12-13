/**
 * The JSON shapes the pages read, in one place. The fake API and the HTTP client both produce exactly these,
 * so swapping the server in changes this file and nothing else.
 */

/** @typedef {'allow' | 'ask' | 'deny'} Verdict */
/** @typedef {'rule' | 'human_yes' | 'human_no' | 'typed' | 'learned' | 'release' | 'monitor'} DecidedBy */

/**
 * One audit entry.
 * @typedef {object} Entry
 * @property {string} id
 * @property {number} ts Epoch ms.
 * @property {string} session
 * @property {string} agent
 * @property {string} sub Subagent type, `main` for the agent itself.
 * @property {string} tool
 * @property {string} cmd Command shape as stored, already redacted.
 * @property {string} rule
 * @property {string} layer `embedded`, `user` or `project`.
 * @property {Verdict} verdict
 * @property {Verdict} base Verdict before an approval or release lowered it.
 * @property {DecidedBy} by
 * @property {'ran' | 'stopped' | null} outcome
 * @property {'ui' | 'cli' | null} confirmedBy
 * @property {string | null} approvalId
 * @property {string | null} releaseId
 * @property {boolean} monitored
 * @property {boolean} tainted
 * @property {string} project
 */

/**
 * @typedef {object} Release
 * @property {string} id
 * @property {string} title
 * @property {number} createdAt
 * @property {number} expiresAt
 */

/**
 * @typedef {object} Session
 * @property {string} id
 * @property {string} agent
 * @property {string} host
 * @property {string} cwd
 * @property {number} started
 * @property {boolean} live
 * @property {string | null} taint Source of the taint, null when clean.
 * @property {{ calls: number, asks: number, denies: number }} stats
 */

/**
 * @typedef {object} RuleInfo
 * @property {string} id
 * @property {Verdict} verdict
 * @property {string} layer
 * @property {string} desc
 * @property {readonly string[]} tags
 */

/**
 * Result of evaluating a command, the same for a dry run and for an audit entry.
 * @typedef {object} Evaluation
 * @property {RuleInfo} rule The winning rule.
 * @property {readonly { id: string, verdict: Verdict, layer: string }[]} hits Every matching rule, winner first.
 * @property {number} rulesEvaluated
 * @property {{ start: number, end: number } | null} span The part of the command the winner matched.
 */

/**
 * @typedef {object} Explanation
 * @property {Entry} entry
 * @property {Session | null} session
 * @property {Evaluation} evaluation
 * @property {string} blast Plain sentence about what the command can reach, empty when unknown.
 * @property {number} redactions Value-like strings hidden in the stored preview.
 */

/**
 * A decision that can wait (the Needs-you stack).
 * @typedef {object} Need
 * @property {string} id
 * @property {'probation' | 'taint' | 'learn' | 'toolclass' | 'expiring' | 'health'} type
 * @property {string} kicker
 * @property {string} title
 * @property {readonly (readonly [string, string])[]} evidence
 * @property {string} [sample]
 * @property {string} approve
 * @property {string} dismiss
 * @property {string | null} [loosens]
 * @property {Entry} subject The entry the Console shows for this card.
 */

/** @typedef {{ status: 'pass' | 'warn' | 'fail', title: string, detail: string }} Check */

/**
 * @typedef {object} Overview
 * @property {{ allow: number, ask: number, deny: number }} day Decisions in the last 24 h.
 * @property {readonly { key: DecidedBy, count: number }[]} decidedBy Last 24 h.
 * @property {readonly Release[]} releases
 * @property {number} taintedLive
 * @property {number} hookP50Ms
 * @property {readonly Check[]} checks
 */

/**
 * @typedef {object} AuditQuery
 * @property {number} rangeMs
 * @property {string} [q]
 * @property {Record<string, readonly string[]>} [filters] Facet id to the selected values.
 * @property {number} [limit]
 */

/**
 * @typedef {object} AuditResult
 * @property {readonly Entry[]} rows Newest first, at most `limit`.
 * @property {number} total Rows that match, not only the returned ones.
 * @property {Record<string, Record<string, number>>} facets Facet id to value to count; each facet ignores its own selection.
 * @property {readonly { allow: number, ask: number, deny: number }[]} hours The last 24 hours, oldest first.
 */

/**
 * @typedef {object} LaneSession
 * @property {Session} session
 * @property {readonly Pick<Entry, 'id' | 'ts' | 'verdict' | 'outcome' | 'sub' | 'cmd'>[]} ticks
 * @property {readonly { id: string, title: string, from: number, to: number }[]} releases
 * @property {number | null} taintAt
 */

/**
 * @typedef {object} SessionDetail
 * @property {Session} session
 * @property {Release | null} release
 * @property {readonly Entry[]} recent
 * @property {number} fingerprints Secret fingerprints tracked for the session; the values are never stored.
 */

/**
 * @typedef {object} SearchGroup
 * @property {string} key Rule id or session id.
 * @property {RuleInfo | null} rule
 * @property {Session | null} session
 * @property {string} why Sentence that says which words matched.
 * @property {number} count
 * @property {readonly Entry[]} entries A few examples.
 */

/**
 * @typedef {object} SearchResult
 * @property {number} rules
 * @property {number} entries
 * @property {readonly SearchGroup[]} groups
 */

/**
 * Everything the command palette ranks locally.
 * @typedef {object} PaletteData
 * @property {readonly RuleInfo[]} rules
 * @property {readonly Pick<Session, 'id' | 'agent' | 'cwd'>[]} sessions
 * @property {readonly { id: string, cmd: string, verdict: Verdict }[]} recent
 * @property {readonly Pick<Entry, 'cmd' | 'rule' | 'session'>[]} entries Compact recent entries for grouped audit hits.
 * @property {Readonly<Record<string, readonly string[]>>} synonyms
 */

/**
 * @typedef {object} Status
 * @property {string} product Product and version line.
 * @property {boolean} hookOk
 * @property {boolean} armed
 * @property {boolean} factor Whether a possession factor code is asked for.
 * @property {number} graceMs Remaining time of a remembered confirmation.
 * @property {number} idleStopMs Idle time after which the server stops.
 * @property {number} writesToday Writes confirmed in the UI in the last 24 h.
 * @property {number} writeCap Daily cap of UI writes.
 */

/**
 * @typedef {object} WriteResult
 * @property {boolean} ok
 * @property {string} [error] Plain sentence for the user.
 */

export {};
