package wikipage

// OpenProblems lists what is wrong in the wiki, or in the draft shown, each problem
// below its page, which a click on it opens. The bar has the problems of the page in
// front; these are everybody's, for the person who looks after the wiki. Only who may
// edit is told.
func (p *Page) OpenProblems() {
	p.start()
	p.openServed("problems")
}
