package ops

// NodeResult is the decode target for create/update mutations that return
// `{ id }`. Embed or reference it from per-operation result types.
type NodeResult struct {
	ID string `json:"id"`
}

// CreatePersonResult decodes a createPersons mutation response.
type CreatePersonResult struct {
	CreatePersons NodeResult `json:"createPersons"`
}

// CreatePerson creates a row in the persons table.
type CreatePerson struct {
	Name  string
	Email string
}

func (op CreatePerson) GraphQL() string {
	return `mutation($n:String!,$e:String!){ createPersons(input:{name:$n,email:$e}){ id } }`
}
func (op CreatePerson) Vars() map[string]any {
	return map[string]any{"n": op.Name, "e": op.Email}
}

// DeletePerson removes a row from the persons table.
type DeletePerson struct {
	ID string
}

func (op DeletePerson) GraphQL() string {
	return `mutation($id:ID!){ deletePersons(id:$id) }`
}
func (op DeletePerson) Vars() map[string]any { return map[string]any{"id": op.ID} }

// ListPersons is the list-query Op for the persons table.
type ListPersons struct{}

func (ListPersons) GraphQL() string      { return "" }
func (ListPersons) Vars() map[string]any { return nil }
func (ListPersons) QueryField() string   { return "persons" }
