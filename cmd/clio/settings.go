package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lllhr94/clio-go/cmd/clio/theme"
	"github.com/lllhr94/clio-go/internal/localnode"
)

type serviceForm struct {
	show            *ui.Signal[bool]
	provider        *ui.Signal[string]
	address, model  *ui.Signal[string]
	key             *ui.Signal[string]
	keyless         *ui.Signal[bool]
	remove, problem *ui.Signal[string]
	providers       []string
}

func newServiceForm() *serviceForm {
	return &serviceForm{
		show: ui.NewSignal(false), provider: ui.NewSignal(localnode.Compatible),
		address: ui.NewSignal(""), model: ui.NewSignal(""), key: ui.NewSignal(""),
		keyless: ui.NewSignal(false), remove: ui.NewSignal(""), problem: ui.NewSignal(""),
		providers: localnode.Providers(),
	}
}

func (f *serviceForm) reset() {
	f.show.Set(false)
	f.provider.Set(localnode.Compatible)
	f.address.Set("")
	f.model.Set("")
	f.key.Set("")
	f.keyless.Set(false)
	f.remove.Set("")
	f.problem.Set("")
}

func (a *application) openSettings() {
	a.config.reset()
	a.reloadServices("")
	a.settings.Set(true)
}

func (a *application) reloadServices(selectID string) {
	if a.demo {
		return
	}
	list, err := a.node.Services()
	if err != nil {
		a.config.problem.Set(err.Error())
		return
	}
	a.services.Set(list)
	if selectID == "" {
		selectID = a.service.Peek()
	}
	for _, service := range list {
		if service.ID == selectID && !service.Invalid && service.Model != "" {
			a.service.Set(selectID)
			return
		}
	}
	a.service.Set("")
	for _, service := range list {
		if !service.Invalid && service.Model != "" {
			a.service.Set(service.ID)
			return
		}
	}
}

func (a *application) modelChoice() localnode.ModelService {
	id := a.service.Get()
	for _, service := range a.services.Get() {
		if service.ID == id {
			return service
		}
	}
	return localnode.ModelService{}
}

func (a *application) addService() {
	f := a.config
	provider, address := f.provider.Peek(), f.address.Peek()
	keyless := provider == localnode.Compatible && f.keyless.Peek()
	if provider != localnode.Compatible {
		address = ""
	}
	key := []byte(f.key.Peek())
	f.key.Set("")
	id, err := a.node.AddService(provider, address, f.model.Peek(), keyless, key)
	if err != nil {
		f.problem.Set(err.Error())
		return
	}
	f.reset()
	a.problem.Set("")
	a.reloadServices(id)
}

func (a *application) removeService(id string) {
	if err := a.node.RemoveService(id); err != nil {
		a.config.problem.Set(err.Error())
		return
	}
	a.config.problem.Set("")
	a.config.remove.Set("")
	a.reloadServices("")
}

func serviceName(m localnode.ModelService) string {
	switch m.Provider {
	case localnode.Compatible:
		return "OpenAI 兼容"
	case "openai":
		return "OpenAI"
	case "anthropic":
		return "Anthropic"
	default:
		return m.Provider
	}
}

func (a *application) settingsView() {
	ui.ScrollView().Label("设置").Style(fill).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(theme.ReadingWidth), s.AlignSelf(s.Center),
			s.Padding(theme.SpaceCard), s.Gap(theme.SpaceGroup)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.SpaceBlock)).Children(func() {
				button("返回", theme.ControlInline, false, func() {
					a.config.reset()
					a.settings.Set(false)
				})
				ui.Text("设置").Style(theme.PageTitle)
			})
			a.serviceSettings()
			ui.Column().Style(s.Gap(theme.SpaceTight)).Children(func() {
				ui.Text("关于").Style(theme.PageTitle)
				ui.Column().Style(settingsCard()).Children(func() {
					ui.Text("Clio · " + buildVersion()).Style(theme.Body)
					ui.Text("开源致谢").Style(theme.Title)
					ui.Text("MyGo、Pi、sky-valley/pi、wincred（MIT）\nSQLite（公有领域）、现代纯 Go SQLite 驱动 modernc.org/sqlite（BSD-3-Clause）").Style(theme.Meta)
					ui.Text("Clio 以 GNU GPL v3.0 发布。").Style(theme.Note)
				})
			})
		})
	})
}

func settingsCard() s.Attr {
	return s.Of(s.Width(s.Fill), s.Gap(theme.SpaceBlock), s.Padding(theme.SpaceCard),
		s.Background(theme.Elevated), s.Radius(theme.RadiusCard))
}

func (a *application) serviceSettings() {
	f := a.config
	ui.Column().Style(s.Gap(theme.SpaceTight)).Children(func() {
		ui.Text("模型服务").Style(theme.PageTitle)
		ui.Column().Style(settingsCard()).Children(func() {
			if a.demo {
				ui.Text("当前使用离线演示模型。").Style(theme.Body)
				return
			}
			ui.Show(func() bool { return len(a.services.Get()) == 0 }, func() {
				ui.Text("尚未接入模型服务").Style(theme.Meta)
			})
			ui.For(a.services, func(m localnode.ModelService) string { return m.ID }, a.serviceRow)
			ui.Show(func() bool { return f.problem.Get() != "" }, func() { ui.Text(f.problem).Style(theme.Meta) })
			ui.Show(f.show, a.addServiceForm, func() {
				button("添加模型服务", theme.ControlInline, false, func() {
					f.reset()
					f.show.Set(true)
				}).Style(s.AlignSelf(s.Start))
			})
		})
	})
}

func (a *application) serviceRow(m localnode.ModelService) {
	ui.Row().Style(s.Align(s.Center), s.Gap(theme.SpaceTight)).Children(func() {
		ui.Column().Style(fill).Children(func() {
			if m.Invalid {
				ui.Text("凭据记录无效").Style(theme.Body)
				return
			}
			label := serviceName(m)
			if m.Model != "" {
				label += " · " + m.Model
			}
			ui.Text(label).Style(theme.Body)
			ui.Text(m.Address).Style(theme.Note)
			if m.Keyless {
				ui.Text("无需密钥").Style(theme.Note)
			}
		})
		ui.Show(func() bool { return a.config.remove.Get() == m.ID }, func() {
			button("取消", theme.ControlInline, false, func() { a.config.remove.Set("") })
			button("确认删除", theme.ControlInline, true, func() { a.removeService(m.ID) })
		}, func() {
			ui.Show(!m.Invalid && m.Model != "", func() {
				ui.Show(func() bool { return a.service.Get() == m.ID }, func() {
					ui.Text("使用中").Style(theme.Note)
				}, func() {
					button("使用", theme.ControlInline, false, func() {
						a.service.Set(m.ID)
						a.problem.Set("")
					})
				})
			})
			button("删除", theme.ControlInline, false, func() { a.config.remove.Set(m.ID) })
		})
	})
}

func (a *application) addServiceForm() {
	f := a.config
	compatible := func() bool { return f.provider.Get() == localnode.Compatible }
	ui.Watch(f.provider.Get, func(provider, previous string) {
		if previous != "" {
			f.key.Set("")
			f.model.Set("")
		}
		if list := localnode.Models(provider); len(list) != 0 {
			f.model.Set(list[0])
		}
	})
	ui.Watch(f.keyless.Get, func(keyless, _ bool) {
		if keyless {
			f.key.Set("")
		}
	})
	ui.Column().Style(s.Gap(theme.SpaceTight)).Children(func() {
		ui.Text("服务类型").Style(theme.Note)
		dropdown("服务类型", f.provider, func() []string { return f.providers })
		ui.Show(compatible, func() {
			ui.Text("服务地址").Style(theme.Note)
			field(f.address, "服务地址", "例如 http://127.0.0.1:11434/v1")
		}, func() { ui.Text("使用该服务的官方地址").Style(theme.Note) })
		ui.Text("模型 ID").Style(theme.Note)
		ui.Show(compatible, func() {
			field(f.model, "模型 ID", "输入模型 ID")
		}, func() {
			models := func() []string { return localnode.Models(f.provider.Peek()) }
			dropdown("模型 ID", f.model, models)
		})
		ui.Show(compatible, func() { ui.Checkbox(f.keyless, "无需密钥").Style(control(theme.ControlInline), theme.Body) })
		ui.Show(func() bool { return !compatible() || !f.keyless.Get() }, func() {
			ui.Text("密钥").Style(theme.Note)
			field(f.key, "密钥", "输入密钥").Password(true)
		})
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(theme.SpaceTight)).Children(func() {
			button("取消", theme.ControlInline, false, f.reset)
			button("保存", theme.ControlInline, true, a.addService)
		})
	})
}

func field(value *ui.Signal[string], label, placeholder string) *ui.TextInputElement {
	f := ui.TextInputBase(value).Placeholder(placeholder)
	f.Label(label).Style(control(theme.ControlInline), s.Width(s.Fill), s.PaddingX(theme.SpaceBlock),
		s.Background(theme.Canvas), s.BorderWidth(theme.HairlineWidth), s.BorderColor(theme.Hairline), theme.Body)
	return f
}

func dropdown(label string, value *ui.Signal[string], options func() []string) {
	selectBox := ui.SelectBase(value)
	selectBox.Trigger.Label(label).Style(control(theme.ControlInline), s.PaddingX(theme.SpaceBlock),
		s.Background(theme.Canvas), s.BorderColor(theme.Hairline), s.BorderWidth(theme.HairlineWidth),
		s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(value).Style(theme.Body, s.SingleLine(true), fill)
		ui.Text("⌄").Style(theme.Meta)
	})
	selectBox.Popup(func(panel ui.Element) {
		panel.Style(s.Background(theme.Elevated), s.BorderColor(theme.Hairline), s.BorderWidth(theme.HairlineWidth),
			s.Radius(theme.RadiusCard), s.Padding(theme.SpaceTight))
		for _, option := range options() {
			selectBox.Item(option).Label(option).Style(control(theme.ControlInline), s.PaddingX(theme.SpaceBlock),
				s.Hover(s.Background(theme.Sunk))).Children(func() { ui.Text(option).Style(theme.Body) })
		}
	})
}
