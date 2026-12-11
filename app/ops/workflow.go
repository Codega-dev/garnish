package ops

// CreateWorkflowStateResult decodes a createWorkflowStates mutation response.
type CreateWorkflowStateResult struct {
	CreateWorkflowStates NodeResult `json:"createWorkflowStates"`
}

// CreateWorkflowState creates a row in the workflowStates table.
type CreateWorkflowState struct {
	TemplateID string
	Name       string
	Category   string
	Kind       string
}

func (op CreateWorkflowState) GraphQL() string {
	return `mutation($t:ID!,$n:String!,$c:String!,$k:String!){
        createWorkflowStates(input:{
          templateId:$t, name:$n, category:$c, kind:$k
        }){ id }
    }`
}
func (op CreateWorkflowState) Vars() map[string]any {
	return map[string]any{"t": op.TemplateID, "n": op.Name, "c": op.Category, "k": op.Kind}
}

// CreateWorkflowTransitionResult decodes a createWorkflowTransitions response.
type CreateWorkflowTransitionResult struct {
	CreateWorkflowTransitions NodeResult `json:"createWorkflowTransitions"`
}

// CreateWorkflowTransition creates a row in the workflowTransitions table.
// Roles is the list of role names that may cross the edge: empty means
// anyone holding `transition` on the kind may cross it, kind:human and
// kind:plugin read the caller's account kind, and any other entry is a
// role name. It rides the create input whole (the proven
// WorkflowTransitionsCreateInput shape), since a list has no scalar-var
// form to inline.
type CreateWorkflowTransition struct {
	FromStateID string
	ToStateID   string
	Name        string
	Roles       []string
}

func (op CreateWorkflowTransition) GraphQL() string {
	return `mutation($in:WorkflowTransitionsCreateInput!){
        createWorkflowTransitions(input:$in){ id }
    }`
}
func (op CreateWorkflowTransition) Vars() map[string]any {
	return map[string]any{"in": map[string]any{
		"fromStateId": op.FromStateID, "toStateId": op.ToStateID, "name": op.Name, "roles": op.Roles,
	}}
}
