package update

// Constants of the wire formats this package speaks. They are properties of
// the protocols, not tunables: a different value would be a different protocol.
const (
	schemeHTTPS = "https"
	formatTarGz = "tar.gz"
	formatZip   = "zip"
	defaultKey  = "default"
)

// File modes of the files an update creates.
const (
	lockPerm   = 0o600
	stagedPerm = 0o700
)
