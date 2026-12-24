package tvui

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

const (
	audioAmbientCacheLimit = 16
	audioPauseDimOpacity   = float32(0.50)
)

type audioAmbientKey struct {
	art    *app.CatalogArtwork
	dark   bool
	canvas theme.Color
}

type audioAmbientEntry struct {
	bitmap   *ui.Bitmap
	lastUsed uint64
}

var (
	audioAmbientMu    sync.Mutex
	audioAmbientCache = make(map[audioAmbientKey]audioAmbientEntry)
	audioAmbientClock uint64
)

func cachedAudioAmbientBackdrop(art *app.CatalogArtwork, dark bool, canvas theme.Color) *ui.Bitmap {
	if art == nil || art.Image == nil {
		return nil
	}
	key := audioAmbientKey{art: art, dark: dark, canvas: canvas}
	audioAmbientMu.Lock()
	audioAmbientClock++
	if hit, ok := audioAmbientCache[key]; ok {
		hit.lastUsed = audioAmbientClock
		audioAmbientCache[key] = hit
		audioAmbientMu.Unlock()
		return hit.bitmap
	}
	audioAmbientMu.Unlock()

	bmp := buildAudioAmbientBackdrop(art.Image, dark, canvas)

	audioAmbientMu.Lock()
	audioAmbientClock++
	audioAmbientCache[key] = audioAmbientEntry{bitmap: bmp, lastUsed: audioAmbientClock}
	if len(audioAmbientCache) > audioAmbientCacheLimit {
		var oldestKey audioAmbientKey
		var oldestUse uint64
		first := true
		for k, entry := range audioAmbientCache {
			if first || entry.lastUsed < oldestUse {
				oldestKey, oldestUse, first = k, entry.lastUsed, false
			}
		}
		delete(audioAmbientCache, oldestKey)
	}
	audioAmbientMu.Unlock()
	return bmp
}

// buildAudioAmbientBackdrop generates a silky blurred ambient wash from album art,
// matched to either MikuTV Dark or MikuTV Light canvases with zero per-frame GPU cost.
func buildAudioAmbientBackdrop(src image.Image, dark bool, canvas theme.Color) *ui.Bitmap {
	const sw, sh = 96, 54
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil
	}
	buf := make([][3]float64, sw*sh)
	for y := 0; y < sh; y++ {
		y0 := b.Min.Y + y*b.Dy()/sh
		y1 := b.Min.Y + (y+1)*b.Dy()/sh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < sw; x++ {
			x0 := b.Min.X + x*b.Dx()/sw
			x1 := b.Min.X + (x+1)*b.Dx()/sw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sr, sg, sb, cnt float64
			for py := y0; py < y1; py++ {
				for px := x0; px < x1; px++ {
					r, g, bl, _ := src.At(px, py).RGBA()
					sr += float64(r) / 65535.0
					sg += float64(g) / 65535.0
					sb += float64(bl) / 65535.0
					cnt++
				}
			}
			buf[y*sw+x] = [3]float64{sr / cnt, sg / cnt, sb / cnt}
		}
	}
	tmp := make([][3]float64, sw*sh)
	const rad = 8
	for pass := 0; pass < 4; pass++ {
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				var r, g, bl, n float64
				for dx := -rad; dx <= rad; dx++ {
					p := buf[y*sw+min(max(x+dx, 0), sw-1)]
					r += p[0]
					g += p[1]
					bl += p[2]
					n++
				}
				tmp[y*sw+x] = [3]float64{r / n, g / n, bl / n}
			}
		}
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				var r, g, bl, n float64
				for dy := -rad; dy <= rad; dy++ {
					p := tmp[min(max(y+dy, 0), sh-1)*sw+x]
					r += p[0]
					g += p[1]
					bl += p[2]
					n++
				}
				buf[y*sw+x] = [3]float64{r / n, g / n, bl / n}
			}
		}
	}

	cn := canvas.NRGBA()
	cr, cg, cb := float64(cn.R)/255.0, float64(cn.G)/255.0, float64(cn.B)/255.0
	sat := 1.48
	maxWeight := 0.46
	if !dark {
		sat = 1.55
		maxWeight = 0.24
	}

	const outW, outH = 480, 270
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := 0; y < outH; y++ {
		fy := float64(y) / float64(outH-1) * float64(sh-1)
		y0 := int(math.Floor(fy))
		y1 := min(y0+1, sh-1)
		ty := fy - float64(y0)
		ny := float64(y)/float64(outH) - 0.48
		for x := 0; x < outW; x++ {
			fx := float64(x) / float64(outW-1) * float64(sw-1)
			x0 := int(math.Floor(fx))
			x1 := min(x0+1, sw-1)
			tx := fx - float64(x0)

			p00, p10 := buf[y0*sw+x0], buf[y0*sw+x1]
			p01, p11 := buf[y1*sw+x0], buf[y1*sw+x1]
			var col [3]float64
			for i := 0; i < 3; i++ {
				top := p00[i]*(1-tx) + p10[i]*tx
				bot := p01[i]*(1-tx) + p11[i]*tx
				col[i] = top*(1-ty) + bot*ty
			}
			luma := 0.2126*col[0] + 0.7152*col[1] + 0.0722*col[2]
			for i := 0; i < 3; i++ {
				col[i] = min(max(luma+(col[i]-luma)*sat, 0), 1)
			}
			nx := float64(x)/float64(outW) - 0.28
			dist := math.Sqrt(nx*nx*1.25 + ny*ny*1.55)
			vignette := min(max(1.0-dist*0.72, 0.18), 1.0)
			w := maxWeight * vignette
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(min(max(math.Round((cr*(1-w)+col[0]*w)*255), 0), 255)),
				G: uint8(min(max(math.Round((cg*(1-w)+col[1]*w)*255), 0), 255)),
				B: uint8(min(max(math.Round((cb*(1-w)+col[2]*w)*255), 0), 255)),
				A: 255,
			})
		}
	}
	return ui.NewBitmap(out)
}

func activeAudioLyricIndex(cues []provider.SubtitleCue, position float64) int {
	if len(cues) == 0 {
		return -1
	}
	// First cue with Start > position; active line is index-1.
	idx := sort.Search(len(cues), func(i int) bool {
		return cues[i].Start > position
	}) - 1
	if idx < 0 {
		return 0
	}
	return idx
}

func splitAudioLyricText(raw string) (primary, secondary string) {
	trimmed := strings.TrimSpace(raw)
	if before, after, ok := strings.Cut(trimmed, "\n"); ok {
		return strings.TrimSpace(before), strings.TrimSpace(after)
	}
	return trimmed, ""
}

func audioStageSubtitle(item playbackItem) string {
	var parts []string
	if item.item.Creator != nil && strings.TrimSpace(item.item.Creator.Name) != "" {
		parts = append(parts, strings.TrimSpace(item.item.Creator.Name))
	}
	if cat := strings.TrimSpace(item.item.Category); cat != "" {
		parts = append(parts, cat)
	}
	return strings.Join(parts, " · ")
}

func (p *PageContext) renderAudioStage(state app.PlaybackState, item playbackItem) {
	s := &p.host.player
	colors := p.Theme.Colors
	var cover *ui.Bitmap
	var art *app.CatalogArtwork
	if item.item.BackdropURL != "" {
		cover = p.catalogBitmap(catalogImageKey{location: item.item.BackdropURL, backdrop: true})
		art = p.catalogArtwork(catalogImageKey{location: item.item.BackdropURL, backdrop: true})
	}
	if cover == nil {
		cover = p.catalogCover(item.item.CoverURL)
	}
	if art == nil {
		art = p.catalogArtwork(catalogImageKey{location: item.item.CoverURL})
	}
	ambient := cachedAudioAmbientBackdrop(art, p.Theme.Dark, colors.Surface.Canvas)

	// Keep the outermost stage container 100% opaque Surface.Canvas so OLED pause
	// dimming on the inner canvas never leaks underlying transparent window pixels.
	ui.Box().Key("audio-stage").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(0), style.Background(paint(colors.Surface.Canvas)), style.Overflow(style.Clip)).IgnoreInput(true).Children(func() {
		inner := ui.Box().Key("audio-stage-canvas").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill))
		if state.AudioDimmed {
			inner.Style(ui.LiveOpacity(audioPauseDimOpacity))
		}
		inner.Children(func() {
			if ambient != nil {
				ui.Image(ambient).Fit(ui.Cover).Key("audio-ambient").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill))
			}
			cues := s.content.cues
			title := item.item.Title
			sub := audioStageSubtitle(item)
			compact := p.Width < 1500

			if s.relatedOpen {
				p.renderAudioStageUpperBand(cover, title, sub, cues, state.Position)
				return
			}
			if s.visible && s.canShowRelatedTray(p.host, state, false) {
				p.renderAudioStagePeekBand(cover, cues, state.Position, compact)
				return
			}
			if len(cues) == 0 && s.content.subtitleQuery == nil {
				p.renderAudioStageArtworkOnly(cover, title, sub, compact)
				return
			}
			p.renderAudioStageLyricsSplit(cover, title, sub, cues, state.Position, compact)
		})
	})
}

func (p *PageContext) renderAudioCoverSquare(key string, cover *ui.Bitmap, size, radius float32) {
	colors := p.Theme.Colors
	shadow := withAlpha(colors.Overlay.Shadow, 0x99)
	border := withAlpha(colors.Text.Primary, 0x1e)
	if !p.Theme.Dark {
		shadow = withAlpha(colors.Overlay.Shadow, 0x38)
		border = withAlpha(colors.Text.Primary, 0x14)
	}
	box := ui.Box().Key(key).Style(style.Width(size), style.Height(size), style.Radius(radius), style.Overflow(style.Clip), style.Background(paint(colors.Surface.Panel)), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 28, Blur: 68, Spread: 0, Color: shadow}))
	box.Children(func() {
		if cover != nil {
			ui.Image(cover).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		} else {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("stage-audio")).Style(style.Width(size*0.24), style.Height(size*0.24), style.TextColor(paint(colors.Text.Muted)))
			})
		}
	})
}

func (p *PageContext) renderAudioStageUpperBand(cover *ui.Bitmap, title, sub string, cues []provider.SubtitleCue, position float64) {
	colors := p.Theme.Colors
	ui.Row().Key("audio-stage-upper").Style(
		style.Position(style.Absolute),
		style.Top(86), style.Left(96), style.Right(96), style.Height(260),
		style.Gap(40), style.Align(style.Center),
	).Children(func() {
		p.renderAudioCoverSquare("audio-cover-upper", cover, 224, 18)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(12)).Children(func() {
			ui.Text(title).Style(style.FontSize(36), style.FontWeight(650), style.MaxLines(1), style.TextColor(paint(colors.Text.Primary)))
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(22), style.MaxLines(1), style.TextColor(paint(colors.Text.Secondary)))
			}
			if len(cues) > 0 {
				activeIdx := activeAudioLyricIndex(cues, position)
				mainLine, transLine := splitAudioLyricText(cues[activeIdx].Text)
				if mainLine != "" {
					ui.Text(mainLine).Style(style.Margin(10, 0, 0, 0), style.FontSize(28), style.FontWeight(600), style.MaxLines(1), style.TextColor(withAlpha(colors.Text.Primary, 0xe8)))
				}
				if transLine != "" {
					ui.Text(transLine).Style(style.FontSize(19), style.MaxLines(1), style.TextColor(withAlpha(colors.Text.Secondary, 0xc0)))
				}
			}
		})
	})
}

// renderAudioStagePeekBand fits album artwork and a clipped 3-line lyrics window cleanly
// inside the free middle band between the top HUD header (y~148) and the lifted timeline
// bar (y~681) when the HUD + bottom related/playlist peek strip are visible.
func (p *PageContext) renderAudioStagePeekBand(cover *ui.Bitmap, cues []provider.SubtitleCue, position float64, compact bool) {
	s, colors := &p.host.player, p.Theme.Colors
	bandTop := float32(172)
	bandH := max(float32(1), min(float32(468), p.Height-peekHUDReserve-bandTop))
	if len(cues) == 0 && s.content.subtitleQuery == nil {
		coverSize := float32(348)
		if compact {
			coverSize = 296
		}
		ui.Box().Key("audio-stage-peek").Style(
			style.Position(style.Absolute),
			style.Top(bandTop), style.Left(0), style.Right(0), style.Height(bandH),
			style.Overflow(style.Clip),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			p.renderAudioCoverSquare("audio-cover-peek", cover, min(coverSize, bandH), 20)
		})
		return
	}

	coverSize := float32(336)
	padLeft, padRight, gap := float32(140), float32(124), float32(96)
	if compact {
		coverSize = 280
		padLeft, padRight, gap = 72, 64, 52
	}
	coverSize = min(coverSize, bandH)
	activeIdx := activeAudioLyricIndex(cues, position)
	windowHalf := 1
	if bandH < 250 {
		windowHalf = 0
	}
	startIdx := max(0, activeIdx-windowHalf)
	endIdx := min(len(cues), activeIdx+windowHalf+1)

	ui.Row().Key("audio-stage-peek").Style(
		style.Position(style.Absolute),
		style.Top(bandTop), style.Left(0), style.Right(0), style.Height(bandH),
		style.Overflow(style.Clip),
		style.Padding(0, padRight, 0, padLeft), style.Gap(gap), style.Align(style.Center),
	).Children(func() {
		ui.Box().Key("audio-stage-peek-left").Style(style.Width(coverSize), style.NoShrink(true)).Children(func() {
			p.renderAudioCoverSquare("audio-cover-peek", cover, coverSize, 20)
		})
		ui.Column().Key("audio-stage-peek-lyrics").Style(style.Grow(1), style.MinWidth(0), style.Gap(24)).Children(func() {
			for i := startIdx; i < endIdx; i++ {
				mainLine, transLine := splitAudioLyricText(cues[i].Text)
				dist := i - activeIdx
				if dist < 0 {
					dist = -dist
				}
				mainSize, subSize := float32(28), float32(18)
				if compact {
					mainSize, subSize = 24, 16
				}
				mainWeight := 550
				var mainCol, subCol style.Color
				if dist == 0 {
					mainSize, subSize, mainWeight = 38, 22, 700
					if compact {
						mainSize, subSize = 32, 19
					}
					mainCol = paint(colors.Text.Primary)
					subCol = withAlpha(colors.Text.Primary, 0xc8)
				} else {
					mainCol = withAlpha(colors.Text.Primary, 0x5c)
					subCol = withAlpha(colors.Text.Primary, 0x3d)
				}
				ui.Column().Key(i).Style(style.Gap(6)).Children(func() {
					ui.Text(mainLine).Style(style.FontSize(mainSize), style.FontWeight(style.Weight(mainWeight)), style.MaxLines(2), style.TextColor(mainCol))
					if transLine != "" {
						ui.Text(transLine).Style(style.FontSize(subSize), style.MaxLines(1), style.TextColor(subCol))
					}
				})
			}
		})
	})
}

func (p *PageContext) renderAudioStageArtworkOnly(cover *ui.Bitmap, title, sub string, compact bool) {
	colors := p.Theme.Colors
	coverSize := float32(490)
	if compact {
		coverSize = 420
	}
	ui.Column().Key("audio-stage-centered").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 80, 0, 80)).Children(func() {
		p.renderAudioCoverSquare("audio-cover-hero", cover, coverSize, 22)
		ui.Column().Style(style.Margin(36, 0, 0, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(40), style.FontWeight(650), style.MaxLines(1), style.TextColor(paint(colors.Text.Primary)))
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(22), style.MaxLines(1), style.TextColor(paint(colors.Text.Secondary)))
			}
		})
	})
}

func (p *PageContext) renderAudioStageLyricsSplit(cover *ui.Bitmap, title, sub string, cues []provider.SubtitleCue, position float64, compact bool) {
	colors := p.Theme.Colors
	coverSize := float32(490)
	padLeft, padRight, gap := float32(140), float32(124), float32(108)
	if compact {
		coverSize = min(coverSize, 360)
		padLeft, padRight, gap = 72, 64, 56
	}

	activeIdx := activeAudioLyricIndex(cues, position)
	const windowHalf = 2
	startIdx := max(0, activeIdx-windowHalf)
	endIdx := min(len(cues), activeIdx+windowHalf+1)

	ui.Row().Key("audio-stage-split").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, padRight, 0, padLeft), style.Gap(gap), style.Align(style.Center)).Children(func() {
		ui.Column().Key("audio-stage-left").Style(style.Width(coverSize), style.NoShrink(true)).Children(func() {
			p.renderAudioCoverSquare("audio-cover-square", cover, coverSize, 22)
			ui.Column().Style(style.Margin(30, 0, 0, 0), style.Gap(10)).Children(func() {
				ui.Text(title).Style(style.FontSize(34), style.FontWeight(650), style.MaxLines(1), style.TextColor(paint(colors.Text.Primary)))
				if sub != "" {
					ui.Text(sub).Style(style.FontSize(21), style.MaxLines(1), style.TextColor(paint(colors.Text.Secondary)))
				}
			})
		})
		ui.Column().Key("audio-stage-lyrics").Style(style.Grow(1), style.MinWidth(0), style.Gap(36)).Children(func() {
			for i := startIdx; i < endIdx; i++ {
				mainLine, transLine := splitAudioLyricText(cues[i].Text)
				dist := i - activeIdx
				if dist < 0 {
					dist = -dist
				}
				mainSize, subSize := float32(34), float32(21)
				if compact {
					mainSize, subSize = 28, 19
				}
				mainWeight := 550
				var mainCol, subCol style.Color
				switch dist {
				case 0:
					mainSize, subSize, mainWeight = 46, 25, 700
					if compact {
						mainSize, subSize = 36, 22
					}
					mainCol = paint(colors.Text.Primary)
					subCol = withAlpha(colors.Text.Primary, 0xc8)
				case 1:
					mainCol = withAlpha(colors.Text.Primary, 0x5c)
					subCol = withAlpha(colors.Text.Primary, 0x3d)
				default:
					mainCol = withAlpha(colors.Text.Primary, 0x33)
					subCol = withAlpha(colors.Text.Primary, 0x22)
				}
				ui.Column().Key(i).Style(style.Gap(8)).Children(func() {
					ui.Text(mainLine).Style(style.FontSize(mainSize), style.FontWeight(style.Weight(mainWeight)), style.MaxLines(2), style.TextColor(mainCol))
					if transLine != "" {
						ui.Text(transLine).Style(style.FontSize(subSize), style.MaxLines(2), style.TextColor(subCol))
					}
				})
			}
		})
	})
}
