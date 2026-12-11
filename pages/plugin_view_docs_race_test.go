package pages

import (
	"fmt"
	"sync"
	"testing"

	"example.com/garnish/app/tickets"
)

// TestResolveKindDoc_ConcurrentParsesShareRegistrySafely pins that parses
// against the one shared view registry are serialised: every goroutine
// parses a root type the catalog lacks, so every parse registers one.
func TestResolveKindDoc_ConcurrentParsesShareRegistrySafely(t *testing.T) {
	const goroutines, rounds = 16, 50
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			typ := fmt.Sprintf("RaceRoot%dCard", g)
			src := fmt.Sprintf("package views\n\nfunc (w *%s) Build() {}\n", typ)
			for i := 0; i < rounds; i++ {
				resolveKindDoc(tickets.KindDoc{Kind: fmt.Sprintf("race_root_%d", g), Source: src})
			}
		}(g)
	}
	wg.Wait()
}
