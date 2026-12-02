package spec

// Commands is the content of commands.yml.
type Commands struct {
	Commands []Command `yaml:"commands"`
}

// Command is one command table entry: the names it answers to and its rules,
// tried in order.
type Command struct {
	Names    []string      `yaml:"names"`
	Category string        `yaml:"category"`
	Rule     string        `yaml:"rule"`
	Rules    []CommandRule `yaml:"rules"`
}

// CommandRule is one verdict of a command. A nil When always holds.
type CommandRule struct {
	When     *Cond  `yaml:"when"`
	Verdict  string `yaml:"verdict"`
	Rule     string `yaml:"rule"`
	Category string `yaml:"category"`
	Why      string `yaml:"why"`
}

// Verdicts of a command rule.
const (
	VerdictMatch = "match"
	VerdictAllow = "allow"
)

// Cond is a condition on a parsed argument list. Exactly one field is set.
type Cond struct {
	All                []Cond   `yaml:"all"`
	Any                []Cond   `yaml:"any"`
	Not                *Cond    `yaml:"not"`
	Seq                []string `yaml:"seq"`
	Words              []string `yaml:"words"`
	Flags              []string `yaml:"flags"`
	Contains           []string `yaml:"contains"`
	Format             []string `yaml:"format"`
	WordCount          *int     `yaml:"word_count"`
	WordsOver          *int     `yaml:"words_over"`
	ArgCount           *int     `yaml:"arg_count"`
	WordContains       string   `yaml:"word_contains"`
	WordLacks          string   `yaml:"word_lacks"`
	WordLettersWith    string   `yaml:"word_letters_with"`
	WordCredentialName bool     `yaml:"word_credential_name"`
	FirstWord          []string `yaml:"first_word"`
}
