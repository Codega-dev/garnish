package hrprofile

import (
	"fmt"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Hrprofile is the reference employee-profile page: its child tree is declared
// in hrprofile.glimmer.go, its rows come from the *Source methods below.
//
// **invariant:** NewHrprofile always returns a fully built page — the sample
// rows are in place before Build (which binds data) runs, so a source never
// serves an empty table to the first frame.
type Hrprofile struct {
	*core.BaseWidget

	employment []entry
	job        []entry
	comp       []entry
	leave      []entry
	upcoming   []entry
	year       string
	query      string
	nextID     int
}

// NewHrprofile builds the page. Nullary, so the designer canvas can construct it.
func NewHrprofile() *Hrprofile {
	h := &Hrprofile{
		BaseWidget: core.NewBaseWidget("hrprofile"),
		employment: append([]entry(nil), sampleEmployment...),
		job:        append([]entry(nil), sampleJob...),
		comp:       append([]entry(nil), sampleComp...),
		leave:      append([]entry(nil), sampleLeave...),
		upcoming:   append([]entry(nil), sampleUpcoming...),
		year:       "2026",
		nextID:     100,
	}
	h.Build()
	h.wireRequestMenu()
	return h
}

// entry is one dated history row; F holds the cell values by field name.
type entry struct {
	ID string
	F  map[string]string
}

func e(id string, kv ...string) entry {
	f := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		f[kv[i]] = kv[i+1]
	}
	return entry{ID: id, F: f}
}

var sampleEmployment = []entry{
	e("emp-3", "date", "2023-01-01", "status", "Full-Time", "comment", "Conversion to permanent headcount"),
	e("emp-2", "date", "2019-09-01", "status", "Full-Time", "comment", "Probation period complete"),
	e("emp-1", "date", "2019-03-04", "status", "Part-Time", "comment", "Joined on a 30 hour contract"),
}

var sampleJob = []entry{
	e("job-4", "date", "2025-07-01", "location", "Austin, TX", "department", "Design", "title", "Senior Product Designer", "reports", "Daniel Reyes"),
	e("job-3", "date", "2023-01-01", "location", "Austin, TX", "department", "Design", "title", "Product Designer II", "reports", "Daniel Reyes"),
	e("job-2", "date", "2021-04-12", "location", "Remote - US", "department", "Design", "title", "Product Designer", "reports", "Helen Park"),
	e("job-1", "date", "2019-03-04", "location", "Remote - US", "department", "Marketing", "title", "Visual Designer", "reports", "Helen Park"),
}

var sampleComp = []entry{
	e("cmp-4", "date", "2025-07-01", "rate", "$132,000.00", "per", "Year", "type", "Salary", "reason", "Promotion"),
	e("cmp-3", "date", "2024-01-01", "rate", "$121,500.00", "per", "Year", "type", "Salary", "reason", "Annual review"),
	e("cmp-2", "date", "2023-01-01", "rate", "$112,000.00", "per", "Year", "type", "Salary", "reason", "Role change"),
	e("cmp-1", "date", "2019-09-01", "rate", "$38.50", "per", "Hour", "type", "Hourly", "reason", "New hire"),
}

var sampleLeave = []entry{
	e("lv-12", "date", "2026-11-26", "type", "Vacation", "days", "2.0", "status", "approved", "note", "Thanksgiving week", "year", "2026"),
	e("lv-11", "date", "2026-10-09", "type", "Sick", "days", "1.0", "status", "approved", "note", "Flu", "year", "2026"),
	e("lv-10", "date", "2026-08-17", "type", "Vacation", "days", "5.0", "status", "approved", "note", "Family trip", "year", "2026"),
	e("lv-9", "date", "2026-05-22", "type", "Personal", "days", "1.0", "status", "approved", "note", "Moving day", "year", "2026"),
	e("lv-8", "date", "2026-03-30", "type", "Sick", "days", "0.5", "status", "denied", "note", "Missing doctor note", "year", "2026"),
	e("lv-7", "date", "2026-02-14", "type", "Vacation", "days", "3.0", "status", "approved", "note", "Long weekend", "year", "2026"),
	e("lv-6", "date", "2025-12-22", "type", "Vacation", "days", "6.0", "status", "approved", "note", "Winter break", "year", "2025"),
	e("lv-5", "date", "2025-09-05", "type", "Sick", "days", "2.0", "status", "approved", "note", "Out two days", "year", "2025"),
	e("lv-4", "date", "2025-06-16", "type", "Vacation", "days", "4.0", "status", "approved", "note", "Conference travel", "year", "2025"),
	e("lv-3", "date", "2025-03-03", "type", "Personal", "days", "1.0", "status", "approved", "note", "Appointment", "year", "2025"),
	e("lv-2", "date", "2024-11-27", "type", "Vacation", "days", "3.0", "status", "approved", "note", "Holiday week", "year", "2024"),
	e("lv-1", "date", "2024-07-08", "type", "Vacation", "days", "5.0", "status", "approved", "note", "Summer break", "year", "2024"),
}

var sampleUpcoming = []entry{
	e("up-1", "when", "Dec 22 - Dec 31, 2026", "what", "Vacation, 6 working days", "status", "approved"),
	e("up-2", "when", "Jan 19, 2027", "what", "Personal day, 1 working day", "status", "pending"),
	e("up-3", "when", "Mar 8 - Mar 12, 2027", "what", "Vacation, 5 working days", "status", "pending"),
}

// slice builds a SliceSource over entries: Texts follow fields, Record carries
// every field by name.
func slice(items []entry, fields []string, label string) *inputs.SliceSource[entry] {
	return &inputs.SliceSource[entry]{
		Items: items,
		Key:   func(r entry) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r entry) inputs.Row {
			texts := make([]string, len(fields))
			rec := map[string]any{
				"id": r.ID, "edit_icon": "edit", "edit_tip": "Edit entry",
				"delete_icon": "delete", "delete_tip": "Delete entry", "icon_variant": "Icon",
			}
			for i, f := range fields {
				texts[i] = r.F[f]
			}
			for k, v := range r.F {
				rec[k] = v
			}
			return inputs.Row{Key: inputs.RowKey(r.ID), Label: r.F[label], Texts: texts, Record: rec}
		},
	}
}

// EmploymentSource feeds the Employment Status history table.
func (h *Hrprofile) EmploymentSource() inputs.DataSource {
	return slice(h.employment, []string{"date", "status", "comment"}, "date")
}

// JobSource feeds the Job Information history table.
func (h *Hrprofile) JobSource() inputs.DataSource {
	return slice(h.job, []string{"date", "location", "department", "title", "reports"}, "date")
}

// CompSource feeds the Compensation history table.
func (h *Hrprofile) CompSource() inputs.DataSource {
	return slice(h.comp, []string{"date", "rate", "per", "type", "reason"}, "date")
}

// LeaveSource feeds the Time Off history table, filtered by the year picker.
func (h *Hrprofile) LeaveSource() inputs.DataSource {
	var rows []entry
	for _, r := range h.leave {
		if r.F["year"] == h.year {
			rows = append(rows, r)
		}
	}
	return slice(rows, []string{"date", "type", "days", "status", "note"}, "date")
}

// UpcomingSource feeds the Upcoming Time Off table.
func (h *Hrprofile) UpcomingSource() inputs.DataSource {
	return slice(h.upcoming, []string{"when", "what", "status"}, "when")
}

// person is one direct report.
type person struct{ ID, Name, Title, Email string }

var sampleReports = []person{
	{"r1", "Aiko Tanaka", "Product Designer", "aiko.tanaka@example.com"},
	{"r2", "Marcus Bell", "Visual Designer", "marcus.bell@example.com"},
	{"r3", "Sofia Lindqvist", "UX Researcher", "sofia.lindqvist@example.com"},
	{"r4", "Tomas Herrera", "Design Technologist", "tomas.herrera@example.com"},
}

// ReportsSource feeds the left rail's direct reports list.
func (h *Hrprofile) ReportsSource() inputs.DataSource {
	var items []person
	q := strings.ToLower(strings.TrimSpace(h.query))
	for _, p := range sampleReports {
		if q == "" || strings.Contains(strings.ToLower(p.Name+" "+p.Title), q) {
			items = append(items, p)
		}
	}
	return &inputs.SliceSource[person]{
		Items: items,
		Key:   func(p person) inputs.RowKey { return inputs.RowKey(p.ID) },
		Row: func(p person) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(p.ID), Label: p.Name, Icon: "person",
				Texts:  []string{p.Name},
				Record: map[string]any{"name": p.Name, "title": p.Title, "email": p.Email},
			}
		},
	}
}

// balance is one time-off bucket.
type balance struct {
	Name, Icon, Left, Accrued, Used string
}

var sampleBalances = []balance{
	{"Vacation", "calendar_month", "12.5", "20.0", "7.5"},
	{"Sick", "favorite", "8.0", "10.0", "2.0"},
	{"Personal", "star", "2.0", "3.0", "1.0"},
}

// BalancesSource feeds the Time Off Balances table: one row per bucket, the
// policy name with its icon in the first column and the day counts after it.
func (h *Hrprofile) BalancesSource() inputs.DataSource {
	return &inputs.SliceSource[balance]{
		Items: sampleBalances,
		Key:   func(b balance) inputs.RowKey { return inputs.RowKey(b.Name) },
		Row: func(b balance) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(b.Name), Label: b.Name, Icon: b.Icon,
				Texts:  []string{b.Name, b.Left, b.Accrued, b.Used},
				Record: map[string]any{"policy": b.Name, "left": b.Left, "accrued": b.Accrued, "used": b.Used},
			}
		},
	}
}

// selectReport shows the clicked direct report's title and email under the list.
func (h *Hrprofile) selectReport(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		return
	}
	if l, ok := core.FindByID(h, "hrp-reports-email").(*inputs.Label); ok {
		v, _ := ev.Node.Record["email"].(string)
		l.SetText(v)
	}
}

// filterReports narrows the direct-reports list to the people matching the
// search box.
func (h *Hrprofile) filterReports(q string) {
	h.query = q
	if t, ok := core.FindByID(h, "hrp-reports").(*inputs.Tree); ok {
		t.SetSource(h.ReportsSource())
	}
}

// wireRequestMenu gives the "Request a Change" menu its behaviour: picking an
// item opens the Job tab and starts a new entry in the matching history. The
// items are declared in Build; a Button.Menu item cannot carry a handler there
// yet, so the click targets are attached to the declared items here.
func (h *Hrprofile) wireRequestMenu() {
	btn, ok := core.FindByID(h, "hrp-request").(*inputs.Button)
	if !ok {
		return
	}
	kinds := []string{"job", "comp", "employment"}
	for i := range btn.Menu {
		if i >= len(kinds) {
			break
		}
		kind := kinds[i]
		btn.Menu[i].OnClick = func() {
			if tv, ok := core.FindByID(h, "hrp-tabs").(*inputs.TabView); ok {
				tv.Select(1)
			}
			h.addEntry(kind)
		}
	}
}

// rowsChanged keeps the backing history in step with the table: a row the user
// deleted is dropped from its slice and the table is served again.
func (h *Hrprofile) rowsChanged(kind string, ev inputs.RowsChanged) {
	if ev.Kind != inputs.RowsDeleted {
		return
	}
	drop := func(rows []entry) []entry {
		out := rows[:0:0]
		for _, r := range rows {
			if inputs.RowKey(r.ID) != ev.Key {
				out = append(out, r)
			}
		}
		return out
	}
	switch kind {
	case "employment":
		h.employment = drop(h.employment)
	case "job":
		h.job = drop(h.job)
	case "comp":
		h.comp = drop(h.comp)
	}
	h.rebind()
}

// addEntry prepends a new sample row to one of the three Job-tab histories and
// rebinds its table.
func (h *Hrprofile) addEntry(kind string) {
	h.nextID++
	id := fmt.Sprintf("new-%d", h.nextID)
	switch kind {
	case "employment":
		h.employment = append([]entry{e(id, "date", "2026-12-01", "status", "Full-Time", "comment", "New entry")}, h.employment...)
	case "job":
		h.job = append([]entry{e(id, "date", "2026-12-01", "location", "Austin, TX", "department", "Design", "title", "Staff Product Designer", "reports", "Daniel Reyes")}, h.job...)
	case "comp":
		h.comp = append([]entry{e(id, "date", "2026-12-01", "rate", "$138,000.00", "per", "Year", "type", "Salary", "reason", "Annual review")}, h.comp...)
	}
	h.rebind()
}

// filterYear re-serves the history table for the picked year.
func (h *Hrprofile) filterYear(ev inputs.ComboChangeEvent) {
	h.year = ev.Value
	h.rebind()
}

// requestTimeOff files a pending request into the upcoming list.
func (h *Hrprofile) requestTimeOff() {
	h.nextID++
	h.upcoming = append(h.upcoming, e(fmt.Sprintf("up-%d", h.nextID), "when", "Apr 5, 2027", "what", "Vacation, 1 working day", "status", "pending"))
	h.rebind()
}

// rebind re-serves every bound table from the receiver's current rows.
func (h *Hrprofile) rebind() {
	set := func(id string, src inputs.DataSource) {
		if t, ok := core.FindByID(h, id).(*inputs.Tree); ok {
			t.SetSource(src)
		}
	}
	set("hrp-employment-table", h.EmploymentSource())
	set("hrp-job-table", h.JobSource())
	set("hrp-comp-table", h.CompSource())
	set("hrp-leave-table", h.LeaveSource())
	set("hrp-upcoming", h.UpcomingSource())
}
