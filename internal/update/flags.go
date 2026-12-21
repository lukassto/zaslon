package update

import (
	"errors"
	"flag"
	"io"
)

// Flags are the parsed command line of `update`.
type Flags struct {
	CheckOnly       bool
	DryRun          bool
	Yes             bool
	Force           bool
	SkipAttestation bool
	// Notes lists what changed in the release and installs nothing.
	Notes   bool
	Version string
	Help    bool
}

// ParseFlags parses args. Unknown flags and stray arguments are ErrUsage
// failures, there is no partial parse.
func ParseFlags(args []string) (Flags, error) {
	var f Flags
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&f.CheckOnly, "check", false, "")
	fs.BoolVar(&f.DryRun, "dry-run", false, "")
	fs.BoolVar(&f.Yes, "yes", false, "")
	fs.BoolVar(&f.Yes, "y", false, "")
	fs.BoolVar(&f.Force, "force", false, "")
	fs.BoolVar(&f.SkipAttestation, "skip-attestation", false, "")
	fs.BoolVar(&f.Notes, "notes", false, "")
	fs.StringVar(&f.Version, "version", "", "")
	fs.BoolVar(&f.Help, "help", false, "")
	fs.BoolVar(&f.Help, "h", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Flags{Help: true}, nil
		}
		return Flags{}, newErr(ErrUsage, "error.usage", "detail", err.Error())
	}
	if fs.NArg() > 0 {
		return Flags{}, newErr(ErrUsage, "error.usage", "detail", "unexpected argument "+fs.Arg(0))
	}
	return f, nil
}
