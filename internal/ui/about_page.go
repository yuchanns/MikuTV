package tvui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
	"github.com/yuchanns/MikuTV/internal/app"
)

type aboutPage struct{}

func (p *PageContext) resolvedAboutInfo() app.AboutInfo {
	info := p.host.About.Normalized(p.Version)
	if len(info.Plugins) == 0 && p.State != nil {
		for _, entry := range p.State.Entries() {
			info.Plugins = append(info.Plugins, app.AboutPlugin{
				ID:      entry.ID,
				Name:    entry.Name,
				Kind:    "source",
				Bundled: true,
			})
		}
	}
	if len(info.Dependencies) == 0 {
		info.Dependencies = app.RuntimeDependencies()
	}
	return info
}

func (p *PageContext) aboutPluginsSummary(info app.AboutInfo) string {
	about := p.Assets.Text.About
	if len(info.Plugins) == 0 {
		return about.NoPlugins
	}
	first := info.Plugins[0]
	name := strings.TrimSpace(first.Name)
	if name == "" {
		name = first.ID
	}
	if first.Version != "" {
		name += " v" + first.Version
	}
	if len(info.Plugins) == 1 {
		return name
	}
	return fmt.Sprintf(about.PluginsMore, name, len(info.Plugins))
}

func (aboutPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.entriesSig.Get()
		v.pluginsSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		p.region("content", nil)
		text, colors, d := p.Assets.Text, p.Theme.Colors, p.uiColors()
		info := p.resolvedAboutInfo()
		ui.Row().Style(s.Width(s.Fill), s.Padding(24, 0, 0, 0), s.Gap(65), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Width(320), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(176), s.Height(176), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Image(func() ui.ImageSource { return p.Assets.BrandMark(p.currentTheme().Dark) }).Style(s.Width(176), s.Height(176))
				})
				ui.Text("MikuTV").Style(s.FontSize(40), s.FontWeight(500), s.LetterSpacing(3), s.Margin(22, 0, 0, 0))
				ui.Text(text.AboutNote).Style(s.MaxWidth(300), s.TextAlign(s.Center), s.FontSize(17), s.LineHeight(1.8), s.Margin(26, 0, 0, 0), s.TextColor(paint(colors.Text.Muted)))
			})
			ui.Column().Style(s.Grow(1)).Children(func() {
				facts := [][2]string{
					{text.Version, info.DisplayVersion()},
					{text.Licenses, info.License},
					{text.Platform, info.Platform},
					{text.About.Plugins, p.aboutPluginsSummary(info)},
				}
				for _, row := range facts {
					ui.Box().Style(s.Width(s.Fill), s.Height(76)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 19), s.Align(s.Center)).Children(func() {
							ui.Text(row[0]).Style(s.FontSize(21), s.TextColor(paint(colors.Text.Muted)))
							ui.Spacer().Style(s.Grow(1))
							ui.Text(row[1]).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
						})
						ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(d.subtleBorder))
					})
				}
				p.aboutActionRow(app.ShowLicenses, text.Licenses, func() {
					p.State.Push(app.Route{Page: app.Licenses, Section: "about"})
				})
				p.aboutActionRow(app.ShowPrivacyDetails, text.Privacy.DetailsTitle, func() {
					p.State.Push(app.Route{Page: app.PrivacyDetails, Section: "about"})
				})
				p.aboutActionRow(app.ShowProjectHome, text.About.ProjectHome, func() {
					p.State.Push(app.Route{Page: app.AboutProject, Section: "about"})
				})
			})
		})
	})
}

func (p *PageContext) aboutActionRow(id app.FocusID, label string, action func()) {
	button := ui.Button("").Key(string(id)).Label(label).
		Style(
			s.Width(s.Fill), s.Height(76), s.Radius(8), s.Padding(0),
			ui.Animate(&focusColorTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				col, dd := th.Colors, deriveColors(th)
				background, ink := s.Transparent, dd.secondaryText
				borderW, borderColor := float32(0), s.Transparent
				if p.isFocused(id) {
					background, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
					if !th.Dark {
						borderW, borderColor = 1, dd.focusBorder
					}
				}
				return s.Of(s.BorderWidth(borderW), s.BorderColor(borderColor), s.Background(background), s.TextColor(ink))
			}),
		).
		OnClick(func() { p.dispatch(action) })
	p.bind(button, id, "content")
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 19), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(21))
		})
		ui.Show(func() bool { return !p.isFocused(id) || p.currentTheme().Dark }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(func() s.Color {
				return deriveColors(p.currentTheme()).subtleBorder
			}))
		})
	})
}

func (v *View) projectQRCode(payload string) *ui.Bitmap {
	if payload == "" {
		return nil
	}
	if payload == v.projectQRURL && v.projectQRImage != nil {
		return v.projectQRImage
	}
	code, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return nil
	}
	code.DisableBorder = true
	v.projectQRURL = payload
	v.projectQRImage = ui.NewBitmap(code.Image(220))
	return v.projectQRImage
}

type aboutProjectPage struct{}

func (aboutProjectPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		info := p.resolvedAboutInfo()
		about, colors := p.Assets.Text.About, p.Theme.Colors
		p.region("about-project", nil)
		ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
			p.framelessHeader("ABOUT \u00b7 PROJECT", "info", about.ProjectHome, about.ProjectBody)
			ui.Row().Style(s.Margin(32, 0, 0, 0), s.Gap(34), s.Align(s.Center)).Children(func() {
				if qr := p.host.projectQRCode(info.ProjectURL); qr != nil {
					ui.Box().Style(s.Width(196), s.Height(196), s.Radius(18), s.Padding(10), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 56, Spread: 0, Color: paint(colors.Overlay.Shadow)})).Children(func() {
						ui.Box().Style(s.Width(176), s.Height(176), s.Radius(10), s.Overflow(s.Clip)).Children(func() {
							ui.Image(qr).Style(s.Width(176), s.Height(176)).Label(about.ProjectHome)
						})
					})
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
					ui.Text(info.ProjectURL).Style(s.Font("monospace"), s.FontSize(22), s.FontWeight(500), s.TextColor(paint(colors.Accent.Soft)), s.LineHeight(1.5))
					meta := "MikuTV " + info.DisplayVersion() + " \u00b7 " + info.License
					if info.Commit != "" {
						meta += " \u00b7 " + info.Commit
					}
					ui.Text(meta).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)), s.LineHeight(1.6))
				})
			})
			ui.Row().Style(s.Margin(38, 0, 0, 0), s.Gap(16)).Children(func() {
				p.styledButton(p.Assets.Text.Close, "", app.CloseModal, "about-project", func() {
					p.State.Back()
				}, p.framelessButtonAppearance())
			})
		})
	})
}
