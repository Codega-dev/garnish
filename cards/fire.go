package cards

// fire calls fn when it is set. The card's buttons are always live; whether
// they do anything is the host's business.
func fire(fn func()) {
	if fn != nil {
		fn()
	}
}
