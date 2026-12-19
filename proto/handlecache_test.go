package proto

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// handleCorpus holds handles and near-handles: the cache must answer exactly as the pattern does.
func handleCorpus() []string {
	return []string{
		"myrepo.2+desk.podman",
		"myrepo.owner-seat+desk.podman",
		"a.1+b.c",
		"",
		"myrepo",
		"myrepo.2+desk",
		"MYREPO.2+desk.podman",
		"myrepo.2+desk.podman\n",
		" myrepo.2+desk.podman",
		strings.Repeat("r", 300) + ".2+desk.podman",
		"myrepo.0+desk.podman",
		"myrepo.2+desk.podman.extra",
	}
}

func TestTheHandleCacheAnswersAsThePatternDoes(t *testing.T) {
	resetHandleCache()
	for pass := range 3 {
		for _, s := range handleCorpus() {
			got, gotOK := ParseHandle(s)
			want, wantOK := parseHandleUncached(s)
			if got != want || gotOK != wantOK {
				t.Errorf("pass %d: ParseHandle(%q) = %+v, %v; the pattern says %+v, %v", pass, s, got, gotOK, want, wantOK)
			}
		}
	}
}

func TestTheHandleCacheIsBounded(t *testing.T) {
	resetHandleCache()
	for i := range 3 * handleCacheMax {
		ParseHandle(fmt.Sprintf("repo.%d+site.podman", i))
		if n := handleCacheLen(); n > handleCacheMax {
			t.Fatalf("after %d distinct handles the cache holds %d entries, over its bound of %d", i+1, n, handleCacheMax)
		}
	}
	if handleCacheLen() == 0 {
		t.Fatalf("a cache that keeps nothing is no cache")
	}
}

func TestTheHandleCacheKeepsNoLongKey(t *testing.T) {
	resetHandleCache()
	ParseHandle(strings.Repeat("r", maxUserID+1) + ".2+desk.podman")
	if n := handleCacheLen(); n != 0 {
		t.Fatalf("a string longer than a user id was kept: %d entries", n)
	}
}

func TestTheHandleCacheIsSafeUnderConcurrency(t *testing.T) {
	resetHandleCache()
	var wg sync.WaitGroup
	for w := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 2000 {
				s := fmt.Sprintf("repo.%d+site.podman", (i*7+w)%5000)
				got, ok := ParseHandle(s)
				want, wantOK := parseHandleUncached(s)
				if got != want || ok != wantOK {
					t.Errorf("ParseHandle(%q) = %+v, %v; want %+v, %v", s, got, ok, want, wantOK)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func BenchmarkParseHandleRepeated(b *testing.B) {
	resetHandleCache()
	ids := make([]string, 64)
	for i := range ids {
		ids[i] = fmt.Sprintf("myrepo.%d+desk.podman", i+1)
	}
	b.ResetTimer()
	for i := range b.N {
		ParseHandle(ids[i%len(ids)])
	}
}

func BenchmarkParseHandleUncached(b *testing.B) {
	ids := make([]string, 64)
	for i := range ids {
		ids[i] = fmt.Sprintf("myrepo.%d+desk.podman", i+1)
	}
	b.ResetTimer()
	for i := range b.N {
		parseHandleUncached(ids[i%len(ids)])
	}
}
