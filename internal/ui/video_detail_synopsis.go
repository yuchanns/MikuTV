package tvui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

type videoDetailSynopsis struct {
	full, first, second string
	truncated           bool
}

func videoSynopsisWidth(pageWidth float32) float32 {
	return (pageWidth - 2*videoDetailInset - 80) * 2 / 3
}

func (d *videoDetailState) cachedSynopsis(body string, width float32) videoDetailSynopsis {
	return d.cachedSynopsisLocalized(body, width, "zh-CN", videoDetailFont)
}

func (d *videoDetailState) cachedSynopsisLocalized(body string, width float32, lang, fontFamily string) videoDetailSynopsis {
	if d.synopsisReady && d.synopsisBody == body && d.synopsisWidth == width && d.synopsisLang == lang {
		return d.synopsis
	}
	d.synopsis = prepareVideoSynopsis(body, width, lang, fontFamily)
	d.synopsisBody, d.synopsisWidth, d.synopsisLang, d.synopsisReady = body, width, lang, true
	return d.synopsis
}

func prepareVideoSynopsis(body string, width float32, lang, fontFamily string) videoDetailSynopsis {
	synopsis := videoDetailSynopsis{full: body}
	if body == "" {
		return synopsis
	}
	if fontFamily == "" {
		fontFamily = videoDetailFont
	}
	layout := ui.ShapeText(body, s.Of(s.Font(fontFamily), s.FontSize(24), s.FontWeight(400), s.LineHeight(1.8)), width)
	if len(layout.Lines) <= 2 {
		return synopsis
	}
	lineText := func(idx int) string {
		line := layout.Lines[idx]
		return strings.TrimSpace(string(layout.Runes[line.Start:line.End]))
	}
	synopsis.first = lineText(0)
	synopsis.second = lineText(1) + "\u2026"
	synopsis.truncated = true
	return synopsis
}

func (p *PageContext) videoSynopsis(synopsis videoDetailSynopsis, width float32, expanded bool) {
	const (
		lineHeight    = 43.2
		previewHeight = 88
		linkWidth     = 58
		linkGap       = 12
	)
	if synopsis.full == "" {
		synopsis.full = p.Assets.Text.Detail.Empty
	}
	if !synopsis.truncated {
		p.videoDetailText(synopsis.full).Style(s.MinHeight(previewHeight), s.Y(3))
		if expanded {
			p.videoSynopsisLink(p.Assets.Text.Detail.Collapse, false).Style(s.AlignSelf(s.Start))
		}
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(previewHeight)).Children(func() {
		p.videoDetailText(synopsis.first).Style(s.Height(lineHeight), s.MaxLines(1), s.Y(3))
		ui.Row().Style(s.Width(s.Fill), s.Height(lineHeight), s.Align(s.Center), s.Gap(linkGap)).Children(func() {
			p.videoDetailText(synopsis.second).Style(s.Width(width-linkWidth-linkGap), s.Height(lineHeight), s.MaxLines(1), s.Y(3))
			p.videoSynopsisLink(p.Assets.Text.Detail.More, true).Style(s.Width(linkWidth))
		})
	})
}

func (p *PageContext) videoSynopsisLink(label string, expand bool) ui.Element {
	button := ui.Button("").Key(string(videoDetailMore)).Label(label).Style(
		s.Height(43.2), s.Padding(0, 0), s.Radius(8), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.FontSize(24), s.FontWeight(550), s.Align(s.Center), s.Justify(s.Center),
		ui.Animate(&focusColorShadowTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			if p.isFocused(videoDetailMore) {
				attrs := []s.Attr{s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground))}
				if th.Dark {
					attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: withAlpha(th.Colors.Overlay.Shadow, 0x55)}))
				}
				return s.Of(attrs...)
			}
			attrs := []s.Attr{s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Primary))}
			if th.Dark {
				attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: s.Transparent}))
			}
			return s.Of(attrs...)
		}),
	).OnClick(func() {
		p.dispatch(func() { p.host.setVideoSynopsisExpanded(expand) })
	})
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(24), s.FontWeight(550), s.Y(2))
	})
	p.bind(button, videoDetailMore, videoDetailControls)
	if p.active && p.host.reveal && p.State.Focus == videoDetailMore {
		button.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
	}
	return button
}

func (v *View) setVideoSynopsisExpanded(expanded bool) {
	v.videoDetail.expanded = expanded
	if !expanded {
		v.moveFocus(videoDetailMore, app.Up, true)
		v.Notify()
		return
	}
	v.moveFocus(videoDetailOverview.focusID(), app.Down, true)
	if scroll := v.activeScroll; scroll != nil {
		scroll.ScrollTo(scroll.X(), 275+v.videoDetailSectionOffset(scroll), focusScroll)
	}
	v.Notify()
}
