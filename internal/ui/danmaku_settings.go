package tvui

import (
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type danmakuSettingKind string

const (
	danmakuSettingDensity danmakuSettingKind = "density"
	danmakuSettingArea    danmakuSettingKind = "area"
	danmakuSettingOpacity danmakuSettingKind = "opacity"
	danmakuSettingSize    danmakuSettingKind = "size"
)

type danmakuRuleFilter string

const (
	danmakuFilterAll     danmakuRuleFilter = "all"
	danmakuFilterKeyword danmakuRuleFilter = "keyword"
	danmakuFilterUser    danmakuRuleFilter = "user"
)

const (
	danmakuPrefShow      app.FocusID = "settings/danmaku/show"
	danmakuPrefDensity   app.FocusID = "settings/danmaku/density"
	danmakuPrefArea      app.FocusID = "settings/danmaku/area"
	danmakuPrefOpacity   app.FocusID = "settings/danmaku/opacity"
	danmakuPrefSize      app.FocusID = "settings/danmaku/size"
	danmakuPrefBlocklist app.FocusID = "settings/danmaku/blocklist"

	danmakuRulesBack       app.FocusID = "settings/danmaku/rules-back"
	danmakuRulesSyncRetry  app.FocusID = "settings/danmaku/rules-sync-retry"
	danmakuRulesAdd        app.FocusID = "settings/danmaku/rule-add"
	danmakuFilterAllID     app.FocusID = "settings/danmaku/filter/all"
	danmakuFilterKeywordID app.FocusID = "settings/danmaku/filter/keyword"
	danmakuFilterUserID    app.FocusID = "settings/danmaku/filter/user"

	danmakuEditorKindKeyword app.FocusID = "danmaku-rule/kind/keyword"
	danmakuEditorKindUser    app.FocusID = "danmaku-rule/kind/user"
	danmakuEditorField       app.FocusID = "danmaku-rule/field"
	danmakuEditorInput       app.FocusID = "danmaku-rule/input"
	danmakuEditorSave        app.FocusID = "danmaku-rule/save"
	danmakuEditorCancel      app.FocusID = "danmaku-rule/cancel"
)

func danmakuPickerOptionID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("settings/danmaku/choice/%d", index))
}

func danmakuRuleToggleID(id string) app.FocusID {
	return app.FocusID("settings/danmaku/rule-toggle/" + id)
}

func danmakuRuleRemoveID(id string) app.FocusID {
	return app.FocusID("settings/danmaku/rule-remove/" + id)
}

type danmakuRuleDraft struct {
	kind    provider.DanmakuRuleKind
	body    string
	input   string
	editing bool
	failure string
}

type danmakuSettingsUI struct {
	rulesOpen  bool
	filter     danmakuRuleFilter
	pickerKind danmakuSettingKind
	draft      danmakuRuleDraft
}

func (v *View) danmakuDisplay() app.DanmakuDisplay {
	if v.DanmakuRules == nil {
		return app.DefaultDanmakuDisplay()
	}
	return v.DanmakuRules.Display()
}

func (v *View) hasDanmakuSettingsCapability() bool {
	entry, ok := v.State.Current()
	if !ok {
		return false
	}
	return entry.Capabilities.Has(provider.ReadDanmaku) || entry.Capabilities.Has(provider.LiveChat)
}

func (v *View) showSettingsFeedback(message string) {
	v.settingsFeedback = videoDetailFeedback{text: message}
	v.Notify()
}

func (v *View) backFromDanmakuSettings() bool {
	if v.danmakuUI.rulesOpen {
		v.danmakuUI.rulesOpen = false
		v.State.Focus, v.reveal = danmakuPrefBlocklist, true
		return true
	}
	return false
}

func syncDanmakuSettings(v *View) {
	if v.DanmakuRules != nil && v.hasDanmakuSettingsCapability() {
		v.DanmakuRules.EnsureSynced()
	}
}

type danmakuChoice struct {
	label    string
	selected bool
	apply    func(*app.DanmakuDisplay)
}

func (v *View) danmakuChoices(kind danmakuSettingKind) (string, []danmakuChoice) {
	l := v.Assets.Text.Danmaku
	cur := v.danmakuDisplay()
	switch kind {
	case danmakuSettingDensity:
		return l.Density, []danmakuChoice{
			{label: "30%", selected: cur.Density <= 45, apply: func(d *app.DanmakuDisplay) { d.Density = 30 }},
			{label: "60%", selected: cur.Density > 45 && cur.Density < 85, apply: func(d *app.DanmakuDisplay) { d.Density = 60 }},
			{label: "100%", selected: cur.Density >= 85, apply: func(d *app.DanmakuDisplay) { d.Density = 100 }},
		}
	case danmakuSettingArea:
		return l.Area, []danmakuChoice{
			{label: l.AreaUpper, selected: cur.Area == app.DanmakuAreaUpper, apply: func(d *app.DanmakuDisplay) { d.Area = app.DanmakuAreaUpper }},
			{label: l.AreaFull, selected: cur.Area == app.DanmakuAreaFull, apply: func(d *app.DanmakuDisplay) { d.Area = app.DanmakuAreaFull }},
			{label: l.AreaTop, selected: cur.Area == app.DanmakuAreaTop, apply: func(d *app.DanmakuDisplay) { d.Area = app.DanmakuAreaTop }},
		}
	case danmakuSettingOpacity:
		return l.Opacity, []danmakuChoice{
			{label: "50%", selected: cur.Opacity <= 62, apply: func(d *app.DanmakuDisplay) { d.Opacity = 50 }},
			{label: "75%", selected: cur.Opacity > 62 && cur.Opacity < 88, apply: func(d *app.DanmakuDisplay) { d.Opacity = 75 }},
			{label: "100%", selected: cur.Opacity >= 88, apply: func(d *app.DanmakuDisplay) { d.Opacity = 100 }},
		}
	case danmakuSettingSize:
		return l.FontSize, []danmakuChoice{
			{label: l.SizeNormal, selected: cur.FontSize == app.DanmakuFontNormal, apply: func(d *app.DanmakuDisplay) { d.FontSize = app.DanmakuFontNormal }},
			{label: l.SizeLarge, selected: cur.FontSize == app.DanmakuFontLarge, apply: func(d *app.DanmakuDisplay) { d.FontSize = app.DanmakuFontLarge }},
		}
	default:
		return "", nil
	}
}

func (v *View) danmakuPickerInitialFocus() app.FocusID {
	_, choices := v.danmakuChoices(v.danmakuUI.pickerKind)
	for i, ch := range choices {
		if ch.selected {
			return danmakuPickerOptionID(i)
		}
	}
	return danmakuPickerOptionID(0)
}

func (p *PageContext) danmakuAreaLabel(area app.DanmakuArea) string {
	l := p.Assets.Text.Danmaku
	switch area {
	case app.DanmakuAreaFull:
		return l.AreaFull
	case app.DanmakuAreaTop:
		return l.AreaTop
	default:
		return l.AreaUpper
	}
}

func (p *PageContext) danmakuSizeLabel(size app.DanmakuFontSize) string {
	l := p.Assets.Text.Danmaku
	if size == app.DanmakuFontLarge {
		return l.SizeLarge
	}
	return l.SizeNormal
}

type danmakuSettingsPage struct{}

func (danmakuSettingsPage) Render(p *PageContext) {
	v := p.host
	ui.Watch(v.entrySig.Get, func(_, _ string) {
		if v.DanmakuRules != nil && v.hasDanmakuSettingsCapability() {
			v.DanmakuRules.EnsureSynced()
		}
	})
	ui.Dynamic(func() {
		v.danmakuSig.Get()
		v.entrySig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		if !v.hasDanmakuSettingsCapability() {
			settingsEmptyPage{}.Render(p)
			return
		}
		if v.danmakuUI.rulesOpen {
			p.renderDanmakuRules()
			return
		}
		p.renderDanmakuPreferences()
	})
}

func (p *PageContext) renderDanmakuPreferences() {
	v := p.host
	l := p.Assets.Text.Danmaku
	display := v.danmakuDisplay()
	p.region("content", nil)

	p.settingsSectionHeader(l.Title, l.Intro)

	p.settingsToggleRow(danmakuPrefShow, "comment", l.DefaultShow, "", display.Show, func() {
		if v.DanmakuRules != nil {
			if err := v.DanmakuRules.UpdateDisplay(func(cfg *app.DanmakuDisplay) { cfg.Show = !cfg.Show }); err != nil {
				v.setNotice(p.Assets.Text.SaveFailed)
			}
		}
	})
	p.settingsValueRow(danmakuPrefDensity, "comment", l.Density, "", fmt.Sprintf("%d%%", display.Density), func() {
		v.danmakuUI.pickerKind = danmakuSettingDensity
		p.State.Push(app.Route{Page: app.DanmakuSettingPicker, Section: "danmaku"})
		p.State.Focus, v.reveal = v.danmakuPickerInitialFocus(), true
	})
	p.settingsValueRow(danmakuPrefArea, "following", l.Area, "", p.danmakuAreaLabel(display.Area), func() {
		v.danmakuUI.pickerKind = danmakuSettingArea
		p.State.Push(app.Route{Page: app.DanmakuSettingPicker, Section: "danmaku"})
		p.State.Focus, v.reveal = v.danmakuPickerInitialFocus(), true
	})
	p.settingsValueRow(danmakuPrefOpacity, "comment", l.Opacity, "", fmt.Sprintf("%d%%", display.Opacity), func() {
		v.danmakuUI.pickerKind = danmakuSettingOpacity
		p.State.Push(app.Route{Page: app.DanmakuSettingPicker, Section: "danmaku"})
		p.State.Focus, v.reveal = v.danmakuPickerInitialFocus(), true
	})
	p.settingsValueRow(danmakuPrefSize, "captions", l.FontSize, "", p.danmakuSizeLabel(display.FontSize), func() {
		v.danmakuUI.pickerKind = danmakuSettingSize
		p.State.Push(app.Route{Page: app.DanmakuSettingPicker, Section: "danmaku"})
		p.State.Focus, v.reveal = v.danmakuPickerInitialFocus(), true
	})
	p.settingsValueRow(danmakuPrefBlocklist, "lock", l.Blocklist, l.BlocklistNote, "", func() {
		v.danmakuUI.rulesOpen = true
		if v.danmakuUI.filter == "" {
			v.danmakuUI.filter = danmakuFilterAll
		}
		if v.DanmakuRules != nil {
			v.DanmakuRules.EnsureSynced()
		}
		p.State.Focus, v.reveal = danmakuRulesAdd, true
	})
}

func (p *PageContext) renderDanmakuRules() {
	v := p.host
	l, colors, d := p.Assets.Text.Danmaku, p.Theme.Colors, p.uiColors()
	snap := app.DanmakuRulesSnapshot{}
	if v.DanmakuRules != nil {
		snap = v.DanmakuRules.Snapshot()
	}
	if v.danmakuUI.filter == "" {
		v.danmakuUI.filter = danmakuFilterAll
	}
	visible := make([]provider.DanmakuRule, 0, len(snap.Rules))
	for _, rule := range snap.Rules {
		switch v.danmakuUI.filter {
		case danmakuFilterKeyword:
			if rule.Kind != provider.DanmakuRuleKeyword {
				continue
			}
		case danmakuFilterUser:
			if rule.Kind != provider.DanmakuRuleUser {
				continue
			}
		}
		visible = append(visible, rule)
	}

	selectedFilterID := danmakuFilterAllID
	switch v.danmakuUI.filter {
	case danmakuFilterKeyword:
		selectedFilterID = danmakuFilterKeywordID
	case danmakuFilterUser:
		selectedFilterID = danmakuFilterUserID
	}
	listEdges := focusEdges{
		app.Up:   {Focus: selectedFilterID},
		app.Left: p.left,
	}
	tabEdges := focusEdges{
		app.Up:   {Focus: danmakuRulesAdd},
		app.Left: p.left,
	}
	if len(visible) > 0 {
		tabEdges[app.Down] = focusDestination{Focus: danmakuRuleToggleID(visible[0].ID)}
	}
	p.region("rules-top", focusEdges{
		app.Left: p.left,
		app.Down: {Focus: danmakuRulesAdd},
	})
	p.region("content", focusEdges{
		app.Up:   {Focus: danmakuRulesBack},
		app.Left: {Focus: selectedFilterID},
		app.Down: {Focus: selectedFilterID},
	})
	p.region("rules-tabs", tabEdges)
	p.region("rules-list", listEdges)

	// Top row: Back to danmaku settings + sync status indicator
	ui.Row().Key("danmaku-rules-top").Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Margin(0, 0, 25, 0)).Children(func() {
		backBtn := ui.Button("").Key(string(danmakuRulesBack)).Label(l.RulesBack).Style(
			s.Height(40), s.Padding(0, 4), s.Radius(8), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			ui.Animate(&focusColorTransition),
			s.TextColor(func() s.Color {
				th := p.currentTheme()
				if p.isFocused(danmakuRulesBack) {
					return paint(th.Colors.Text.Primary)
				}
				return paint(th.Colors.Text.Secondary)
			}),
		).OnClick(func() {
			p.dispatch(func() {
				v.danmakuUI.rulesOpen = false
				p.State.Focus, v.reveal = danmakuPrefBlocklist, true
			})
		})
		p.bind(backBtn, danmakuRulesBack, "rules-top")
		backBtn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("back")).Style(s.Width(20), s.Height(20))
				ui.Text(l.RulesBack).Style(s.FontSize(19))
			})
		})

		switch {
		case !snap.CloudAvailable:
			ui.Text(l.RulesLocalOnly).Style(s.FontSize(16), s.TextColor(paint(colors.Text.Muted)))
		case !snap.SignedIn:
			ui.Text(l.RulesGuest).Style(s.FontSize(16), s.TextColor(paint(colors.Text.Muted)))
		case snap.SyncState == app.DanmakuRulesSyncing:
			ui.Text(l.RulesSyncing).Style(s.FontSize(16), s.TextColor(paint(colors.Accent.Soft)))
		case snap.SyncState == app.DanmakuRulesFailed:
			retryBtn := ui.Button("").Key(string(danmakuRulesSyncRetry)).Label(l.RulesSyncFailed).
				Style(
					s.Height(36), s.Padding(0, 14), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent),
					ui.Animate(&focusColorTransition),
					s.Dynamic(func() s.Attr {
						th := p.currentTheme()
						if p.isFocused(danmakuRulesSyncRetry) {
							return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
						}
						return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Status.Warning.Foreground)))
					}),
				).
				OnClick(func() {
					p.dispatch(func() {
						if v.DanmakuRules != nil {
							v.DanmakuRules.Sync()
						}
					})
				})
			p.bind(retryBtn, danmakuRulesSyncRetry, "rules-top")
			retryBtn.Children(func() {
				ui.Text(l.RulesSyncFailed).Style(s.FontSize(16))
			})
		default:
			ui.Text(l.RulesSynced).Style(s.FontSize(16), s.TextColor(paint(colors.Text.Muted)))
		}
	})

	// Section heading + "+ 添加规则"
	ui.Row().Key("danmaku-rules-heading").Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(25)).Children(func() {
		ui.Column().Style(s.Grow(1)).Children(func() {
			ui.Text(l.RulesTitle).Style(s.FontSize(32), s.FontWeight(550), s.LineHeight(1.3))
			ui.Text(l.RulesNote).Style(s.FontSize(19), s.LineHeight(1.7), s.Margin(12, 0, 20, 0), s.TextColor(paint(colors.Text.Muted)))
		})
		p.styledButton(l.AddRule, "plus", danmakuRulesAdd, "content", func() {
			defaultKind := provider.DanmakuRuleKeyword
			if v.danmakuUI.filter == danmakuFilterUser {
				defaultKind = provider.DanmakuRuleUser
			}
			v.danmakuUI.draft = danmakuRuleDraft{kind: defaultKind}
			p.State.Push(app.Route{Page: app.DanmakuRuleEditor, Section: "danmaku"})
		}, buttonAppearance{
			height: 52, padding: 24, radius: 13, fontSize: 19, fontWeight: 500, iconSize: 20, iconGap: 10,
			focusShadow: true,
			background:  d.secondaryFill, foreground: paint(colors.Text.Primary), border: d.secondaryBorder,
		})
	})

	// Filter tabs: 全部 / 关键词 / 用户
	ui.Row().Key("danmaku-rule-tabs").Style(s.Gap(16), s.Margin(15, 0, 25, 0), s.Align(s.Center)).Children(func() {
		for _, tab := range []struct {
			filter danmakuRuleFilter
			id     app.FocusID
			label  string
		}{
			{danmakuFilterAll, danmakuFilterAllID, l.FilterAll},
			{danmakuFilterKeyword, danmakuFilterKeywordID, l.FilterKeyword},
			{danmakuFilterUser, danmakuFilterUserID, l.FilterUser},
		} {
			tabID := tab.id
			filterVal := tab.filter
			selected := v.danmakuUI.filter == tab.filter
			btn := ui.Button("").Key(string(tabID)).Label(tab.label).Style(
				s.Height(48), s.Padding(0, 14), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent),
				ui.Animate(&focusColorTransition),
				s.Dynamic(func() s.Attr {
					th := p.currentTheme()
					col, dd := th.Colors, deriveColors(th)
					bg, ink := s.Transparent, paint(col.Text.Muted)
					if selected {
						bg, ink = dd.subtleFill, paint(col.Text.Primary)
					}
					if p.isFocused(tabID) {
						bg, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
					}
					return s.Of(s.Background(bg), s.TextColor(ink))
				}),
			).AccessSelected(selected).OnClick(func() {
				p.dispatch(func() { v.danmakuUI.filter = filterVal })
			})
			p.bind(btn, tabID, "rules-tabs")
			btn.Children(func() {
				ui.Column().Style(s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
					ui.Text(tab.label).Style(s.FontSize(21), s.FontWeight(500))
					ui.Show(func() bool { return selected && !p.isFocused(tabID) }, func() {
						ui.Box().Style(s.Width(18), s.Height(3), s.Radius(1.5), s.Background(paint(colors.Accent.Primary)))
					}, func() {
						ui.Box().Style(s.Width(18), s.Height(3), s.Background(s.Transparent))
					})
				})
			})
		}
	})

	// Rule list
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.subtleBorder))
	if len(visible) == 0 {
		ui.Column().Key("danmaku-rules-empty").Style(s.Width(s.Fill), s.Padding(60, 20), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Icon(p.Assets.Icon("lock")).Style(s.Width(44), s.Height(44), s.TextColor(paint(colors.Accent.Soft)))
			ui.Text(l.EmptyRules).Style(s.FontSize(25), s.FontWeight(450), s.TextColor(paint(colors.Text.Primary)))
			ui.Text(l.EmptyRulesNote).Style(s.FontSize(18), s.TextColor(paint(colors.Text.Muted)))
		})
		return
	}
	for _, rule := range visible {
		p.renderDanmakuRuleItem(rule, snap.Busy)
	}
}

func (p *PageContext) renderDanmakuRuleItem(rule provider.DanmakuRule, busy bool) {
	v := p.host
	l, d := p.Assets.Text.Danmaku, p.uiColors()
	toggleID := danmakuRuleToggleID(rule.ID)
	removeID := danmakuRuleRemoveID(rule.ID)

	kindLabel := l.FilterKeyword
	if rule.Kind == provider.DanmakuRuleUser {
		kindLabel = l.FilterUser
	}

	ui.Box().Key("rule-row-"+rule.ID).Style(s.Width(s.Fill), s.MinHeight(93)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(93), s.Gap(14), s.Align(s.Center)).Children(func() {
			ruleID := rule.ID
			toggleBtn := ui.Button("").Key(string(toggleID)).Label(kindLabel+" "+rule.Pattern).
				Style(
					s.Grow(1), s.MinHeight(80), s.Radius(8), s.Padding(16, 18), s.BorderWidth(0), s.BorderColor(s.Transparent),
					ui.Animate(&focusColorTransition),
					s.Dynamic(func() s.Attr {
						th := p.currentTheme()
						if p.isFocused(toggleID) {
							return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
						}
						return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Primary)))
					}),
				).
				Role(ui.RoleSwitch).OnClick(func() {
				p.dispatch(func() {
					if v.DanmakuRules != nil {
						if err := v.DanmakuRules.Toggle(ruleID); err != nil {
							v.showSettingsFeedback(p.Assets.Text.SaveFailed)
						}
					}
				})
			})
			p.bind(toggleBtn, toggleID, "rules-list")
			toggleBtn.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(25), s.Align(s.Center)).Children(func() {
					ui.Box().Style(
						s.MinWidth(66), s.Padding(6, 10), s.Radius(6), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center),
						s.BorderColor(func() s.Color {
							th := p.currentTheme()
							if p.isFocused(toggleID) {
								return withAlpha(th.Colors.Focus.Foreground, 0x38)
							}
							return deriveColors(th).secondaryBorder
						}),
					).Children(func() {
						ui.Text(kindLabel).Style(s.FontSize(15), s.TextColor(func() s.Color {
							th := p.currentTheme()
							if p.isFocused(toggleID) {
								return deriveColors(th).focusSubtext
							}
							return paint(th.Colors.Text.Muted)
						}))
					})
					ui.Text(rule.Pattern).Style(s.Grow(1), s.MinWidth(0), s.FontSize(23), s.FontWeight(400), s.SingleLine(true))
					p.preferenceSwitch(rule.Enabled)
				})
			})

			removeBtn := ui.Button("").Key(string(removeID)).Label(l.RuleRemove+" "+rule.Pattern).
				Style(
					s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(24), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
					ui.Animate(&focusColorTransition),
					s.Dynamic(func() s.Attr {
						th := p.currentTheme()
						if p.isFocused(removeID) {
							return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
						}
						return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Muted)))
					}),
				).
				Disabled(busy).OnClick(func() {
				p.dispatch(func() {
					if v.DanmakuRules == nil {
						return
					}
					v.DanmakuRules.Remove(ruleID, func(err error) {
						p.dispatch(func() {
							if err != nil {
								v.showSettingsFeedback(l.RuleRemoveFailed)
								return
							}
							v.showSettingsFeedback(l.RuleDeleted)
							p.State.Focus, v.reveal = danmakuRulesAdd, true
						})
					})
				})
			})
			p.bind(removeBtn, removeID, "rules-list")
			removeBtn.Children(func() {
				ui.Icon(p.Assets.Icon("trash")).Style(s.Width(20), s.Height(20))
			})
		})
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(d.subtleBorder))
	})
}

type danmakuSettingPickerPage struct{}

func (danmakuSettingPickerPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.danmakuSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		title, rawChoices := v.danmakuChoices(v.danmakuUI.pickerKind)
		choices := make([]settingsPickerChoice, len(rawChoices))
		for i, choice := range rawChoices {
			apply := choice.apply
			choices[i] = settingsPickerChoice{
				id:       danmakuPickerOptionID(i),
				label:    choice.label,
				selected: choice.selected,
				onSelect: func() {
					if v.DanmakuRules != nil {
						if err := v.DanmakuRules.UpdateDisplay(apply); err != nil {
							v.showSettingsFeedback(p.Assets.Text.SaveFailed)
						}
					}
					p.State.Back()
				},
			}
		}
		p.renderSettingsPickerDrawer("DANMAKU \u00b7 PREFERENCES", title, choices)
	})
}

type danmakuRuleEditorPage struct{}

func (danmakuRuleEditorPage) Render(p *PageContext) {
	v := p.host
	draft := &v.danmakuUI.draft
	if draft.kind == "" {
		draft.kind = provider.DanmakuRuleKeyword
	}

	editingSig := ui.NewMemo(func() bool {
		v.danmakuSig.Get()
		return draft.editing
	})

	p.region("modal-kinds", focusEdges{
		app.Down: {Focus: danmakuEditorField},
	})
	p.region("modal-actions", focusEdges{
		app.Up: {Focus: danmakuEditorField},
	})
	ui.Watch(func() provider.DanmakuRuleKind {
		v.danmakuSig.Get()
		if draft.kind == "" {
			return provider.DanmakuRuleKeyword
		}
		return draft.kind
	}, func(kind, _ provider.DanmakuRuleKind) {
		selectedKindID := danmakuEditorKindKeyword
		if kind == provider.DanmakuRuleUser {
			selectedKindID = danmakuEditorKindUser
		}
		p.region("modal-field", focusEdges{
			app.Up:   {Focus: selectedKindID},
			app.Down: {Focus: danmakuEditorSave},
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		ui.Dynamic(func() {
			v.danmakuSig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			l, colors := p.Assets.Text.Danmaku, p.Theme.Colors
			busy := v.DanmakuRules != nil && v.DanmakuRules.Snapshot().Busy
			p.framelessHeader("DANMAKU \u00b7 BLOCK RULE", "lock", l.AddRuleTitle, "")

			// Kind tabs: 关键词 / 用户
			ui.Row().Key("danmaku-editor-kinds").Style(s.Gap(14), s.Margin(0, 0, 24, 0)).Children(func() {
				for _, opt := range []struct {
					kind  provider.DanmakuRuleKind
					id    app.FocusID
					label string
				}{
					{provider.DanmakuRuleKeyword, danmakuEditorKindKeyword, l.FilterKeyword},
					{provider.DanmakuRuleUser, danmakuEditorKindUser, l.FilterUser},
				} {
					optID := opt.id
					kindVal := opt.kind
					selected := draft.kind == opt.kind
					btn := ui.Button("").Key(string(optID)).Label(opt.label).Style(
						s.Height(50), s.Padding(0, 18), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent),
						ui.Animate(&focusColorTransition),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							col, dd := th.Colors, deriveColors(th)
							bg, ink := s.Transparent, paint(col.Text.Muted)
							if selected {
								bg, ink = dd.subtleFill, paint(col.Text.Primary)
							}
							if p.isFocused(optID) {
								bg, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
							}
							return s.Of(s.Background(bg), s.TextColor(ink))
						}),
					).AccessSelected(selected).Disabled(busy).OnClick(func() {
						p.dispatch(func() {
							draft.kind = kindVal
							draft.failure = ""
						})
					})
					p.bind(btn, optID, "modal-kinds")
					btn.Children(func() {
						ui.Column().Style(s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
							ui.Text(opt.label).Style(s.FontSize(20), s.FontWeight(500))
							ui.Show(func() bool { return selected && !p.isFocused(optID) }, func() {
								ui.Box().Style(s.Width(18), s.Height(3), s.Radius(1.5), s.Background(paint(colors.Accent.Primary)))
							}, func() {
								ui.Box().Style(s.Width(18), s.Height(3), s.Background(s.Transparent))
							})
						})
					})
				}
			})
		})

		ui.Show(editingSig, func() {
			inputSig := ui.NewSignal(draft.input).OwnedWrite()
			l := p.Assets.Text.Danmaku
			placeholder := l.KeywordPlaceholder
			if draft.kind == provider.DanmakuRuleUser {
				placeholder = l.UserPlaceholder
			}
			field := ui.TextInput(inputSig).
				Placeholder(placeholder).MaxLength(provider.DanmakuRuleLimit).
				ReturnKey(ui.ReturnDone).
				OnChange(func() {
					draft.input = inputSig.Peek()
				}).
				OnTextKey(func(key ui.TextKey) bool {
					switch key.Key {
					case ui.KeyEnter:
						v.dispatch(func() {
							draft.body = key.Text()
							draft.failure = ""
							draft.editing = false
							if strings.TrimSpace(draft.body) != "" {
								p.State.Focus, v.reveal = danmakuEditorSave, true
							} else {
								p.State.Focus, v.reveal = danmakuEditorField, true
							}
						})
						return true
					case ui.KeyEscape:
						v.dispatch(func() {
							draft.editing = false
							p.State.Focus, v.reveal = danmakuEditorField, true
						})
						return true
					default:
						return false
					}
				})
			el := field.Key("danmaku-rule-text-input").Style(s.Width(s.Fill), s.Height(96), s.FontSize(26)).
				Label(l.AddRuleTitle)
			p.bindTextInput(el, danmakuEditorInput, "modal-field")
			if p.active {
				el.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		}, func() {
			ui.Dynamic(func() {
				v.danmakuSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				p.Theme = v.Theme
				l, colors, d := p.Assets.Text.Danmaku, p.Theme.Colors, p.uiColors()
				busy := v.DanmakuRules != nil && v.DanmakuRules.Snapshot().Busy
				placeholder := l.KeywordPlaceholder
				if draft.kind == provider.DanmakuRuleUser {
					placeholder = l.UserPlaceholder
				}
				displayText := strings.TrimSpace(draft.body)
				ink := paint(colors.Text.Primary)
				if displayText == "" {
					displayText = placeholder
					ink = paint(colors.Text.Muted)
				}
				fieldBtn := ui.Button("").Key(string(danmakuEditorField)).Label(placeholder).
					Style(
						s.Width(s.Fill), s.Height(82), s.Padding(0, 22), s.Radius(14), s.Background(d.subtleFill), s.TextColor(ink),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							if p.isFocused(danmakuEditorField) {
								return s.Of(s.BorderWidth(3), s.BorderColor(paint(th.Colors.Focus.Ring)))
							}
							return s.Of(s.BorderWidth(1.5), s.BorderColor(deriveColors(th).secondaryBorder))
						}),
					).
					Disabled(busy).OnClick(func() {
					p.dispatch(func() {
						draft.editing = true
						draft.input = draft.body
						draft.failure = ""
						p.State.Focus, v.reveal = danmakuEditorInput, true
					})
				})
				p.bind(fieldBtn, danmakuEditorField, "modal-field")
				fieldBtn.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(displayText).Style(s.Grow(1), s.FontSize(25), s.SingleLine(true), s.TextColor(ink))
					})
				})
			})
		})

		ui.Dynamic(func() {
			v.danmakuSig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			l, colors := p.Assets.Text.Danmaku, p.Theme.Colors
			busy := v.DanmakuRules != nil && v.DanmakuRules.Snapshot().Busy
			if draft.failure != "" {
				ui.Text(draft.failure).Key("danmaku-rule-error").Style(s.Margin(14, 0, 0, 0), s.FontSize(18), s.TextColor(paint(colors.Status.Warning.Foreground)))
			}

			ui.Row().Key("danmaku-editor-actions").Style(s.Gap(16), s.Margin(32, 0, 0, 0), s.AlignSelf(s.Start)).Children(func() {
				saveLabel := l.SaveRule
				if busy {
					saveLabel = l.SavingRule
				}
				p.styledButton(saveLabel, "check", danmakuEditorSave, "modal-actions", func() {
					if v.DanmakuRules == nil || busy {
						return
					}
					v.DanmakuRules.Add(draft.kind, draft.body, func(err error) {
						p.dispatch(func() {
							if err != nil {
								switch {
								case errors.Is(err, app.ErrDanmakuRuleEmpty):
									draft.failure = l.RuleRequired
								case errors.Is(err, app.ErrDanmakuRuleInvalidUser):
									draft.failure = l.RuleInvalidUser
								case errors.Is(err, app.ErrDanmakuRuleDuplicate):
									draft.failure = l.RuleDuplicate
								default:
									draft.failure = l.RuleSaveFailed
								}
								p.State.Focus, v.reveal = danmakuEditorField, true
								return
							}
							v.danmakuUI.draft = danmakuRuleDraft{}
							if p.State.Page == app.DanmakuRuleEditor {
								p.State.Back()
							}
							v.showSettingsFeedback(l.RuleAdded)
							p.State.Focus, v.reveal = danmakuRulesAdd, true
						})
					})
				}, p.framelessButtonAppearance()).Disabled(busy)
				p.styledButton(p.Assets.Text.Cancel, "", danmakuEditorCancel, "modal-actions", func() {
					if !busy {
						p.State.Back()
					}
				}, p.framelessButtonAppearance()).Disabled(busy)
			})
		})
	})
}
