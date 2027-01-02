package wikipage

import (
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file follows the server's translator: a job runs on the server and saves to a
// draft, so the person goes on working, closes the wiki or comes back to it. While one of
// theirs runs, the bar above the page and the list of languages say how far it is.

// jobPause is how long after an answer the server is asked again while a job runs. A
// variable for tests.
var jobPause = 2 * time.Second

// translating is what is known of the translator's jobs.
type translating struct {
	jobs   []wikifs.TranslateJob // oldest first, as last heard
	asking bool
	asked  bool // ever
	// mine are the person's jobs seen running here, with whether the end was read: one
	// that ended before the wiki was opened is no news.
	mine map[string]bool
}

// translate starts a job.
func (p *Page) translate(r wikifs.TranslateRequest) {
	w := p.wiki
	w.Translate(r, func(j wikifs.TranslateJob, err error) {
		if p.wiki != w {
			return
		}
		switch {
		case err != nil:
			p.opts.Notify.Error("wiki-translate", "Nothing was translated: "+plain(err))
			return
		case j.ID == "":
			p.opts.Notify.Success("wiki-translate", j.Message)
			return
		}
		p.loadDrafts() // it may be a new one
		p.jobs.mine[j.ID] = false
		p.heardJob(j)
		if p.LanguagesShown() {
			p.openLanguages(j.Draft)
		}
		p.soonJobs()
	})
}

// heardJob takes what the server said about one job.
func (p *Page) heardJob(j wikifs.TranslateJob) {
	if i := slices.IndexFunc(p.jobs.jobs, func(k wikifs.TranslateJob) bool { return k.ID == j.ID }); i >= 0 {
		p.jobs.jobs[i] = j
	} else {
		p.jobs.jobs = append(p.jobs.jobs, j)
	}
	p.sync()
	p.tongues.sync()
}

// askJobs asks how the jobs are, and goes on asking while one runs that shows here.
func (p *Page) askJobs() {
	if p.jobs.asking || !p.access.Edit || !p.HasLanguages() {
		return
	}
	p.jobs.asking, p.jobs.asked = true, true
	w := p.wiki
	w.TranslateJobs(func(list []wikifs.TranslateJob, err error) {
		if p.wiki != w {
			return
		}
		p.jobs.asking = false
		if err != nil {
			if len(p.jobs.jobs) > 0 { // a server without the translator is not asked again
				p.soonJobs()
			}
			return
		}
		ended := false
		for _, j := range list {
			was := p.job(j.ID)
			ended = ended || j.Over() && was != nil && !was.Over()
			if j.By == p.bind.Viewer.ID && !j.Over() {
				if _, known := p.jobs.mine[j.ID]; !known {
					p.jobs.mine[j.ID] = false
				}
			}
		}
		for i := range p.jobs.jobs {
			// A server that began anew knows nothing of it.
			if j := &p.jobs.jobs[i]; !j.Over() && !slices.ContainsFunc(list, func(k wikifs.TranslateJob) bool { return k.ID == j.ID }) {
				j.State, j.Stopped = wikifs.JobCancelled, "The server was started again"
				j.Message = "What was translated until then is in the draft. Translate again for the rest."
				list = append(list, *j)
			}
		}
		saved := p.savedBy(list) != p.savedBy(p.jobs.jobs)
		p.jobs.jobs = list
		if ended || saved && p.LanguagesShown() {
			p.tongues.load()
		}
		p.sync()
		p.tongues.sync()
		if slices.ContainsFunc(list, func(j wikifs.TranslateJob) bool { return !j.Over() }) {
			p.soonJobs()
		}
	})
}

// firstJobs asks for the jobs once it is known that the person may edit and that the wiki
// has languages, for one that runs since before.
func (p *Page) firstJobs() {
	if !p.jobs.asked {
		p.askJobs()
	}
}

func (p *Page) soonJobs() {
	w := p.wiki
	p.after(jobPause, func() {
		if p.wiki == w {
			p.askJobs()
		}
	})
}

// job is the job id as last heard of, nil for none.
func (p *Page) job(id string) *wikifs.TranslateJob {
	for i := range p.jobs.jobs {
		if p.jobs.jobs[i].ID == id {
			return &p.jobs.jobs[i]
		}
	}
	return nil
}

// savedBy counts what the jobs in the draft that the languages are shown of have done.
func (p *Page) savedBy(jobs []wikifs.TranslateJob) int {
	n := 0
	for _, j := range jobs {
		if j.Draft == p.tongues.ref {
			n += j.Done
		}
	}
	return n
}

func (p *Page) cancelJob(id string) {
	w := p.wiki
	w.CancelTranslate(id, func(j wikifs.TranslateJob, err error) {
		if p.wiki != w {
			return
		}
		if err != nil {
			p.opts.Notify.Error("wiki-translate", "The translation could not be stopped: "+plain(err))
			return
		}
		p.heardJob(j)
	})
}

// forgetJob takes the end of one of the person's jobs as read.
func (p *Page) forgetJob(id string) {
	p.jobs.mine[id] = true
	p.sync()
	p.tongues.sync()
}

// jobTitle says how a job is doing, in one line.
func (p *Page) jobTitle(j wikifs.TranslateJob) string {
	switch {
	case j.State == wikifs.JobQueued:
		return "Waiting to translate " + count(j.Total, "page") + " in “" + p.draftName(j.Draft) + "”"
	case !j.Over():
		return "Translating in “" + p.draftName(j.Draft) + "”: " + itoa(j.Done) + " of " + count(j.Total, "page")
	case j.Stopped != "":
		return "The translation stopped: " + j.Stopped
	case j.State == wikifs.JobCancelled:
		return "The translation was cancelled"
	}
	return "Translated in “" + p.draftName(j.Draft) + "”"
}

// maxProblems is how many pages a message about a job names.
const maxProblems = 3

// jobProblems are the pages of a job that failed, and then those to look at.
func jobProblems(j wikifs.TranslateJob) (list []wikifs.TranslateProblem, more int) {
	all := append(slices.Clone(j.Failed), j.Review...)
	return all[:min(len(all), maxProblems)], max(0, len(all)-maxProblems)
}

// jobNotice is the message above the page about the person's own latest job, until they
// have read how it ended.
func (p *Page) jobNotice() *notice {
	for _, j := range slices.Backward(p.jobs.jobs) {
		if read, mine := p.jobs.mine[j.ID]; !mine || read {
			continue
		}
		show := noticeAction{"Show languages", func() { p.openLanguages(j.Draft) }}
		n := &notice{severity: inputs.NoticeInfo, text: p.jobTitle(j) + "."}
		if !j.Over() {
			n.actions = []noticeAction{show, {"Cancel", func() { p.cancelJob(j.ID) }}}
			return n
		}
		if j.Message != "" {
			n.text += " " + upperFirst(j.Message) + "."
			n.text = strings.Replace(n.text, "..", ".", 1)
		}
		if n.severity = inputs.NoticeSuccess; len(j.Failed) > 0 || j.Stopped != "" {
			n.severity = inputs.NoticeWarning
		}
		problems, _ := jobProblems(j)
		for _, f := range problems {
			n.rows = append(n.rows, noticeRow{strings.TrimPrefix(f.Path, "/") + ": " + f.Message, func() { p.tongues.openIn(j.Draft, f.Path) }})
		}
		n.actions = []noticeAction{show, {"Close", func() { p.forgetJob(j.ID) }}}
		return n
	}
	return nil
}

func upperFirst(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
