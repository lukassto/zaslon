package uiapi

// Latency is the hook latency from the diagnostic log.
type Latency struct {
	Samples int            `json:"samples"`
	P50Ms   *float64       `json:"p50_ms"`
	P95Ms   *float64       `json:"p95_ms"`
	Series  []LatencyPoint `json:"series"`
}

// LatencyPoint is one bucket of the latency series.
type LatencyPoint struct {
	Time    string   `json:"time"`
	P50Ms   *float64 `json:"p50_ms"`
	P95Ms   *float64 `json:"p95_ms"`
	Samples int      `json:"samples"`
}

// ChainReport is the result of verifying the log itself.
type ChainReport struct {
	OK      *bool  `json:"ok"`
	Entries int    `json:"entries"`
	Problem string `json:"problem"`
}

// Health is the health page.
type Health struct {
	Checks        []Check      `json:"checks"`
	Summary       CheckSummary `json:"summary"`
	Latency       Latency      `json:"latency"`
	Version       string       `json:"version"`
	ZaslonVersion string       `json:"zaslon_version"`
	Index         IndexStatus  `json:"index"`
	Chain         ChainReport  `json:"chain"`
}

// LogLine is one line of the diagnostic log.
type LogLine struct {
	Time      string         `json:"time"`
	Level     string         `json:"level"`
	Component string         `json:"component"`
	Event     string         `json:"event"`
	Fields    map[string]any `json:"fields"`
}

// LogTail is the tail of the diagnostic log.
type LogTail struct {
	Lines []LogLine `json:"lines"`
	Path  string    `json:"path"`
}

// Theme is the look of the dashboard.
type Theme struct {
	Preset  string      `json:"preset,omitempty"`
	Mode    string      `json:"mode,omitempty"`
	Density string      `json:"density,omitempty"`
	Motion  string      `json:"motion,omitempty"`
	Tokens  *ModeTokens `json:"tokens,omitempty"`
	AppName string      `json:"app_name,omitempty"`
}
