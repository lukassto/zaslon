package uiapi

// NotifyDigest is the weekly digest of one channel. It is off unless Enabled is
// set. Weekday is mon to sun and Hour the local hour, 0 to 23.
type NotifyDigest struct {
	Enabled bool   `json:"enabled"`
	Weekday string `json:"weekday"`
	Hour    int    `json:"hour"`
}
