// Package tokens estimates how many tokens a text costs an agent. It divides
// the number of characters by a configured ratio. The result is an estimate
// from text length, not a tokenizer count, and every output that shows it says
// so.
package tokens

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// DefaultRatio is the characters per token used when the configuration does
// not set one.
const DefaultRatio = 4.0

// Estimator converts text length to estimated tokens.
type Estimator struct {
	CharsPerToken float64
}

// New returns an estimator, or an error for a ratio that is not positive.
func New(ratio float64) (Estimator, error) {
	if ratio <= 0 {
		return Estimator{}, errors.New("chars per token must be positive")
	}
	return Estimator{CharsPerToken: ratio}, nil
}

// Chars counts characters (runes) of b.
func Chars(b []byte) int { return utf8.RuneCount(b) }

// FromChars converts a number of characters to estimated tokens.
func (e Estimator) FromChars(chars float64) float64 { return chars / e.CharsPerToken }

// Note is the sentence every output with tokens carries.
func (e Estimator) Note() string {
	return fmt.Sprintf("Tokens are estimated from text length (characters divided by %g), not counted with a tokenizer.", e.CharsPerToken)
}
