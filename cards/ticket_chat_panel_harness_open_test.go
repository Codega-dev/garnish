package cards

import "testing"

// OpenHarnessSession is the voice popover's way in: with the harness
// offered it selects the harness backend and binds the session's thread;
// with the harness not offered it changes nothing.
func TestOpenHarnessSession(t *testing.T) {
	t.Run("offered", func(t *testing.T) {
		srv := panelGQL(t)
		yes := true
		p := NewTicketChatPanel("harness-open")
		t.Cleanup(p.Close)
		p.presenceOverride = &yes
		p.SetEndpointURL(srv.URL)
		p.OpenHarnessSession("t-harness")
		if got := p.currentBackend(); got != backendHarness {
			t.Errorf("backend = %q, want %q", got, backendHarness)
		}
		if got := p.TicketID(); got != "t-harness" {
			t.Errorf("TicketID = %q, want t-harness", got)
		}
	})
	t.Run("not offered", func(t *testing.T) {
		no := false
		p := NewTicketChatPanel("harness-refused")
		t.Cleanup(p.Close)
		p.presenceOverride = &no
		before := p.currentBackend()
		p.OpenHarnessSession("t-refused")
		if got := p.currentBackend(); got != before {
			t.Errorf("backend = %q, want it unchanged at %q", got, before)
		}
		if got := p.TicketID(); got != "" {
			t.Errorf("TicketID = %q, want empty", got)
		}
	})
}
