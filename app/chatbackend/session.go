package chatbackend

import "example.com/omni/omnichat"

// WatchSessionOpened subscribes to svc's conversation-opened events and
// delivers each (id, title) to onOpened on the caller's goroutine.
// The helper lives here, outside cards/, because the event source is
// the omni service — not a widget — and a Subscribe<Signal> written
// by hand in a cards file would be invisible to the designer.
func WatchSessionOpened(svc *omnichat.Service, onOpened func(id, title string)) func() {
	return svc.SubscribeConversationOpened(onOpened)
}
