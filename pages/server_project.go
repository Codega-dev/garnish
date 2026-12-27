package pages

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectfs"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/serverproject"
	"example.com/garnish/app/session"
	"example.com/garnish/app/userconfig"
	"example.com/garnish/app/viewer"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// topBarServerID is the button beside the project's name that says where the project
// stands with the server.
const topBarServerID = "topbar-server"

// Topics of the notes about the project on the server.
const (
	serverProjectTopic = "server-project"
	signOutTopic       = "server-project:sign-out"
)

// ServerProject lets the browser build work on projects in the server's repository. It
// shows what app/serverproject's Host says, in the button beside the project's name, and
// it holds the dialogs for what the person can do: open and create projects, change the
// version, publish, discard, and settle files that two people changed. The desktop has
// none.
//
// It is in no layout: its dialogs show themselves over the shell. The shell calls frame
// every frame.
//
// **invariant:** the UI goroutine never waits for the Host; what blocks runs in work or a
// goroutine of its own, and its outcome comes back through post.
type ServerProject struct {
	*core.BaseWidget
	shell *MainPage
	host  *serverproject.Host
	seam  serverSeam

	token   string    // the sign-in that was last acted on
	coming  bool      // SignIn runs
	retry   time.Time // when to try it again, after it failed
	unsaved bool      // what the browser was last told
	edited  bool      // whether the Designer had unsaved edits in the last frame
	shown   serverproject.Line
	linked  bool // the page was opened with a link to one of its pages
	atStart int  // the shell's page then

	cancel context.CancelFunc // of the work that runs, nil when none does
	open   openState
	filed  filesState
	ask    question

	mu    sync.Mutex
	posts []func()
}

// serverSeam is what a ServerProject has from the browser and the server; tests replace it.
type serverSeam struct {
	config func(tabs *tabFiles) serverproject.Config
	who    func(ctx context.Context, token string) (string, error)
	root   string // the working directory without a project
	// setUnsaved has the browser ask before it closes a tab with unsaved edits.
	setUnsaved func(bool)
}

var newServerSeam = func() serverSeam {
	endpoint := gql.CurrentServerURL()
	return serverSeam{
		config: func(tabs *tabFiles) serverproject.Config {
			return serverproject.Config{
				Storage: serverproject.Browser(),
				Remote: func(token func() string) projectsync.Remote {
					return projectsync.NewHTTPRemote(func() (string, string) { return endpoint, token() })
				},
				Server: endpoint,
				Busy:   tabs.Busy,
				Watch: func(ctx context.Context, token string, changed func()) {
					serverproject.WatchMain(ctx, endpoint, token, changed)
				},
			}
		},
		who: func(ctx context.Context, token string) (string, error) {
			return serverproject.Who(ctx, userconfig.Path("viewer.json", "viewer.json"), token, func(ctx context.Context) (string, error) {
				ctx, cancel := context.WithTimeout(ctx, 10*time.Second) // then as offline
				defer cancel()
				return viewer.ID(ctx, gql.New(endpoint, token))
			})
		},
		root:       projectfs.Root,
		setUnsaved: projectfs.SetUnsaved,
	}
}

// newServerProject joins the shell's Designer to the projects on the server. linked says
// that the page was opened with a link.
func newServerProject(shell *MainPage, linked bool) *ServerProject {
	p := &ServerProject{BaseWidget: core.NewBaseWidget("server-project"), shell: shell, seam: newServerSeam(), linked: linked}
	p.SetSelf(p)
	p.Build()
	tabs := newTabFiles(func(fn func() error) error { return p.host.Exclusive(fn) }, p.askClash)
	p.host = serverproject.New(p.seam.config(tabs))
	shell.designer.tabs = tabs
	shell.designer.startProject = p.newProject
	shell.designer.createProject = p.create
	if settings := shellPageOf[*Settings](shell.shell); settings != nil {
		settings.leave = p.leave
	}
	if shell.shell != nil {
		p.atStart = shell.shell.Active()
	}
	serverproject.OnPage(p.host.SetVisible, func() {
		p.host.Focused()
		p.post(func() { p.retry = time.Now() })
	})
	shell.AddUnmountCancel(func() {
		p.stopWork()
		go p.host.Close()
	})
	return p
}

// post has fn run on the UI goroutine in the next frame. Any goroutine may call it.
func (p *ServerProject) post(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.posts = append(p.posts, fn)
}

// retryAfter is how often a sign-in that failed, offline for example, is tried again.
const retryAfter = 30 * time.Second

func (p *ServerProject) frame() {
	p.mu.Lock()
	posts := p.posts
	p.posts = nil
	p.mu.Unlock()
	for _, fn := range posts {
		fn()
	}
	token := appsettings.Load().DataToken()
	failed := token != "" && p.host.State().NoCopy != nil && time.Now().After(p.retry)
	if !p.coming && (token != p.token || failed) {
		p.token = token
		p.signedIn()
	}
	files, changed := p.host.Changed()
	if len(files) > 0 {
		p.shell.designer.filesChanged(files)
		p.shell.RefreshWindowTitle()
	}
	if changed {
		p.refresh()
	}
	p.shell.designer.tabs.look(p.shell.designer)
	if unsaved := p.shell.HasUnsavedChanges(); unsaved != p.unsaved {
		p.unsaved = unsaved
		p.seam.setUnsaved(unsaved)
	}
	if edited := p.shell.designer.HasUnsavedChanges(); edited != p.edited {
		p.edited = edited
		p.refresh()
	}
}

// signedIn follows the sign-in to p.token, or its end when it is "": the person's copy
// comes, with the project they had open, and another person's goes.
func (p *ServerProject) signedIn() {
	token := p.token
	if p.coming || token == "" && p.host.State().User == "" {
		return
	}
	_, failures := p.shell.designer.SaveAllCanvases() // they are of whoever was here before
	if len(failures) > 0 && p.shell.designer.projectRoot != "" {
		p.note(notify.Error, "Not saved: "+strings.Join(failures, "; "))
	}
	p.coming = true
	go func() {
		ctx := context.Background()
		var err error
		if token == "" {
			var kept int
			if kept, err = p.host.SignOut(ctx, false); err == nil {
				p.post(func() { p.sayKept(kept) })
			}
		} else if err = p.host.SignIn(ctx, token, p.seam.who); err == nil {
			if folder, ok := p.host.Last(); ok && p.host.State().Project == nil {
				err = p.host.Open(ctx, folder, nil)
			}
		}
		p.post(func() {
			p.coming, p.retry = false, time.Now().Add(retryAfter)
			// Why there is no copy stands beside the project's name.
			if why := serverproject.Explain(err); why != "" && p.host.State().NoCopy == nil {
				p.note(notify.Error, "Could not open your last project. "+why)
			}
			p.follow(true)
		})
	}()
}

// follow has the Designer show the project that the Host has open. When it is restored
// after a start, the page in front stays there if a link or the person chose it.
func (p *ServerProject) follow(restored bool) {
	d := p.shell.designer
	open := p.host.State().Project
	p.refresh()
	if open == nil {
		if d.projectRoot != "" {
			_ = os.Chdir(p.seam.root)
			d.closeProject()
		}
		return
	}
	if open.Dir == d.projectRoot {
		return
	}
	place := session.Load().ForProject(open.Dir) // before opening it saves another
	_ = os.Chdir(open.Dir)
	d.quiet = restored
	d.OpenProject(open.Dir, p.shell.env.Notify)
	if place.Restorable() && place.Document != resolveProjectEntry(open.Dir) {
		d.OpenCanvasTab(place.Document)
	}
	d.quiet = false
	if sh := p.shell.shell; restored && !p.linked && sh != nil && sh.Active() == p.atStart && place.Tab >= 0 && place.Tab < sh.PageCount() {
		sh.Select(place.Tab)
	}
	p.linked = false
}

func (p *ServerProject) note(kind notify.Kind, text string) {
	p.shell.showNote(notify.Note{Topic: serverProjectTopic, Kind: kind, Text: text})
}

// work runs fn, which may wait for the server, and then done with its error on the UI
// goroutine. It ends the work before it. Nothing is done after stopWork.
func (p *ServerProject) work(fn func(ctx context.Context) error, done func(error)) {
	p.stopWork()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() {
		err := fn(ctx)
		p.post(func() {
			if ctx.Err() != nil {
				return
			}
			p.stopWork()
			done(err)
		})
	}()
}

func (p *ServerProject) stopWork() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

// refresh shows the Host's state in the bar and in the dialogs that are open.
func (p *ServerProject) refresh() {
	st := p.host.State()
	line := st.Line()
	p.shown = line
	if btn, ok := core.FindByID(p.shell, topBarServerID).(*inputs.Button); ok {
		icon := map[serverproject.Tone]string{serverproject.Calm: "cloud_done", serverproject.Working: "sync",
			serverproject.Warning: "warning"}[line.Tone]
		if line.Text == "" && st.User != "" && !p.coming {
			line.Text, icon = "Open a project…", "folder_open"
		}
		if p.edited && st.Project != nil && line.Tone == serverproject.Calm {
			line.Text, line.Why, icon = "Not saved yet", "An open page has edits that are not saved. "+line.Text+" is what was saved before.", "edit"
		}
		btn.SetVisible(line.Text != "")
		btn.SetText(line.Text)
		if p.shell.barCompact {
			btn.SetText("")
		}
		btn.SetStartIcon(icon)
		tip := "" // the menu says why; a tooltip would lie over it
		if p.shell.barCompact {
			tip = line.Text
		}
		btn.SetTooltip(tip)
		btn.Menu = nil
		if p.shown.Text != "" {
			btn.Menu = p.menu(line)
		}
		btn.Repaint()
	}
	if p.dialog("server-open-dialog").IsOpen() {
		p.showOpen()
	}
	if p.dialog("server-files-dialog").IsOpen() && p.filed.clash == nil {
		p.showFiles()
	}
}

// pickServerProject is a click on the button that shows no project's state.
func (s *MainPage) pickServerProject() {
	if s.server != nil && s.server.shown.Text == "" {
		s.server.showOpenDialog()
	}
}

// menu is what can be done with the project as it is now.
func (p *ServerProject) menu(line serverproject.Line) []menus.MenuItem {
	st := p.host.State()
	items := []menus.MenuItem{{Label: line.Text, Detail: line.Why, Disabled: true}}
	add := func(when bool, label string, do func()) {
		if when {
			items = append(items, menus.MenuItem{Label: label, OnClick: do})
		}
	}
	y := st.Sync
	gone := errors.Is(y.Err, projectsync.ErrDraftGone)
	open := st.Project != nil
	add(st.NoCopy != nil, "Try again", p.signedIn)
	add(open && len(y.Conflicts) > 0, "Settle conflicts…", p.showFilesDialog)
	add(open && gone, "Keep my changes in a new draft", p.sendNow)
	add(open && !gone && y.Err != nil && !y.Saved(), "Send the changes now", p.sendNow)
	add(open && y.Draft != "", "Publish…", p.askPublish)
	add(open, "Switch version…", p.switchVersion)
	add(open && len(y.Conflicts) == 0 && len(p.fileRows()) > 0, "See files…", p.showFilesDialog)
	add(open && y.Draft != "", "Discard draft…", p.askDiscard)
	add(open && y.Draft == "" && !y.Saved(), "Discard my changes…", p.askDiscard)
	add(open, "Close project", p.closeProject)
	return items
}

func (p *ServerProject) sendNow() {
	p.work(func(ctx context.Context) error {
		return p.host.Do(func(e *projectsync.Engine) error { return e.Flush(ctx) })
	}, p.report)
}

// report tells how something ended that has no dialog of its own.
func (p *ServerProject) report(err error) {
	p.note(notify.Error, serverproject.Explain(err))
	p.refresh()
}

func (p *ServerProject) closeProject() {
	p.guard(func() {
		p.work(p.host.CloseProject, func(err error) {
			p.report(err)
			p.follow(false)
		})
	})
}

// guard runs next once no tab of the open project has edits that it would lose.
func (p *ServerProject) guard(next func()) {
	if d := p.shell.designer; d.projectRoot != "" && d.HasUnsavedChanges() {
		d.confirmSwitchProject(next)
		return
	}
	next()
}

// --- open a project, or another version of it ---

// openState is the dialog with the versions and projects.
type openState struct {
	switching bool // another version of the open project, not a project
	drafts    []projectsync.Draft
	projects  []projectsync.Project
	err       error
	loading   bool // the lists
	opening   bool
}

// mainPick stands for the main version in the picker, whose options need a value.
const mainPick = "\x00main"

// showOpenDialog lists the projects of the version that is open now.
func (p *ServerProject) showOpenDialog() {
	p.guard(func() { p.showVersionsDialog(false) })
}

func (p *ServerProject) switchVersion() {
	p.guard(func() { p.showVersionsDialog(true) })
}

func (p *ServerProject) showVersionsDialog(switching bool) {
	d := p.dialog("server-open-dialog")
	d.Title = "Open project"
	p.button("server-open-ok").SetText("Open")
	if switching {
		d.Title = "Switch version"
		p.button("server-open-ok").SetText("Switch")
	}
	p.open = openState{switching: switching}
	p.setVersions(p.host.State().Sync.Draft)
	d.OpenIn(p.shell)
	p.loadProjects(true)
}

// setVersions fills the picker and picks the version with that id.
func (p *ServerProject) setVersions(id string) {
	options := []inputs.ComboOption{{Value: mainPick, Label: "Main version"}}
	known := id == ""
	for _, d := range p.open.drafts {
		options = append(options, inputs.ComboOption{Value: d.ID, Label: draftLabel(d, time.Now())})
		known = known || d.ID == id
	}
	if !known {
		options = append(options, inputs.ComboOption{Value: id, Label: id})
	}
	if id == "" {
		id = mainPick
	}
	pick := p.combo("server-open-version")
	pick.SetOptionPairs(options)
	pick.SetValue(id)
	pick.Layout(pick.Bounds()) // else the picture keeps the old value, see wikipage's bar
}

func draftLabel(d projectsync.Draft, now time.Time) string {
	parts := []string{d.ID}
	if d.Name != "" && d.Name != d.ID {
		parts = append(parts, d.Name)
	}
	if d.Creator != "" {
		parts = append(parts, d.Creator)
	}
	if !d.Updated.IsZero() {
		parts = append(parts, age(d.Updated, now))
	}
	return strings.Join(parts, " · ")
}

// age says when t was, for a person.
func age(t, now time.Time) string {
	switch days := int(now.Sub(t).Hours() / 24); {
	case now.Sub(t) < time.Hour:
		return "just now"
	case days == 0:
		return t.Local().Format("today 15:04")
	case days < 7:
		return serverproject.Count(days, "day") + " ago"
	}
	return t.Local().Format("2 Jan 2006")
}

func (p *ServerProject) version() string {
	if v := p.combo("server-open-version").Value(); v != mainPick {
		return v
	}
	return ""
}

func (p *ServerProject) versionPicked() {
	if !p.open.opening && !p.open.switching { // no list depends on it when switching
		p.loadProjects(false)
	}
}

// loadProjects asks for the projects of the picked version, and for the drafts too with
// drafts.
func (p *ServerProject) loadProjects(drafts bool) {
	id := p.version()
	p.open.loading, p.open.err, p.open.projects = true, nil, nil
	p.setRows("server-open-list", nil)
	p.showOpen()
	var ds []projectsync.Draft
	var ps []projectsync.Project
	p.work(func(ctx context.Context) (err error) {
		r := p.host.Remote()
		if drafts {
			if ds, err = projectsync.Drafts(ctx, r); err != nil {
				return err
			}
		}
		if !p.open.switching {
			ps, err = projectsync.Projects(ctx, r, id)
		}
		return err
	}, func(err error) {
		p.open.loading, p.open.err, p.open.projects = false, err, ps
		if no := p.host.State().NoCopy; no != nil {
			p.open.err = no
		}
		if drafts && err == nil {
			p.open.drafts = ds
			p.setVersions(id)
		}
		labels := make([]string, len(ps))
		at := 0
		for i, one := range ps {
			labels[i] = projectLabel(one)
			if open := p.host.State().Project; open != nil && open.Folder == one.Folder {
				at = i
			}
		}
		p.setRows("server-open-list", labels)
		p.selectRow("server-open-list", at)
		p.showOpen()
	})
}

func projectLabel(p projectsync.Project) string {
	switch {
	case p.Folder == "":
		return p.Name
	case strings.EqualFold(p.Name, p.Folder):
		return p.Name
	}
	return p.Name + " · " + p.Folder
}

// showOpen brings the dialog's note and buttons up to date.
func (p *ServerProject) showOpen() {
	o := &p.open
	st := p.host.State()
	note := ""
	switch {
	case o.opening && st.Opening != nil && st.Opening.ToLoad > 0:
		note = fmt.Sprintf("Loading %d of %d files…", st.Opening.Loaded, st.Opening.ToLoad)
	case o.opening:
		note = "Opening…"
	case o.loading:
		note = "Asking the server…"
	case o.err != nil:
		note = serverproject.Explain(o.err)
	case o.switching:
		note = "Your changes so far are sent to the draft they are in."
		if st.Sync.Draft == "" && st.Sync.Saved() {
			note = "A draft holds changes that are not published yet. The first change to the main version starts a new one."
		}
	case len(o.projects) == 0:
		note = "This version has no projects yet. Create the first one."
	}
	p.label("server-open-note", note)
	list := p.tree("server-open-list")
	list.SetVisible(!o.switching && len(o.projects) > 0)
	p.combo("server-open-version").SetEnabled(!o.opening)
	p.button("server-open-new").SetVisible(!o.switching && !o.opening && !o.loading && o.err == nil)
	ready := !o.opening && !o.loading && o.err == nil
	if !o.switching {
		ready = ready && p.pickedRow("server-open-list") >= 0
	}
	p.button("server-open-ok").SetEnabled(ready)
	p.dialog("server-open-dialog").Repaint()
}

func (p *ServerProject) openPicked() {
	o := &p.open
	if o.opening || o.loading {
		return
	}
	folder, draft := "", p.version()
	if o.switching {
		open := p.host.State().Project
		if open == nil {
			return
		}
		folder = open.Folder
		// guard has asked: edits that are left are not wanted, and the engine replaces no
		// file while there are some.
		d := p.shell.designer
		d.eachCanvas(func(_ int, c *widgets.Canvas) {
			if c.IsDirty() && exists(c.Path) {
				_ = d.reloadCanvas(c)
			}
		})
		d.tabs.look(d)
	} else {
		i := p.pickedRow("server-open-list")
		if i < 0 || i >= len(o.projects) {
			return
		}
		folder = o.projects[i].Folder
	}
	o.opening, o.err = true, nil
	p.showOpen()
	p.work(func(ctx context.Context) error { return p.host.Open(ctx, folder, &draft) }, func(err error) {
		o.opening, o.err = false, err
		p.follow(false)
		if err != nil {
			p.showOpen()
			return
		}
		p.closeOpen()
	})
}

// closeOpen closes the dialog, and gives up what it waits for.
func (p *ServerProject) closeOpen() { p.dialog("server-open-dialog").Close() }

// newProject shows the wizard, which asks for a folder of the repository here.
func (p *ServerProject) newProject() {
	p.closeOpen()
	if no := p.host.State(); no.User == "" {
		why := serverproject.Explain(no.NoCopy)
		if why == "" {
			why = "Your projects are still being fetched. Try again in a moment."
		}
		p.note(notify.Warning, why)
		return
	}
	p.guard(func() { p.shell.designer.showNewProjectDialog(p.shell.env.Notify) })
}

// create makes the wizard's project. done gets what went wrong, "" for nothing.
func (p *ServerProject) create(name string, opts ProjectOptions, done func(why string)) {
	p.work(func(ctx context.Context) error {
		return p.host.Create(ctx, name, func(dir string) error { return CreateNewProjectWithOptions(dir, opts) })
	}, func(err error) {
		p.follow(false)
		done(serverproject.Explain(err))
	})
}

// --- publish and discard ---

// question is what the asking dialog is about. do runs when the person agrees; it calls
// done with what went wrong, or "" to close the dialog.
type question struct {
	title, body, ok string
	text            string // the label of a line to fill in, "" for none
	do              func(text string, done func(why string))
	running         bool
}

func (p *ServerProject) askFor(q question) {
	p.ask = q
	d := p.dialog("server-ask-dialog")
	d.Close()
	d.Title = q.title
	p.label("server-ask-body", q.body)
	p.label("server-ask-error", "")
	in, _ := p.find("server-ask-text").(*inputs.TextInput)
	in.SetVisible(q.text != "")
	in.SetLabel(q.text)
	in.SetText("")
	p.button("server-ask-ok").SetText(q.ok)
	p.button("server-ask-ok").SetEnabled(true)
	d.OpenIn(p.shell)
}

func (p *ServerProject) answer() {
	if p.ask.running {
		return
	}
	p.ask.running = true
	p.button("server-ask-ok").SetEnabled(false)
	p.label("server-ask-error", "")
	in, _ := p.find("server-ask-text").(*inputs.TextInput)
	p.ask.do(strings.TrimSpace(in.Text()), func(why string) {
		p.ask.running = false
		if why == "" {
			p.closeAsk()
			return
		}
		p.button("server-ask-ok").SetEnabled(true)
		p.label("server-ask-error", why)
	})
}

func (p *ServerProject) closeAsk() { p.dialog("server-ask-dialog").Close() }

func (p *ServerProject) askPublish() {
	body := "Everything in draft " + p.host.State().Sync.Draft + " becomes the main version, for everybody."
	if labels := p.shell.designer.DirtyCanvasLabels(); len(labels) > 0 {
		body += " Edits that are not saved stay out of it: " + summarizeUnsaved(labels) + "."
	}
	p.askFor(question{title: "Publish", body: body, ok: "Publish", text: "What changed (optional)",
		do: func(text string, done func(string)) {
			p.work(func(ctx context.Context) error {
				return p.host.Do(func(e *projectsync.Engine) error { return e.Publish(ctx, text) })
			}, func(err error) {
				p.refresh()
				done(serverproject.Explain(err))
				switch {
				case err == nil:
					p.note(notify.Success, "Published.")
				case len(p.host.State().Sync.Conflicts) > 0:
					p.closeAsk()
					p.showFilesDialog()
				}
			})
		}})
}

// askDiscard says what goes before it goes.
func (p *ServerProject) askDiscard() {
	draft := p.host.State().Sync.Draft
	lost := map[string]bool{}
	for _, f := range p.host.State().Sync.Waiting {
		lost[f] = true
	}
	p.work(func(ctx context.Context) error {
		if draft == "" {
			return nil
		}
		cs, err := p.host.Remote().Changes(ctx, draft)
		for _, c := range cs {
			lost[c.Path] = true
		}
		return err
	}, func(err error) {
		if err != nil {
			p.report(err)
			return
		}
		q := question{title: "Discard my changes?", ok: "Discard",
			body: "This gives up the changes to " + listFiles(lost) + " that are only in this browser. It cannot be undone."}
		if draft != "" {
			q.title = "Discard draft " + draft + "?"
			q.body = "This deletes the draft for everybody, with its changes to " + listFiles(lost) + ". It cannot be undone."
		}
		q.do = func(_ string, done func(string)) {
			p.work(func(ctx context.Context) error {
				return p.host.Do(func(e *projectsync.Engine) error { return e.DiscardDraft(ctx) })
			}, func(err error) {
				p.refresh()
				done(serverproject.Explain(err))
			})
		}
		p.askFor(q)
	})
}

func listFiles(set map[string]bool) string {
	names := pagePaths(asPageFiles(set))
	if len(names) == 0 {
		return "no files"
	}
	return serverproject.Count(len(names), "file") + " (" + summarizeUnsaved(names) + ")"
}

func asPageFiles(set map[string]bool) pageFiles {
	out := pageFiles{}
	for p := range set {
		out[p] = nil
	}
	return out
}

// --- sign out ---

// leave runs next, which signs the person out, when their work is where it can be: on the
// server, or stored in this browser. Else it asks.
func (p *ServerProject) leave(next func()) {
	p.shell.ConfirmUnsavedClose(func() {
		p.shell.showNote(notify.Note{Topic: signOutTopic, Kind: notify.Progress, Text: "Sending your last changes…"})
		p.signOut(false, next, func(why string) {})
	})
}

func (p *ServerProject) signOut(lose bool, next func(), done func(why string)) {
	kept := 0
	p.work(func(ctx context.Context) (err error) {
		kept, err = p.host.SignOut(ctx, lose)
		return err
	}, func(err error) {
		p.sayKept(0)
		if err != nil && !lose {
			body := "This browser could not put your projects away: " + err.Error() + ". Signing out may lose changes that the server does not have."
			if errors.Is(err, serverproject.ErrNotKept) {
				body = serverproject.Count(kept, "change") + " could not be sent, and this browser cannot store what was not sent. Signing out loses it."
			}
			p.askFor(question{title: "Sign out and lose changes?", body: body, ok: "Sign out",
				do: func(_ string, done func(string)) { p.signOut(true, next, done) }})
			return
		}
		done("")
		p.token = "" // it goes now, and there is nothing left to do then
		p.follow(false)
		p.shell.designer.closeAllCanvases() // also what belongs to no project
		next()
		p.sayKept(kept)
	})
}

// sayKept says after a sign-out that n changes are only in this browser.
func (p *ServerProject) sayKept(n int) {
	text := ""
	if n > 0 {
		text = "Not on the server yet: " + serverproject.Count(n, "change") + ", kept in this browser until you sign in again."
	}
	p.shell.showNote(notify.Note{Topic: signOutTopic, Kind: notify.Warning, Text: text})
}

// --- files ---

// fileRow is a file, or a group of them, that is not simply on the server.
type fileRow struct {
	label, note string
	conflict    string // the path to settle
	missing     bool
}

// filesState is the dialog about files. With clash it is about a save that was refused,
// else about the project's Status.
type filesState struct {
	rows  []fileRow
	on    string // the label of the row that is shown
	clash *clashError
	tab   *widgets.Canvas

	base, mine, theirs []byte // of the row that is shown
	loaded             bool
}

// fileRows are the files of the project in folder that are not simply on the server. The
// person knows a file by its path in the project, folder is what all of them share.
func fileRows(folder string, y projectsync.Status) []fileRow {
	var rows []fileRow
	in := func(path string) string { return strings.TrimPrefix(path, folder+"/") }
	special := map[string]bool{}
	for _, c := range y.Conflicts {
		special[c.Path] = true
		note := "You and somebody else changed this file, and " + c.Why + "."
		if c.Main {
			note = "The draft and the main version both changed this file, and " + c.Why + ". It has to be settled before the draft can be published."
		}
		rows = append(rows, fileRow{label: "Conflict: " + in(c.Path), note: note, conflict: c.Path})
	}
	if len(y.Missing) > 0 {
		var gone []string
		for _, f := range y.Missing {
			gone = append(gone, in(f))
		}
		rows = append(rows, fileRow{label: serverproject.Count(len(y.Missing), "missing file"), missing: true,
			note: "These files disappeared from this browser all at once: " + strings.Join(gone, ", ") + ". Delete them from the project, or bring them back from the server?"})
	}
	list := func(kind, note string, files []projectsync.FileNote) {
		for _, f := range files {
			special[f.Path] = true
			why := note
			if f.Why != "" {
				why += " Why: " + f.Why + "."
			}
			rows = append(rows, fileRow{label: kind + in(f.Path), note: why})
		}
	}
	list("Not sent: ", "This file cannot be sent to the server. It is only in this browser.", y.Unsendable)
	var waiting []projectsync.FileNote
	for _, f := range y.Waiting {
		if !special[f] {
			waiting = append(waiting, projectsync.FileNote{Path: f})
		}
	}
	list("Waiting: ", "This change is stored here and has not been sent yet.", waiting)
	list("Not loaded: ", "This browser does not have the file as it is on the server.", y.NotLoaded)
	var ignored []projectsync.FileNote
	for _, f := range y.Ignored {
		ignored = append(ignored, projectsync.FileNote{Path: f})
	}
	list("Only here: ", "A .gitignore of the repository leaves this file out, so it is not sent.", ignored)
	return rows
}

func (p *ServerProject) fileRows() []fileRow {
	s := p.host.State()
	if s.Project == nil {
		return nil
	}
	return fileRows(s.Project.Folder, s.Sync)
}

func (p *ServerProject) showFilesDialog() {
	p.filed = filesState{}
	d := p.dialog("server-files-dialog")
	d.Title = "Files"
	p.showFiles()
	d.OpenIn(p.shell)
}

// askClash shows a save that would have gone over somebody else's work.
func (p *ServerProject) askClash(c *widgets.Canvas, e *clashError) {
	p.filed = filesState{clash: e, tab: c}
	d := p.dialog("server-files-dialog")
	d.Title = "Somebody else changed this page"
	p.showFiles()
	d.OpenIn(p.shell)
}

// showFiles brings the list up to date and shows the row that was shown, or the first.
func (p *ServerProject) showFiles() {
	f := &p.filed
	rows := p.fileRows()
	if f.clash != nil {
		rows = nil
		for _, c := range f.clash.clashes {
			rows = append(rows, fileRow{label: "Conflict: " + p.shell.designer.shownPath(c.path), conflict: c.path,
				note: "Your edits are not saved: this file was changed while you edited it, and " + c.why + ". The choice counts for the whole page."})
		}
	}
	same := len(rows) == len(f.rows)
	for i := range rows {
		same = same && rows[i] == f.rows[i]
	}
	if same && len(rows) > 0 {
		return
	}
	f.rows = rows
	labels := make([]string, len(rows))
	at := 0
	for i, r := range rows {
		labels[i] = r.label
		if r.label == f.on {
			at = i
		}
	}
	p.setRows("server-files-list", labels)
	p.selectRow("server-files-list", at)
	p.filePicked()
}

func (p *ServerProject) row() fileRow {
	if i := p.pickedRow("server-files-list"); i >= 0 && i < len(p.filed.rows) {
		return p.filed.rows[i]
	}
	return fileRow{note: "Every file is on the server."}
}

func (p *ServerProject) filePicked() {
	f := &p.filed
	r := p.row()
	f.on, f.loaded = r.label, false
	p.label("server-files-note", r.note)
	mine, theirs := p.button("server-files-mine"), p.button("server-files-theirs")
	mine.SetVisible(r.conflict != "" || r.missing)
	theirs.SetVisible(r.conflict != "" || r.missing)
	mine.SetEnabled(true)
	theirs.SetEnabled(true)
	mine.SetText("Keep mine")
	theirs.SetText("Use theirs")
	if r.missing {
		mine.SetText("Delete them")
		theirs.SetText("Bring them back")
	}
	p.showVersions()
	switch {
	case r.conflict == "":
	case f.clash != nil:
		for _, c := range f.clash.clashes {
			if c.path == r.conflict {
				f.base, f.mine, f.theirs, f.loaded = c.base, c.mine, c.theirs, true
			}
		}
		p.showVersions()
	default:
		var base, ours, others []byte
		p.work(func(ctx context.Context) error {
			return p.host.Do(func(e *projectsync.Engine) (err error) {
				base, ours, others, err = e.Compare(ctx, r.conflict)
				return err
			})
		}, func(err error) {
			if f.on != r.label {
				return
			}
			if err != nil {
				p.label("server-files-note", r.note+" "+serverproject.Explain(err))
				return
			}
			f.base, f.mine, f.theirs, f.loaded = base, ours, others, true
			p.showVersions()
		})
	}
}

// showVersions shows the version that is picked of a file in conflict.
func (p *ServerProject) showVersions() {
	f := &p.filed
	pick := p.combo("server-files-view")
	pick.SetVisible(f.loaded)
	text := ""
	switch pick.Value() {
	case "What you changed":
		text = versionText(f.mine, serverproject.Changes(string(f.base), string(f.mine)))
	case "Your version":
		text = versionText(f.mine, string(f.mine))
	case "Their version":
		text = versionText(f.theirs, string(f.theirs))
	default:
		text = versionText(f.theirs, serverproject.Changes(string(f.base), string(f.theirs)))
	}
	if ed, ok := p.find("server-files-text").(*editors.Editor); ok {
		ed.SetVisible(f.loaded)
		ed.SetFlavor(editors.PlainTextFlavor{})
		ed.Reload(text)
	}
	p.dialog("server-files-dialog").Repaint()
}

func versionText(file []byte, text string) string {
	switch {
	case file == nil:
		return "The file was deleted."
	case strings.ContainsRune(text, 0):
		return "This file is not text."
	}
	return text
}

// settle answers for the row that is shown.
func (p *ServerProject) settle(mine bool) {
	r := p.row()
	if clash := p.filed.clash; clash != nil {
		p.settleSave(mine)
		return
	}
	p.button("server-files-mine").SetEnabled(false)
	p.button("server-files-theirs").SetEnabled(false)
	p.work(func(ctx context.Context) error {
		return p.host.Do(func(e *projectsync.Engine) error {
			if r.missing {
				return e.ResolveMissing(ctx, mine)
			}
			side := projectsync.Theirs
			if mine {
				side = projectsync.Mine
			}
			return e.Resolve(ctx, r.conflict, side)
		})
	}, func(err error) {
		p.refresh()
		p.filePicked()
		if why := serverproject.Explain(err); why != "" {
			p.label("server-files-note", why)
		} else if len(p.host.State().Sync.Conflicts) == 0 && len(p.host.State().Sync.Missing) == 0 {
			p.closeFiles()
		}
	})
}

// settleSave ends a save that was refused: mine saves over the parts that clash, else
// the tab shows what is there and its edits go.
func (p *ServerProject) settleSave(mine bool) {
	d, c := p.shell.designer, p.filed.tab
	p.closeFiles()
	var err error
	if mine {
		if err = d.writeServerCanvas(c, c.Path, true); err == nil {
			c.MarkSaved()
		}
	} else if exists(c.Path) {
		err = d.reloadCanvas(c)
	} else {
		d.eachCanvas(func(i int, tab *widgets.Canvas) {
			if tab == c {
				d.removeCanvasTab(i)
			}
		})
	}
	d.eachCanvas(func(i int, _ *widgets.Canvas) { d.refreshCanvasDirtyTab(i) })
	text := ""
	if err != nil {
		text = "Save failed: " + err.Error()
	}
	p.shell.showNote(notify.Note{Topic: saveTopic + c.Path, Kind: notify.Error, Text: text})
}

func (p *ServerProject) closeFiles() { p.dialog("server-files-dialog").Close() }

// --- widgets ---

func (p *ServerProject) find(id string) core.Widget { return core.FindByID(p, id) }

func (p *ServerProject) dialog(id string) *dialogs.Dialog {
	for _, c := range p.Children() {
		if d, ok := c.(*dialogs.Dialog); ok && d.ID() == id {
			return d
		}
	}
	panic("server project page without its dialog " + id)
}

func (p *ServerProject) button(id string) *inputs.Button  { return p.find(id).(*inputs.Button) }
func (p *ServerProject) combo(id string) *inputs.ComboBox { return p.find(id).(*inputs.ComboBox) }
func (p *ServerProject) tree(id string) *inputs.Tree      { return p.find(id).(*inputs.Tree) }

// label shows text, or nothing for "".
func (p *ServerProject) label(id, text string) {
	l := p.find(id).(*inputs.Label)
	l.SetText(text)
	l.SetVisible(text != "")
}

// setRows fills a list; a row's key is its place.
func (p *ServerProject) setRows(id string, labels []string) {
	places := make([]int, len(labels))
	for i := range places {
		places[i] = i
	}
	key := func(i int) inputs.RowKey { return inputs.RowKey(strconv.Itoa(i)) }
	p.tree(id).SetSource(&inputs.SliceSource[int]{Items: places, Key: key,
		Row: func(i int) inputs.Row { return inputs.Row{Key: key(i), Label: labels[i]} }})
}

func (p *ServerProject) selectRow(id string, i int) {
	if nodes := p.tree(id).VisibleNodes(); i >= 0 && i < len(nodes) {
		p.tree(id).Select(nodes[i])
	}
}

// pickedRow is the place of the selected row, -1 for none.
func (p *ServerProject) pickedRow(id string) int {
	t := p.tree(id)
	for _, n := range t.SelectedNodes() {
		if i, err := strconv.Atoi(string(t.RowKeyOf(n))); err == nil {
			return i
		}
	}
	return -1
}
