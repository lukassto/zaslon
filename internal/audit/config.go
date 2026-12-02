package audit

import (
	"io/fs"
	"time"
)

// Config is the typed form of data/audit.yaml. Callers may start from
// [DefaultConfig], change fields and pass it to [New].
type Config struct {
	Limits struct {
		MaxField         int `yaml:"max_field"`
		MaxPreview       int `yaml:"max_preview"`
		MaxLine          int `yaml:"max_line"`
		TailWindow       int `yaml:"tail_window"`
		SessionHashBytes int `yaml:"session_hash_bytes"`
	} `yaml:"limits"`
	Genesis struct {
		Fill   string `yaml:"fill"`
		Length int    `yaml:"length"`
	} `yaml:"genesis"`
	TimeLayout string `yaml:"time_layout"`
	Files      struct {
		DefaultName string      `yaml:"default_name"`
		LockSuffix  string      `yaml:"lock_suffix"`
		NewSuffix   string      `yaml:"new_suffix"`
		DirMode     fs.FileMode `yaml:"dir_mode"`
		FileMode    fs.FileMode `yaml:"file_mode"`
	} `yaml:"files"`
	Env struct {
		FileVar string `yaml:"file_var"`
	} `yaml:"env"`
	Locks struct {
		Wait         time.Duration `yaml:"wait"`
		BackoffStart time.Duration `yaml:"backoff_start"`
		BackoffMax   time.Duration `yaml:"backoff_max"`
		StaleAfter   time.Duration `yaml:"stale_after"`
		Poll         time.Duration `yaml:"poll"`
	} `yaml:"locks"`
	Rotation struct {
		MaxBytes      int64  `yaml:"max_bytes"`
		Event         string `yaml:"event"`
		Reason        string `yaml:"reason"`
		StampLayout   string `yaml:"stamp_layout"`
		MaxCollisions int    `yaml:"max_collisions"`
	} `yaml:"rotation"`
}

// GenesisValue is the "prev" of the first entry of a chain.
func (c Config) GenesisValue() string {
	return stringsRepeat(c.Genesis.Fill, c.Genesis.Length)
}
