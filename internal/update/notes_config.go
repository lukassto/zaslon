package update

import "errors"

// Notes tells how release notes are read and shown.
type Notes struct {
	// NewSections and FixedSections are the headings that count as new things
	// and as fixes.
	NewSections   []string `yaml:"new_sections"`
	FixedSections []string `yaml:"fixed_sections"`
	// EntryIndent is the indent of an entry in the `--notes` list.
	EntryIndent string `yaml:"entry_indent"`
	// Acronyms are scope names that show in capitals, compared in lower case.
	Acronyms []string `yaml:"acronyms"`
	// DefaultWidth is used when the terminal width is not known.
	DefaultWidth int `yaml:"default_width"`
	// Ellipsis marks the end of a line that was cut to the width.
	Ellipsis string `yaml:"ellipsis"`
}

func (n Notes) validate() error {
	var errs []error
	if len(n.NewSections) == 0 || len(n.FixedSections) == 0 {
		errs = append(errs, errors.New("notes needs new_sections and fixed_sections"))
	}
	if n.DefaultWidth <= 0 || n.Ellipsis == "" {
		errs = append(errs, errors.New("notes needs a positive default_width and an ellipsis"))
	}
	return errors.Join(errs...)
}
