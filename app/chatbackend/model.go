package chatbackend

// DefaultModel is the model a chat asks for when the question names none:
// "default", omni's name for the server's own default model. A question
// that names a model is sent with that one.
func DefaultModel() string { return "default" }
