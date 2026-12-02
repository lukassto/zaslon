package provenance

// Kind says what sort of value a fingerprint stands for.
type Kind string

// The kinds of value that are followed.
const (
	KindURL     Kind = "url"
	KindHost    Kind = "host"
	KindIP      Kind = "ip"
	KindEmail   Kind = "email"
	KindPackage Kind = "package"
	KindCommand Kind = "command"
	KindPath    Kind = "path"
)

// Value is one candidate: a kind and its normalised text. The text never
// leaves this package's callers, only fingerprints are stored.
type Value struct {
	Kind Kind
	Text string
}

// Origin says where a batch of values came from.
type Origin struct {
	// Tool is the name of the tool whose output held the values.
	Tool string
}

// Hit is a value of a call that was copied from untrusted output and is new
// to the user's context. It carries no value text.
type Hit struct {
	Kind Kind
	// Tool is the tool whose output held the value.
	Tool string
	// Seq numbers the recorded outputs of the session, starting at 1.
	Seq int
	// ID is a short fingerprint prefix that ties an audit entry to a stored
	// value without revealing it.
	ID string

	val Value
}
