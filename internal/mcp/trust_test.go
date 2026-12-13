package mcp

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func newMemFS() *memFS { return &memFS{files: map[string][]byte{}} }

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func trustStore(t *testing.T, m *memFS) *TrustStore {
	t.Helper()
	return OpenTrust(m, "/state/mcp-trust.json", catalog(t).Limits, func() time.Time { return t0 })
}

func rec(server, scope, digest string, classes ...string) TrustRecord {
	return TrustRecord{
		Server:   server,
		Identity: TrustIdentity{Kind: IdentityKindConfig, Scope: scope, Source: "/home/u/.claude.json", Digest: digest, Summary: "npx srv"},
		Classes:  classes, Via: ActorTTY,
	}
}

func TestTrustGrantExtendRevokePrune(t *testing.T) {
	s := trustStore(t, newMemFS())
	r1, action, err := s.Grant(rec("gh", "user", "aaaaaaaaaaaa", "write", "read", "read"), 24*time.Hour)
	if err != nil || action != ActionGrant || r1.State != StateActive || !strings.HasPrefix(r1.ID, "t-") || len(r1.ID) != 10 {
		t.Fatalf("grant: %+v %s %v", r1, action, err)
	}
	if got := strings.Join(r1.Classes, ","); got != "read,write" {
		t.Errorf("classes %s", got)
	}
	r2, action, err := s.Grant(rec("gh", "user", "aaaaaaaaaaaa", "read"), 48*time.Hour)
	if err != nil || action != ActionExtend || r2.ID == r1.ID {
		t.Fatalf("extend: %+v %s %v", r2, action, err)
	}
	if f, _ := s.Load(); len(f.Records) != 1 {
		t.Fatalf("a record of the same server and scope must be replaced: %d", len(f.Records))
	}
	if _, action, _ := s.Grant(rec("gh", "user", "bbbbbbbbbbbb", "read"), time.Hour); action != ActionGrant {
		t.Errorf("a new digest is a new grant, got %s", action)
	}
	if _, _, err := s.Grant(rec("db", "project", "cccccccccccc", "read"), time.Hour); err != nil {
		t.Fatal(err)
	}
	gone, err := s.Revoke("gh")
	if err != nil || len(gone) != 1 {
		t.Fatalf("revoke by server: %v %v", gone, err)
	}
	if again, _ := s.Revoke("gh"); len(again) != 0 {
		t.Error("a revoked record is not revoked twice")
	}
	pruned, err := s.Prune()
	if err != nil || len(pruned) != 1 || pruned[0].Server != "gh" {
		t.Fatalf("prune: %v %v", pruned, err)
	}
	f, _ := s.Load()
	if len(f.Records) != 1 || f.Records[0].Server != "db" {
		t.Errorf("left %+v", f.Records)
	}
}

func TestTrustSuspendOnce(t *testing.T) {
	s := trustStore(t, newMemFS())
	r, _, _ := s.Grant(rec("gh", "user", "aaaaaaaaaaaa", "read"), time.Hour)
	got, done, err := s.Suspend(r.ID, StateSuspended, "bbbbbbbb")
	if err != nil || !done || got.State != StateSuspended || got.Seen != "bbbbbbbb" {
		t.Fatalf("%+v %v %v", got, done, err)
	}
	if _, done, _ := s.Suspend(r.ID, StateSuspended, "cccccccc"); done {
		t.Error("a second suspend must report nothing done, so the audit entry is written once")
	}
}

func TestTrustLoadFailsClosed(t *testing.T) {
	good := `{"version":1,"records":[{"id":"t-00000001","server":"gh","identity":{"kind":"config","scope":"user","source":"/f","digest":"d","summary":"s"},"classes":["read"],"granted":"2026-12-01T10:00:00Z","expires":"2026-12-02T10:00:00Z","via":"tty","state":"active"}]}`
	cases := map[string]string{
		"not json":         "{",
		"other version":    strings.Replace(good, `"version":1`, `"version":2`, 1),
		"danger class":     strings.Replace(good, `["read"]`, `["danger"]`, 1),
		"bad id":           strings.Replace(good, "t-00000001", "x", 1),
		"bad state":        strings.Replace(good, `"active"`, `"on"`, 1),
		"empty digest":     strings.Replace(good, `"digest":"d"`, `"digest":""`, 1),
		"other kind":       strings.Replace(good, `"kind":"config"`, `"kind":"plugin"`, 1),
		"duplicate ids":    strings.Replace(good, `"records":[`, `"records":[`+strings.TrimSuffix(strings.SplitN(good, `"records":[`, 2)[1], "]}")+",", 1),
		"too large":        good + strings.Repeat(" ", catalog(t).Limits.MaxTrustFileBytes),
		"null record list": `{"version":1,"records":null}`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMemFS()
			m.files["/state/mcp-trust.json"] = []byte(data)
			_, err := trustStore(t, m).Load()
			if name == "null record list" {
				if err != nil {
					t.Errorf("a null list is an empty store: %v", err)
				}
				return
			}
			if err == nil {
				t.Error("must not load")
			}
		})
	}
	m := newMemFS()
	m.files["/state/mcp-trust.json"] = []byte(good)
	if f, err := trustStore(t, m).Load(); err != nil || len(f.Records) != 1 {
		t.Fatalf("the good file must load: %v", err)
	}
	if f, err := trustStore(t, newMemFS()).Load(); err != nil || len(f.Records) != 0 {
		t.Errorf("a missing file is an empty store: %v", err)
	}
}

func TestTrustDamagedFileIsNeverOverwritten(t *testing.T) {
	m := newMemFS()
	m.files["/state/mcp-trust.json"] = []byte("{")
	s := trustStore(t, m)
	if _, _, err := s.Grant(rec("gh", "user", "aaaaaaaaaaaa", "read"), time.Hour); err == nil {
		t.Fatal("grant must fail on a damaged file")
	}
	if string(m.files["/state/mcp-trust.json"]) != "{" {
		t.Error("the damaged file was overwritten")
	}
}

type mutex struct{ mu sync.Mutex }

func (m *mutex) Lock(string) (func(), error) { m.mu.Lock(); return m.mu.Unlock, nil }

func TestTrustConcurrentGrantsLoseNothing(t *testing.T) {
	m := newMemFS()
	s := trustStore(t, m).WithLocker(&mutex{})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := "srv" + string(rune('a'+i))
			if _, _, err := s.Grant(rec(name, "user", "dddddddddddd", "read"), time.Hour); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if f, err := s.Load(); err != nil || len(f.Records) != 20 {
		t.Errorf("records %d, err %v", len(f.Records), err)
	}
}

func TestTrustKey(t *testing.T) {
	m := newMemFS()
	if _, err := LoadTrustKey(m, "/k", 16); !errors.Is(err, ErrNoTrustKey) {
		t.Fatalf("missing: %v", err)
	}
	k1, err := EnsureTrustKey(m, "/k", 16)
	if err != nil || len(k1) < 16 {
		t.Fatal(err)
	}
	k2, err := EnsureTrustKey(m, "/k", 16)
	if err != nil || string(k1) != string(k2) {
		t.Errorf("a second call must read the same key: %v", err)
	}
	for name, data := range map[string]string{"short": "abcd\n", "not hex": strings.Repeat("zz", 32)} {
		m.files["/k"] = []byte(data)
		if _, err := LoadTrustKey(m, "/k", 16); err == nil || errors.Is(err, ErrNoTrustKey) {
			t.Errorf("%s: want a damaged key error, got %v", name, err)
		}
		if _, err := EnsureTrustKey(m, "/k", 16); err == nil {
			t.Errorf("%s: a damaged key must not be replaced", name)
		}
	}
}

func FuzzParseTrust(f *testing.F) {
	f.Add([]byte(`{"version":1,"records":[]}`))
	f.Add([]byte(`{"version":1,"records":[{"id":"t-00000001","server":"a","identity":{"kind":"config","digest":"d"},"classes":["read"],"state":"active"}]}`))
	f.Add([]byte(`{"version":1,"records":[null]}`))
	f.Add([]byte(`[`))
	lim := Limits{MaxTrustFileBytes: 1 << 16, MaxTrustRecords: 8}
	f.Fuzz(func(t *testing.T, data []byte) {
		tf, err := ParseTrust(data, lim)
		if err == nil && (tf.Version != trustFormat || len(tf.Records) > lim.MaxTrustRecords) {
			t.Fatalf("accepted %+v", tf)
		}
	})
}
