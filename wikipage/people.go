package wikipage

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"example.com/garnish/app/server/gql"
)

// userID is what the server's ids look like. Anything else that signs a comment
// or a suggestion is a name already.
var userID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// nobodyKnown stands for a person whose name the server did not say.
const nobodyKnown = "Somebody"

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

// personName is the name to show for the author of a comment. The first time it
// meets an id it asks the server, and the margins show the name when it is in.
func (p *Page) personName(id string) string {
	if id != "" && id == p.bind.Viewer.ID {
		if name := p.myName(); name != "" {
			return name
		}
		return "You"
	}
	if name, asked := p.people[id]; asked || !userID.MatchString(id) {
		if name == "" && asked {
			return nobodyKnown
		}
		return name
	}
	p.people[id] = ""
	p.askPeople = append(p.askPeople, id)
	return nobodyKnown
}

// lookUpPeople asks for the names personName did not have. It runs every frame,
// so the ids of one page go in one request.
//
// The wiki's own roles do not let a person read the accounts of others: they stay
// Somebody, unless the person holds a grant to read Users as well.
func (p *Page) lookUpPeople() {
	p.myName() // their own signatures are found by it
	if p.askMe && p.bind.Token != "" {
		p.askMe = false
		p.askNames(`{ viewer { id name } }`, nil)
	}
	if ids := p.askPeople; len(ids) > 0 {
		p.askPeople = nil
		p.askNames(`query($ids: [UUID!]) { users(filter: {id: {_in: $ids}}) { id name } }`, map[string]any{"ids": ids})
	}
}

func (p *Page) askNames(doc string, vars map[string]any) {
	w, client := p.wiki, gql.New(p.bind.Endpoint, p.bind.Token)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		raw, err := client.Execute(ctx, doc, vars)
		type person struct{ ID, Name string }
		var a struct {
			Users  []person `json:"users"`
			Viewer person   `json:"viewer"`
		}
		if err != nil || json.Unmarshal(raw, &a) != nil {
			return // they stay as they are
		}
		p.post(func() {
			if p.wiki != w {
				return
			}
			for _, u := range append(a.Users, a.Viewer) {
				p.people[u.ID] = u.Name
			}
			p.docs.AuthorChanged()
		})
	}()
}
