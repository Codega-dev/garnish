package ops

// CreateTicketTemplateResult decodes a createTicketTemplates mutation response.
type CreateTicketTemplateResult struct {
	CreateTicketTemplates NodeResult `json:"createTicketTemplates"`
}

// CreateTicketTemplate creates a row in the ticketTemplates table.
type CreateTicketTemplate struct {
	Name    string
	GroupID string
}

func (op CreateTicketTemplate) GraphQL() string {
	return `mutation($n:String!,$g:String!){
        createTicketTemplates(input:{name:$n,groupId:$g}){ id }
    }`
}
func (op CreateTicketTemplate) Vars() map[string]any {
	return map[string]any{"n": op.Name, "g": op.GroupID}
}

// CreateTicketTemplateFieldResult decodes a createTicketTemplateFields response.
type CreateTicketTemplateFieldResult struct {
	CreateTicketTemplateFields NodeResult `json:"createTicketTemplateFields"`
}

// CreateTicketTemplateField creates a row in the ticketTemplateFields table.
type CreateTicketTemplateField struct {
	TemplateID string
	FieldName  string
	FieldType  string
}

func (op CreateTicketTemplateField) GraphQL() string {
	return `mutation($t:ID!,$n:String!,$ft:String!){
        createTicketTemplateFields(input:{
          templateId:$t, fieldName:$n, fieldType:$ft
        }){ id }
    }`
}
func (op CreateTicketTemplateField) Vars() map[string]any {
	return map[string]any{"t": op.TemplateID, "n": op.FieldName, "ft": op.FieldType}
}
