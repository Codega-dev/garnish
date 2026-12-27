package serverproject

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"example.com/garnish/app/projectfs"
	"example.com/garnish/app/projectsync"
)

// Explain says in plain words what an error of this package, app/projectsync or
// app/projectfs means for the person, "" for nil and for what they canceled.
func Explain(err error) string {
	var remote *projectsync.RemoteError
	var unsent *projectsync.UnsentError
	var busy *projectsync.BusyError
	switch {
	case err == nil, errors.Is(err, context.Canceled):
		return ""
	case errors.As(err, &busy):
		return "Save or close " + names(busy.Paths) + " first: there are edits that are not saved."
	case errors.As(err, &unsent):
		return unsentText(unsent.Files)
	case errors.Is(err, projectfs.ErrOtherTab):
		return "This browser has your projects open in another tab. Close that tab, then try again."
	case errors.Is(err, projectfs.ErrUnreadable):
		return "This browser could not read your projects from its storage. Nothing in it was changed. Try again, or reload the page."
	case errors.Is(err, projectsync.ErrChangedAgain):
		return "Something changed since this was shown, so nothing was done. Look at it again."
	case errors.As(err, &remote) && strings.Contains(remote.Message, "no plugin registered") && !errors.Is(err, projectsync.ErrTooOld):
		return "This server keeps no projects: its git plugin is not installed or not running."
	case errors.Is(err, projectsync.ErrTooOld):
		return "The git plugin of this server is too old for projects in the browser. Whoever runs the server has to update it."
	case errors.Is(err, projectsync.ErrSignedOut):
		return "The server no longer accepts your sign-in. Sign out and in again."
	case errors.Is(err, projectsync.ErrDenied):
		return "Your account may not do this with the projects on this server. Ask whoever runs it for access to the git plugin."
	case errors.Is(err, projectsync.ErrDraftGone):
		return "Somebody published or discarded this draft. Your changes are kept here."
	case errors.Is(err, projectsync.ErrMaybeSent):
		return "The server did not answer, and nobody can tell whether it got your last changes. They are kept here. Send them again, or discard them if they are on the server already."
	case errors.Is(err, projectsync.ErrOffline):
		return "The server does not answer at the moment."
	case errors.Is(err, projectsync.ErrRefused) && remote != nil:
		return "The server refused: " + remote.Message
	case errors.Is(err, projectsync.ErrTooLarge):
		return "The change is larger than this server takes at once."
	case errors.Is(err, projectsync.ErrNothingToPublish):
		return "There is nothing to publish."
	case errors.Is(err, projectsync.ErrNoConflict):
		return "This conflict is settled already."
	case errors.Is(err, ErrExists):
		return "The repository has a folder of this name already. Choose another name."
	case errors.Is(err, ErrNotKept):
		return "This tab still has changes of whoever was signed in before, because the browser does not store them. They have to sign in again. Closing the tab loses the changes."
	case errors.Is(err, ErrAnother):
		return "Another project or version is open by now, so nothing was done. Cancel, and look at what is open."
	case errors.Is(err, ErrLeaving):
		return "You are signing out, so this was not saved."
	case errors.Is(err, ErrNoCopy):
		return "This browser has no place for projects at the moment."
	case errors.Is(err, context.DeadlineExceeded):
		return "The server took too long to answer."
	}
	return err.Error()
}

func unsentText(files []projectsync.FileNote) string {
	var parts []string
	for i, f := range files {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("and %d more", len(files)-i))
			break
		}
		parts = append(parts, f.Path+": "+f.Why)
	}
	return Count(len(files), "file") + " must be settled first. " + strings.Join(parts, "; ") + "."
}

func names(paths []string) string {
	if len(paths) > 3 {
		return strings.Join(paths[:3], ", ") + fmt.Sprintf(" and %d more", len(paths)-3)
	}
	return strings.Join(paths, ", ")
}

// Count is n and a noun: "1 file", "2 files".
func Count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Tone is how much a Line asks for the person's attention.
type Tone int

// The tones.
const (
	Calm    Tone = iota
	Working      // it will pass
	Warning      // the person has to know, or to do something
)

// Line is where the open project stands, for the status beside its name.
type Line struct {
	Text string // a few words
	Why  string // a sentence, may be ""
	Tone Tone
}

// Line sums the state up. Its Text is "" when there is nothing to say: nobody is signed
// in, or no project is open and none is being opened.
func (s State) Line() Line {
	y := s.Sync
	waiting := Count(len(y.Waiting), "change") + " waiting"
	switch {
	case s.Opening != nil && s.Opening.ToLoad > 0:
		return Line{fmt.Sprintf("Loading %d of %d", s.Opening.Loaded, s.Opening.ToLoad), "Loading " + title(s.Opening.Folder), Working}
	case s.Opening != nil:
		return Line{"Opening…", "Opening " + title(s.Opening.Folder), Working}
	case errors.Is(s.NoCopy, projectfs.ErrOtherTab):
		return Line{"Open in another tab", Explain(s.NoCopy), Warning}
	case errors.Is(s.NoCopy, projectfs.ErrUnreadable):
		return Line{"Projects cannot be read", Explain(s.NoCopy), Warning}
	case s.NoCopy != nil:
		return Line{"No projects", Explain(s.NoCopy), Warning}
	case s.Project == nil:
		return Line{}
	case s.Unstored:
		what, until := Count(len(y.Waiting), "change"), " before the changes are sent."
		if len(y.Waiting) == 0 {
			what, until = Count(len(y.Ignored), "file"), ": a .gitignore leaves these files out, so they are never sent."
		}
		return Line{what + " only in this tab", "This browser stores nothing at the moment" + because(s.Storage) + ". Do not close the tab" + until, Warning}
	case len(y.Conflicts) > 0:
		return Line{Count(len(y.Conflicts), "conflict"), "Somebody else changed the same files. Choose for each which version stays.", Warning}
	case len(y.Missing) > 0:
		return Line{Count(len(y.Missing), "missing file"), "They are gone from this browser, maybe by mistake. Say whether they are to be deleted.", Warning}
	case y.Held != nil:
		l := Line{waiting, Explain(y.Held), Warning}
		if errors.Is(y.Held, projectsync.ErrDraftGone) {
			l.Text = "The draft is gone"
		}
		if y.Err != nil && !errors.Is(y.Err, y.Held) {
			l.Why += " " + Explain(y.Err)
		}
		return l
	case errors.Is(y.Err, projectsync.ErrDraftGone): // what was edited since is sent
		return Line{"The draft is gone", Explain(y.Err), Warning}
	case errors.Is(y.Err, projectsync.ErrDenied) && len(y.Waiting) > 0:
		return Line{"Not allowed to save", "Your account may read this project but not change it. The changes stay in this browser.", Warning}
	case y.Phase == projectsync.PhasePublishing:
		return Line{"Publishing…", "", Working}
	case y.Phase == projectsync.PhaseSending && y.Err == nil && len(y.Waiting) > 0:
		return Line{"Sending…", "", Working}
	case y.Err != nil && len(y.Waiting) > 0:
		return Line{waiting, Explain(y.Err) + " The changes are kept in this browser and sent as soon as it can be done.", Warning}
	case len(y.Unsendable) > 0:
		return Line{Count(len(y.Unsendable), "file") + " not sent", y.Unsendable[0].Path + ": " + y.Unsendable[0].Why, Warning}
	case len(y.Waiting) > 0:
		return Line{"Sending…", waiting, Working}
	}
	why := ""
	if y.Err != nil {
		why = Explain(y.Err) + " You see the project as this browser had it last."
	} else if s.Storage != nil {
		why = "This browser stores nothing at the moment" + because(s.Storage) + ", but everything is on the server."
	}
	if y.Draft == "" {
		return Line{"Main version", why, Calm}
	}
	return Line{"Saved to draft " + y.Draft, why, Calm}
}

func because(err error) string {
	if err == nil {
		return ""
	}
	return " (" + err.Error() + ")"
}

func title(folder string) string {
	if folder == "" {
		return "the project"
	}
	return folder
}
