package uilog

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

// Line is one decoded line of the log.
type Line struct {
	Time      string
	Level     string
	Component string
	Event     string
	Fields    map[string]any
}

// Tail returns the last n lines at or above minLevel, oldest first. A missing
// file is an empty log. A line that does not decode is skipped.
func Tail(cfg Config, path string, n int, minLevel string) ([]Line, error) {
	if n <= 0 {
		n = cfg.TailDefaultLines
	}
	floor, err := ParseLevel(orDefault(minLevel, "debug"))
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path) //nolint:gosec // G304: the path comes from the composition root
	if errors.Is(err, fs.ErrNotExist) {
		return []Line{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("uilog: open: %w", err)
	}
	defer func() { _ = f.Close() }()
	ring, err := scanTail(f, min(n, cfg.TailMaxLines), floor)
	if ring == nil {
		ring = []Line{}
	}
	return ring, err
}

// scanTail keeps the last n lines at or above the floor.
func scanTail(r io.Reader, n int, floor slog.Level) ([]Line, error) {
	var ring []Line
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		l, ok := decode(sc.Bytes())
		if !ok {
			continue
		}
		if lv, err := ParseLevel(l.Level); err != nil || lv < floor {
			continue
		}
		ring = append(ring, l)
		if len(ring) > n {
			ring = ring[1:]
		}
	}
	if err := sc.Err(); err != nil {
		return ring, fmt.Errorf("uilog: read: %w", err)
	}
	return ring, nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func decode(b []byte) (Line, bool) {
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return Line{}, false
	}
	l := Line{Fields: map[string]any{}}
	for k, v := range raw {
		switch k {
		case "time":
			l.Time, _ = v.(string)
		case "level":
			s, _ := v.(string)
			l.Level = strings.ToLower(s)
		case "component":
			l.Component, _ = v.(string)
		case "msg":
			l.Event, _ = v.(string)
		default:
			l.Fields[k] = v
		}
	}
	return l, l.Event != ""
}
