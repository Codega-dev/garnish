package projectsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
)

// callTimeout bounds one call. The server gives a plugin 30 s, so past this
// no answer is coming.
const callTimeout = 90 * time.Second

// HTTPRemote is the git plugin of an omni server, over the transport every
// plugin call of garnish takes (gql.Client.PluginCall).
type HTTPRemote struct {
	conn func() (serverURL, token string)
	http *http.Client
	// Rejected, when set, is told of a token that the server does not take, from the
	// goroutine of the call. Set it before the first call.
	Rejected func(token string)
}

// NewHTTPRemote returns the Remote at the address and with the token conn
// answers, which it asks at every call, so a new sign-in is used at once. conn
// must be safe to call from any goroutine.
func NewHTTPRemote(conn func() (serverURL, token string)) *HTTPRemote {
	return &HTTPRemote{conn: conn, http: &http.Client{Timeout: callTimeout}}
}

var _ Remote = (*HTTPRemote)(nil)

// call sends one plugin call and decodes the answer into out (nil: ignored).
func (r *HTTPRemote) call(ctx context.Context, op string, in, out any) error {
	url, token := r.conn()
	if token == "" {
		return &RemoteError{Op: op, Kind: ErrSignedOut}
	}
	c := &gql.Client{Endpoint: strings.TrimSuffix(url, "/"), APIKey: token, HTTP: r.http}
	raw, err := c.PluginCall(ctx, op, in)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = remoteError(op, err)
		if r.Rejected != nil && errors.Is(err, ErrSignedOut) {
			r.Rejected(token)
		}
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &RemoteError{Op: op, Kind: ErrOffline, Message: "unreadable answer: " + err.Error()}
	}
	return nil
}

// remoteError gives a failed call its kind. Only an answer that says so is a
// refusal; everything whose outcome is unknown (no answer, a gateway error, a
// timeout behind the proxy) is ErrOffline, and is tried again.
func remoteError(op string, err error) error {
	var se *gql.PluginStatusError
	if !errors.As(err, &se) {
		return &RemoteError{Op: op, Kind: ErrOffline, Message: err.Error()}
	}
	e := &RemoteError{Op: op, Kind: ErrOffline, Message: se.Message}
	switch {
	case se.Status == http.StatusUnauthorized:
		e.Kind = ErrSignedOut
	case se.Status == http.StatusForbidden || se.Code == "NOT_ALLOWED":
		e.Kind = ErrDenied
	case se.Code != "" && (strings.Contains(se.Message, "unknown worktree") || strings.Contains(se.Message, "unknown draft")):
		e.Kind = ErrDraftGone
	case se.Code == "REQUEST_TOO_LARGE" || se.Status == http.StatusRequestEntityTooLarge:
		e.Kind = ErrTooLarge
	case se.Code == "PLUGIN_DISCONNECTED", se.Code == "REPLY_TOO_LARGE" && (op == "git.commit" || op == "git.publish"):
		// The handler may have run.
	case se.Code != "" || se.Status/100 == 4:
		e.Kind = ErrRefused
	}
	return e
}

// List implements Remote with git.ls.
func (r *HTTPRemote) List(ctx context.Context, draft, prefix string) (Listing, error) {
	var out struct {
		Head  string `json:"head"`
		Files []struct {
			Path    string `json:"path"`
			Version string `json:"version"`
			Size    int64  `json:"size"`
		} `json:"files"`
	}
	if err := r.call(ctx, "git.ls", map[string]any{"worktree": draft, "prefix": prefix}, &out); err != nil {
		return Listing{}, err
	}
	if out.Head == "" {
		return Listing{}, &RemoteError{Op: "git.ls", Kind: ErrOffline, Message: "the answer names no commit"}
	}
	l := Listing{Head: out.Head, Files: make([]ListedFile, len(out.Files))}
	for i, f := range out.Files {
		l.Files[i] = ListedFile(f)
	}
	return l, nil
}

// ReadMany implements Remote with git.read_many. That handler fails the whole
// call for one version it does not know and names it; that version is Unknown
// here and the others come back as Rest.
//
// **On error:** ErrTooOld when the server serves git.ls but not this.
func (r *HTTPRemote) ReadMany(ctx context.Context, versions []string) (Contents, error) {
	const op = "git.read_many"
	var out struct {
		Files    map[string]string `json:"files"`
		Rest     []string          `json:"rest"`
		TooLarge []struct {
			Version string `json:"version"`
		} `json:"too_large"`
	}
	err := r.call(ctx, op, map[string]any{"versions": versions}, &out)
	var re *RemoteError
	if errors.As(err, &re) && re.Kind == ErrRefused {
		var unknown, rest []string
		for _, v := range versions {
			if strings.Contains(re.Message, v) {
				unknown = append(unknown, v)
			} else {
				rest = append(rest, v)
			}
		}
		if len(unknown) > 0 {
			return Contents{Unknown: unknown, Rest: rest}, nil
		}
	}
	if err != nil {
		return Contents{}, r.notServed(ctx, err)
	}
	c := Contents{Files: make(map[string][]byte, len(out.Files)), Rest: out.Rest}
	for v, b64 := range out.Files {
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || Version(b) != v {
			return Contents{}, &RemoteError{Op: op, Kind: ErrOffline, Message: "a file arrived damaged"}
		}
		c.Files[v] = b
	}
	for _, t := range out.TooLarge {
		c.TooLarge = append(c.TooLarge, t.Version)
	}
	return c, nil
}

// Changes implements Remote with git.changes.
func (r *HTTPRemote) Changes(ctx context.Context, draft string) ([]DraftChange, error) {
	var out struct {
		Files []struct {
			Path string `json:"path"`
			New  string `json:"version"`
			Old  string `json:"old_version"`
		} `json:"files"`
	}
	if err := r.call(ctx, "git.changes", map[string]any{"worktree": draft}, &out); err != nil {
		return nil, err
	}
	cs := make([]DraftChange, len(out.Files))
	for i, f := range out.Files {
		cs[i] = DraftChange{Path: f.Path, Old: f.Old, New: f.New}
	}
	return cs, nil
}

type wireOp struct {
	Op      string  `json:"op"`
	Path    string  `json:"path"`
	Content *string `json:"content_b64,omitempty"`
	Base    string  `json:"base"`
}

// Commit implements Remote with git.commit.
func (r *HTTPRemote) Commit(ctx context.Context, req CommitRequest) (CommitAnswer, error) {
	ops := make([]wireOp, len(req.Ops))
	for i, o := range req.Ops {
		ops[i] = wireOp{Op: "remove", Path: o.Path, Base: o.Base}
		if !o.Remove {
			b64 := base64.StdEncoding.EncodeToString(o.Content)
			ops[i].Op, ops[i].Content = "write", &b64
		}
	}
	in := map[string]any{"message": req.Message, "ops": ops}
	for k, v := range map[string]string{
		"worktree": req.Draft, "draft_name": req.NewDraft,
		"expect_head": req.ExpectHead, "merge_trunk": req.MergeTrunk,
	} {
		if v != "" {
			in[k] = v
		}
	}
	var out struct {
		Status   string            `json:"status"`
		Draft    string            `json:"worktree"`
		Commit   string            `json:"commit"`
		Versions map[string]string `json:"versions"`
		Trunk    string            `json:"trunk"`
		Files    []wireConflict    `json:"files"`
	}
	if err := r.call(ctx, "git.commit", in, &out); err != nil {
		return CommitAnswer{}, err
	}
	return CommitAnswer{Status: out.Status, Draft: out.Draft, Commit: out.Commit, Versions: out.Versions,
		Trunk: out.Trunk, Files: conflictsOf(out.Files)}, nil
}

type wireConflict struct {
	Path  string `json:"path"`
	Base  string `json:"base_version"`
	Draft string `json:"draft_version"`
	Main  string `json:"trunk_version"`
}

func conflictsOf(files []wireConflict) (out []MainConflict) {
	for _, f := range files {
		out = append(out, MainConflict(f))
	}
	return out
}

// Drafts implements Remote with git.drafts.list.
func (r *HTTPRemote) Drafts(ctx context.Context) ([]Draft, error) {
	var out struct {
		Drafts []struct {
			ID      string    `json:"id"`
			Updated time.Time `json:"updated"`
			Ahead   int       `json:"ahead"`
			Details struct {
				Name    string `json:"name"`
				Creator string `json:"creator"`
			} `json:"details"`
		} `json:"drafts"`
	}
	if err := r.call(ctx, "git.drafts.list", map[string]any{}, &out); err != nil {
		return nil, err
	}
	ds := make([]Draft, len(out.Drafts))
	for i, d := range out.Drafts {
		ds[i] = Draft{ID: d.ID, Name: d.Details.Name, Creator: d.Details.Creator, Updated: d.Updated, Commits: d.Ahead}
	}
	return ds, nil
}

// DeleteDraft implements Remote with git.worktrees.delete. An older plugin ignores
// expect_head and deletes all the same, so one that does not serve git.contains,
// which came with it, is not asked to.
func (r *HTTPRemote) DeleteDraft(ctx context.Context, draft, head string) error {
	if _, err := r.Contains(ctx, head); err != nil {
		return err
	}
	const op = "git.worktrees.delete"
	var out struct {
		Status string `json:"status"`
		Head   string `json:"head"`
	}
	if err := r.call(ctx, op, map[string]any{"worktree": draft, "expect_head": head}, &out); err != nil {
		return err
	}
	if out.Status == Moved {
		return &RemoteError{Op: op, Kind: ErrChangedAgain, Message: "the draft is at " + out.Head}
	}
	return nil
}

// Contains implements Remote with git.contains.
func (r *HTTPRemote) Contains(ctx context.Context, commit string) (bool, error) {
	const op = "git.contains"
	var out struct {
		Status string `json:"status"`
	}
	if err := r.call(ctx, op, map[string]any{"commit": commit}, &out); err != nil {
		return false, r.notServed(ctx, err)
	}
	return out.Status == "contained", nil
}

// Log implements Remote with git.log.
func (r *HTTPRemote) Log(ctx context.Context, draft, path string, limit int) ([]LoggedCommit, error) {
	var out struct {
		History []struct {
			ID      string `json:"sha"`
			Subject string `json:"message"`
		} `json:"history"`
	}
	if err := r.call(ctx, "git.log", map[string]any{"worktree": draft, "path": path, "limit": limit}, &out); err != nil {
		return nil, r.notServed(ctx, err)
	}
	h := make([]LoggedCommit, len(out.History))
	for i, c := range out.History {
		h[i] = LoggedCommit(c)
	}
	return h, nil
}

// notServed makes err ErrTooOld when it says that the server does not serve a handler
// though its git plugin is there.
func (r *HTTPRemote) notServed(ctx context.Context, err error) error {
	var re *RemoteError
	if errors.As(err, &re) && strings.Contains(re.Message, "no plugin registered") {
		if _, lsErr := r.List(ctx, "", "go.mod"); lsErr == nil {
			re.Kind = ErrTooOld
		}
	}
	return err
}

// Publish implements Remote with git.publish.
func (r *HTTPRemote) Publish(ctx context.Context, draft, head, trunk, message string) (PublishAnswer, error) {
	in := map[string]any{"worktree": draft, "expect_head": head}
	if trunk != "" {
		in["expect_trunk"] = trunk
	}
	if message != "" {
		in["message"] = message
	}
	var out struct {
		Status string         `json:"status"`
		Trunk  string         `json:"trunk"`
		Files  []wireConflict `json:"files"`
	}
	if err := r.call(ctx, "git.publish", in, &out); err != nil {
		return PublishAnswer{}, err
	}
	return PublishAnswer{Status: out.Status, Trunk: out.Trunk, Files: conflictsOf(out.Files)}, nil
}
