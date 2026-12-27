package projectsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/ricochet2200/glimmer/editors"
)

// Why a file's two versions could not be merged.
const (
	whyClash      = "both changed the same lines"
	whyBothAdded  = "both added this file"
	whyDeleted    = "it was deleted here and changed on the server"
	whyDeletedOut = "it was changed here and deleted on the server"
	whyBinary     = "it is not text"
	whyBroken     = "the merged file would not be valid"
	whyNoBase     = "the version both started from is gone"
	whyLarge      = "the server's version is too large to load"
	whyUnsure     = "the server did not answer when it was sent, and others have changed the draft since"
)

// isText reports whether b can go through a merge of lines.
func isText(b []byte) bool { return bytes.IndexByte(b, 0) < 0 && utf8.Valid(b) }

// Merge merges mine and theirs, two descendants of base, the way the engine does
// for the file at p, or says why a person has to choose. An app needs it for a
// file that was replaced under a tab with edits, see Engine.OnFiles.
//
// **Ensures:** with why == "" nothing either side wrote is missing, except where
// the other side deleted it while this one left it alone (editors.Merge3).
func Merge(p string, base, mine, theirs []byte) (merged []byte, why string) {
	switch {
	case bytes.Equal(mine, theirs), bytes.Equal(base, theirs):
		return mine, ""
	case bytes.Equal(base, mine):
		return theirs, ""
	case !isText(base) || !isText(mine) || !isText(theirs):
		return nil, whyBinary
	}
	text, clashes := editors.Merge3(string(base), string(mine), string(theirs))
	if len(clashes) > 0 {
		return nil, whyClash
	}
	if !wellFormed(p, []byte(text), mine, theirs) {
		return nil, whyBroken
	}
	return []byte(text), ""
}

// wellFormed reports whether a merged file can be read as what its name says.
// Two edits that do not touch still can break a file together: a name declared
// twice, a comma that is missing. JSON that was no JSON before (one with
// comments, say) is not held to it. A key that is there twice breaks it as well:
// who reads the file sees one of the two values, and the other edit is gone.
func wellFormed(p string, merged, mine, theirs []byte) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".go":
		_, err := parser.ParseFile(token.NewFileSet(), "", merged, parser.DeclarationErrors)
		return err == nil
	case ".json":
		return cleanJSON(merged) || !cleanJSON(mine) || !cleanJSON(theirs)
	}
	return true
}

// cleanJSON reports whether b is one JSON value in which no object has a key twice.
func cleanJSON(b []byte) bool {
	if !json.Valid(b) {
		return false
	}
	type level struct {
		keys map[string]bool // nil in an array
		key  bool            // a key comes next
	}
	var in []level
	for d := json.NewDecoder(bytes.NewReader(b)); ; {
		t, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		if t == json.Delim('}') || t == json.Delim(']') {
			in = in[:len(in)-1]
			continue
		}
		if n := len(in) - 1; n >= 0 && in[n].keys != nil {
			if in[n].key {
				name := t.(string)
				if in[n].keys[name] {
					return false
				}
				in[n].keys[name] = true
			}
			in[n].key = !in[n].key
		}
		switch t {
		case json.Delim('{'):
			in = append(in, level{keys: map[string]bool{}, key: true})
		case json.Delim('['):
			in = append(in, level{})
		}
	}
}
