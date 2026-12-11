package pagedesign

import (
	"encoding/json"
	"strings"
)

// Bundle is one stored round: the brief under work, three alternatives,
// the model's questions and the timing. It is what mci.page.bundle
// returns (latest round by default) and what the Tickets view renders.
//
// **invariant:** Alts holds the alternatives in pick order (alt1..3);
// Picked names one of them, or "" before the person picks.
type Bundle struct {
	Ticket      string        `json:"ticket"`
	Round       int           `json:"round"`
	Rounds      int           `json:"rounds"`
	Project     string        `json:"project"`
	Brief       Brief         `json:"brief"`
	Alts        []Alternative `json:"alts"`
	Questions   []Question    `json:"questions"`
	Timing      Timing        `json:"timing"`
	Annotations []Annotation  `json:"annotations,omitempty"`
	Feedback    *Feedback     `json:"feedback,omitempty"`
	Warnings    []string      `json:"warnings,omitempty"`
}

// Alternative is one generated page: the .glimmer.go source, the anatomy
// the builder accepts, the edit summary, the kind label, the placeholder
// texts and the provenance of every output node.
type Alternative struct {
	ID           string          `json:"id"`
	Base         string          `json:"base"`
	BaseKind     string          `json:"base_kind"`
	Source       string          `json:"source"`
	Anatomy      json.RawMessage `json:"anatomy"`
	Summary      Summary         `json:"summary"`
	SummaryText  string          `json:"summary_text"`
	Check        json.RawMessage `json:"check"`
	KindLabel    KindLabel       `json:"kind_label"`
	Placeholders []string        `json:"placeholders"`
	Provenance   json.RawMessage `json:"provenance"`
	Layout       []LayoutRect    `json:"layout,omitempty"`
}

// Summary counts the round's edit: kept / deleted / inserted rows against
// the base page, the coverage of the brief's items and the precision of
// what was built.
type Summary struct {
	Kept       int     `json:"kept"`
	Deleted    int     `json:"deleted"`
	Replaced   int     `json:"replaced"`
	Inserted   int     `json:"inserted"`
	Reused     int     `json:"reused"`
	Relabelled int     `json:"relabelled"`
	Rebound    int     `json:"rebound"`
	Coverage   float64 `json:"coverage"`
	Precision  float64 `json:"precision"`
}

// KindLabel pairs the brief's declared kind with the classifier's vote:
// "declared dashboard, classified dashboard 0.81".
type KindLabel struct {
	Declared   string  `json:"declared"`
	Classified string  `json:"classified"`
	Confidence float64 `json:"confidence"`
}

// String renders the kind label the way the picked summary shows it:
// "declared X, classified Y 0.81".
func (k KindLabel) String() string {
	decl, cls := strings.TrimSpace(k.Declared), strings.TrimSpace(k.Classified)
	switch {
	case decl == "" && cls == "":
		return ""
	case decl == "" || cls == "":
		if c := decl + cls; c != "" {
			if k.Confidence > 0 {
				return "kind " + c + " " + formatConfidence(k.Confidence)
			}
			return "kind " + c
		}
		return ""
	default:
		if k.Confidence > 0 {
			return "declared " + decl + ", classified " + cls + " " + formatConfidence(k.Confidence)
		}
		return "declared " + decl + ", classified " + cls
	}
}

// Question is one fork the model could not call: a single-select with
// its options. An answer maps to a retrieval constraint on the next round.
type Question struct {
	ID      string    `json:"id"`
	Text    string    `json:"text"`
	Options []QOption `json:"options"`
	Margin  float64   `json:"margin,omitempty"`
}

// QOption is one answer to a Question.
type QOption struct {
	Value      string `json:"value"`
	Label      string `json:"label"`
	Constraint string `json:"constraint,omitempty"`
}

// Timing carries the round's cost: the brief seconds (the summariser) and
// the model seconds (under one for the CPU step).
type Timing struct {
	BriefS float64 `json:"brief_s"`
	ModelS float64 `json:"model_s"`
	Ms     int64   `json:"ms,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// Feedback is the person's answer to a round: the picked alternative,
// the pins on its widgets, the answers to the questions and the free
// revise text from the composer. Stored on the round and as one
// structured comment (data.step = feedback); the next round reads it.
type Feedback struct {
	Picked  string   `json:"picked"`
	Pins    []Pin    `json:"pins"`
	Answers []Answer `json:"answers"`
	Revise  string   `json:"revise"`
}

// Pin fixes one widget of the picked alternative: keep, remove
// (forced DELETE) or change to the named catalog widget (forced REPLACE).
type Pin struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Widget string `json:"widget,omitempty"`
}

// Answer names one question of the round and one of its options.
type Answer struct {
	Q      string `json:"q"`
	Choice string `json:"choice"`
}

// Annotation is one stroke comment mci.page.bundle returns under
// annotations: garnish resolves every stroke to widget ids and stores
// them; the model does not act on them in v1.
type Annotation struct {
	ID     string          `json:"id"`
	Author string          `json:"author"`
	Body   string          `json:"body"`
	Data   json.RawMessage `json:"data"`
}

// Brief is the edited record the brief card holds: the brief v3 record of
// the page model (mci train/pagemodel/brief.schema.json). Kind, Domain,
// Purpose and Regions are the fields the card edits; every other top-level
// field (data, nav, brief_origin, anything newer) travels verbatim in Raw.
//
// **invariant:** a Brief decoded and encoded again without edits encodes to
// the JSON it was decoded from: unknown fields survive at the top level, in
// every region and in every items object.
type Brief struct {
	Kind    string
	Domain  string
	Purpose string
	Regions []BriefRegion
	// Raw is the received record; MarshalJSON overlays the edited fields
	// on it.
	Raw json.RawMessage
}

// BriefRegion is one named block of the page: a name a person would say,
// a landmark role, what the block holds and at most one level of sections
// (a section has none of its own).
type BriefRegion struct {
	Name     string
	Role     string
	Items    BriefItems
	Sections []BriefRegion
	extra    map[string]json.RawMessage
}

// BriefItems is what a person would list for a region: the brief v3 items
// object.
type BriefItems struct {
	Headings []string
	Fields   []BriefField
	Actions  []string
	Lists    []BriefList
	Media    BriefMedia
	Links    int
	More     BriefMore
	extra    map[string]json.RawMessage
}

// BriefField is one input: its caption, its value type and, for a choice,
// some of its options.
type BriefField struct {
	Caption string   `json:"caption"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

// BriefList is a table, list, grid or card group with its approximate
// row count.
type BriefList struct {
	Kind    string   `json:"kind"`
	Columns []string `json:"columns,omitempty"`
	Count   int      `json:"count,omitempty"`
}

// BriefMedia counts a region's pictures and charts.
type BriefMedia struct {
	Images int `json:"images,omitempty"`
	Charts int `json:"charts,omitempty"`
}

// BriefMore counts what each capped list left out.
type BriefMore struct {
	Headings int `json:"headings,omitempty"`
	Fields   int `json:"fields,omitempty"`
	Actions  int `json:"actions,omitempty"`
	Lists    int `json:"lists,omitempty"`
}

// ItemCount is the number of chips the brief card shows for the items: one
// per heading, field, action and list plus one per media kind present.
func (it BriefItems) ItemCount() int {
	n := len(it.Headings) + len(it.Fields) + len(it.Actions) + len(it.Lists)
	if it.Media.Images > 0 {
		n++
	}
	if it.Media.Charts > 0 {
		n++
	}
	return n
}

// UnmarshalJSON decodes the typed fields and keeps the whole record in Raw.
func (b *Brief) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*b = Brief{Raw: append(json.RawMessage(nil), data...)}
	if err := decodeKey(m, "kind", &b.Kind); err != nil {
		return err
	}
	if err := decodeKey(m, "domain", &b.Domain); err != nil {
		return err
	}
	if err := decodeKey(m, "purpose", &b.Purpose); err != nil {
		return err
	}
	return decodeKey(m, "regions", &b.Regions)
}

// MarshalJSON overlays the edited fields on Raw so fields the card does
// not edit round-trip verbatim.
func (b Brief) MarshalJSON() ([]byte, error) {
	m := map[string]json.RawMessage{}
	if len(b.Raw) > 0 {
		if err := json.Unmarshal(b.Raw, &m); err != nil {
			return nil, err
		}
	}
	if err := setKey(m, "kind", b.Kind, b.Kind != "" || has(m, "kind")); err != nil {
		return nil, err
	}
	if err := setKey(m, "domain", b.Domain, b.Domain != "" || has(m, "domain")); err != nil {
		return nil, err
	}
	if err := setKey(m, "purpose", b.Purpose, b.Purpose != "" || has(m, "purpose")); err != nil {
		return nil, err
	}
	if err := setKey(m, "regions", b.Regions, len(b.Regions) > 0 || has(m, "regions")); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// Clone returns a deep copy: editing the copy never touches the received
// record.
func (b Brief) Clone() Brief {
	raw, err := json.Marshal(b)
	if err != nil {
		return b
	}
	var out Brief
	if err := json.Unmarshal(raw, &out); err != nil {
		return b
	}
	return out
}

func (r *BriefRegion) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*r = BriefRegion{}
	for _, k := range []struct {
		key string
		dst any
	}{{"name", &r.Name}, {"role", &r.Role}, {"items", &r.Items}, {"sections", &r.Sections}} {
		if err := decodeKey(m, k.key, k.dst); err != nil {
			return err
		}
	}
	r.extra = m
	return nil
}

func (r BriefRegion) MarshalJSON() ([]byte, error) {
	m := cloneRawMap(r.extra)
	if err := setKey(m, "name", r.Name, true); err != nil {
		return nil, err
	}
	if err := setKey(m, "role", r.Role, true); err != nil {
		return nil, err
	}
	if err := setKey(m, "items", r.Items, true); err != nil {
		return nil, err
	}
	if err := setKey(m, "sections", r.Sections, len(r.Sections) > 0 || has(m, "sections")); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

func (it *BriefItems) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*it = BriefItems{}
	for _, k := range []struct {
		key string
		dst any
	}{{"headings", &it.Headings}, {"fields", &it.Fields}, {"actions", &it.Actions}, {"lists", &it.Lists},
		{"media", &it.Media}, {"links", &it.Links}, {"more", &it.More}} {
		if err := decodeKey(m, k.key, k.dst); err != nil {
			return err
		}
	}
	it.extra = m
	return nil
}

// MarshalJSON always writes the seven keys the schema requires; lists are
// arrays, never null.
func (it BriefItems) MarshalJSON() ([]byte, error) {
	m := cloneRawMap(it.extra)
	vals := []struct {
		key string
		val any
	}{
		{"headings", nonNil(it.Headings)}, {"fields", nonNil(it.Fields)}, {"actions", nonNil(it.Actions)},
		{"lists", nonNil(it.Lists)}, {"links", it.Links},
	}
	for _, kv := range vals {
		if err := setKey(m, kv.key, kv.val, true); err != nil {
			return nil, err
		}
	}
	// Media and More keep the received counts verbatim (explicit zeros
	// included) until the card changes them.
	if err := setIfChanged(m, "media", it.Media); err != nil {
		return nil, err
	}
	if err := setIfChanged(m, "more", it.More); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// setIfChanged writes val under key unless the record already holds an
// equal value there.
func setIfChanged[T comparable](m map[string]json.RawMessage, key string, val T) error {
	var old T
	if raw, ok := m[key]; ok && json.Unmarshal(raw, &old) == nil && old == val {
		return nil
	}
	return setKey(m, key, val, true)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func has(m map[string]json.RawMessage, key string) bool { _, ok := m[key]; return ok }

func decodeKey(m map[string]json.RawMessage, key string, dst any) error {
	raw, ok := m[key]
	if !ok || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func setKey(m map[string]json.RawMessage, key string, val any, write bool) error {
	if !write {
		return nil
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	m[key] = raw
	return nil
}

func cloneRawMap(m map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(m)+4)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// LayoutRect is one widget's laid-out bounds: the join between an
// anatomy's node ids and the regions of the PNG, for hit-testing pins
// (stroke bounds resolve to covered ids through this map).
type LayoutRect struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	Type string  `json:"type"`
}

func formatConfidence(f float64) string {
	if f <= 0 {
		return ""
	}
	s := strings.TrimRight(strings.TrimRight(jsonNumber(f), "0"), ".")
	return s
}

func jsonNumber(f float64) string {
	raw, _ := json.Marshal(f)
	return string(raw)
}

// AltByID returns the alternative with id, or nil.
func (b *Bundle) AltByID(id string) *Alternative {
	for i := range b.Alts {
		if b.Alts[i].ID == id {
			return &b.Alts[i]
		}
	}
	return nil
}

// PickedAlt returns the picked alternative: Feedback.Picked when set,
// else the first alternative, else nil.
func (b *Bundle) PickedAlt() *Alternative {
	if b == nil || len(b.Alts) == 0 {
		return nil
	}
	if b.Feedback != nil && strings.TrimSpace(b.Feedback.Picked) != "" {
		if a := b.AltByID(strings.TrimSpace(b.Feedback.Picked)); a != nil {
			return a
		}
	}
	return &b.Alts[0]
}
