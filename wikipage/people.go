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

// personName is the name to show for the author of a comment. The first time it
// meets an id it asks the server, and the margins show the name when it is in.
func (p *Page) personName(id string) string {
	if id == p.bind.Viewer.ID && p.bind.Viewer.Name != "" {
		return p.bind.Viewer.Name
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
func (p *Page) lookUpPeople() {
	if len(p.askPeople) == 0 {
		return
	}
	ids, w := p.askPeople, p.wiki
	p.askPeople = nil
	client := gql.New(p.bind.Endpoint, p.bind.Token)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		raw, err := client.Execute(ctx, `query($ids: [UUID!]) { users(filter: {id: {_in: $ids}}) { id name } }`, map[string]any{"ids": ids})
		var a struct {
			Users []struct{ ID, Name string } `json:"users"`
		}
		if err != nil || json.Unmarshal(raw, &a) != nil {
			return // they stay Somebody
		}
		p.post(func() {
			if p.wiki != w {
				return
			}
			for _, u := range a.Users {
				p.people[u.ID] = u.Name
			}
			p.docs.AuthorChanged()
		})
	}()
}
