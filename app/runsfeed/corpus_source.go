package runsfeed

import (
	"fmt"
	"sort"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// The columns of the corpus grid, in order. Name is the tree column (a row's
// Label); the rest are a row's Texts at the same index.
const (
	colName = iota
	colTrain
	colHoldout
	colBase
	colTuned
	colDelta
	colMacro
	corpusColumns
)

// noFamilyKey stands in for an empty family in a row key: the empty key is
// the root parent, so a row with no family needs a key of its own.
const noFamilyKey = "-"

// CorpusSource is the inputs.DataSource behind every grid on the Training
// page: Family → Domain → Stratum rows over a run's corpus counts and its
// holdout scores, roll-ups computed on the parents.
//
// A row's Key is its lake values joined by "/": "family",
// "family/domain" and "family/domain/stratum" (an empty family is "-", an
// empty domain leaves the segment empty). Keys are identities, never display
// text. Label is the level's name, with an empty value shown as Absent.
// Texts carries the other columns (Train, Holdout, Base, Tuned, Change, Macro);
// Record carries the same numbers typed, for tests and for cards that filter
// on them: "level" ("family", "domain" or "stratum"), "family", "domain",
// "stratum", "strata" (the strata under the row), and, when known, "train"
// and "holdout" (int), "base", "tuned", "delta" and "macro" (float64).
//
// Leaves show a stratum's counts and its recorded accuracies. A parent shows
// the summed counts, the micro accuracy (hits over rows) of the scored strata
// under it for Base and Tuned, Change as tuned minus base micro over the strata
// both sides scored, and Macro, the unweighted mean of the strata's
// accuracies on the tuned side when any stratum under the row has been tuned
// and on the base side otherwise. Macro is blank on a leaf. A number the
// record does not carry reads Absent, never zero.
//
// A family whose strata all lack a domain nests its strata directly under
// the family row; the domain level is skipped for it. A score with no domain
// (filed before the column existed) joins the one corpus cell sharing its
// family and stratum, and stands alone when there is none or several.
//
// The source is synchronous and in memory (Page calls done before it
// returns) and publishes one ChangeReload per Set.
//
// **invariant:** every row's Key is the same on every Page call for the same
// Set, and Page(parent) of a key that is not a family or domain row is empty.
// **invariant:** a stratum present in the scores but not in the corpus files
// still has a row, with Train (or Holdout) Absent.
type CorpusSource struct {
	changes core.Publisher[data.Change[data.Row]]
	kids    map[data.Key][]data.Row

	// What the rows were built from, kept so a mirror (Filtered) and a
	// bounds change can rebuild them.
	corpus  Corpus
	scores  []Score
	floor   int
	ceiling int
	mirrors []*CorpusSource
}

// NewCorpusSource builds an empty source.
func NewCorpusSource() *CorpusSource {
	return &CorpusSource{kids: map[data.Key][]data.Row{}}
}

// Columns implements inputs.DataSource: Name, Train, Holdout, Base, Tuned, Change
// and Macro, the counts and scores right-aligned.
func (s *CorpusSource) Columns() []inputs.TreeColumn {
	titles := [corpusColumns]string{"Name", "Train", "Holdout", "Base", "Tuned", "Change", "Macro"}
	cols := make([]inputs.TreeColumn, corpusColumns)
	for i, title := range titles {
		cols[i] = inputs.TreeColumn{Title: title, Resizable: true}
		if i != colName {
			cols[i].Align = inputs.ColumnAlignRight
		}
	}
	return cols
}

// Changes implements data.Source[data.Row].
func (s *CorpusSource) Changes() *core.Publisher[data.Change[data.Row]] { return &s.changes }

// Set replaces the source's content with a run's corpus counts and holdout
// scores and publishes ChangeReload, so a bound tree re-pages from the root.
func (s *CorpusSource) Set(corpus Corpus, scores []Score) {
	s.corpus, s.scores = corpus, scores
	s.rebuild()
	for _, m := range s.mirrors {
		m.Set(corpus, scores)
	}
}

// rebuild re-derives the rows and publishes one ChangeReload.
func (s *CorpusSource) rebuild() {
	s.kids = buildCorpusRows(s.corpus, s.scores, s.floor, s.ceiling)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// Filtered returns a mirror of s that follows every later Set and can narrow
// its strata with SetTrainBounds without touching s: the grid that has its
// own floor and ceiling controls binds a mirror, the others bind s itself.
// The mirror is filled from s's current content.
func (s *CorpusSource) Filtered() *CorpusSource {
	m := NewCorpusSource()
	s.mirrors = append(s.mirrors, m)
	m.Set(s.corpus, s.scores)
	return m
}

// SetTrainBounds keeps only the strata whose train count lies between floor
// and ceiling (0 leaves a bound off), drops the domains and families left
// with none, rolls the parents up over the strata that remain, and publishes
// one ChangeReload. A stratum whose train count is unknown (the dataset file
// is not on disk) is never dropped: there is nothing to compare with a bound.
func (s *CorpusSource) SetTrainBounds(floor, ceiling int) {
	s.floor, s.ceiling = floor, ceiling
	s.rebuild()
}

// Page implements data.PagedSource[data.Row]: a synchronous window over one
// parent's rows, sorted by name. limit == 0 means all remaining from offset.
// The root lists families, a family its domains (or its strata when the
// domain level is skipped), a domain its strata; anything else is empty.
func (s *CorpusSource) Page(parent data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	rows := s.kids[parent]
	total := len(rows)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: append([]data.Row(nil), rows[offset:end]...), Total: total}, nil)
}

// side is one model side's score of a stratum.
type side struct {
	n, hits int
	acc     float64
}

// add folds another score of the same stratum and side into s.
func (s *side) add(n, hits int, acc float64) {
	if s.n == 0 && s.hits == 0 {
		*s = side{n: n, hits: hits, acc: acc}
		return
	}
	s.n += n
	s.hits += hits
	if s.n > 0 {
		s.acc = float64(s.hits) / float64(s.n)
	}
}

// cell is one stratum: its corpus counts and its two sides' scores.
type cell struct {
	family, domain, stratum string
	train, holdout          int
	hasTrain, hasHold       bool
	base, tuned             *side
}

type cellKey struct{ family, domain, stratum string }

// rollup is the arithmetic of a set of cells, shared by leaf and parent.
type rollup struct {
	strata            int
	train, holdout    int
	hasTrain, hasHold bool
	// Per side: the rows and hits of the scored strata, how many strata
	// scored, and the sum of their accuracies (the macro's numerator).
	baseN, baseHits, baseCells    int
	tunedN, tunedHits, tunedCells int
	baseAccSum, tunedAccSum       float64
	// The strata both sides scored: their rows and each side's hits.
	pairN, pairBaseHits, pairTunedHits int
}

func (r *rollup) add(c *cell) {
	r.strata++
	if c.hasTrain {
		r.train += c.train
		r.hasTrain = true
	}
	if c.hasHold {
		r.holdout += c.holdout
		r.hasHold = true
	}
	if c.base != nil {
		r.baseN += c.base.n
		r.baseHits += c.base.hits
		r.baseCells++
		r.baseAccSum += c.base.acc
	}
	if c.tuned != nil {
		r.tunedN += c.tuned.n
		r.tunedHits += c.tuned.hits
		r.tunedCells++
		r.tunedAccSum += c.tuned.acc
	}
	if c.base != nil && c.tuned != nil {
		r.pairBaseHits += c.base.hits
		r.pairTunedHits += c.tuned.hits
		r.pairN += c.base.n // the paired items are the base side's rows
	}
}

// micro is hits over rows; ok is false with no rows.
func micro(hits, n int) (float64, bool) {
	if n == 0 {
		return 0, false
	}
	return float64(hits) / float64(n), true
}

// row renders the rollup as a tree row. leaf rows carry the sides' recorded
// accuracies; parent rows carry micro accuracies and the macro.
func (r *rollup) row(key data.Key, label, level, family, domain, stratum string, leaf *cell) data.Row {
	rec := map[string]any{"level": level, "family": family, "domain": domain, "stratum": stratum, "strata": r.strata}
	texts := make([]string, corpusColumns)
	for i := range texts {
		texts[i] = Absent
	}
	texts[colName] = ""
	if r.hasTrain {
		rec["train"] = r.train
		texts[colTrain] = fmt.Sprintf("%d", r.train)
	}
	if r.hasHold {
		rec["holdout"] = r.holdout
		texts[colHoldout] = fmt.Sprintf("%d", r.holdout)
	}
	var base, tuned, delta, macro *float64
	if leaf != nil {
		if leaf.base != nil {
			v := leaf.base.acc
			base = &v
		}
		if leaf.tuned != nil {
			v := leaf.tuned.acc
			tuned = &v
		}
		if base != nil && tuned != nil {
			v := *tuned - *base
			delta = &v
		}
	} else {
		if v, ok := micro(r.baseHits, r.baseN); ok {
			base = &v
		}
		if v, ok := micro(r.tunedHits, r.tunedN); ok {
			tuned = &v
		}
		if b, ok := micro(r.pairBaseHits, r.pairN); ok {
			t, _ := micro(r.pairTunedHits, r.pairN)
			v := t - b
			delta = &v
		}
		switch {
		case r.tunedCells > 0:
			v := r.tunedAccSum / float64(r.tunedCells)
			macro = &v
		case r.baseCells > 0:
			v := r.baseAccSum / float64(r.baseCells)
			macro = &v
		}
	}
	put := func(col int, key string, v *float64, format string) {
		if v == nil {
			return
		}
		rec[key] = *v
		texts[col] = fmt.Sprintf(format, *v)
	}
	put(colBase, "base", base, "%.3f")
	put(colTuned, "tuned", tuned, "%.3f")
	put(colDelta, "delta", delta, "%+.3f")
	put(colMacro, "macro", macro, "%.3f")
	if leaf != nil {
		texts[colMacro] = "" // a macro over one stratum is the stratum
	}
	return data.Row{Key: key, Label: label, HasKids: leaf == nil, Texts: texts, Record: rec}
}

// buildCorpusRows joins the corpus counts and the scores into cells, groups
// them family → domain → stratum, and renders every parent's page.
func buildCorpusRows(corpus Corpus, scores []Score, floor, ceiling int) map[data.Key][]data.Row {
	cells := map[cellKey]*cell{}
	get := func(k cellKey) *cell {
		c, ok := cells[k]
		if !ok {
			c = &cell{family: k.family, domain: k.domain, stratum: k.stratum}
			cells[k] = c
		}
		return c
	}
	if corpus.TrainOK {
		for _, r := range corpus.Train {
			c := get(cellKey{r.Family, r.Domain, r.Stratum})
			c.train += r.N
			c.hasTrain = true
		}
	}
	if corpus.HoldoutOK {
		for _, r := range corpus.Holdout {
			c := get(cellKey{r.Family, r.Domain, r.Stratum})
			c.holdout += r.N
			c.hasHold = true
		}
	}
	// A score with no domain joins the one corpus cell with its family and
	// stratum; with none or several it stands alone.
	owners := map[[2]string][]cellKey{}
	for k := range cells {
		fs := [2]string{k.family, k.stratum}
		owners[fs] = append(owners[fs], k)
	}
	for _, sc := range scores {
		k := cellKey{sc.Family, sc.Domain, sc.Stratum}
		if sc.Domain == "" {
			if o := owners[[2]string{sc.Family, sc.Stratum}]; len(o) == 1 {
				k = o[0]
			}
		}
		c := get(k)
		var dst **side
		switch sc.Side {
		case SideBase:
			dst = &c.base
		case SideTuned:
			dst = &c.tuned
		default:
			continue
		}
		if *dst == nil {
			*dst = &side{}
		}
		(*dst).add(sc.N, sc.Hits, sc.Accuracy)
	}
	for _, c := range cells {
		if corpus.TrainOK {
			c.hasTrain = true // a stratum absent from a file on disk has no rows in it
		}
		if corpus.HoldoutOK {
			c.hasHold = true
		} else if n, ok := scoredRows(c); ok {
			c.holdout, c.hasHold = n, true
		}
	}
	for k, c := range cells {
		if c.hasTrain && (floor > 0 && c.train < floor || ceiling > 0 && c.train > ceiling) {
			delete(cells, k)
		}
	}
	return groupRows(cells)
}

// scoredRows is a stratum's holdout rows from its scores: the base side's
// when it scored, else the tuned side's.
func scoredRows(c *cell) (int, bool) {
	switch {
	case c.base != nil:
		return c.base.n, true
	case c.tuned != nil:
		return c.tuned.n, true
	}
	return 0, false
}

// groupRows nests the cells by family and domain and renders each parent's
// page, sorted by name at every level.
func groupRows(cells map[cellKey]*cell) map[data.Key][]data.Row {
	byFamily := map[string][]*cell{}
	for _, c := range cells {
		byFamily[c.family] = append(byFamily[c.family], c)
	}
	out := map[data.Key][]data.Row{}
	var rootRows []data.Row
	for _, family := range sortedKeys(byFamily) {
		fcells := byFamily[family]
		famKey := data.Key(familyKey(family))
		var fr rollup
		skipDomain := true
		byDomain := map[string][]*cell{}
		for _, c := range fcells {
			fr.add(c)
			byDomain[c.domain] = append(byDomain[c.domain], c)
			if c.domain != "" {
				skipDomain = false
			}
		}
		rootRows = append(rootRows, fr.row(famKey, display(family), "family", family, "", "", nil))
		if skipDomain {
			out[famKey] = stratumRows(fcells)
			continue
		}
		var domainRows []data.Row
		for _, domain := range sortedKeys(byDomain) {
			dcells := byDomain[domain]
			domKey := data.Key(string(famKey) + "/" + domain)
			var dr rollup
			for _, c := range dcells {
				dr.add(c)
			}
			domainRows = append(domainRows, dr.row(domKey, display(domain), "domain", family, domain, "", nil))
			out[domKey] = stratumRows(dcells)
		}
		out[famKey] = domainRows
	}
	out[""] = rootRows
	return out
}

// stratumRows renders a parent's leaves, sorted by stratum. The key joins
// the cell's own family, domain and stratum, so a stratum under a skipped
// domain level has the empty domain segment ("family//stratum").
func stratumRows(cells []*cell) []data.Row {
	sort.Slice(cells, func(i, j int) bool { return cells[i].stratum < cells[j].stratum })
	rows := make([]data.Row, 0, len(cells))
	for _, c := range cells {
		var r rollup
		r.add(c)
		key := data.Key(familyKey(c.family) + "/" + c.domain + "/" + c.stratum)
		rows = append(rows, r.row(key, display(c.stratum), "stratum", c.family, c.domain, c.stratum, c))
	}
	return rows
}

// familyKey is a family's row key.
func familyKey(family string) string {
	if family == "" {
		return noFamilyKey
	}
	return family
}

// display is a level's name as shown: an empty value reads Absent.
func display(s string) string {
	if s == "" {
		return Absent
	}
	return s
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Compile-time proof that the source is the Tree's data seam.
var _ inputs.DataSource = (*CorpusSource)(nil)
