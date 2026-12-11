package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lllhr94/clio-go/cmd/clio/theme"
	"github.com/lllhr94/clio-go/internal/session"
)

func (a *application) approvalCard(approval *ui.Memo[*session.Approval]) {
	read := func() session.Approval {
		if v := approval.Get(); v != nil {
			return *v
		}
		return session.Approval{}
	}
	pending := func() bool { return read().State == session.Pending }
	disabled := func() bool {
		id := a.selected.Get()
		return a.jobs.Get()[id] || a.stopping.Get()[id] != ""
	}
	ui.Column().Style(s.Background(theme.Elevated), s.Radius(theme.RadiusCard),
		s.BorderWidth(theme.HairlineWidth), s.BorderColor(theme.StrongBorder), s.Overflow(s.Clip)).Children(func() {
		ui.Column().Style(s.Padding(theme.SpaceCard), s.Gap(theme.SpaceTight)).Children(func() {
			ui.Text(func() string {
				if pending() {
					return "等你批准"
				}
				return "审批已答复"
			}).Style(theme.Title)
			ui.Text(func() string { return read().Operation.Target }).Style(theme.Body, s.TextColor(theme.AccentText))
			ui.Text(func() string { return read().Tool }).Style(theme.Meta)
			ui.Show(func() bool { return read().Operation.Parameters != "" }, func() {
				ui.Text(func() string { return read().Operation.Parameters }).Style(theme.Meta)
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(theme.SpaceTight), s.Padding(theme.SpaceBlock),
			s.Background(theme.ApprovalFoot)).Children(func() {
			ui.Show(pending, func() {
				button("拒绝", theme.ControlInline, false, func() { a.decide(session.Denied) }).Disabled(disabled)
				button("批准", theme.ControlInline, true, func() { a.decide(session.Approved) }).Disabled(disabled)
			}, func() {
				ui.Show(func() bool { return read().State == session.Approved || read().State == session.Denied }, func() {
					button("继续这一轮", theme.ControlInline, true, func() { a.decide(read().State) }).Disabled(disabled)
				})
			})
		})
	})
}
