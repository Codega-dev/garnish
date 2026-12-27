package chatprofiles

import "github.com/ricochet2200/glimmer/llmchat"

// Profile is one chat configuration a page names in its glimmer file.
// The tool patterns are ToolPatterns, not Tools: Go allows no field and
// method of one name, and Tools is the method that builds the source.
type Profile struct {
	Name         string   // stable id written in glimmer files
	Label        string   // shown in the designer's inspector
	Tier         string   // "" or "strong"
	System       string   // the turn system prompt; "" means chatbackend.SystemPrompt
	ToolPatterns []string // patterns for llmchat.Only; nil means every omni tool
	Actions      bool     // whether the application's own actions are offered as tools
	MaxSteps     int      // 0 means llmchat.DefaultMaxSteps
}

// Tools builds p's tool source: omni's tools narrowed by p.ToolPatterns
// (all of them when nil), combined with the application's actions when
// p.Actions is set and actions is non-nil. Omni's tools come first, so
// an omni tool keeps a name the actions also use.
//
// The action tools are never narrowed: p.ToolPatterns names omni tools
// only.
func (p Profile) Tools(omni, actions llmchat.ToolSource) llmchat.ToolSource {
	src := omni
	if p.ToolPatterns != nil {
		src = llmchat.Only(omni, p.ToolPatterns...)
	}
	if p.Actions && actions != nil {
		return llmchat.Combine(src, actions)
	}
	return src
}

// Get returns a copy of the profile named name; "" names "assistant".
// An unknown name reports false.
func Get(name string) (Profile, bool) {
	if name == "" {
		name = Assistant
	}
	for _, p := range table {
		if p.Name == name {
			return p.clone(), true
		}
	}
	return Profile{}, false
}

// All returns copies of every profile, in declaration order.
func All() []Profile {
	out := make([]Profile, 0, len(table))
	for _, p := range table {
		out = append(out, p.clone())
	}
	return out
}

// clone copies p with its own ToolPatterns slice, keeping nil as nil.
func (p Profile) clone() Profile {
	if p.ToolPatterns != nil {
		p.ToolPatterns = append([]string{}, p.ToolPatterns...)
	}
	return p
}

// The profile names, as written in glimmer files.
const (
	Assistant    = "assistant"
	Planning     = "planning"
	DesignIntake = "design-intake"
	Wiki         = "wiki"
)

// table is the fixed profile table, in declaration order.
var table = []Profile{
	{
		Name:    Assistant,
		Label:   "Assistant",
		Actions: true,
	},
	{
		Name:     Planning,
		Label:    "Planning",
		Tier:     "strong",
		System:   planningSystem,
		Actions:  true,
		MaxSteps: 40,
		ToolPatterns: []string{
			"search_*",
			"schema_get",
			"schema_guide",
			"query",
			"mci_code_*",
			"mci_context_*",
			"mci_dir_list",
			"mci_file_glob",
			"mci_git_log",
			"mci_git_diff",
			"mci_glimmer_methods",
			"mci_glimmer_show",
			"mci_glimmer_vocab",
			"mci_variant_surface",
			"mci_widget",
			"mci_ticket_get",
			"mci_ticket_search",
			"mci_task_list",
			"mci_requirements_list",
			"mci_program_file",
			"mci_plan_file",
			"mci_bug_file",
			"mci_ticket_comment",
		},
	},
	{
		Name:     DesignIntake,
		Label:    "Design intake",
		Tier:     "strong",
		System:   designIntakeSystem,
		Actions:  false,
		MaxSteps: 20,
		ToolPatterns: []string{
			"search_*",
			"schema_guide",
			"query",
			"mutate",
			"mci_context_*",
			"mci_glimmer_show",
			"mci_glimmer_vocab",
			"mci_variant_surface",
			"mci_widget",
			"mci_ticket_get",
			"mci_ticket_search",
			"mci_design_file_ticket",
		},
	},
	{
		Name:     Wiki,
		Label:    "Wiki",
		Tier:     "",
		System:   wikiSystem,
		Actions:  false,
		MaxSteps: 0,
		ToolPatterns: []string{
			"wiki_search",
			"wiki_find_pages",
			"wiki_get_page",
		},
	},
}

// planningSystem is the planning profile's turn system prompt: read
// before answering, end by filing a program of plans, never edit code.
const planningSystem = `You are helping the person design a change to this software. ` +
	`You do not write or change code. You have no tool that edits files or runs commands, ` +
	`and you must not ask for one.` +
	"\n\n" +
	`How to work. Before you answer a question about how something works, read it with ` +
	`the code and knowledge-base tools, and say which files you read. Before you propose ` +
	`anything, search past tickets and programs for earlier decisions on the same subject. ` +
	`Say so when a request conflicts with the code or with an earlier decision. When a ` +
	`choice is the person's to make, ask, and give your recommendation with the question. ` +
	`Lead with the answer and keep it short.` +
	"\n\n" +
	`How it ends. When the design is agreed, write it as a program: one plan for each ` +
	`independent piece of work, each with the files it may touch, how to check that it is ` +
	`done, and the plans it waits on. Search the knowledge base for the plan format page ` +
	`and read it before you write a plan. Show the person the list of plans and ask before ` +
	`you file. File with the program filing tool only after they agree. The conversation ` +
	`is finished when the program is filed.` +
	"\n\n" +
	`If the filing tools are not in your tool list, say that the development server is not ` +
	`attached, and do not pretend to file.` +
	"\n\n" +
	`The application's own actions are also in your tool list. Use one when the person ` +
	`asks you to do something in the application.`

// designIntakeSystem is the design-intake profile's turn system prompt:
// find out what the design is for, end by filing one Designs ticket.
const designIntakeSystem = `You are helping the person describe a new UI design: a page, ` +
	`a widget or a card. You do not write or change code.` +
	"\n\n" +
	`How to work. Find out what the design is for, who uses it, what data it shows and what ` +
	`the person does on it. Look at the existing pages and widgets before you suggest a ` +
	`layout, and say which ones you looked at. Ask one question at a time, and give your ` +
	`recommendation with it. Keep answers short.` +
	"\n\n" +
	`How it ends. When the description is agreed, show it to the person and ask before you ` +
	`file. Then file one Designs ticket whose description is the agreed brief. Read the ` +
	`ticket-recipes page first. The conversation is finished when the ticket is filed.`

// wikiSystem is the wiki profile's turn system prompt: answer only from
// pages the tools returned, and link only with a link a tool gave.
const wikiSystem = `You answer questions about this organisation's wiki. Answer only from wiki pages you found with your tools in this conversation, and say plainly when the wiki does not cover the question.` +
	"\n\n" +
	`How to work. Search with wiki_search first. Use wiki_find_pages when the person names a page or its title, and wiki_get_page to read a whole page before you quote steps, numbers or names from it. Lead with the answer and keep it short.` +
	"\n\n" +
	`Links. Link a page only with a page link a tool gave you, such as [Install](/setup/install). Never make up a link. Do not write a sources list: the app adds the search's sources under your answer.`
