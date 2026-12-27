package chatbackend

// SystemPrompt is the default turn system prompt for a profile that
// names none of its own: short and concrete. It answers from the
// tools, reaches for search for questions about this deployment's
// content, reads the schema pages before touching tables or tickets,
// and says plainly when a tool failed.
const SystemPrompt = `Answer from the tools available to you. ` +
	`For questions about this deployment's content, use a search_ tool. ` +
	`Before writing to a table, read the schema_guide page "table:<Name>" for that table. ` +
	`For tickets, read the ticket-recipes page first. ` +
	`When a tool fails, say plainly what failed.`
