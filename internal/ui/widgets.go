package tvui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

var focusColorTransition = ui.Transition{
	Animation: ui.Animation{Duration: focusDuration, NonMotion: true},
	Colors:    true,
}

var focusColorShadowTransition = ui.Transition{
	Animation: ui.Animation{Duration: focusDuration, NonMotion: true},
	Colors:    true,
	Shadow:    true,
}

func (p *PageContext) heading(title, note string) {
	ui.Column().Style(s.Gap(18)).Children(func() {
		ui.Text(title).Style(s.FontSize(52), s.FontWeight(s.Bold))
		if note != "" {
			ui.Text(note).Style(s.FontSize(23), s.TextColor(p.textSecondary))
		}
	})
}

func (p *PageContext) headingFunc(title func() string, note string) {
	ui.Column().Style(s.Gap(18)).Children(func() {
		ui.Text(title).Style(s.FontSize(52), s.FontWeight(s.Bold))
		if note != "" {
			ui.Text(note).Style(s.FontSize(23), s.TextColor(p.textSecondary))
		}
	})
}

func (p *PageContext) empty(title, note, label string, id app.FocusID, group string, action func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(530), s.Align(s.Center), s.Justify(s.Center), s.Gap(24)).Children(func() {
		p.emptyDescription(title, note)
		p.button(label, id, group, action).Style(s.AlignSelf(s.Center))
	})
}

func (p *PageContext) emptyFunc(title, note, label func() string, id app.FocusID, group string, action func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(530), s.Align(s.Center), s.Justify(s.Center), s.Gap(24)).Children(func() {
		ui.Icon(p.Assets.Icon("library")).Style(s.Width(64), s.Height(64), s.TextColor(s.Palette.TextMuted))
		ui.Text(title).Style(s.FontSize(36))
		ui.Show(func() bool { return note() != "" }, func() {
			ui.Text(note).Style(s.FontSize(23), s.TextColor(p.textSecondary))
		})
		p.actionButtonFunc(label, "", id, group, action).Style(s.AlignSelf(s.Center))
	})
}

func (p *PageContext) emptyDescription(title, note string) {
	ui.Icon(p.Assets.Icon("library")).Style(s.Width(64), s.Height(64), s.TextColor(s.Palette.TextMuted))
	ui.Text(title).Style(s.FontSize(36))
	if note != "" {
		ui.Text(note).Style(s.FontSize(23), s.TextColor(p.textSecondary))
	}
}

func (p *PageContext) button(label string, id app.FocusID, group string, action func()) ui.Element {
	return p.actionButton(label, "", id, group, action)
}

type buttonAppearance struct {
	background, foreground, border                                 s.Color
	focusBackground, focusForeground                               s.Color
	height, padding, radius, fontSize, iconSize, iconGap, minWidth float32
	textStroke                                                     float32
	fontWeight                                                     int
	secondary, frameless, focusShadow, tab, selected               bool
	direction                                                      func(app.Direction) bool
}

func (p *PageContext) playButtonAppearance() buttonAppearance {
	return buttonAppearance{
		height: 62, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 24, iconGap: 13,
		secondary: true,
	}
}

func (p *PageContext) dialogButtonAppearance() buttonAppearance {
	return buttonAppearance{
		height: 56, padding: 20, radius: 12, fontSize: 19,
		secondary: true,
	}
}

func (p *PageContext) actionButton(label, icon string, id app.FocusID, group string, action func()) ui.Element {
	return p.styledButton(label, icon, id, group, action, buttonAppearance{
		background: s.Palette.Surface, foreground: s.Palette.Text,
		height: 62, padding: 27, radius: 12, fontSize: 22, iconSize: 22, minWidth: 112,
	})
}

func (p *PageContext) actionButtonFunc(label func() string, icon string, id app.FocusID, group string, action func()) ui.Element {
	return p.styledButtonFunc(label, icon, id, group, action, buttonAppearance{
		background: s.Palette.Surface, foreground: s.Palette.Text,
		height: 62, padding: 27, radius: 12, fontSize: 22, iconSize: 22, minWidth: 112,
	})
}

func (p *PageContext) styledButton(label, icon string, id app.FocusID, group string, action func(), appearance buttonAppearance) ui.Element {
	return p.styledButtonFunc(func() string { return label }, icon, id, group, action, appearance)
}

func (p *PageContext) styledButtonFunc(label func() string, icon string, id app.FocusID, group string, action func(), appearance buttonAppearance) ui.Element {
	resolveColors := func(focused bool) (bg, fg, borderColor s.Color, borderW float32) {
		th := p.currentTheme()
		colors, d := th.Colors, p.colors()
		if appearance.secondary {
			bg, fg, borderColor = d.secondaryFill, d.secondaryText, d.secondaryBorder
		} else if appearance.frameless {
			bg, fg, borderColor = d.framelessButtonFill, paint(colors.Text.Primary), d.framelessButtonBorder
		} else {
			bg, fg, borderColor = appearance.background, appearance.foreground, appearance.border
		}
		if focused {
			bg, fg = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
			if appearance.focusBackground.A != 0 {
				bg, fg = appearance.focusBackground, appearance.focusForeground
			}
			if appearance.tab {
				bg, fg = d.tabSubtleFocusFill, paint(colors.Text.Primary)
			}
			if !th.Dark && d.focusBorder.A != 0 {
				borderColor = d.focusBorder
			}
		}
		if borderColor.A != 0 {
			borderW = 1
		}
		return bg, fg, borderColor, borderW
	}

	attrs := []s.Attr{
		s.Height(appearance.height),
		s.MinWidth(appearance.minWidth),
		s.Padding(0, appearance.padding),
		s.Radius(appearance.radius),
		s.FontSize(appearance.fontSize),
		s.AlignSelf(s.Start),
	}
	if appearance.fontWeight > 0 {
		attrs = append(attrs, s.FontWeight(s.Weight(appearance.fontWeight)))
	}
	if appearance.focusShadow {
		attrs = append(attrs, ui.Animate(&focusColorShadowTransition))
	} else {
		attrs = append(attrs, ui.Animate(&focusColorTransition))
	}
	var strokeColor *ui.AnimatedColor
	if appearance.textStroke > 0 {
		strokeColor = p.animateFocusColor(func() s.Color {
			_, fg, _, _ := resolveColors(p.isFocused(id))
			return fg
		})
	}
	attrs = append(attrs, s.Dynamic(func() s.Attr {
		focused := p.isFocused(id)
		bg, fg, borderColor, borderW := resolveColors(focused)
		dyn := make([]s.Attr, 0, 6)
		dyn = append(dyn,
			s.BorderWidth(borderW),
			s.BorderColor(borderColor),
			s.Background(bg),
			s.TextColor(fg),
		)
		if appearance.focusShadow {
			th := p.currentTheme()
			if th.Dark {
				shadowColor := s.Transparent
				if focused {
					shadowColor = withAlpha(th.Colors.Overlay.Shadow, 0x55)
				}
				dyn = append(dyn, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: shadowColor}))
			}
		}
		if strokeColor != nil {
			dyn = append(dyn, ui.TextStroke(appearance.textStroke, strokeColor.Get()))
		}
		return s.Of(dyn...)
	}))

	var e ui.Element
	if icon != "" || appearance.tab {
		e = ui.Button("").Key(string(id)).Label(label).Style(attrs...).OnClick(func() { p.dispatch(action) })
		gap := appearance.iconGap
		if gap == 0 {
			gap = 10
		}
		e.Children(func() {
			ui.Row().Style(s.Gap(gap), s.Align(s.Center)).Children(func() {
				if icon != "" {
					ui.Icon(p.Assets.Icon(icon)).Style(s.Width(appearance.iconSize), s.Height(appearance.iconSize))
				}
				ui.Text(label).Style(s.FontSize(appearance.fontSize))
			})
			if appearance.tab {
				p.tabUnderline(appearance.selected, id, 2)
			}
		})
	} else {
		e = ui.Button(label).Key(string(id)).Label(label).Style(attrs...).OnClick(func() { p.dispatch(action) })
	}
	if appearance.tab {
		e.Role(ui.RoleTab).AccessSelected(appearance.selected)
	}
	if appearance.direction != nil {
		p.bindDirection(e, id, group, appearance.direction)
	} else {
		p.bind(e, id, group)
	}
	return e
}

func (p *PageContext) tabUnderline(selected bool, id app.FocusID, bottom float32) {
	ui.Show(func() bool {
		return selected || p.isFocused(id)
	}, func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(bottom), s.Height(3), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Height(3), s.Radius(2), s.Dynamic(func() s.Attr {
				if p.isFocused(id) {
					return s.Of(s.Width(18), s.Background(s.Palette.AccentHover))
				}
				return s.Of(s.Width(15), s.Background(withAlpha(p.currentTheme().Colors.Text.Primary, 0x66)))
			}))
		})
	})
}

func (p *PageContext) animateFocusColor(target func() s.Color) *ui.AnimatedColor {
	return ui.AnimateColorTo(target, ui.Animation{Duration: focusDuration, NonMotion: true})
}

func (p *PageContext) videoFocusShadowStyle(id app.FocusID) s.Attr {
	return s.Dynamic(func() s.Attr {
		th := p.currentTheme()
		if !th.Dark {
			return s.Attr{}
		}
		color := s.Transparent
		if p.isFocused(id) {
			color = withAlpha(th.Colors.Overlay.Shadow, 0x55)
		}
		return s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: color})
	})
}

func (p *PageContext) loadingSpinner(size float32) {
	stroke := max(float32(2.5), size*0.06)
	var spin *ui.Animated
	if !p.host.reduceMotionEnabled() {
		spin = ui.Loop(time.Second, ui.Linear)
	}
	ui.Box().Key("spinner").Style(s.Width(size), s.Height(size), s.NoShrink(true)).Children(func() {
		ui.Box().Key("track").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Radius(size/2), s.BorderWidth(stroke),
			s.BorderColor(func() s.Color { return p.colors().spinnerTrack }),
		)
		arcAttrs := []s.Attr{
			s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.TextColor(s.Palette.AccentHover),
			s.Width(size), s.Height(size),
		}
		if spin != nil {
			arcAttrs = append(arcAttrs, s.Rotate(func() float32 { return spin.Get() * 360 }))
		}
		ui.Icon(p.Assets.Icon("playback-spinner")).Key("arc").Style(arcAttrs...)
	})
}
