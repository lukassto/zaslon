package config

// CheckFile reports whether data is a config file this build loads: valid YAML
// with known keys and valid values, in a format version it reads. It never
// writes, so `zaslon migrate` can test its output before it replaces a file.
func CheckFile(path string, data []byte) error {
	base, err := Defaults()
	if err != nil {
		return err
	}
	_, _, err = parseFile(data, base, path, false)
	return err
}
