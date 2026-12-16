package notify

// ChannelsConfig holds the wire facts of each channel type.
type ChannelsConfig struct {
	Telegram TelegramConfig `yaml:"telegram"`
	Slack    TextLimit      `yaml:"slack"`
	Ntfy     NtfyConfig     `yaml:"ntfy"`
	Webhook  TextLimit      `yaml:"webhook"`
}

// TelegramConfig is the Bot API address and its message limit.
type TelegramConfig struct {
	API      string `yaml:"api"`
	MaxUnits int    `yaml:"max_units"`
}

// TextLimit is the longest message of a channel, in runes.
type TextLimit struct {
	MaxRunes int `yaml:"max_runes"`
}

// NtfyConfig is the message limit and the priority per event kind.
type NtfyConfig struct {
	MaxRunes int            `yaml:"max_runes"`
	Priority map[string]int `yaml:"priority"`
}
