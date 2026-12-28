package heldedits

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/serverproject"
)

// Storage keeps values by name. Browser is the one of the browser.
type Storage interface {
	Names() []string
	Get(name string) string
	Set(name, value string) error
	Remove(name string)
}

// Held are the stored edits of one tab.
type Held struct {
	serverproject.Edits
	Name string
}

// area starts the names of what person has.
func area(person string) string { return "garnish_held:" + url.QueryEscape(person) + ":" }

// Put stores edits for person: all of them, or on an error none.
func Put(s Storage, person string, edits []serverproject.Edits) error {
	if person == "" {
		return errors.New("heldedits: nobody to keep them for")
	}
	batch := fmt.Sprintf("%s%020d-%s", area(person), time.Now().UnixNano(), rand.Text())
	var done []string
	for i, e := range edits {
		name := fmt.Sprintf("%s-%04d", batch, i)
		b, err := json.Marshal(e)
		if err == nil {
			err = s.Set(name, string(b))
		}
		if err != nil {
			for _, n := range done {
				s.Remove(n)
			}
			return err
		}
		done = append(done, name)
	}
	return nil
}

// Of returns what is stored for person, in the order it was put there. Nobody else's is
// looked at. What cannot be read is left out, and stays.
func Of(s Storage, person string) []Held {
	var out []Held
	for _, name := range s.Names() {
		if person == "" || !strings.HasPrefix(name, area(person)) {
			continue
		}
		h := Held{Name: name}
		if json.Unmarshal([]byte(s.Get(name)), &h.Edits) == nil {
			out = append(out, h)
		}
	}
	slices.SortFunc(out, func(a, b Held) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// Replace stores h as it is now.
func Replace(s Storage, h Held) error {
	b, err := json.Marshal(h.Edits)
	if err != nil {
		return err
	}
	return s.Set(h.Name, string(b))
}

// Drop erases h.
func Drop(s Storage, h Held) { s.Remove(h.Name) }
