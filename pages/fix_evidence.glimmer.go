package pages

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (fixEvidence *FixEvidence) Build() {
	fixEvidence.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	heading := inputs.NewLabel(fixEvidence.ID()+"-heading", "Fix evidence")
	heading.Typography = theme.UITextStyleSubtitle
	fixEvidence.AddChild(heading)
	meta := inputs.NewLabel(fixEvidence.ID()+"-meta", "")
	meta.SetVisible(false)
	meta.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	meta.Typography = theme.UITextStyleCaption
	meta.Wrap = true
	fixEvidence.AddChild(meta)
	empty := inputs.NewLabel(fixEvidence.ID()+"-empty", "No fix evidence was recorded for this fix.")
	empty.SetVisible(false)
	empty.Typography = theme.UITextStyleBody
	fixEvidence.AddChild(empty)
	shots := inputs.NewContainer(fixEvidence.ID() + "-shots")
	catalog.ApplyVariant(shots, "Container", "Plain")
	shots.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	shots.SetVisible(false)
	fixEvidence.AddChild(shots)
	omitted := inputs.NewLabel(fixEvidence.ID()+"-omitted", "")
	omitted.SetVisible(false)
	omitted.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	omitted.Typography = theme.UITextStyleCaption
	fixEvidence.AddChild(omitted)
	checks := inputs.NewContainer(fixEvidence.ID() + "-checks")
	catalog.ApplyVariant(checks, "Container", "Plain")
	checks.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	checks.SetVisible(false)
	fixEvidence.AddChild(checks)
	tests_heading := inputs.NewLabel(fixEvidence.ID()+"-tests-heading", "Tests added")
	tests_heading.SetVisible(false)
	tests_heading.Typography = theme.UITextStyleStrong
	fixEvidence.AddChild(tests_heading)
	tests := inputs.NewContainer(fixEvidence.ID() + "-tests")
	catalog.ApplyVariant(tests, "Container", "Plain")
	tests.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	tests.SetVisible(false)
	fixEvidence.AddChild(tests)
	diff := inputs.NewAccordion(fixEvidence.ID()+"-diff", "Diff")
	diff.SetVisible(false)
	diff.SetExpanded(false)
	diff_text := inputs.NewLabel(fixEvidence.ID()+"-diff-text", "")
	diff_text.SetSelectable(false)
	diff_text.SetVisible(false)
	diff_text.Wrap = true
	diff.AddChild(diff_text)
	diff_truncated := inputs.NewLabel(fixEvidence.ID()+"-diff-truncated", "Diff cut at 256 KiB")
	diff_truncated.SetVisible(false)
	diff_truncated.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	diff_truncated.Typography = theme.UITextStyleCaption
	diff.AddChild(diff_truncated)
	fixEvidence.AddChild(diff)
	note := inputs.NewLabel(fixEvidence.ID()+"-note", "")
	note.SetVisible(false)
	note.Typography = theme.UITextStyleBody
	note.Wrap = true
	fixEvidence.AddChild(note)
	reason := inputs.NewContainer(fixEvidence.ID() + "-reason")
	catalog.ApplyVariant(reason, "Container", "Plain")
	reason.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	reason.SetVisible(false)
	reason_input := inputs.NewTextInput(fixEvidence.ID() + "-reason-input")
	reason_input.Multiline = true
	reason_input.MinRows = 2
	reason_input.MaxRows = 6
	reason_input.SetLabel("What is wrong?")
	reason.AddChild(reason_input)
	send := inputs.NewButton(fixEvidence.ID()+"-send", "Send")
	catalog.ApplyVariant(send, "Button", "Filled")
	send.SetIconName("send")
	send.SetEnabled(false)
	reason.AddChild(send)
	fixEvidence.AddChild(reason)
	actions := inputs.NewContainer(fixEvidence.ID() + "-actions")
	catalog.ApplyVariant(actions, "Container", "Plain")
	actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	actions.SetVisible(false)
	actions_spacer := inputs.NewLabel(fixEvidence.ID()+"-actions-spacer", "")
	actions_spacer.SetStretch(1, 0)
	actions.AddChild(actions_spacer)
	approve := inputs.NewButton(fixEvidence.ID()+"-approve", "Approve fix")
	catalog.ApplyVariant(approve, "Button", "Filled")
	approve.SetVisible(false)
	approve.SetIconName("check")
	actions.AddChild(approve)
	request := inputs.NewButton(fixEvidence.ID()+"-request", "Request changes")
	catalog.ApplyVariant(request, "Button", "Outlined")
	request.SetVisible(false)
	request.SetIconName("edit")
	actions.AddChild(request)
	verify := inputs.NewButton(fixEvidence.ID()+"-verify", "Verify")
	catalog.ApplyVariant(verify, "Button", "Filled")
	verify.SetVisible(false)
	verify.SetIconName("check_circle")
	actions.AddChild(verify)
	reject := inputs.NewButton(fixEvidence.ID()+"-reject", "Reject fix")
	catalog.ApplyVariant(reject, "Button", "Outlined")
	reject.SetVisible(false)
	reject.SetIconName("close")
	actions.AddChild(reject)
	fixEvidence.AddChild(actions)

	// Wires
	approve.SubscribeClicked(func() { fixEvidence.clickApprove() })
	request.SubscribeClicked(func() { fixEvidence.clickRequestChanges() })
	verify.SubscribeClicked(func() { fixEvidence.clickVerify() })
	reject.SubscribeClicked(func() { fixEvidence.clickReject() })
	reason_input.SubscribeChanged(func(_ string) { fixEvidence.refreshReason() })
	send.SubscribeClicked(func() { fixEvidence.sendReason() })
	diff.SubscribeToggled(func(v bool) { fixEvidence.onDiffToggled(v) })

	fixEvidence.bindData()
}

// bindData stamps the repeating rows — shots, checks and tests — through
// their containers' SetSource seams. The static frame is declared in Build;
// only the data rows are attached here.
func (fixEvidence *FixEvidence) bindData() {
	shotsHost, _ := core.FindByID(fixEvidence, fixEvidence.ID()+"-shots").(*inputs.Container)
	if shotsHost != nil {
		if len(fixEvidence.record.Shots) == 0 {
			shotsHost.SetSource(nil, nil)
		} else {
			rows := make([]data.Row, len(fixEvidence.record.Shots))
			for i := range rows {
				rows[i] = data.Row{Key: data.Key(strconv.Itoa(i))}
			}
			next := 0
			shotsHost.SetSource(&inputs.SliceSource[data.Row]{
				Items: rows,
				Row:   func(r data.Row) data.Row { return r },
			}, func() (core.Widget, func(data.Row)) {
				if next >= len(fixEvidence.record.Shots) {
					return nil, nil
				}
				idx := next
				shot := fixEvidence.record.Shots[next]
				next++
				group := inputs.NewContainer(fmt.Sprintf("%s-shot-%d", fixEvidence.ID(), idx))
				group.SetVariant(theme.ContainerPlain)
				group.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
				scene := shot.Scene
				if strings.TrimSpace(scene) == "" {
					if strings.TrimSpace(shot.Name) != "" {
						scene = path.Base(shot.Name)
					} else {
						scene = path.Base(firstShotPath(shot.ChangedPath, shot.AfterPath, shot.BeforePath))
					}
					if scene == "." || scene == "/" {
						scene = ""
					}
				}
				if scene != "" {
					sceneLabel := inputs.NewLabel(fmt.Sprintf("%s-shot-%d-scene", fixEvidence.ID(), idx), scene)
					sceneLabel.Typography = theme.UITextStyleStrong
					group.AddChild(sceneLabel)
				}
				caption := shotCaption(shot)
				if caption != "" {
					captionLabel := inputs.NewLabel(fmt.Sprintf("%s-shot-%d-caption", fixEvidence.ID(), idx), caption)
					captionLabel.Typography = theme.UITextStyleCaption
					captionLabel.TextColor = theme.TokenColor(theme.ColorOnSurfaceVariant)
					captionLabel.Wrap = true
					group.AddChild(captionLabel)
				}
				type picture struct {
					label string
					path  string
				}
				pictures := []picture{
					{"Before", shot.BeforePath},
					{"After", shot.AfterPath},
					{"Changed", shot.ChangedPath},
				}
				hasPicture := false
				for _, p := range pictures {
					if p.path != "" {
						hasPicture = true
						break
					}
				}
				if hasPicture {
					row := inputs.NewContainer(fmt.Sprintf("%s-shot-%d-pictures", fixEvidence.ID(), idx))
					row.SetVariant(theme.ContainerPlain)
					row.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
					for _, p := range pictures {
						if p.path == "" {
							continue
						}
						cell := inputs.NewContainer(fmt.Sprintf("%s-shot-%d-picture-%s", fixEvidence.ID(), idx, strings.ToLower(p.label)))
						cell.SetVariant(theme.ContainerPlain)
						cell.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
						small := inputs.NewLabel(fmt.Sprintf("%s-shot-%d-picture-%s-label", fixEvidence.ID(), idx, strings.ToLower(p.label)), p.label)
						small.Typography = theme.UITextStyleCaption
						small.TextColor = theme.TokenColor(theme.ColorOnSurfaceVariant)
						cell.AddChild(small)
						img := inputs.NewImage(fmt.Sprintf("%s-shot-%d-picture-%s-image", fixEvidence.ID(), idx, strings.ToLower(p.label)), nil)
						img.Fit = inputs.FitContain
						img.SetFixedSize(theme.Active().Tokens.Space(36), theme.Active().Tokens.Space(20))
						img.SetPath("omni://" + p.path)
						cell.AddChild(img)
						row.AddChild(cell)
					}
					group.AddChild(row)
				}
				return group, nil
			})
		}
	}

	checksHost, _ := core.FindByID(fixEvidence, fixEvidence.ID()+"-checks").(*inputs.Container)
	if checksHost != nil {
		if len(fixEvidence.record.Checks) == 0 {
			checksHost.SetSource(nil, nil)
		} else {
			rows := make([]data.Row, len(fixEvidence.record.Checks))
			for i := range rows {
				rows[i] = data.Row{Key: data.Key(strconv.Itoa(i))}
			}
			next := 0
			checksHost.SetSource(&inputs.SliceSource[data.Row]{
				Items: rows,
				Row:   func(r data.Row) data.Row { return r },
			}, func() (core.Widget, func(data.Row)) {
				if next >= len(fixEvidence.record.Checks) {
					return nil, nil
				}
				idx := next
				check := fixEvidence.record.Checks[next]
				next++
				row := inputs.NewContainer(fmt.Sprintf("%s-check-%d", fixEvidence.ID(), idx))
				row.SetVariant(theme.ContainerPlain)
				row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
				icon := inputs.NewLabel(fmt.Sprintf("%s-check-%d-icon", fixEvidence.ID(), idx), "")
				if check.Passed {
					icon.IconName = theme.IconCheckCircle
					icon.TextColor = theme.TokenColor(theme.ColorPrimary)
				} else {
					icon.IconName = theme.IconError
					icon.TextColor = theme.TokenColor(theme.ColorError)
				}
				row.AddChild(icon)
				name := inputs.NewLabel(fmt.Sprintf("%s-check-%d-name", fixEvidence.ID(), idx), check.Name)
				name.Typography = theme.UITextStyleLabel
				row.AddChild(name)
				if check.Detail != "" {
					detail := inputs.NewLabel(fmt.Sprintf("%s-check-%d-detail", fixEvidence.ID(), idx), check.Detail)
					detail.Typography = theme.UITextStyleCaption
					detail.TextColor = theme.TokenColor(theme.ColorOnSurfaceVariant)
					detail.Wrap = true
					detail.SetStretch(1, 0)
					row.AddChild(detail)
				}
				return row, nil
			})
		}
	}

	testsHost, _ := core.FindByID(fixEvidence, fixEvidence.ID()+"-tests").(*inputs.Container)
	if testsHost != nil {
		if len(fixEvidence.record.Tests) == 0 {
			testsHost.SetSource(nil, nil)
		} else {
			rows := make([]data.Row, len(fixEvidence.record.Tests))
			for i := range rows {
				rows[i] = data.Row{Key: data.Key(strconv.Itoa(i))}
			}
			next := 0
			testsHost.SetSource(&inputs.SliceSource[data.Row]{
				Items: rows,
				Row:   func(r data.Row) data.Row { return r },
			}, func() (core.Widget, func(data.Row)) {
				if next >= len(fixEvidence.record.Tests) {
					return nil, nil
				}
				idx := next
				test := fixEvidence.record.Tests[next]
				next++
				row := inputs.NewContainer(fmt.Sprintf("%s-test-%d", fixEvidence.ID(), idx))
				row.SetVariant(theme.ContainerPlain)
				row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
				iconName, tone, result := testRegression(test.Regression)
				icon := inputs.NewLabel(fmt.Sprintf("%s-test-%d-icon", fixEvidence.ID(), idx), "")
				icon.IconName = iconName
				icon.TextColor = theme.TokenColor(tone)
				row.AddChild(icon)
				name := inputs.NewLabel(fmt.Sprintf("%s-test-%d-name", fixEvidence.ID(), idx), test.Name)
				name.Typography = theme.UITextStyleLabel
				row.AddChild(name)
				resultLabel := inputs.NewLabel(fmt.Sprintf("%s-test-%d-result", fixEvidence.ID(), idx), result)
				resultLabel.Typography = theme.UITextStyleCaption
				resultLabel.TextColor = theme.TokenColor(theme.ColorOnSurfaceVariant)
				resultLabel.Wrap = true
				resultLabel.SetStretch(1, 0)
				row.AddChild(resultLabel)
				return row, nil
			})
		}
	}
}
