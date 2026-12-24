package cards

// Live send/reply capture: drives a managed TicketChatPanel against a fake
// omni server the way the Bugs page does, screenshotting idle, busy
// (mutation delayed so the spinner must show), and replied states. This is
// the harness behind "type in the chat and watch what happens".
import (
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/render"
)

type liveThread struct {
	mu       sync.Mutex
	comments []string // raw row JSON
	posts    int
	postWait chan struct{}
	// entered, when non-nil, is closed the first time the post handler is
	// reached, just before it blocks on postWait: the signal that the
	// mutation is in flight.
	entered     chan struct{}
	enteredOnce sync.Once
}

func (l *liveThread) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"},{"name":"description"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			l.mu.Lock()
			rows := strings.Join(l.comments, ",")
			l.mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[`+rows+`]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash","description":"On save"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":{"id":"u-1"}}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			// Hold the mutation so the busy state is observable, then
			// file the comment so the re-page shows the user's message.
			if l.entered != nil {
				l.enteredOnce.Do(func() { close(l.entered) })
			}
			<-l.postWait
			l.mu.Lock()
			l.posts++
			l.comments = append(l.comments, `{"id":"c-mine","body":"hello from test"}`)
			l.mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-mine"}}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}
}

func shotPanel(t *testing.T, outDir, name string, p *TicketChatPanel) {
	t.Helper()
	const w, h = 800, 600
	surf := canvas.NewCPUSurface(w, h)
	p.Measure(render.Constraints{MaxW: w, MaxH: h})
	p.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	p.Draw(surf)
	f, err := os.Create(filepath.Join(outDir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestTicketChatPanel_LiveSendReply(t *testing.T) {
	withTheme(t)
	thread := &liveThread{
		comments: []string{`{"id":"c-1","body":"first"}`},
		postWait: make(chan struct{}),
		entered:  make(chan struct{}),
	}
	srv := httptest.NewServer(thread.handler(t))
	defer srv.Close()
	outDir := os.Getenv("TICKET_CHAT_SHOTS")
	if outDir == "" {
		outDir = t.TempDir()
	} else if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	p := NewTicketChatPanel("tcp-live")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetRecordID("t-1")
	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})
	shotPanel(t, outDir, "idle.png", p)

	p.send(gql.New(srv.URL, ""), "hello from test")
	select {
	case <-thread.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the post never reached the server")
	}
	for i := 0; i < 5; i++ {
		p.Update()
	}
	if !p.Chat().Busy() {
		t.Error("chat is not busy mid-post - no spinner can show")
	}
	shotPanel(t, outDir, "busy.png", p)

	close(thread.postWait)
	replied := false
	testwait.UntilDo(t, 5*time.Second, "the sent message to land", p.Update, func() bool {
		for _, m := range p.Chat().Messages() {
			if m.ID == "c-mine" {
				replied = true
				return true
			}
		}
		return false
	})
	shotPanel(t, outDir, "replied.png", p)
	if !replied {
		t.Fatalf("user message never landed: %+v", p.Chat().Messages())
	}
	if p.Chat().Busy() {
		t.Error("chat still busy after the reply landed")
	}
	thread.mu.Lock()
	defer thread.mu.Unlock()
	if thread.posts != 1 {
		t.Errorf("posted %d comments, want exactly 1", thread.posts)
	}
	t.Logf("shots in %s", outDir)
	_ = image.Rect(0, 0, 1, 1)
}
