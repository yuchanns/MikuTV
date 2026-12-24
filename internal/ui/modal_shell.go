package tvui

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

type modalPresentation uint8

const (
	modalDrawer modalPresentation = iota
	modalFrameless
)

const (
	drawerBlurRadius    float32 = 9
	framelessBlurRadius float32 = 34
)

var drawerTransition = pageTransition{
	transition: ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Position:  true,
	},
	enter: []s.Attr{s.Opacity(0), s.X(72)},
	exit:  []s.Attr{s.Opacity(0), s.X(48)},
}

var framelessTransition = pageTransition{
	transition: ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Position:  true,
	},
	enter: []s.Attr{s.Opacity(0), s.Y(16)},
	exit:  []s.Attr{s.Opacity(0), s.Y(-10)},
}

func (v *View) modalStyle(route app.Route) modalPresentation {
	reg := v.Pages.components[route]
	if reg.ResolveModalPresentation != nil {
		return reg.ResolveModalPresentation(v)
	}
	return reg.ModalPresentation
}

func (v *View) modalBlur(route app.Route) float32 {
	if v != nil && v.commentLightbox != nil {
		return framelessBlurRadius
	}
	reg, ok := v.Pages.components[route]
	if !ok || !reg.Policy.Modal {
		return 0
	}
	if reg.ModalBlur != 0 {
		return reg.ModalBlur
	}
	if v.modalStyle(route) == modalFrameless {
		return framelessBlurRadius
	}
	return drawerBlurRadius
}

func (v *View) renderModalLayer(m modalLayerDesc) {
	c := ui.Current()
	scope := newFocusScope()
	v.focus.pushScope(scope)
	ui.OnCleanup(func() { v.focus.popScope(scope) })

	reg := v.Pages.components[m.route]
	makePage := func(w, h float32) *PageContext {
		loc := app.Location{Route: m.route}
		for _, layer := range v.State.Layers() {
			if layer.Route == m.route {
				loc = layer
				break
			}
		}
		page := v.context(loc, scope, true, w, h)
		page.left = focusDestination{}
		page.Title, page.Node = reg.Title, reg.Policy.Route
		return page
	}

	sz := c.Size().Peek()
	shellPage := makePage(sz.Width, sz.Height)
	presMemo := ui.NewMemo(func() modalPresentation {
		if reg.ResolveModalPresentation != nil {
			v.activitySig.Get()
			return reg.ResolveModalPresentation(v)
		}
		return reg.ModalPresentation
	})

	renderBody := func() {
		curSz := c.Size().Peek()
		reg.Component.Render(makePage(curSz.Width, curSz.Height))
	}

	ui.DynamicOn(presMemo.Get, func(presentation modalPresentation) {
		prevSync := v.focus.syncing
		v.focus.syncing = true
		defer func() { v.focus.syncing = prevSync }()
		ui.Overlay(func() {
			shadeKey := struct{ Shade app.Route }{m.route}
			if presentation == modalFrameless {
				w := reg.ModalWidth
				if w == 0 {
					w = 840
				}
				shellPage.drawFramelessModal(shadeKey, m.route, w, framelessTransition, renderBody)
				return
			}
			w := reg.ModalWidth
			if w == 0 {
				w = 620
			}
			shellPage.drawDrawerModal(shadeKey, m.route, w, drawerTransition, renderBody)
		})
	})
}

func (p *PageContext) drawDrawerModal(shadeKey, panelKey any, width float32, trans pageTransition, body func()) {
	c := ui.Current()
	reduceMotion := p.host.reduceMotionEnabled()

	ui.Box().Key(shadeKey).Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		trans.fadeAttr(reduceMotion),
		s.Dynamic(func() s.Attr {
			d := p.colors()
			sz := c.Size().Get()
			return s.Of(
				ui.GradientFill(ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: d.drawerScrimLeft, At: 0},
						{Color: d.drawerScrimMid, At: 0.54},
						{Color: d.drawerScrimRight, At: 1},
					},
				}),
				s.Width(sz.Width),
				s.Height(sz.Height),
			)
		}),
	)

	panel := ui.Box().Key(panelKey).
		MaterialFunc(func() ui.Material {
			if !p.currentTheme().Dark {
				return glass.Blur{Radius: 36}
			}
			return nil
		}).
		Style(
			s.Position(s.Absolute),
			s.Right(0),
			s.Top(0),
			trans.attr(reduceMotion),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				d := p.colors()
				sz := c.Size().Get()
				drawerW := min(width, sz.Width-220)
				attrs := []s.Attr{
					ui.GradientFill(ui.LinearGradient{From: d.drawerStart, To: d.drawerEnd, Angle: 180}),
					s.Width(drawerW),
					s.Height(sz.Height),
				}
				if th.Dark {
					attrs = append(attrs, s.Shadow(s.BoxShadow{X: -36, Y: 0, Blur: 90, Color: paint(th.Colors.Overlay.Shadow)}))
				}
				return s.Of(attrs...)
			}),
		).Modal()

	panel.Children(func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(1),
			s.Background(func() s.Color { return p.colors().drawerBorder }),
		)
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(1), s.Top(0), s.Bottom(0), s.Width(1),
			s.Background(func() s.Color { return p.colors().drawerAccentRim }),
		)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				sz := c.Size().Get()
				drawerW := min(width, sz.Width-220)
				padX := float32(52)
				if drawerW >= 620 {
					padX = 56
				}
				return s.Padding(66, padX, 46, padX)
			}),
		).Children(body)
	})
}

func (p *PageContext) drawFramelessModal(shadeKey, panelKey any, width float32, trans pageTransition, body func()) {
	c := ui.Current()
	reduceMotion := p.host.reduceMotionEnabled()

	ui.Box().Key(shadeKey).Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		trans.fadeAttr(reduceMotion),
		s.Dynamic(func() s.Attr {
			d := p.colors()
			sz := c.Size().Get()
			return s.Of(s.Background(d.framelessScrim), s.Width(sz.Width), s.Height(sz.Height))
		}),
	)

	ui.Box().Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		s.Dynamic(func() s.Attr {
			d := p.colors()
			sz := c.Size().Get()
			return s.Of(
				ui.GradientFill(ui.LinearGradient{
					Angle: 155,
					Stops: []ui.GradientStop{
						{Color: d.framelessGlow, At: 0},
						{Color: s.Transparent, At: 0.55},
					},
				}),
				s.Width(sz.Width),
				s.Height(sz.Height),
			)
		}),
	)

	col := ui.Column().Key(panelKey).Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(80, 120),
		trans.attr(reduceMotion),
		s.Dynamic(func() s.Attr {
			sz := c.Size().Get()
			return s.Of(s.Width(sz.Width), s.Height(sz.Height))
		}),
	).Modal()
	col.Children(func() {
		ui.Column().Style(s.Width(func() s.Length {
			sz := c.Size().Get()
			return s.Px(min(width, sz.Width-240))
		})).Children(body)
	})
}

func (p *PageContext) renderPlayerDrawer(key string, width float32, body func()) {
	p.drawDrawerModal(key+"-scrim", key, width, pageTransition{}, body)
}

func (p *PageContext) renderPlayerFrameless(key string, width float32, body func()) {
	p.drawFramelessModal(key+"-scrim", key, width, pageTransition{}, body)
}

func (p *PageContext) drawerHeader(eyebrow, title, meta, subtitle string) {
	if eyebrow != "" {
		ui.Row().Style(s.Height(20), s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(22), s.Height(2), s.Radius(1), s.Background(s.Palette.AccentHover))
			ui.Text(eyebrow).Style(s.FontSize(13), s.FontWeight(500), s.LetterSpacing(3.4), s.TextColor(p.textSecondary))
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(40), s.FontWeight(600), s.LetterSpacing(0.8), s.SingleLine(true)).Role(ui.RoleHeading).Level(2)
		if meta != "" {
			ui.Text(meta).Style(s.NoShrink(true), s.FontSize(16), s.FontWeight(450), s.LetterSpacing(0.5), s.TextColor(s.Palette.AccentHover))
		}
	})
	if subtitle != "" {
		ui.Text(subtitle).Style(s.Width(s.Fill), s.Margin(10, 0, 0, 0), s.FontSize(18), s.LineHeight(1.5), s.MaxLines(2), s.TextColor(s.Palette.TextMuted))
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(26, 0, 26, 0), s.Dynamic(func() s.Attr {
		d := p.colors()
		return ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: d.drawerHairlineStart, At: 0},
				{Color: d.drawerHairlineEnd, At: 1},
			},
		})
	}))
}

func (p *PageContext) drawerFooter(hints ...string) {
	ui.Column().Style(s.Width(s.Fill), s.Margin(22, 0, 0, 0)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(func() s.Color { return p.colors().drawerHairlineEnd }))
		ui.Row().Style(s.Width(s.Fill), s.Margin(20, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(22), s.Align(s.Center)).Children(func() {
				for _, hint := range hints {
					if hint != "" {
						ui.Text(hint).Style(s.FontSize(15), s.LetterSpacing(0.5), s.TextColor(s.Palette.TextMuted))
					}
				}
			})
			ui.Spacer().Style(s.Grow(1))
			ui.Text(func() string { return p.text().Modal.HintClose }).Style(s.FontSize(15), s.LetterSpacing(0.5), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (p *PageContext) drawerOptionRow(id app.FocusID, region, label, sub string, selected bool, action func()) ui.Element {
	btn := ui.Button("").Key(string(id)).Label(label).Style(
		s.Width(s.Fill), s.Height(64), s.Margin(0, 0, 6, 0), s.Padding(0, 22), s.Radius(14),
		ui.Animate(&focusColorShadowTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			colors, d := th.Colors, p.colors()
			focused := p.isFocused(id)
			bg, fg := s.Transparent, paint(colors.Text.Secondary)
			borderW, borderColor := float32(0), s.Transparent
			if selected {
				bg, fg = withAlpha(colors.Accent.Primary, 0x16), paint(colors.Accent.Soft)
			}
			if focused {
				bg, fg = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
				if !th.Dark {
					bg = withAlpha(colors.Focus.Background, 0xc4)
					borderW, borderColor = 1, d.focusBorder
				}
			}
			attrs := []s.Attr{
				s.BorderWidth(borderW),
				s.BorderColor(borderColor),
				s.Background(bg),
				s.TextColor(fg),
			}
			if th.Dark {
				shadowColor := s.Transparent
				if focused {
					shadowColor = withAlpha(colors.Overlay.Shadow, 0x55)
				}
				attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: shadowColor}))
			}
			return s.Of(attrs...)
		}),
	).OnClick(func() { p.dispatch(action) })
	p.bind(btn, id, region)
	btn.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(23), s.FontWeight(500), s.SingleLine(true))
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(16), s.SingleLine(true), s.TextColor(func() s.Color {
					if p.isFocused(id) {
						return p.colors().focusSubtext
					}
					return paint(p.currentTheme().Colors.Text.Muted)
				}))
			}
			ui.Spacer().Style(s.Grow(1))
			if selected {
				ui.Icon(p.Assets.Icon("check")).Style(s.Width(22), s.Height(22))
			}
		})
	})
	return btn
}

func (p *PageContext) framelessHeader(eyebrow, icon, title, body string) {
	if eyebrow != "" || icon != "" {
		ui.Row().Style(s.Height(26), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(28), s.Height(2), s.Radius(1), s.Background(s.Palette.AccentHover))
			if icon != "" {
				ui.Icon(p.Assets.Icon(icon)).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.AccentHover))
			}
			if eyebrow != "" {
				ui.Text(eyebrow).Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(2.6), s.TextColor(s.Palette.AccentHover), s.MaxLines(1))
			}
		})
	}
	ui.Text(title).Style(s.Width(s.Fill), s.Margin(22, 0, 0, 0), s.FontSize(56), s.FontWeight(600), s.LetterSpacing(1.2), s.LineHeight(1.24), s.MaxLines(2)).Role(ui.RoleHeading).Level(2)
	ui.Box().Style(s.Width(56), s.Height(2), s.Radius(1), s.Margin(28, 0, 26, 0), s.Dynamic(func() s.Attr {
		return ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: paint(p.currentTheme().Colors.Accent.Soft), At: 0},
				{Color: s.Transparent, At: 1},
			},
		})
	}))
	if body != "" {
		ui.Text(body).Style(s.Width(s.Fill), s.FontSize(23), s.LineHeight(1.8), s.TextColor(p.textSecondary))
	}
}

func (p *PageContext) framelessButtonAppearance() buttonAppearance {
	return buttonAppearance{
		height: 62, padding: 30, radius: 14, fontSize: 21, fontWeight: 550,
		iconSize: 21, iconGap: 12, focusShadow: true, frameless: true,
	}
}

func (p *PageContext) drawerButtonAppearance() buttonAppearance {
	return buttonAppearance{
		height: 56, padding: 26, radius: 13, fontSize: 20, fontWeight: 550,
		iconSize: 20, iconGap: 11, focusShadow: true, secondary: true,
	}
}
