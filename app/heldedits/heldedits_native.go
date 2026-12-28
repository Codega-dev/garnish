//go:build !js

package heldedits

import "errors"

type none struct{}

// Browser is the storage of the browser that the page is in; a native build has none.
func Browser() Storage { return none{} }

func (none) Names() []string          { return nil }
func (none) Get(string) string        { return "" }
func (none) Set(string, string) error { return errors.ErrUnsupported }
func (none) Remove(string)            {}
