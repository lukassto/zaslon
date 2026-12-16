package uiapi

// ViewColumn is a column of a view.
type ViewColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// View is a read-only view of the index.
type View struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Columns     []ViewColumn `json:"columns"`
}

// QueryViews lists the views and the limits.
type QueryViews struct {
	Views     []View `json:"views"`
	MaxRows   int    `json:"max_rows"`
	TimeoutMs int    `json:"timeout_ms"`
}

// QueryRequest is one statement.
type QueryRequest struct {
	SQL   string `json:"sql"`
	Limit int    `json:"limit,omitempty"`
}

// QueryResult is the rows of a statement.
type QueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
	ElapsedMs int      `json:"elapsed_ms"`
}

// Check is one line of the doctor report.
type Check struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
	// Fix is the command to run, alone, so that it can be copied as it is. It is
	// empty when the fix is no command of Zaslon.
	Fix string `json:"fix"`
	// FixNote is the fix as a sentence in the language of the request.
	FixNote string `json:"fix_note"`
}

// CheckSummary counts the checks by status.
type CheckSummary struct {
	OK   int `json:"ok"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
}
