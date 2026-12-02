package spec

import (
	"errors"
	"fmt"
	"strings"
)

// Names is the content of names.yml.
type Names struct {
	Segments         Segments   `yaml:"segments"`
	NeedsCompany     []string   `yaml:"needs_company"`
	Pairs            [][]string `yaml:"pairs"`
	BenignSuffixes   []string   `yaml:"benign_suffixes"`
	PlaceholderWords []string   `yaml:"placeholder_words"`
	PlaceholderParts []string   `yaml:"placeholder_parts"`
	Values           Values     `yaml:"values"`
	Post             PostParams `yaml:"post"`
}

// Segments lists the name segments that mark a credential, by value class.
type Segments struct {
	Token    []string `yaml:"token"`
	Password []string `yaml:"password"`
}

// Values holds the plausibility thresholds for a value next to a credential name.
type Values struct {
	RejectFirst     string        `yaml:"reject_first"`
	PathPrefixes    []string      `yaml:"path_prefixes"`
	HexPrefix       string        `yaml:"hex_prefix"`
	HexMaxLen       int           `yaml:"hex_max_len"`
	PasswordSymbols string        `yaml:"password_symbols"`
	Digits          string        `yaml:"digits"`
	Blanks          string        `yaml:"blanks"`
	Token           TokenValues   `yaml:"token"`
	Password        PasswordValue `yaml:"password"`
}

// TokenValues are the thresholds for values of token-class names.
type TokenValues struct {
	MinLen               int     `yaml:"min_len"`
	StrictMinLen         int     `yaml:"strict_min_len"`
	MinEntropy           float64 `yaml:"min_entropy"`
	NoDigitMinLen        int     `yaml:"no_digit_min_len"`
	NoDigitMinEntropy    float64 `yaml:"no_digit_min_entropy"`
	IdentifierMinLen     int     `yaml:"identifier_min_len"`
	IdentifierMinEntropy float64 `yaml:"identifier_min_entropy"`
}

// PasswordValue are the thresholds for values of password-class names.
type PasswordValue struct {
	MinLen    int `yaml:"min_len"`
	EnvMinLen int `yaml:"env_min_len"`
}

// PostParams are the tables of the candidate checks of the context rules.
type PostParams struct {
	SchemeWords      []string `yaml:"scheme_words"`
	ReferenceFirst   string   `yaml:"reference_first"`
	URLPasswordFirst string   `yaml:"url_password_first"`
	URLPasswordParts []string `yaml:"url_password_parts"`
	CredentialWords  []string `yaml:"credential_words"`
	CookieMarker     string   `yaml:"cookie_marker"`
	MaxNameLead      int      `yaml:"max_name_lead"`
}

// Validate checks every field of n and reports all problems at once.
func (n *Names) Validate() error {
	var p []error
	p = append(p, lowerList("segments.token", n.Segments.Token)...)
	p = append(p, lowerList("segments.password", n.Segments.Password)...)
	p = append(p, lowerList("needs_company", n.NeedsCompany)...)
	p = append(p, lowerList("benign_suffixes", n.BenignSuffixes)...)
	p = append(p, lowerList("placeholder_words", n.PlaceholderWords)...)
	p = append(p, lowerList("placeholder_parts", n.PlaceholderParts)...)
	p = append(p, lowerList("post.scheme_words", n.Post.SchemeWords)...)
	p = append(p, lowerList("post.url_password_parts", n.Post.URLPasswordParts)...)
	p = append(p, lowerList("post.credential_words", n.Post.CredentialWords)...)
	for i, pair := range n.Pairs {
		if len(pair) != 2 {
			p = append(p, fmt.Errorf("pairs[%d] must hold exactly two segments", i))
		}
		p = append(p, lowerList(fmt.Sprintf("pairs[%d]", i), pair)...)
	}
	p = append(p, n.Values.validate()...)
	p = append(p, positive("post.max_name_lead", n.Post.MaxNameLead)...)
	return joinProblems(p)
}

func (v Values) validate() []error {
	var p []error
	p = append(p, positive("values.hex_max_len", v.HexMaxLen)...)
	p = append(p, positive("values.token.min_len", v.Token.MinLen)...)
	p = append(p, positive("values.token.strict_min_len", v.Token.StrictMinLen)...)
	p = append(p, positive("values.token.no_digit_min_len", v.Token.NoDigitMinLen)...)
	p = append(p, positive("values.token.identifier_min_len", v.Token.IdentifierMinLen)...)
	p = append(p, positive("values.password.min_len", v.Password.MinLen)...)
	p = append(p, positive("values.password.env_min_len", v.Password.EnvMinLen)...)
	if v.Digits == "" || v.RejectFirst == "" || len(v.PathPrefixes) == 0 {
		p = append(p, errors.New("values digits, reject_first and path_prefixes must not be empty"))
	}
	return p
}

// lowerList requires non-empty lower case entries, which is how they are compared.
func lowerList(name string, in []string) []error {
	var p []error
	if len(in) == 0 {
		p = append(p, fmt.Errorf("%s must not be empty", name))
	}
	for _, s := range in {
		if s == "" || s != strings.ToLower(s) {
			p = append(p, fmt.Errorf("%s entry %q must be non-empty and lower case", name, s))
		}
	}
	return p
}
