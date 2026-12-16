package uilog

import (
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// ParseLevel maps a configured level name to a slog level.
func ParseLevel(name string) (slog.Level, error) {
	switch strings.ToLower(name) {
	case "error":
		return slog.LevelError, nil
	case "warn":
		return slog.LevelWarn, nil
	case "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	}
	return 0, fmt.Errorf("uilog: unknown level %q", name)
}

var eventName = regexp.MustCompile(`^[a-z0-9_.]{1,64}$`)

// Logger writes allow-listed fields only.
type Logger struct {
	log     *slog.Logger
	cfg     Config
	level   *slog.LevelVar
	rotator *Rotator
}

// F is one field of a log line.
type F struct {
	Key   string
	Value any
}

// New opens the log file at path.
func New(cfg Config, path, component string, level slog.Level) (*Logger, error) {
	rot, err := NewRotator(path, cfg)
	if err != nil {
		return nil, err
	}
	lv := &slog.LevelVar{}
	lv.Set(level)
	h := slog.NewJSONHandler(rot, &slog.HandlerOptions{Level: lv})
	return &Logger{log: slog.New(h).With("component", component), cfg: cfg, level: lv, rotator: rot}, nil
}

// SetLevel changes the level at run time.
func (l *Logger) SetLevel(level slog.Level) { l.level.Set(level) }

// Close closes the file.
func (l *Logger) Close() error { return l.rotator.Close() }

// Log writes one line. The event must be a short identifier. A field whose
// name is not on the allow-list is dropped, and a string value is cut.
func (l *Logger) Log(level slog.Level, event string, fields ...F) {
	if l == nil || !eventName.MatchString(event) {
		return
	}
	attrs := make([]any, 0, len(fields)*2)
	for _, f := range fields {
		if !slices.Contains(l.cfg.AllowedFields, f.Key) {
			continue
		}
		attrs = append(attrs, f.Key, l.value(f.Value))
	}
	// The level methods keep the context out of sight: a log line has none.
	switch {
	case level >= slog.LevelError:
		l.log.Error(event, attrs...)
	case level >= slog.LevelWarn:
		l.log.Warn(event, attrs...)
	case level >= slog.LevelInfo:
		l.log.Info(event, attrs...)
	default:
		l.log.Debug(event, attrs...)
	}
}

func (l *Logger) value(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	if len(s) > l.cfg.ValueMaxBytes {
		s = s[:l.cfg.ValueMaxBytes]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}
