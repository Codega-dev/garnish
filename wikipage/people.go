package wikipage

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"example.com/garnish/app/server/gql"
)

// The names of people. The wiki's roles let nobody read the accounts of others, so
// the plugin answers the names of the people in a review with it, and those are the
// ones shown (meet). Who is signed in, a person may ask the server themselves.

// userID is what the server's ids look like. Anything else that signs a comment
// or a suggestion is a name already.
var userID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

const (
	// nobodyKnown stands for a person the server did not name: their account is
	// gone, or the wiki plugin is from before it answered names.
	nobodyKnown = "Somebody"
	// noName stands for a person whose account has no name.
	noName = "Unnamed person"
)

// myName is the signed-in person's name, "" while it is not known. A host that did
// not give it needs no grant for it: everybody may ask who they are themselves.
func (p *Page) myName() string {
	me := p.bind.Viewer
	if me.Name != "" || me.ID == "" {
		return me.Name
	}
	name, asked := p.people[me.ID]
	if !asked {
		p.people[me.ID] = ""
		p.askMe = true
	}
	return name
}

// personName is the name to show for the author of a comment.
func (p *Page) personName(id string) string {
	if id != "" && id == p.bind.Viewer.ID {
		if name := p.myName(); name != "" {
			return name
		}
		return "You"
	}
	if !userID.MatchString(id) {
		return id
	}
	name, known := p.people[id]
	switch {
	case !known:
		return nobodyKnown
	case name == "":
		return noName
	}
	return name
}

// meet takes in the names that came with a review, and has the margins show them.
func (p *Page) meet(people map[string]string) {
	news := false
	for id, name := range people {
		if old, known := p.people[id]; !known || old != name {
			p.people[id], news = name, true
		}
	}
	if news {
		p.docs.AuthorChanged()
	}
}

// lookUpMe asks for the signed-in person's own name when somebody wanted it. It
// runs every frame.
func (p *Page) lookUpMe() {
	p.myName() // their own signatures are found by it
	if !p.askMe || p.bind.Token == "" {
		return
	}
	p.askMe = false
	w, client := p.wiki, gql.New(p.bind.Endpoint, p.bind.Token)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		raw, err := client.Execute(ctx, `{ viewer { id name } }`, nil)
		var a struct {
			Viewer struct{ ID, Name string } `json:"viewer"`
		}
		if err != nil || json.Unmarshal(raw, &a) != nil {
			return // they stay "You"
		}
		p.post(func() {
			if p.wiki == w {
				p.meet(map[string]string{a.Viewer.ID: a.Viewer.Name})
			}
		})
	}()
}
