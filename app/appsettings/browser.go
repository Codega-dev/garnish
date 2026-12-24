package appsettings

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
)

// InBrowser reports whether this is the GOOS=js browser build. It returns
// the build-tag constant inBrowser, so behaviour that differs in the
// browser keys off one capability function.
func InBrowser() bool { return inBrowser }

// KVStore is the browser's localStorage, abstracted so native tests can
// supply a map. A missing key reads "", and setting "" removes the key. Set
// returns the browser's refusal to store a value (a full storage).
type KVStore interface {
	Get(key string) string
	Set(key string, value string) error
}

// BrowserStore returns the browser build's localStorage, or nil in the
// native build, where garnish keeps its state in files. Other packages that
// persist state (app/themestate) go through it, so there is one wrapper.
func BrowserStore() KVStore { return browserStore() }

// Local storage keys for the browser build. The first is read by
// web/index.html (its KEY constant), so its name is fixed.
const (
	apiKeyStorageKey = "garnish_apikey"
	prefsStorageKey  = "garnish_prefs"
	// tokenStorageKey is the retired operator-token localStorage key. No
	// code writes it; Load deletes it so a stored secret left behind by an
	// older build does not sit in the browser forever. Delete this once no
	// browser profile can still hold the key.
	tokenStorageKey = "garnish_super_admin_token"
)

// queryURLForOrigin returns scheme://host/query for an http or https origin
// with a host, built from the parsed URL (so a trailing slash, path, or
// user info on the input is dropped). It returns "" for anything else,
// including "null" (the origin of a file:// page) and the empty string.
func queryURLForOrigin(origin string) string {
	if origin == "" || origin == "null" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/query"
}

// browserPrefs is the subset of Settings persisted in the browser build,
// stored as one JSON value under the garnish_prefs localStorage key.
type browserPrefs struct {
	ExpertAskFirst    bool `json:"expertAskFirst,omitempty"`
	SearchHideSources bool `json:"searchHideSources,omitempty"`
}

// encodeBrowserPrefs encodes the browser-persisted preferences as one JSON
// value: "" when both are false (so the key is removed), otherwise the
// JSON object.
func encodeBrowserPrefs(s Settings) string {
	if !s.ExpertAskFirst && !s.SearchHideSources {
		return ""
	}
	data, err := json.Marshal(browserPrefs{
		ExpertAskFirst:    s.ExpertAskFirst,
		SearchHideSources: s.SearchHideSources,
	})
	if err != nil {
		return ""
	}
	return string(data)
}

// applyBrowserPrefs overlays a stored garnish_prefs value onto s. Empty or
// malformed input returns s unchanged: Load never fails.
func applyBrowserPrefs(s Settings, raw string) Settings {
	if raw == "" {
		return s
	}
	var p browserPrefs
	if json.Unmarshal([]byte(raw), &p) != nil {
		return s
	}
	s.ExpertAskFirst = p.ExpertAskFirst
	s.SearchHideSources = p.SearchHideSources
	return s
}

// loadFrom reads settings through st when non-nil (the browser: origin,
// credentials and prefs from localStorage, never a file) and through the
// settings file when nil (the native build, verbatim what Load did).
func loadFrom(st KVStore, origin string) Settings {
	if st != nil {
		s := Defaults()
		if q := queryURLForOrigin(origin); q != "" {
			s.ServerURL = q
		}
		if v := st.Get(apiKeyStorageKey); v != "" {
			s.APIKey = v
		}
		// The retired operator-token key is removed, never read: a browser
		// profile that stored one under an older build drops the secret.
		// Delete this line (and the key constant) once no browser profile
		// can still hold the key.
		_ = st.Set(tokenStorageKey, "")
		s = applyBrowserPrefs(s, st.Get(prefsStorageKey))
		return s
	}
	s := Defaults()
	data, err := os.ReadFile(Path())
	if err == nil {
		var stored Settings
		if json.Unmarshal(data, &stored) == nil {
			if stored.ServerURL != "" {
				s.ServerURL = stored.ServerURL
			}
			if stored.SchemaPath != "" {
				s.SchemaPath = stored.SchemaPath
			}
			s.APIKey = stored.APIKey
			s.GoogleFontsAPIKey = stored.GoogleFontsAPIKey
			s.ExpertAskFirst = stored.ExpertAskFirst
			s.SearchHideSources = stored.SearchHideSources
			s.ViewDirs = stored.ViewDirs
			if stored.ClaimletURL != "" {
				s.ClaimletURL = stored.ClaimletURL
			}
			if stored.CorpusDir != "" {
				s.CorpusDir = stored.CorpusDir
			}
		}
	}
	return s
}

// saveTo persists settings through st when non-nil (the browser: the
// per-user API key under its localStorage key plus the preferences as one
// garnish_prefs JSON value, never touching the file system) and through the settings file when nil (the native build,
// verbatim what Save did). It never writes the retired operator-token
// key.
func saveTo(st KVStore, s Settings) error {
	if st != nil {
		if err := st.Set(apiKeyStorageKey, s.APIKey); err != nil {
			return err
		}
		return st.Set(prefsStorageKey, encodeBrowserPrefs(s))
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	p := Path()
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// MkdirAll leaves an existing directory's mode alone: tighten garnish's
	// own config directory when an older build created it 0755. Never chmod
	// a directory above it (the "." fallback is the working directory).
	if dir != "." && dir != string(filepath.Separator) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() && info.Mode().Perm() != 0o700 {
			if err := os.Chmod(dir, 0o700); err != nil {
				return err
			}
		}
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	// WriteFile applies the mode only when it creates tmp; tighten a
	// temporary file an interrupted save left behind.
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
