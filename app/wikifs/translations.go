package wikifs

import (
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// This file is the plugin's translator: the jobs that make translations.
// All of it is for people who may edit.

// The states of a translation that Only names.
const (
	TranslationStale   = "stale" // the page has changed since
	TranslationMissing = "missing"
)

// TranslateRequest says what to translate. Pages and Folder are FS paths; with neither,
// and without Changed, it is every page. A translation among Pages means the page it
// translates, into its own language. No Languages means all of them. Only is
// TranslationMissing, TranslationStale (those and the ones out of date) or "".
type TranslateRequest struct {
	Draft     files.Ref // "" for the person's own draft "Translations"
	Pages     []string
	Folder    string
	Changed   bool
	Languages []string
	Only      string
}

// The states of a TranslateJob.
const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobDone      = "done"
	JobCancelled = "cancelled"
)

// TranslateProblem is a translation that failed, or that somebody should look at.
type TranslateProblem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// TranslateJob is a job of the server's translator. ID is "" when there was nothing to
// do. Paths are FS paths.
type TranslateJob struct {
	ID        string             `json:"id"`
	Draft     files.Ref          `json:"draft"`
	By        string             `json:"by"` // user id
	State     string             `json:"state"`
	Total     int                `json:"total"`
	Done      int                `json:"done"`
	Now       []string           `json:"now"`
	Saved     []string           `json:"saved"`
	Unchanged []string           `json:"unchanged"`
	Failed    []TranslateProblem `json:"failed"`
	Review    []TranslateProblem `json:"review"`
	Stopped   string             `json:"stopped"` // why it ended early
	Message   string             `json:"message"` // sums up a finished one
}

// Over reports whether the job has ended.
func (j TranslateJob) Over() bool { return j.State == JobDone || j.State == JobCancelled }

func (j *TranslateJob) clean() {
	for _, list := range [][]string{j.Now, j.Saved, j.Unchanged} {
		for i := range list {
			list[i] = cleanPath(list[i])
		}
	}
	for _, list := range [][]TranslateProblem{j.Failed, j.Review} {
		for i := range list {
			list[i].Path = cleanPath(list[i].Path)
		}
	}
}

// Translate starts a job (wiki.translate). It saves each translation to the draft as it
// is done.
func (w *WikiFS) Translate(r TranslateRequest, done func(TranslateJob, error)) {
	req := map[string]any{"draft": string(r.Draft), "changed": r.Changed, "languages": r.Languages, "only": r.Only}
	if r.Folder != "" {
		req["folder"] = strings.Trim(cleanPath(r.Folder), "/")
	}
	pages := make([]string, len(r.Pages))
	for i, p := range r.Pages {
		pages[i] = strings.TrimPrefix(cleanPath(p), "/")
	}
	req["pages"] = pages
	ask(w, "translate", nil, req, func(j TranslateJob, err error) {
		j.clean()
		done(j, err)
	})
}

// TranslateJobs are the jobs of the server's translator, oldest first, with those that
// ended within the hour (wiki.translate.status).
func (w *WikiFS) TranslateJobs(done func([]TranslateJob, error)) {
	ask(w, "translate.status", nil, map[string]any{}, func(a struct {
		Jobs []TranslateJob `json:"jobs"`
	}, err error) {
		for i := range a.Jobs {
			a.Jobs[i].clean()
		}
		done(a.Jobs, err)
	})
}

// CancelTranslate stops a job. What it saved stays.
func (w *WikiFS) CancelTranslate(id string, done func(TranslateJob, error)) {
	ask(w, "translate.cancel", nil, map[string]any{"job": id}, func(j TranslateJob, err error) {
		j.clean()
		done(j, err)
	})
}
