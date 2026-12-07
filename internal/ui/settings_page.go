package tvui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/theme"
)

func (v *View) settingsSectionAvailable(section string) bool {
	switch section {
	case "danmaku":
		return v.hasDanmakuSettingsCapability()
	case "privacy":
		showSync, showSearch, showHistory := v.privacyRowAvailability()
		return showSync || showSearch || showHistory
	default:
		return true
	}
}

func (v *View) visibleSettingsSections(sections []Registration) []Registration {
	out := make([]Registration, 0, len(sections))
	for _, section := range sections {
		if v.settingsSectionAvailable(section.Policy.Route.Section) {
			out = append(out, section)
		}
	}
	return out
}

func (v *View) fallbackSettingsSection() string {
	if v.Pages != nil {
		for _, section := range v.Pages.children(app.Route{Page: app.Settings}) {
			if v.settingsSectionAvailable(section.Policy.Route.Section) {
				return section.Policy.Route.Section
			}
		}
	}
	return "playback"
}

func (v *View) ensureAvailableSettingsSection() {
	if v.State == nil {
		return
	}
	switch v.State.Page {
	case app.Settings:
		if v.State.Section != "" && !v.settingsSectionAvailable(v.State.Section) {
			fallback := v.fallbackSettingsSection()
			if v.State.Navigate(app.Route{Page: app.Settings, Section: fallback}) {
				v.State.Focus, v.State.Area, v.reveal = app.SectionFocus(fallback), app.ContentArea, true
			}
		}
	case app.DanmakuSettingPicker, app.DanmakuRuleEditor:
		if !v.settingsSectionAvailable("danmaku") {
			v.State.Back()
			v.ensureAvailableSettingsSection()
		}
	case app.PrivacyConfirm:
		if !v.settingsSectionAvailable("privacy") {
			v.State.Back()
			v.ensureAvailableSettingsSection()
		}
	}
}

func (v *View) selectSettingsSection(next app.FocusID) {
	section, ok := strings.CutPrefix(string(next), "section/")
	if !ok || section == "" || !v.settingsSectionAvailable(section) {
		return
	}
	route := app.Route{Page: app.Settings, Section: section}
	if v.State.Route == route {
		return
	}
	if v.State.Navigate(route) {
		v.State.Focus, v.State.Area, v.reveal = next, app.ContentArea, true
		v.Notify()
	}
}

type settingsLayout struct{}

func (settingsLayout) Render(p *PageContext) {
	v := p.host
	p.region("sections", focusEdges{app.Right: {Region: "content"}})
	effectiveRoute := ui.NewMemo(func() app.Route {
		v.entrySig.Get()
		v.entriesSig.Get()
		v.authSig.Get()
		v.activitySig.Get()
		v.privacySig.Get()
		activeRoute := p.Location.Route
		if activeRoute.Page == app.Settings && activeRoute.Section != "" && !v.settingsSectionAvailable(activeRoute.Section) {
			return app.Route{Page: app.Settings, Section: v.fallbackSettingsSection()}
		}
		return activeRoute
	})
	ui.Watch(effectiveRoute.Get, func(route, _ app.Route) {
		if p.active && route != p.Location.Route {
			v.ensureAvailableSettingsSection()
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(187)).Children(func() {
			ui.Text(func() string {
				return p.text().SettingsTitle
			}).Style(s.Position(s.Absolute), s.Top(2), s.Left(0), s.FontSize(54), s.FontWeight(550), s.LetterSpacing(2))
			ui.Text(func() string {
				return p.text().SettingsNote
			}).Style(s.Position(s.Absolute), s.Top(94), s.Left(0), s.FontSize(22), s.LineHeight(1.7), s.TextColor(func() s.Color {
				return paint(p.currentTheme().Colors.Text.Muted)
			}))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(83), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Width(265), s.NoShrink(true), s.Gap(10)).Children(func() {
				ui.Dynamic(func() {
					activeRoute := effectiveRoute.Get()
					v.localeSig.Get()
					sections := v.visibleSettingsSections(p.Pages.children(p.Node))
					for _, sec := range sections {
						section := sec
						id := section.Policy.Initial.Focus
						selected := p.Pages.contains(section.Policy.Route, activeRoute)
						if selected {
							p.left = focusDestination{Focus: id}
						}
						e := ui.Button("").Key(string(id)).Style(
							s.Width(s.Fill), s.Height(68), s.Padding(0, 19), s.Radius(13),
							ui.Animate(&focusColorTransition),
							s.Dynamic(func() s.Attr {
								th := p.currentTheme()
								col, dd := th.Colors, deriveColors(th)
								background, foreground := s.Transparent, paint(col.Text.Secondary)
								borderW, borderColor := float32(0), s.Transparent
								if selected {
									background, foreground = paint(col.Selected.Background), paint(col.Selected.Foreground)
								}
								if p.isFocused(id) {
									if !th.Dark {
										background, foreground = paint(col.Focus.Background), paint(col.Focus.Foreground)
										borderW, borderColor = 1, dd.focusBorder
									} else {
										background, foreground = dd.subtleHoverFill, paint(col.Text.Primary)
									}
								}
								return s.Of(s.BorderWidth(borderW), s.BorderColor(borderColor), s.Background(background), s.TextColor(foreground))
							}),
						).Label(section.Title).
							OnClick(func() {
								p.dispatch(func() { p.State.Navigate(section.Policy.Route); p.State.Focus = id; p.State.Area = app.ContentArea })
							})
						e.Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
								ui.Icon(p.Assets.Icon(section.Icon)).Style(s.Width(24), s.Height(24))
								ui.Text(section.Title).Style(s.FontSize(23))
							})
						})
						p.bind(e, id, "sections")
					}
				})
			})
			ui.DynamicOn(effectiveRoute.Get, func(activeRoute app.Route) {
				for _, sec := range v.visibleSettingsSections(p.Pages.children(p.Node)) {
					if p.Pages.contains(sec.Policy.Route, activeRoute) {
						p.left = focusDestination{Focus: sec.Policy.Initial.Focus}
						break
					}
				}
				renderOutlet := p.Outlet
				if activeRoute != p.Location.Route {
					if reg, ok := p.Pages.components[activeRoute]; ok {
						fallbackCtx := *p
						fallbackCtx.Location.Route = activeRoute
						fallbackCtx.Node = activeRoute
						fallbackCtx.Title = reg.Title
						renderOutlet = func() {
							reg.Component.Render(&fallbackCtx)
						}
					}
				}
				ui.Column().Key("settings-section/"+activeRoute.Section).Style(s.Grow(1), s.MaxWidth(1145), s.Padding(8, 0, 0, 0)).Children(func() { renderOutlet() })
			})
		})
	})
}

type settingsEmptyPage struct{}

func (settingsEmptyPage) Render(p *PageContext) {
	ui.Text(func() string {
		if p.host != nil && p.host.localeSig != nil {
			p.host.localeSig.Get()
			if reg, ok := p.Pages.components[p.Location.Route]; ok && reg.Title != "" {
				return reg.Title
			}
		}
		return p.Title
	}).Style(s.FontSize(32), s.FontWeight(550), s.LineHeight(1.4), s.Margin(0, 0, 13, 0))
	ui.Text(func() string {
		return p.text().EmptySettings
	}).Style(s.FontSize(19), s.TextColor(func() s.Color {
		return paint(p.currentTheme().Colors.Text.Muted)
	}))
}

func (p *PageContext) settingsSectionHeader(title, intro string) {
	ui.Text(title).Style(s.Height(45), s.FontSize(32), s.FontWeight(550), s.LineHeight(1.4), s.Margin(0, 0, 13, 0))
	ui.Text(intro).Style(s.Height(32), s.FontSize(19), s.LineHeight(1.7), s.TextColor(func() s.Color {
		return paint(p.currentTheme().Colors.Text.Muted)
	}), s.Margin(0, 0, 27, 0))
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color {
		return p.colors().subtleBorder
	}))
}

type settingsRowOptions struct {
	id         app.FocusID
	region     string
	icon       string
	label      string
	note       string
	value      string
	accessName string
	role       ui.AccessRole
	singleLine bool
	swatches   *[6]theme.Color
	trailing   func(s.Color)
	action     func()
}

func (p *PageContext) settingsRow(opts settingsRowOptions) {
	region := opts.region
	if region == "" {
		region = "content"
	}
	id := opts.id
	accessLabel := opts.accessName
	if accessLabel == "" {
		accessLabel = opts.label
		if opts.value != "" {
			accessLabel += " " + opts.value
		}
	}
	iconColorFn := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return deriveColors(th).focusSubtext
		}
		return paint(th.Colors.Text.Secondary)
	}
	noteColorFn := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return deriveColors(th).focusSubtext
		}
		return paint(th.Colors.Text.Muted)
	}
	control := ui.Button("").Key(string(id)).Style(
		s.Width(s.Fill), s.MinHeight(88), s.Radius(7), s.Padding(0),
		ui.Animate(&focusColorTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			col, dd := th.Colors, deriveColors(th)
			fill, ink := s.Transparent, paint(col.Text.Primary)
			borderW, borderColor := float32(0), s.Transparent
			if p.isFocused(id) {
				fill, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
				if !th.Dark {
					borderW, borderColor = 1, dd.focusBorder
				}
			}
			return s.Of(s.BorderWidth(borderW), s.BorderColor(borderColor), s.Background(fill), s.TextColor(ink))
		}),
	).Label(accessLabel).
		OnClick(func() { p.dispatch(opts.action) })
	if opts.role != 0 {
		control.Role(opts.role)
	}
	p.bind(control, id, region)
	control.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 20), s.Gap(20), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon(opts.icon)).Style(s.Width(24), s.Height(24), s.TextColor(iconColorFn))
			})
			colAttrs := []s.Attr{s.Grow(1), s.Gap(6)}
			if opts.singleLine {
				colAttrs = append(colAttrs, s.MinWidth(0))
			}
			ui.Column().Style(colAttrs...).Children(func() {
				titleAttrs := []s.Attr{s.FontSize(23), s.FontWeight(450), s.LineHeight(1.4)}
				if opts.singleLine {
					titleAttrs = append(titleAttrs, s.SingleLine(true))
				}
				ui.Text(opts.label).Style(titleAttrs...)
				if opts.note != "" {
					noteAttrs := []s.Attr{s.FontSize(16), s.LineHeight(1.6), s.TextColor(noteColorFn)}
					if opts.singleLine {
						noteAttrs = append(noteAttrs, s.SingleLine(true))
					}
					ui.Text(opts.note).Style(noteAttrs...)
				}
			})
			if opts.swatches != nil {
				p.renderThemeSwatches(*opts.swatches, 76, 46, 8)
			}
			if opts.trailing != nil {
				opts.trailing(paint(p.Theme.Colors.Text.Secondary))
			} else if opts.value != "" {
				ui.Text(opts.value).Style(s.FontSize(21), s.NoShrink(true), s.TextColor(iconColorFn))
			}
		})
		ui.Show(func() bool { return !p.isFocused(id) || p.currentTheme().Dark }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(func() s.Color {
				return deriveColors(p.currentTheme()).subtleBorder
			}))
		})
	})
}

func (p *PageContext) settingsToggleRow(id app.FocusID, iconName, label, note string, enabled bool, action func()) {
	status := p.Assets.Text.Activity.Disabled
	if enabled {
		status = p.Assets.Text.Activity.Enabled
	}
	p.settingsRow(settingsRowOptions{
		id:         id,
		icon:       iconName,
		label:      label,
		note:       note,
		accessName: label + " " + status,
		role:       ui.RoleSwitch,
		trailing:   func(s.Color) { p.preferenceSwitch(enabled) },
		action:     action,
	})
}

func (p *PageContext) settingsValueRow(id app.FocusID, iconName, label, note, value string, action func()) {
	p.settingsRow(settingsRowOptions{
		id:     id,
		icon:   iconName,
		label:  label,
		note:   note,
		value:  value,
		action: action,
	})
}

type settingsPickerChoice struct {
	id       app.FocusID
	label    string
	selected bool
	onSelect func()
}

func (p *PageContext) renderSettingsPickerDrawer(eyebrow, title string, choices []settingsPickerChoice) {
	p.region("modal", nil)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.drawerHeader(eyebrow, title, "", "")
		ui.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			for _, choice := range choices {
				ch := choice
				p.drawerOptionRow(ch.id, "modal", ch.label, "", ch.selected, ch.onSelect)
			}
		})
		p.drawerFooter(p.Assets.Text.Modal.HintSelect, p.Assets.Text.Modal.HintApply)
	})
}
