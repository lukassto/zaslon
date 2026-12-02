package canary

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentPlantingKeepsRegistryConsistent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	const workers = 24
	e.store.cfg.Limits.MaxCanaries = workers
	var wg sync.WaitGroup
	ids := make([]string, workers)
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir, Name: fmt.Sprintf("key-%02d", i)})
			if err != nil {
				t.Errorf("worker %d: %v", i, err)
				return
			}
			ids[i] = c.ID
		}()
	}
	wg.Wait()
	list, err := e.store.List()
	if err != nil || len(list) != workers {
		t.Fatalf("%d canaries, %v", len(list), err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			t.Fatalf("duplicate or missing id %q", id)
		}
		seen[id] = true
	}
}

func TestConcurrentPlantingOneNameHasOneWinner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir, Name: "same"}); err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d winners", wins.Load())
	}
	if list, _ := e.store.List(); len(list) != 1 {
		t.Fatalf("%d registered", len(list))
	}
}

func TestConcurrentReadersWhilePlanting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	e.store.cfg.Limits.MaxCanaries = 64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = e.store.Plant(Spec{Kind: "env-bundle", Dir: workDir, Name: fmt.Sprintf("e%d", i)})
		}()
		go func() {
			defer wg.Done()
			if _, err := e.store.Match("nothing to see"); err != nil {
				t.Errorf("reader saw an inconsistent registry: %v", err)
			}
		}()
	}
	wg.Wait()
}
