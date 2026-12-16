CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS events (
  seq INTEGER PRIMARY KEY,
  ts TEXT NOT NULL,
  t_ms INTEGER NOT NULL,
  day TEXT NOT NULL,
  session TEXT NOT NULL,
  event TEXT NOT NULL,
  tool TEXT NOT NULL,
  verdict TEXT NOT NULL,
  rule TEXT NOT NULL,
  monitored INTEGER NOT NULL,
  reason TEXT NOT NULL,
  input_sha256 TEXT NOT NULL,
  preview TEXT NOT NULL,
  shape TEXT NOT NULL,
  host TEXT NOT NULL,
  project TEXT NOT NULL,
  tainted INTEGER NOT NULL,
  approval TEXT NOT NULL,
  confirmed_by TEXT NOT NULL,
  tool_use TEXT NOT NULL,
  hash TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS events_t ON events (t_ms);
CREATE INDEX IF NOT EXISTS events_session ON events (session, seq);
CREATE INDEX IF NOT EXISTS events_tool_use ON events (tool_use);
CREATE INDEX IF NOT EXISTS events_rule ON events (rule);
CREATE INDEX IF NOT EXISTS events_project ON events (project, seq) WHERE project <> '';
CREATE INDEX IF NOT EXISTS events_approval ON events (approval) WHERE approval <> '';
CREATE VIRTUAL TABLE IF NOT EXISTS events_fts USING fts5 (preview, shape, rule, tool, project, content = 'events', content_rowid = 'seq');

-- Views for the Query page. A call is a pre entry: the guard judged one tool call.
CREATE VIEW IF NOT EXISTS calls AS
  SELECT seq, ts, day, session, tool, verdict, rule, monitored, reason, shape, preview, project, host, tainted, approval, tool_use
  FROM events WHERE event = 'pre';
CREATE VIEW IF NOT EXISTS decisions AS
  SELECT day, verdict, count(*) AS calls, sum(monitored) AS monitored, sum(tainted) AS tainted
  FROM events WHERE event = 'pre' GROUP BY day, verdict;
CREATE VIEW IF NOT EXISTS rules AS
  SELECT rule, verdict, count(*) AS calls, min(ts) AS first_seen, max(ts) AS last_seen, count(DISTINCT session) AS sessions
  FROM events WHERE event = 'pre' AND rule <> '' GROUP BY rule, verdict;
CREATE VIEW IF NOT EXISTS approvals AS
  SELECT seq, ts, session, tool, rule, approval, project, shape
  FROM events WHERE event = 'pre' AND approval <> '' AND reason NOT LIKE 'release.%';
CREATE VIEW IF NOT EXISTS releases AS
  SELECT seq, ts, session, event, reason, confirmed_by, project
  FROM events WHERE reason LIKE 'release.%';
CREATE VIEW IF NOT EXISTS sessions AS
  SELECT session, min(ts) AS first_seen, max(ts) AS last_seen, count(*) AS calls,
         sum(verdict = 'allow') AS allow, sum(verdict = 'ask') AS ask, sum(verdict = 'deny') AS deny, max(tainted) AS tainted,
         coalesce(group_concat(DISTINCT CASE WHEN project <> '' THEN project END), '') AS projects
  FROM events WHERE event = 'pre' AND session <> '' GROUP BY session;
CREATE VIEW IF NOT EXISTS projects AS
  SELECT project, count(*) AS calls, sum(verdict = 'allow') AS allow, sum(verdict = 'ask') AS ask, sum(verdict = 'deny') AS deny,
         count(DISTINCT session) AS sessions, min(ts) AS first_seen, max(ts) AS last_seen
  FROM events WHERE event = 'pre' AND project <> '' GROUP BY project;
CREATE VIEW IF NOT EXISTS learn AS
  SELECT seq, ts, event, tool, shape, project, confirmed_by
  FROM events WHERE event IN ('learn_apply', 'learn_dismiss');
CREATE VIEW IF NOT EXISTS probation AS
  SELECT l.seq AS applied_seq, l.ts AS applied_at, l.shape, l.project, count(c.seq) AS runs_since
  FROM events l LEFT JOIN events c ON c.event = 'pre' AND c.shape = l.shape AND c.project = l.project AND c.seq > l.seq AND c.approval <> ''
  WHERE l.event = 'learn_apply' GROUP BY l.seq;
