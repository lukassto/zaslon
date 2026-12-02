package settings

// The functions below keep the package level API that other packages and
// tests use. They run on the embedded configuration. Code that wants another
// configuration or an injected file system uses [Config] and [Manager].

// Group returns the matcher group that Install registers for a hook
// subcommand ("pre" or "post").
func Group(opts Options, arg string) any {
	c := MustDefaults()
	return c.Group(opts, arg)
}

// CommandLine builds the command string for a hook: the absolute binary path
// (quoted for the shell if it needs it), "hook" and the subcommand.
func CommandLine(binary, arg string) string {
	c := MustDefaults()
	return c.CommandLine(binary, arg)
}

// ParseOwn recognises a Zaslon hook command, see [Config.ParseOwn].
func ParseOwn(command string, args []string) (binary, arg string, ok bool) {
	c := MustDefaults()
	return c.ParseOwn(command, args)
}

// Install registers the pre and post hooks in a settings document, see
// [Config.Install].
func Install(data []byte, opts Options) ([]byte, error) {
	c := MustDefaults()
	return c.Install(data, opts)
}

// Uninstall removes every Zaslon hook entry from a settings document, see
// [Config.Uninstall].
func Uninstall(data []byte) ([]byte, error) {
	c := MustDefaults()
	return c.Uninstall(data)
}

// Inspect reads the hook related parts of a settings document, see
// [Config.Inspect].
func Inspect(data []byte) (Summary, error) {
	c := MustDefaults()
	return c.Inspect(data)
}

// Analyze works out which Zaslon hooks the host runs, see [Config.Analyze].
func Analyze(sources []Source) Analysis {
	c := MustDefaults()
	return c.Analyze(sources)
}
