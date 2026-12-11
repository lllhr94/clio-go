package main

import (
	"crypto/rand"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lllhr94/clio-go/cmd/clio/theme"
	"github.com/lllhr94/clio-go/internal/session"
)

var fill = s.Of(s.Grow(theme.FillWeight), s.MinWidth(theme.NoMinimum), s.MinHeight(theme.NoMinimum))

func (a *application) view() {
	theme.Apply(ui.Current())
	a.prose = theme.ProseFont()
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas)).Children(func() {
		a.sidebar()
		ui.Column().Style(fill).Children(func() {
			ui.Show(a.settings, a.settingsView, a.conversation)
		})
	})
}

var sidebarGroups = []struct{ id, label string }{
	{"today", "今天"}, {"yesterday", "昨天"}, {"week", "本周"},
	{"last-week", "上周"}, {"last-month", "上个月"}, {"earlier", "更早"},
}

func (a *application) sidebar() {
	ui.Column().Style(
		s.Width(theme.SidebarWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(theme.SpaceCard),
		s.Gap(theme.SpaceBlock), s.BorderWidth(theme.NoMinimum, theme.HairlineWidth, theme.NoMinimum, theme.NoMinimum),
		s.BorderColor(theme.Hairline),
	).Children(func() {
		ui.Text("Clio").Style(theme.BrandStyle)
		ui.ScrollView().Style(fill).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.SpaceTurn)).Children(func() {
				for _, group := range sidebarGroups {
					groupRows := func() []sidebarRow {
						var rows []sidebarRow
						for _, row := range a.sessions.Get() {
							if row.group == group.id {
								rows = append(rows, row)
							}
						}
						return rows
					}
					ui.Show(func() bool { return len(groupRows()) != 0 }, func() {
						ui.Column().Style(s.Gap(theme.SpaceTight)).Children(func() {
							ui.Text(group.label).Style(theme.Note, s.PaddingX(theme.SpaceTight))
							ui.For(groupRows, func(row sidebarRow) string { return row.id }, a.sidebarRow)
						})
					})
				}
			})
		})
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			avatar := ui.ButtonBase().Label("打开设置").OnClick(a.openSettings)
			avatar.Style(control(theme.ControlFloat), s.Width(theme.ControlFloat),
				s.Background(theme.Elevated), s.Hover(s.Background(theme.Sunk)))
			avatar.Children(func() { ui.Text("我").Style(theme.Body) })
			button("新对话", theme.ControlFloat, false, func() { a.selectSession(rand.Text()) })
		})
	})
}

func (a *application) sidebarRow(row sidebarRow) {
	ui.ButtonBase().Label(row.title+" · "+row.stamp).OnClick(func() { a.selectSession(row.id) }).
		Style(control(theme.ControlFloat), s.Width(s.Fill), s.Radius(theme.RadiusInner),
			s.Justify(s.SpaceBetween), s.Gap(theme.SpaceTight), s.PaddingX(theme.SpaceTight),
			s.Hover(s.Background(theme.Sunk)),
			s.When(func() bool { return a.selected.Get() == row.id && !a.settings.Get() }, s.Background(theme.Sunk)),
		).Children(func() {
		ui.Text(row.title).Style(theme.SidebarTitle, s.SingleLine(true), fill)
		ui.Text(row.stamp).Style(theme.Note, s.FontFeatures("tnum"), s.NoShrink(true))
	})
}

func (a *application) conversation() {
	ui.Column().Style(fill, s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return len(a.snapshot.Get().Turns) == 0 }, a.welcome, a.transcript)
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(theme.ReadingWidth), s.Padding(theme.SpaceCard),
			s.Gap(theme.SpaceTight)).Children(a.composer)
	})
}

func (a *application) welcome() {
	ui.Column().Style(fill, s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(theme.SpaceCard), s.Gap(theme.SpaceTight)).Children(func() {
		ui.Text("想聊点什么？").Style(theme.Welcome(a.prose))
		ui.Show(func() bool { return !a.demo && a.modelChoice().ID == "" }, func() {
			button("设置模型服务", theme.ControlInline, false, a.openSettings)
		})
		ui.Show(a.demo, func() { ui.Text("离线演示 · 输入 /审批 可试用审批卡").Style(theme.Meta) })
	})
}

func (a *application) transcript() {
	ui.ScrollView().Label("会话正文").FollowEnd().Style(fill, s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(theme.ReadingWidth), s.AlignSelf(s.Center),
			s.Padding(theme.SpaceCard), s.Gap(theme.SpaceTurn)).Children(func() {
			ui.ForStore(func() []session.Turn { return a.snapshot.Get().Turns },
				func(t session.Turn) string { return t.RequestID }, a.turnView)
		})
	})
}

func (a *application) turnView(turn *ui.Store[session.Turn]) {
	reply := turn.Select(func(t *session.Turn) string { return t.Reply })
	status := turn.Select(func(t *session.Turn) session.Status { return t.Status })
	detail := turn.Select(func(t *session.Turn) string { return t.Detail })
	ui.Column().Style(s.Gap(theme.SpaceBlock)).Children(func() {
		ui.Row().Style(s.Justify(s.End), s.Align(s.Start), s.Gap(theme.SpaceTight)).Children(func() {
			ui.Text(turn.Select(func(t *session.Turn) string { return t.Prompt })).
				Style(theme.Body, s.MaxWidth(s.Percent(theme.BubbleWidth)), s.Padding(theme.SpaceBlock),
					s.Background(theme.Bubble), s.Radius(theme.RadiusBubble))
			badge("我")
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.SpaceTight)).Children(func() {
			badge("助")
			ui.Text("助手").Style(theme.Byline)
		})
		markdown.Stream(reply, func() bool { return status.Get() != session.Active }, theme.Markdown(a.prose))
		ui.Show(func() bool { return status.Get() == session.Active && reply.Get() == "" },
			func() { ui.Text("正在回复…").Style(theme.Meta) })
		ui.Show(func() bool { return detail.Get() != "" }, func() {
			ui.Text(detail).Style(theme.Meta)
		}, func() {
			ui.Show(func() bool { return status.Get() == session.Interrupted },
				func() { ui.Text("已停止").Style(theme.Meta) })
		})
		approval := turn.Select(func(t *session.Turn) *session.Approval { return t.Approval })
		ui.Show(func() bool { return approval.Get() != nil }, func() { a.approvalCard(approval) })
	})
}

func (a *application) composer() {
	ui.Show(func() bool { return a.problem.Get() != "" }, func() { ui.Text(a.problem).Style(theme.Meta) })
	if !a.demo {
		ui.Show(func() bool { return a.modelChoice().ID != "" }, func() {
			ui.Text(func() string {
				m := a.modelChoice()
				return serviceName(m) + " · " + m.Model
			}).Style(theme.Note, s.SingleLine(true))
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(theme.SpaceTight), s.Padding(theme.SpaceTight),
		s.Background(theme.Elevated), s.BorderColor(theme.StrongBorder), s.BorderWidth(theme.HairlineWidth),
		s.Radius(theme.RadiusComposer)).Children(func() {
		ui.TextAreaBase(a.draft).Lines(theme.ComposerMinLines, theme.ComposerMaxLines).
			Placeholder("输入消息").OnSubmit(a.send).Label("消息").
			Style(fill, theme.Input, s.MinHeight(theme.ControlInline), s.PaddingX(theme.SpaceTight), s.PaddingY(theme.SpaceBaseline))
		ui.Show(a.working, func() {
			stop := button("停止", theme.ControlInline, true, a.stop)
			stop.Style(s.When(func() bool { return a.currentTurn().Approval != nil },
				s.Background(theme.StopBG), s.TextColor(theme.StopFG),
				s.BorderWidth(theme.HairlineWidth), s.BorderColor(theme.StopBorder)))
			stop.Disabled(func() bool {
				return !turnBusy(a.currentTurn()) || a.stopping.Get()[a.selected.Get()] != ""
			})
		}, func() {
			button("发送", theme.ControlInline, true, a.send).Disabled(func() bool { return !a.canSend() })
		})
	})
}

func badge(label string) {
	ui.Row().Style(s.Width(theme.ControlChip), s.Height(theme.ControlChip), s.NoShrink(true),
		s.Background(theme.Sunk), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(theme.Note)
	})
}

func control(height float32) s.Attr {
	return s.Of(s.Height(height), s.MinWidth(height), s.Radius(theme.RadiusPill), s.NoShrink(true))
}

func button(label string, height float32, primary bool, click func()) ui.Element {
	b := ui.ButtonBase().Label(label).OnClick(click).
		Style(control(height), s.PaddingX(theme.SpaceBlock), theme.Button,
			s.Background(theme.Secondary), s.TextColor(theme.Text),
			s.Hover(s.Background(theme.Sunk)), s.Pressed(s.Background(theme.Pressed)))
	if primary {
		b.Style(theme.MainButton, s.Background(theme.PrimaryBG), s.TextColor(theme.PrimaryFG),
			s.Hover(s.Background(theme.PrimaryBG)), s.Pressed(s.Background(theme.PrimaryBG)))
	}
	b.Style(s.Disabled(s.Background(theme.DisabledBG), s.TextColor(theme.DisabledFG)))
	b.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
	return b
}
