package userstore

// Store holds the values of one application. Its methods are for the UI goroutine.
type Store struct {
	// App is the application's name in lower case ("riki"). In the browser the
	// value key is under "<App>_<key>", which the page's own script can read.
	App string
}

func (s Store) name(key string) string { return s.App + "_" + key }
