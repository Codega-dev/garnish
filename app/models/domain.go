package models

//go:generate go run github.com/ricochet2200/glimmer/cmd/genfieldcodec -type TableField -out tablefield_fields_gen.go

// TableField describes a user-visible column on a Table or BlobNode (or a
// metadata field on a File). The bool flags and Default/Reference map
// directly onto the codegen DSL field modifiers the emitter writes.
type TableField struct {
	Name        string
	Type        string
	Validators  string
	Nullable    bool     // emits the DSL ? modifier
	Unique      bool     // emits the DSL unique modifier
	Filter      bool     // emits the DSL filter modifier
	Sort        bool     // emits the DSL sort modifier
	Hidden      bool     // emits the DSL hidden modifier
	Default     string   // SQL default expression; emits default(<value>) when set
	Reference   string   // target table name; emits ->Target.id when set
	EnumValues  []string // populated when Type names an enum; emits enum(a,b,c)
	Check       string   // SQL check expression; emits check(<expr>) when set
	Description string   // trailing quoted DSL string; emits "<text>" at end of line
}

// Function describes a method the generator should emit on the owning
// Table or BlobNode. Params reuse TableField since each parameter has a
// name and type.
type Function struct {
	Name       string
	Params     []TableField
	ReturnType string
}

// Subscriber is a function fired when rows in the owning Table or BlobNode
// change. The generator translates this into the project's pub/sub
// runtime — the UI only edits the descriptor.
type Subscriber struct {
	Name      string
	EventType string // "" | insert | update | delete
	Handler   string // method-style signature
}

// Table is a Go struct backed by a SQL-style table. X / Y store the
// last known canvas position so layouts persist across saves.
//
// Kind carries the DSL block keyword the table was imported from — "table", or
// one of the kinds the diagram model can describe but not author ("ticket",
// "file", "series"). Empty means an ordinary table (a node the user drew, or a
// document written before Kind existed). Anything other than "table" is
// **display-only**: the emitter can't reproduce its block, so callers must pass
// the original DSL text through verbatim rather than re-emitting it. A `ticket`
// block re-emitted as a plain `table` reads to the server as "drop the typed
// kind and its physical <name>_data table".
type Table struct {
	NodeID      string
	Name        string
	Kind        string
	TenantID    string
	X           int
	Y           int
	Fields      []TableField
	Functions   []Function
	Subscribers []Subscriber
}

// Authored reports whether the diagram model can faithfully re-emit this table's
// DSL block. False for the kinds garnish imports for display but cannot author.
func (t Table) Authored() bool { return t.Kind == "" || t.Kind == "table" }

// BlobNode is a NoSQL-style document store with the same shape as
// Table — vendor-neutral name for the "schemaless record" concept.
type BlobNode struct {
	NodeID      string
	Name        string
	TenantID    string
	X           int
	Y           int
	Fields      []TableField
	Functions   []Function
	Subscribers []Subscriber
}

// File represents S3-compatible blob storage. Only metadata fields are
// edited; functions and subscribers don't apply.
type File struct {
	NodeID   string
	Name     string
	TenantID string
	X        int
	Y        int
	Fields   []TableField
}

// Series is a time-series data store with fields, functions, and subscribers.
// Similar to Table and BlobNode in structure, designed for time-ordered events.
type Series struct {
	NodeID      string
	Name        string
	TenantID    string
	X           int
	Y           int
	Fields      []TableField
	Functions   []Function
	Subscribers []Subscriber
}

// Tenant is a containment scope. Tables / Blobs / Files dropped inside
// a Tenant's chrome get TenantID set to the tenant's NodeID, signalling
// that generated queries must be scoped by that tenant.
// W / H record the user-resized canvas size; zero means use the default.
type Tenant struct {
	NodeID string
	Name   string
	X      int
	Y      int
	W      int
	H      int
}

// Reference is a node-to-node semantic edge. The code generator decides
// whether each reference materialises as an FK column, an embedded id,
// or some other pointer — the diagram only records intent.
type Reference struct {
	FromNodeID string
	ToNodeID   string
}

// EdgeWaypoints records hand-placed routing points for one semantic edge,
// in source-to-destination order. The edge is identified the way the UML
// binder seeds it — (FromNodeID, ToNodeID), plus FromAnchor when several
// FK columns link the same pair (e.g. owner_user_id and assignee_id) —
// because graph EdgeIDs are re-seeded fresh on every document load and
// cannot be persisted. Points are world-space pixels; entries whose edge
// no longer exists are ignored on load, never an error.
type EdgeWaypoints struct {
	FromNodeID string
	ToNodeID   string
	FromAnchor string
	Points     []NodePosition
}
