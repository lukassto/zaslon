package update

// Companion returns the configuration for a second binary of the same release,
// such as the dashboard server. The release, the signature, the checksums and
// the attestation are the same, only the archive and the binary have the name
// of the project. The companion has no doctor, so the check after the
// installation is off, and it answers --version.
func (c Config) Companion(project string) Config {
	c.Assets.Project, c.Assets.BinaryName = project, project
	c.PostInstall.Enabled = false
	c.VersionCheck.Args = []string{"--version"}
	return c
}
