//go:build !js

package userstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/userconfig"
)

func (s Store) path() string { return userconfig.PathFor(s.App, "store.json", s.App+"-store.json") }

func (s Store) load() (map[string]string, error) {
	all := map[string]string{}
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &all)
	}
	return all, err
}

// Get is the value under key, "" when there is none.
func (s Store) Get(key string) string {
	all, _ := s.load()
	return all[key]
}

// Set keeps value under key; "" removes it.
//
// **On error:** nothing changed. A file that cannot be understood is left as it is.
func (s Store) Set(key, value string) error {
	all, err := s.load()
	if err != nil {
		return fmt.Errorf("%s: %w", s.path(), err)
	}
	if all[key] == value {
		return nil
	}
	all[key] = value
	if value == "" {
		delete(all, key)
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path()), 0o700); err != nil {
		return err
	}
	return atomicfile.Write(s.path(), raw, 0o600)
}

// Watch is for the browser, where the application can be open in several tabs.
// Natively fn is never called.
func (s Store) Watch(key string, fn func()) (stop func()) { return func() {} }
