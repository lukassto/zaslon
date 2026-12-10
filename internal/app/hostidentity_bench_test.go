package app

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/mcphost"
)

// syntheticUserFile builds a per-user file of about size bytes: a long history
// and many project entries around a few server tables, like a host file that
// has been used for a long time.
func syntheticUserFile(size int) string {
	var b strings.Builder
	b.WriteString(`{"numStartups":1,"mcpServers":{"gh":{"command":"npx","args":["-y","gh-mcp"],"env":{"T":"${T}"}}},"projects":{`)
	for i := 0; b.Len() < size; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `"/work/p%d":{"allowedTools":[],"history":[%s],"mcpServers":{"s%d":{"command":"c","args":["a","b"]}}}`,
			i, strings.TrimSuffix(strings.Repeat(`{"display":"some prompt text that is typical for a history entry","pastedContents":{}},`, 40), ","), i)
	}
	b.WriteString(`}}`)
	return b.String()
}

// BenchmarkHostResolverMiss8MiB is the miss path on a synthetic file at the
// default size cap. Results go into the pull request (R7.4).
func BenchmarkHostResolverMiss8MiB(b *testing.B) {
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		b.Fatal(err)
	}
	text := syntheticUserFile(lim.MaxConfigBytes - 4096)
	h := newHostFS()
	h.put(hostCfg, text)
	r := NewHostResolver(h, cachePathT, hostKey, lim)
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for range b.N {
		h.put(hostCfg, text) // a new token each round: always a miss
		if _, err := r.Lookup(f, "/work/p3"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkHostResolverMissRealFile measures the miss path on a real host file
// named by ZASLON_BENCH_HOST_CONFIG. The file is read and never printed.
func BenchmarkHostResolverMissRealFile(b *testing.B) {
	path := os.Getenv("ZASLON_BENCH_HOST_CONFIG")
	if path == "" {
		b.Skip("ZASLON_BENCH_HOST_CONFIG is not set")
	}
	data, err := os.ReadFile(path) //nolint:gosec // the benchmark reads the file the caller names
	if err != nil {
		b.Fatal(err)
	}
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		b.Fatal(err)
	}
	h := newHostFS()
	h.put(hostCfg, string(data))
	r := NewHostResolver(h, cachePathT, hostKey, lim)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		h.put(hostCfg, string(data))
		if _, err := r.Lookup(HostFile{Path: hostCfg, Kind: mcphost.FileUser}, "/work/p3"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkHostResolverHit is the cache hit: a stat, a read of the small cache
// file and its decode.
func BenchmarkHostResolverHit(b *testing.B) {
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		b.Fatal(err)
	}
	h := newHostFS()
	h.put(hostCfg, syntheticUserFile(1<<20))
	r := NewHostResolver(h, cachePathT, hostKey, lim)
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	if _, err := r.Lookup(f, "/work/p3"); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := r.Lookup(f, "/work/p3"); err != nil {
			b.Fatal(err)
		}
	}
}
