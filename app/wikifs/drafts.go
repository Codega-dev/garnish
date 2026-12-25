package wikifs

import "github.com/ricochet2200/glimmer/files"

// Draft is one open draft.
type Draft struct {
	ID   files.Ref `json:"id"`
	Name string    `json:"name"`
}

// Drafts lists the open drafts (wiki.drafts.list).
func (w *WikiFS) Drafts(done func([]Draft, error)) {
	c := w.current()
	go func() {
		var out struct {
			Drafts []Draft `json:"drafts"`
		}
		err := w.call(c, "drafts.list", map[string]any{}, &out)
		w.enqueue(func() {
			w.mu.Lock()
			if c.epoch != w.conn.epoch {
				w.mu.Unlock()
				w.Drafts(done)
				return
			}
			if err == nil {
				w.names = map[files.Ref]string{}
				for _, d := range out.Drafts {
					w.names[d.ID] = d.Name
				}
			}
			w.mu.Unlock()
			if err != nil {
				w.errs.Publish(err)
				done(nil, err)
				return
			}
			done(out.Drafts, nil)
		})
	}()
}

// Refs implements files.Refser: trunk ("") first, then each draft's id.
func (w *WikiFS) Refs(_ string, done func([]files.Ref, error)) {
	w.Drafts(func(drafts []Draft, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		refs := []files.Ref{""}
		for _, d := range drafts {
			refs = append(refs, d.ID)
		}
		done(refs, nil)
	})
}

// RefName returns a draft's name from the last listing, "" when unknown.
func (w *WikiFS) RefName(ref files.Ref) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.names[ref]
}
