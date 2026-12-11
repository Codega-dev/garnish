package pagetemplates

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/pagegen"
)

// Every pagegen.EmitPage, RenderPage and Generate materialises a page and
// draws it, which is where this package's test time goes. The wrappers here
// count those runs, and gateFixture lets the tests that only need one
// template's gate result share it.

// fixturePageName is the page name the shared fixture instantiates under.
const fixturePageName = "Same Page"

// gateRuns counts the full-gate runs (emit-and-render or render) this test
// binary has made.
var gateRuns atomic.Int64

func emitGate(reg *catalog.Registry, page *pagegen.Page, packageName string) ([]byte, []pagegen.Gap, error) {
	gateRuns.Add(1)
	return pagegen.EmitPage(reg, page, packageName)
}

func renderGate(reg *catalog.Registry, page *pagegen.Page) (*image.RGBA, error) {
	gateRuns.Add(1)
	return pagegen.RenderPage(reg, page)
}

// generateGate counts one run per page, since Generate gates each of them.
func generateGate(spec pagegen.PageSpec, opts pagegen.Options) (*pagegen.Result, []pagegen.Gap, error) {
	gateRuns.Add(int64(len(spec.Pages)))
	return pagegen.Generate(spec, opts)
}

// emitReadsBack runs the emit gate's three proofs that depend on the page's
// name — gowrite writes the page, goread reads it back, and re-emitting reproduces
// the same bytes — without the render. It rejects exactly what those proofs of
// pagegen.EmitPage reject, so the -short tier is no stricter than the full one.
func emitReadsBack(reg *catalog.Registry, page *pagegen.Page) error {
	if page == nil || page.Document == nil {
		return fmt.Errorf("will not read back: no document to emit")
	}
	src, err := gowrite.EmitFile(reg, page.Document, "pages", page.TypeName)
	if err != nil {
		return fmt.Errorf("will not read back: emit %s: %w", page.FileName, err)
	}
	back, err := goread.ParseSource(page.FileName, src, reg)
	if err != nil {
		return fmt.Errorf("will not read back: %s does not read back: %w", page.FileName, err)
	}
	again, err := gowrite.EmitFile(reg, back, "pages", page.TypeName)
	if err != nil {
		return fmt.Errorf("will not read back: %s does not re-emit: %w", page.FileName, err)
	}
	if !bytes.Equal(src, again) {
		return fmt.Errorf("will not read back: %s does not survive a write→read→write cycle", page.FileName)
	}
	return nil
}

// The -short stand-in must be able to fail, or the fuzz seeds pass vacuously.
//
// A FileName that merely disagrees with TypeName is not such a failure: goread
// falls back to the file's sole Build receiver, so the emit gate accepts it and
// so must the stand-in (TestPageFileNameAndTypeNameAlwaysAgree in pagegen holds
// the agreement itself). The rejected page is instead one the emit gate also
// rejects: two widgets sharing an ID.
func TestEmitReadsBackRejectsADisagreeingFileName(t *testing.T) {
	tmpl, ok := Get("data-table")
	if !ok {
		t.Fatal("data-table not registered")
	}
	reg := catalog.New()
	inst, _, err := Instantiate(reg, tmpl, fixturePageName)
	if err != nil {
		t.Fatal(err)
	}
	if err := emitReadsBack(reg, inst.Page); err != nil {
		t.Fatalf("the untouched page was rejected: %v", err)
	}

	renamed := *inst.Page
	renamed.FileName = "something_else.glimmer.go"
	if err := emitReadsBack(reg, &renamed); err != nil {
		t.Errorf("a disagreeing FileName reads back through goread's own-receiver "+
			"fallback, but the stand-in rejected it: %v", err)
	}

	root := &inst.Page.Document.Root
	if len(root.Children) == 0 {
		t.Fatal("data-table has no children to duplicate")
	}
	root.Children = append(root.Children, root.Children[0])
	err = emitReadsBack(reg, inst.Page)
	if err == nil {
		t.Fatal("a page with duplicate widget IDs was accepted")
	}
	if !strings.Contains(err.Error(), "will not read back") || !strings.Contains(err.Error(), "duplicate widget id") {
		t.Errorf("rejected for the wrong reason: %v", err)
	}
}

// gateRecord is one template's instantiate-and-emit result.
//
// **invariant:** it is read-only. Every test in the binary shares it, so a
// caller must not mutate inst or reg (nor anything reachable from them); a
// test that needs to change a page instantiates its own.
type gateRecord struct {
	reg      *catalog.Registry
	inst     *Instance
	gaps     []pagegen.Gap
	src      []byte
	emitGaps []pagegen.Gap
	// err is the instantiate failure (inst is then nil) or the emit gate's.
	err error
}

type gateEntry struct {
	once sync.Once
	rec  gateRecord
}

var (
	gateMu      sync.Mutex
	gateEntries = map[string]*gateEntry{}
)

// gateFixture instantiates the template under fixturePageName and runs the
// emit gate on it, at most once per template per process.
//
// **invariant:** the returned record is shared and read-only: callers must not
// mutate its inst or reg.
func gateFixture(t testing.TB, id string) *gateRecord {
	t.Helper()
	tmpl, ok := Get(id)
	if !ok {
		t.Fatalf("%s not registered", id)
	}
	gateMu.Lock()
	e := gateEntries[id]
	if e == nil {
		e = &gateEntry{}
		gateEntries[id] = e
	}
	gateMu.Unlock()
	e.once.Do(func() {
		r := &e.rec
		r.reg = catalog.New()
		inst, gaps, err := Instantiate(r.reg, tmpl, fixturePageName)
		r.gaps = gaps
		if err != nil {
			r.err = fmt.Errorf("instantiate: %w", err)
			return
		}
		r.inst = inst
		r.src, r.emitGaps, err = emitGate(r.reg, inst.Page, "pages")
		if err != nil {
			r.err = fmt.Errorf("emit/render gate: %w", err)
		}
	})
	return &e.rec
}

// The first call may find the entry already built by an earlier test (or an
// earlier -count iteration), so it costs at most one run; the second costs none.
func TestGateFixtureIsBuiltOncePerTemplate(t *testing.T) {
	before := gateRuns.Load()
	first := gateFixture(t, "data-table")
	afterFirst := gateRuns.Load()
	second := gateFixture(t, "data-table")
	afterSecond := gateRuns.Load()

	if first.err != nil {
		t.Fatal(first.err)
	}
	if d := afterFirst - before; d > 1 {
		t.Errorf("the first call made %d gate runs, want at most 1", d)
	}
	if d := afterSecond - afterFirst; d != 0 {
		t.Errorf("the second call made %d gate runs, want 0", d)
	}
	if first.inst != second.inst {
		t.Error("two calls returned different instances; the fixture was rebuilt")
	}
	if !strings.Contains(string(second.src), "func (") {
		t.Errorf("the fixture emitted nothing substantial:\n%s", second.src)
	}
}
