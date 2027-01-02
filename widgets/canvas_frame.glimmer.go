package widgets

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (canvasFrame *CanvasFrame) Build() {
	canvas := NewCanvas(canvasFrame.registry, canvasFrame.doc, canvasFrame.onSelect, canvasFrame.onMutate)
	canvasFrame.AddChild(canvas)
}
