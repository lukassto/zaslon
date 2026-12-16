package notify

import "time"

// DurationRange is an inclusive bound of a duration.
type DurationRange struct {
	Min time.Duration `yaml:"min"`
	Max time.Duration `yaml:"max"`
}

// Contains reports whether v is inside the bound.
func (r DurationRange) Contains(v time.Duration) bool { return v >= r.Min && v <= r.Max }

// IntRange is an inclusive bound of a count.
type IntRange struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

// Contains reports whether v is inside the bound.
func (r IntRange) Contains(v int) bool { return v >= r.Min && v <= r.Max }

// FieldSet lists the settings fields a channel type needs and may have.
type FieldSet struct {
	Required []string `yaml:"required"`
	Optional []string `yaml:"optional"`
}
