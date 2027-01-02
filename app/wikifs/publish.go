package wikifs

import (
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/files"
)

// What goes with publishing a draft: looking first, a set time, bringing in what
// was published meanwhile, and taking changes back.

// PublishOptions are a publisher's choices.
type PublishOptions struct {
	// MinorCorrection publishes pages short of signatures with those the published
	// ones have, where the server allows it.
	MinorCorrection bool
	// SkipChangeLogs publishes though a guide's own page says nothing of the change.
	SkipChangeLogs bool
}

func (o PublishOptions) in(req map[string]any) map[string]any {
	if o.MinorCorrection {
		req["minor_correction"] = true
	}
	if o.SkipChangeLogs {
		req["skip_change_logs"] = true
	}
	return req
}

// PublishDraftWith is PublishDraft with a publisher's choices.
func (w *WikiFS) PublishDraftWith(ref files.Ref, o PublishOptions, done func(PublishResult, error)) {
	w.publish("draft.publish", o.in(map[string]any{"draft": string(ref), "statuses": true}), done)
}

// publish runs a handler that answers as wiki.draft.publish does.
func (w *WikiFS) publish(op string, req map[string]any, done func(PublishResult, error)) {
	ask(w, op, nil, req, func(r PublishResult, err error) {
		if err == nil && r.Status == "" {
			r.Status = StatusPublished
		}
		fsPaths(r.NewErrors, nil)
		cleanPaths(r.Unsigned, func(u *UnsignedPage) *string { return &u.Path })
		cleanPaths(r.Suggestions, func(s *SuggestionsOn) *string { return &s.Path })
		cleanPaths(r.Conflicts, func(c *ConflictFile) *string { return &c.Path })
		cleanLogs(r.ChangeLogs)
		done(r, err)
	})
}

// cleanPaths makes FS paths of the repository paths in list.
func cleanPaths[T any](list []T, at func(*T) *string) {
	for i := range list {
		p := at(&list[i])
		*p = cleanPath(*p)
	}
}

func cleanLogs(list []OwedLog) {
	for i := range list {
		o := &list[i]
		o.Guide, o.Page = cleanPath(o.Guide), cleanPath(o.Page)
		cleanPaths(o.Pages, func(p *string) *string { return p })
	}
}

// The states of a Schedule.
const (
	ScheduleWaiting = "waiting"
	ScheduleFailed  = "failed" // its time came, and Error is why it was not published
)

// Schedule is when a draft is to be published, and who said so.
type Schedule struct {
	PublishAt time.Time `json:"publish_at"`
	By        string    `json:"by"`
	ByName    string    `json:"by_name"`
	State     string    `json:"state"`
	Error     string    `json:"error"`
}

// ScheduleDraft has the server publish the draft, as it is at head, at a set time
// (wiki.draft.schedule), in place of an earlier schedule. It ends in
// StatusScheduled, or in a refusal like a publish.
func (w *WikiFS) ScheduleDraft(ref files.Ref, at time.Time, head string, o PublishOptions, done func(PublishResult, error)) {
	w.publish("draft.schedule", o.in(map[string]any{"draft": string(ref), "publish_at": at.UTC().Format(time.RFC3339), "head": head}), done)
}

// CancelSchedule takes a draft's schedule back, or clears a failed one away
// (wiki.draft.unschedule).
func (w *WikiFS) CancelSchedule(ref files.Ref, done func(error)) {
	ask(w, "draft.unschedule", nil, map[string]any{"draft": string(ref)}, func(_ struct{}, err error) { done(err) })
}

// The sides of a SyncChoice.
const (
	TakeDraft     = "draft"
	TakePublished = "published"
)

// The kinds of a SyncChoice.
const (
	ChoiceSetting = "setting" // Key of the front matter, or all of it without one
	ChoiceText    = "text"    // places a suggestion cannot stand in
	ChoiceFile    = "file"    // deleted on one side, or no page
)

// SyncChoice is something both the draft and the published pages changed that only
// a person can settle. Draft and Published are its two texts; a version is "" where
// that side has deleted the file.
type SyncChoice struct {
	Path             string `json:"path"`
	Kind             string `json:"kind"`
	Key              string `json:"key,omitempty"`
	Draft            string `json:"draft,omitempty"`
	Published        string `json:"published,omitempty"`
	DraftVersion     string `json:"draft_version,omitempty"`
	PublishedVersion string `json:"published_version,omitempty"`
	Take             string `json:"take,omitempty"`
}

// The statuses SyncDraft ends in, beside StatusConflict (Choices are to be made),
// StatusUnresolved (those of an earlier sync are still open) and StatusMoved.
const (
	StatusSynced   = "synced"
	StatusUpToDate = "up_to_date"
)

// SyncResult is how a sync ended. Suggestions are the pages on which the published
// text is now suggested beside the draft's.
type SyncResult struct {
	Status      string          `json:"status"`
	Head        string          `json:"head"`
	Trunk       string          `json:"trunk"`
	Suggestions []SuggestionsOn `json:"suggestions"`
	Choices     []SyncChoice    `json:"choices"`
	Message     string          `json:"message"`
}

// SyncDraft brings what was published into the draft (wiki.draft.sync). After an
// answer of StatusConflict it is called again with that answer, each of its Choices
// with its Take set; nil the first time.
func (w *WikiFS) SyncDraft(ref files.Ref, settled *SyncResult, done func(SyncResult, error)) {
	req := map[string]any{"draft": string(ref)}
	if settled != nil {
		type taken struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
			Key  string `json:"key,omitempty"`
			Take string `json:"take"`
		}
		var list []taken
		for _, c := range settled.Choices {
			list = append(list, taken{c.Path, c.Kind, c.Key, c.Take})
		}
		req["head"], req["trunk"], req["choices"] = settled.Head, settled.Trunk, list
	}
	ask(w, "draft.sync", nil, req, func(r SyncResult, err error) {
		cleanPaths(r.Suggestions, func(s *SuggestionsOn) *string { return &s.Path })
		done(r, err)
	})
}

// RevertFiles takes the draft's changes to some files back (wiki.draft.revert): a
// changed or deleted one is as it was published, and a new one is gone.
func (w *WikiFS) RevertFiles(ref files.Ref, paths []string, done func(error)) {
	list := make([]string, len(paths))
	for i, p := range paths {
		list[i] = strings.TrimPrefix(cleanPath(p), "/")
	}
	ask(w, "draft.revert", nil, map[string]any{"draft": string(ref), "paths": list}, func(_ struct{}, err error) { done(err) })
}
