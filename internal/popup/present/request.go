package present

import "github.com/lukassto/zaslon/internal/popup/hosts"

// Answer kinds. They are the values the window script and last-run.json see.
const (
	KindDeny         = "deny"
	KindAllowOnce    = "allow_once"
	KindAllowWindow  = "allow_window"
	KindAllowProject = "allow_project"
)

// Button is one answer of the window. The first one is Deny.
type Button struct {
	Label    string   `json:"label"`
	Sublabel string   `json:"sublabel"`
	Kind     string   `json:"kind"`
	Minutes  *int     `json:"minutes"`
	Hint     string   `json:"hint"`
	Keys     []string `json:"keys"`
}

// LearnRow is the calm row under the buttons: a suggestion to remember what
// the person keeps allowing. Every string is resolved already.
type LearnRow struct {
	ID               string            `json:"id"`
	Text             string            `json:"text"`
	Where            string            `json:"where"`
	WhereFull        string            `json:"where_full"`
	Remember         string            `json:"remember"`
	Dismiss          string            `json:"dismiss"`
	HintRemember     string            `json:"hint_remember"`
	HintDismiss      string            `json:"hint_dismiss"`
	DismissedNote    string            `json:"dismissed_note"`
	ErrorNote        string            `json:"error_note"`
	DismissErrorNote string            `json:"dismiss_error_note"`
	Errors           map[string]string `json:"errors"`
}

// Request is everything a runner shows, top to bottom.
type Request struct {
	Brand         string      `json:"brand"`
	Chip          string      `json:"chip"`
	Tag           string      `json:"tag"`
	Project       string      `json:"project"`
	PathParent    string      `json:"path_parent"`
	PathName      string      `json:"path_name"`
	PathFull      string      `json:"path_full"`
	Branch        string      `json:"branch"`
	Ellipsis      string      `json:"ellipsis"`
	Sentence      string      `json:"sentence"`
	Checks        []string    `json:"checks"`
	Body          string      `json:"body"`
	BodyStrong    string      `json:"body_strong"`
	MoreLines     string      `json:"more_lines"`
	MoreLine      string      `json:"more_line"`
	ReasonLabel   string      `json:"reason_label"`
	Reason        string      `json:"reason"`
	ReasonGiven   bool        `json:"reason_given"`
	WindowsLine   *string     `json:"windows_line"`
	Buttons       []Button    `json:"buttons"`
	Refusal       *string     `json:"refusal"`
	FooterTimeout string      `json:"footer_timeout"`
	FooterFixed   string      `json:"footer_fixed"`
	Countdown     string      `json:"countdown"`
	Reminder      bool        `json:"reminder"`
	FooterClick   string      `json:"footer_click_first"`
	ReminderTitle string      `json:"reminder_title"`
	ReminderText  string      `json:"reminder_text"`
	CloseLabel    string      `json:"close_label"`
	CloseKeys     []string    `json:"close_keys"`
	OpenLabel     string      `json:"open_label"`
	OpenHint      string      `json:"open_hint"`
	OpenKeys      []string    `json:"open_keys"`
	Open          *hosts.Open `json:"open_action"`
	EventFile     string      `json:"event_file"`
	CallEventFile string      `json:"call_event_file"`
	EventSince    float64     `json:"event_since"`
	StackDX       float64     `json:"stack_dx"`
	StackDY       float64     `json:"stack_dy"`
	SlotFile      string      `json:"slot_file"`
	Learn         *LearnRow   `json:"learn"`
	Review        *Review     `json:"review"`
}

// OpenWindow is an open time permission, for the "Time permissions here" line.
type OpenWindow struct {
	Project     bool
	Tool, Shape string
	MinutesLeft int
}

// Run is a piece of text of the review box and whether it is set in semibold.
type Run struct {
	Text   string `json:"text"`
	Strong bool   `json:"strong"`
	// Sep marks the text the popup itself puts between two steps of the summary,
	// which is not part of the command and so is never checked for look-alike letters.
	Sep bool `json:"sep"`
}

// ReviewLine is one line of the command, exactly as written. Shown says that
// the folded box keeps it; the open box shows every line.
type ReviewLine struct {
	Runs  []Run `json:"runs"`
	Shown bool  `json:"shown"`
}

// Review is the summary view of a long command: a header that says what the
// command does, and its lines with the ones that matter marked. A request
// without one shows the command as a plain box.
type Review struct {
	Header    []Run        `json:"header"`
	Lines     []ReviewLine `json:"lines"`
	Expanded  bool         `json:"expanded"`
	Highlight bool         `json:"highlight"`
	// Folds are the texts of the lines that are left out, and ShowAll and
	// ShowLess the two ways to switch views. ShowAll is empty when nothing is
	// left out.
	FoldOne  string `json:"fold_one"`
	FoldMany string `json:"fold_many"`
	ShowAll  string `json:"show_all"`
	ShowLess string `json:"show_less"`
}
