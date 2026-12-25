package pages

import (
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/ticketcmd"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/inputs"
)

// HostEnv groups the app-level services MainPage builds once and threads
// into pages at Wire time: the action registry, the shell toast sink,
// the shell alert strip, the ambient ticket selection, and fonts. One
// struct instead of five parameters so the next service joins the struct,
// never every Wire signature. Zero value is usable: Notify no-ops, Alert is
// absent, Tickets is a fresh provider, Fonts nil.
type HostEnv struct {
	Commands *action.Registry
	Notify   notify.Func
	Alert    Alerter
	Tickets  *ticketcmd.Provider
	Fonts    *fontstore.Env
}

// NewHostEnv builds the service set around an action registry. Notify
// defaults to a no-op until the shell's toast slot is bound; Alert stays
// nil until the shell's alert strip is bound.
func NewHostEnv(commands *action.Registry) HostEnv {
	return HostEnv{
		Commands: commands,
		Notify:   notify.Func(nil),
		Tickets:  ticketcmd.NewProvider(),
	}
}

// Alerter presents shell-level alert messages on whatever strip the
// active shell reserves. Nil means no strip is bound — callers check
// before presenting, so a layout edit that drops the strip degrades
// gracefully instead of panicking.
type Alerter interface {
	ShowError(body string)
	ShowWarning(body string)
	ShowInfo(body string)
}

// alertBanner adapts a live *inputs.NotificationList to Alerter, mirroring
// the tone routing the build report needs: error and warning go through
// their dedicated surface-preserving calls, info sets the severity and
// body explicitly.
type alertBanner struct {
	alert *inputs.NotificationList
}

// AlertBannerFor binds the named alert widget, or nil when the layout
// carries no alert strip.
func AlertBannerFor(alert *inputs.NotificationList) Alerter {
	if alert == nil {
		return nil
	}
	return alertBanner{alert: alert}
}

func (a alertBanner) ShowError(body string)   { a.alert.ShowError(body) }
func (a alertBanner) ShowWarning(body string) { a.alert.ShowWarning(body) }
func (a alertBanner) ShowInfo(body string) {
	a.alert.SetSeverity(inputs.NoticeInfo)
	a.alert.SetBody(body)
	a.alert.Show()
}

// The shell's toast Topics. A Topic names what a message is about, as
// `operation:subject` (notify.Note): `save:` plus the page's path, `open:`
// plus the file, `schema:` plus the table. The two halves of one operation on
// one subject — the failure and the success that replaces it — share one
// Topic, so the shell shows the newest note for that subject and never stacks
// a success on top of its own earlier failure.
//
// The constants hold the `operation:` half; callers append the subject. The
// ones that name a whole page (undo, redo, export, preview, rename, page,
// task, ...) carry no subject of their own and are used bare.
const (
	// saveTopic is every document save: "save:" plus the path. The canvas's
	// own Save, the Files page's editor saves, the unsaved-changes sweep and
	// a Save As all report here, so a retry that works replaces the failure
	// that came before it.
	saveTopic = "save:"
	// saveAllTopic is the roll-up of a Save All, where one Topic carries the
	// outcome of every file at once.
	saveAllTopic = "saveall:"
	// openTopic is one file open: "open:" plus the path.
	openTopic = "open:"
	// buildTopic is one Go build of the native editor: "build:" plus the
	// directory it builds.
	buildTopic = "build:"
	// exportTopic is the standalone-Go export.
	exportTopic = "export:"
	// previewTopic is the browser preview of a page.
	previewTopic = "preview:"
	// renameTopic is a canvas tab's rename, whose companion update can fail
	// after the rename itself worked.
	renameTopic = "rename:"
	// schemaTopic is the data-schema page, bare for the page's own complaints
	// and "schema:" plus the table for one table's edit.
	schemaTopic = "schema:"
	// schemaBusyTopic is "schema-busy:" plus the table, for refusing a second
	// schema edit of a table while one runs; on a Topic of its own so the
	// refusal never replaces the running edit's progress toast.
	schemaBusyTopic = "schema-busy:"
	// staleBindingsTopic warns that bound columns are no longer in the
	// server schema.
	staleBindingsTopic = "bindings:"
	// undoTopic and redoTopic are the two verbs' own Topics, used only by
	// their refusals: a step that worked is dropped, so nothing replaces a
	// message either way.
	undoTopic = "undo:"
	redoTopic = "redo:"
	// projectTopic is opening or creating a project.
	projectTopic = "project:"
	// serverTopic is "server:" plus the project directory, for the server the
	// editor tabs talk to.
	serverTopic = "server:"
	// startupTopic is a project the shell was told to open at launch.
	startupTopic = "startup:"
	// seedsTopic is the templates page, bare for the page's own complaints and
	// "seeds:" plus the template's slug for one template's save or delete.
	seedsTopic = "seeds:"
	// pageTopic is creating a page from the rail.
	pageTopic = "page:"
	// taskTopic is filing a ticket from the templates page.
	taskTopic = "task:"
	// explorerTopic is the Files page's own explorer complaints.
	explorerTopic = "explorer:"
	// unsavedTopic is "<path> has unsaved changes", one per path: a note with
	// empty Text takes it away once the file is saved.
	unsavedTopic = "unsaved:"
	// docxTopic refuses to open a DOCX as plain text.
	docxTopic = "docx:"
	// voiceTopic is a voice command that failed; the next recording takes the
	// message away.
	voiceTopic = "voice:"
)

// topicOr falls back to def when topic is empty, so a caller that names no
// subject of its own still reports on the operation's own Topic.
func topicOr(topic, def string) string {
	if topic == "" {
		return def
	}
	return topic
}
