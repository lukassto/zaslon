package window

import (
	"encoding/json"
	"fmt"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/present"
)

// TimeoutMarker is the one line the script prints when its wait is over and
// it turns into the reminder.
const TimeoutMarker = "timeout"

// StartedMarker is the line the script prints once its window is up. The hook
// waits only a short time for it, so a script that cannot show a window (no
// display after wake) hands over to the host prompt at once.
const StartedMarker = "started"

// CancelOutput is what the script prints when the window disappeared.
const CancelOutput = "cancel"

// GuardRun tells the window how to run the guard after a click on the
// suggestion row: the binary, its exact environment and a timeout.
type GuardRun struct {
	Path      string            `json:"path"`
	Env       map[string]string `json:"env"`
	TimeoutMS int               `json:"timeout_ms"`
}

// Style is the look of the window and its behaviour switches: the tokens plus
// a few settings.
type Style struct {
	Tokens         *look.Tokens
	ReturnAnswer   string
	StderrChars    int
	ReminderMax    int
	FirstLineGrace int
	StartWait      int
	ProbeMS        []int
	InputLogMax    int
	Guard          *GuardRun
}

// NewStyle takes the settings from the configuration. guard is nil while
// learning suggestions are off.
func NewStyle(cfg conf.Config, tok *look.Tokens, guard *GuardRun) Style {
	return Style{
		Tokens: tok, ReturnAnswer: cfg.Popup.ReturnAnswer, StderrChars: cfg.Popup.LogStderrChars,
		ReminderMax: cfg.Popup.ReminderMaxMinutes, FirstLineGrace: cfg.Popup.FirstLineGrace, StartWait: cfg.Popup.StartWait,
		ProbeMS: cfg.Diagnostics.ProbeMS, InputLogMax: cfg.Diagnostics.InputLogMax, Guard: guard,
	}
}

// BuildPayload makes the JSON object the script reads. The hook never sets
// the debug fields: only the dry run and tests do.
func BuildPayload(req present.Request, st Style, waitSeconds int, dryRun bool) (map[string]any, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	payload := map[string]any{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decode request: %w", err)
	}
	payload["tokens"] = st.Tokens.Payload()
	payload["return_answer"] = st.ReturnAnswer
	payload["reminder_max_minutes"] = st.ReminderMax
	payload["probe_ms"] = st.ProbeMS
	payload["input_log_max"] = st.InputLogMax
	payload["wait_seconds"] = waitSeconds
	payload["timeout_marker"] = TimeoutMarker
	payload["started_marker"] = StartedMarker
	payload["dry_run"] = dryRun
	if st.Guard != nil {
		payload["learn_run"] = st.Guard
	}
	return payload, nil
}
