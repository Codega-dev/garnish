package servedhost

import (
	"encoding/base64"
	"errors"
	"fmt"

	"example.com/garnish/app/pickfile"
	"example.com/garnish/app/savefile"
	"example.com/garnish/app/servedpage"
	"github.com/ricochet2200/glimmer/core"
)

// MaxFile is how large a file may be that a page hands to a handler, in bytes. An omni server
// gives a plugin requests of 8 MB at most, with all that is in them, and the file is in one in
// base64, a third larger: 5 MB are 6.7 there, which leaves room for the other arguments.
const MaxFile = 5 << 20

// MaxSave is how large a file may be that a page gives the person: a plugin's answer, which it
// comes in, has 16 MB at most.
const MaxSave = 16 << 20

// PickFile is servedpage.Options.PickFile with the dialog of the browser or the system over
// host (app/pickfile), for files of up to MaxFile. post runs a function on the UI's goroutine.
func PickFile(host core.Widget, post func(func())) func(endings []string, done func(name string, data []byte, err error)) {
	return func(endings []string, done func(string, []byte, error)) {
		pickfile.Read(host, pickfile.Ask{Title: "Open a file", Endings: endings, Most: MaxFile}, post, done)
	}
}

// File is what the arguments of the command "save" say: a file's name, as savefile.Name has
// it, and what is in it.
//
// **On error:** there is nothing in it, it is no base64, or it is larger than MaxSave. The
// error goes on from the name in a message.
func File(a servedpage.Args) (name string, data []byte, err error) {
	name = savefile.Name(a.Text("name"))
	in, inBase64 := a["data"].(string)
	written, isText := a["text"].(string)
	switch {
	case inBase64 && base64.StdEncoding.DecodedLen(len(in)) > MaxSave+2, !inBase64 && len(written) > MaxSave:
		return name, nil, fmt.Errorf("it is larger than %d MB", MaxSave>>20)
	case inBase64:
		if data, err = base64.StdEncoding.DecodeString(in); err != nil {
			return name, nil, errors.New("the server did not send it whole")
		}
		return name, data, nil
	case isText:
		return name, []byte(written), nil
	}
	return name, nil, errors.New("the server sent nothing to save")
}

// saveFile is a variable for tests.
var saveFile = savefile.Save

// save is the command "save".
func (p *Page) save(a servedpage.Args) {
	name, data, err := File(a)
	if err != nil {
		p.o.Notify.Error(p.topic(), name+" was not saved: "+err.Error())
		return
	}
	saveFile(p, name, data, func(as string, err error) {
		if err != nil {
			p.o.Notify.Error(p.topic(), name+" was not saved: "+err.Error())
			return
		}
		p.o.Notify.Success(p.topic(), "Saved "+as)
	})
}
