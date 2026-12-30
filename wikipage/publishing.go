package wikipage

import (
	"cmp"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/files"
)

// scheduleDraft has a draft published at a set time, and says so. why is what the server
// has against it, "" when it is scheduled.
func (p *Page) scheduleDraft(ref files.Ref, at time.Time, head string, o wikifs.PublishOptions, done func(why string)) {
	w, name := p.wiki, p.draftName(ref)
	w.ScheduleDraft(ref, at, head, o, func(r wikifs.PublishResult, err error) {
		if p.wiki != w {
			return
		}
		switch {
		case err != nil:
			done(plain(err))
		case r.Status == wikifs.StatusScheduled:
			done("")
			p.opts.Notify.Success(draftTopic+string(ref), "“"+name+"” will be published at "+inZone(at))
			p.loadDrafts()
		case r.Status == wikifs.StatusMoved:
			done("somebody saved to the draft meanwhile. Look at what changed and try again.")
		case r.Message != "":
			done(r.Message)
		default:
			done("something is in the way now.")
		}
	})
}

// cancelSchedule takes the schedule of a draft back.
func (p *Page) cancelSchedule(ref files.Ref) {
	name := p.draftName(ref)
	p.unscheduled(ref, func(err error) {
		if err != nil {
			p.opts.Notify.Error(draftTopic+string(ref), "The schedule of “"+name+"” was not cancelled: "+plain(err))
			return
		}
		p.opts.Notify.Success(draftTopic+string(ref), "“"+name+"” is not scheduled any more")
	})
}

func (p *Page) unscheduled(ref files.Ref, done func(error)) {
	w := p.wiki
	w.CancelSchedule(ref, func(err error) {
		if p.wiki == w && err == nil {
			p.loadDrafts()
		}
		done(err)
	})
}

// inZone is a time as the person's own clock shows it.
func inZone(t time.Time) string { return shortTime(t.Format(time.RFC3339)) }

// scheduleText says when a draft is to be published, "" without a schedule.
func scheduleText(s *wikifs.Schedule) string {
	switch {
	case s == nil:
		return ""
	case s.State == wikifs.ScheduleFailed:
		return "Not published at " + inZone(s.PublishAt)
	}
	return "To be published " + inZone(s.PublishAt)
}

func unsignedText(u wikifs.UnsignedPage) string {
	return cmp.Or(u.Message, "waiting for "+strings.Join(append(append([]string{}, u.Missing...), u.AnyOf...), ", "))
}

func owedText(p *Page, l wikifs.OwedLog) string {
	names := make([]string, len(l.Pages))
	for i, pg := range l.Pages {
		names[i] = p.PageTitle(pg)
	}
	return cmp.Or(l.Title, p.PageTitle(l.Page)) + ": " + strings.Join(names, ", ")
}
