module github.com/lukassto/zaslon

go 1.27

toolchain go1.27.5

// A tag v0.1.0 existed for a few minutes before the first real release and the
// Go proxy cached it with a different content. The first release is v0.1.1.
retract v0.1.0

require (
	github.com/BurntSushi/toml v1.6.0
	go.yaml.in/yaml/v3 v3.0.6
	mvdan.cc/sh/v3 v3.15.0
)
