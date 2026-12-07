package tvui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

const (
	shelfCollectionHeaderHeight float32 = 102
	shelfCollectionLeft         float32 = 103
	shelfCollectionRight        float32 = 83
	shelfCollectionGridGapTop   float32 = 35
	shelfCollectionGridTop      float32 = 353
)

type shelfCollectionGrid struct {
	cols   int
	gapX   float32
	gapY   float32
	coverH float32
	cardH  float32
}

func (g shelfCollectionGrid) stride() float32 {
	return g.cardH + g.gapY
}

func (g shelfCollectionGrid) cardWidth(viewport float32) float32 {
	return max(1, (viewport-shelfCollectionLeft-shelfCollectionRight-float32(g.cols-1)*g.gapX)/float32(g.cols))
}

var (
	shelfVideoGrid = shelfCollectionGrid{
		cols:   4,
		gapX:   30,
		gapY:   35,
		coverH: 208,
		cardH:  284,
	}
	shelfPosterGrid = shelfCollectionGrid{
		cols:   5,
		gapX:   28,
		gapY:   35,
		coverH: 360,
		cardH:  442,
	}
)

type shelfCollectionSpec struct {
	key         string
	title       string
	countFormat string
	count       int
	grid        shelfCollectionGrid
	backFocus   app.FocusID
	retryFocus  app.FocusID
	itemPrefix  string
	itemFocus   func(index int) app.FocusID
	artworkURLs func(index int) []string
	renderCard  func(index int, id app.FocusID, region string, cardWidth float32)
	emptyIcon   string
	emptyNote   string
	canLoadMore bool
	loading     bool
	loadErr     string
	moreFailed  string
	loadMore    func()
	retryMore   func()
}

type shelfWindowKey struct {
	first, end int
	extraRow   int
}

func (p *PageContext) renderShelfCollection(spec shelfCollectionSpec) {
	headerRegion := spec.key + "/header"
	gridRegion := spec.key + "/grid"
	statusRegion := spec.key + "/status"

	p.restoreShelfCollectionFocus(spec)
	p.shelfCollectionRegions(spec, headerRegion, gridRegion, statusRegion)

	scroll := p.scroll()
	grid := spec.grid
	rows := (spec.count + grid.cols - 1) / grid.cols

	focusedRowOf := func(focus app.FocusID) int {
		if spec.count > 0 && strings.HasPrefix(string(focus), spec.itemPrefix) {
			for i := 0; i < spec.count; i++ {
				if focus == spec.itemFocus(i) {
					return i / grid.cols
				}
			}
		}
		return -1
	}

	// Scroll to top when focus moves to backFocus; load more & prefetch artwork as scroll/focus changes.
	type shelfScrollWatch struct {
		y     float32
		focus app.FocusID
	}
	ui.Watch(func() shelfScrollWatch {
		return shelfScrollWatch{
			y:     scroll.Y(),
			focus: p.host.focusSig.Get(),
		}
	}, func(w shelfScrollWatch, _ shelfScrollWatch) {
		if p.active && p.host.reveal && w.focus == spec.backFocus && w.y > 0 {
			scroll.ScrollTo(0, 0, focusScroll)
		}
		if p.active && spec.canLoadMore && spec.loadErr == "" && spec.loadMore != nil && rows > 0 {
			focusedRow := focusedRowOf(w.focus)
			gridEnd := shelfCollectionGridTop + float32(rows)*grid.stride()
			nearBottom := w.y+p.Height >= gridEnd-grid.stride()*2 || (focusedRow >= 0 && focusedRow >= rows-2)
			if nearBottom {
				spec.loadMore()
			}
		}
		p.prepareShelfCollectionArtwork(spec, w.y, rows)
	})

	text, colors := p.Assets.Text, p.Theme.Colors
	countFormat := spec.countFormat
	if countFormat == "" {
		countFormat = text.Activity.FolderCount
	}
	countLabel := fmt.Sprintf(countFormat, spec.count)

	ui.Column().Key("shelf-collection/"+spec.key).Style(s.Width(s.Fill), s.Padding(shelfCollectionHeaderHeight, 0, screenBottomInset, 0), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.shelfCollectionHeading(spec.backFocus, headerRegion, spec.title, countLabel)
		ui.Box().Style(s.Height(shelfCollectionGridGapTop))

		if spec.count == 0 {
			icon := spec.emptyIcon
			if icon == "" {
				icon = "library"
			}
			note := spec.emptyNote
			if note == "" {
				note = text.EmptyNote
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(90, shelfCollectionRight, 40, shelfCollectionLeft), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon(icon)).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
				ui.Text(text.EmptyTitle).Style(s.Margin(28, 0, 16, 0), s.FontSize(36), s.FontWeight(450), s.LineHeight(1.39))
				ui.Text(note).Style(s.FontSize(21), s.LineHeight(1.5), s.TextColor(paint(colors.Text.Muted)))
			})
			return
		}

		p.shelfCollectionGridBody(spec, gridRegion, scroll, rows, focusedRowOf)

		if spec.loading {
			ui.Row().Style(s.Width(s.Fill), s.Padding(20, shelfCollectionRight, 12, shelfCollectionLeft), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(text.LoadingTitle).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Muted)))
			})
		} else if spec.loadErr != "" && spec.retryMore != nil {
			failLabel := spec.moreFailed
			if failLabel == "" {
				failLabel = text.FailedTitle
			}
			ui.Row().Style(s.Width(s.Fill), s.Padding(20, shelfCollectionRight, 12, shelfCollectionLeft), s.Gap(18), s.Align(s.Center)).Children(func() {
				ui.Text(failLabel).Style(s.FontSize(20), s.TextColor(paint(colors.Status.Error.Foreground)))
				p.button(text.Retry, spec.retryFocus, statusRegion, spec.retryMore)
			})
		}
	})
}

func (p *PageContext) shelfCollectionHeading(backFocus app.FocusID, region, title, countLabel string) {
	colors, backLabel := p.Theme.Colors, p.Assets.Text.Back
	ui.Column().Style(s.Width(s.Fill), s.Padding(37, shelfCollectionRight, 0, shelfCollectionLeft)).Children(func() {
		backBtn := ui.Button("").Key(string(backFocus)).Label(backLabel).
			Style(
				s.Height(40), s.Padding(0, 10), s.Radius(8), s.BorderWidth(0), s.BorderColor(s.Transparent), s.AlignSelf(s.Start),
				ui.Animate(&focusColorTransition),
				s.Dynamic(func() s.Attr {
					th := p.currentTheme()
					if p.isFocused(backFocus) {
						return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Secondary)))
				}),
			).
			OnClick(func() { p.dispatch(func() { p.State.Back() }) })
		p.bind(backBtn, backFocus, region)
		backBtn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("back")).Style(s.Width(20), s.Height(20))
				ui.Text(backLabel).Style(s.FontSize(19))
			})
		})
		ui.Text(title).Style(s.Margin(14, 0, 16, 0), s.FontSize(51), s.FontWeight(550), s.LetterSpacing(1), s.SingleLine(true)).Role(ui.RoleHeading).Level(1)
		ui.Text(countLabel).Style(s.FontSize(22), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Muted)))
	})
}

func (p *PageContext) shelfCollectionGridBody(spec shelfCollectionSpec, region string, scroll *ui.ScrollState, rows int, focusedRowOf func(app.FocusID) int) {
	grid := spec.grid
	cardWidth := grid.cardWidth(p.Width)
	gridHeight := float32(rows)*grid.stride() - grid.gapY

	ui.Box().Key("shelf-grid/"+spec.key).Style(s.Width(s.Fill), s.Height(max(gridHeight, 0))).Children(func() {
		ui.DynamicOn(func() shelfWindowKey {
			first, end := visibleItemRange(scroll.Y()-shelfCollectionGridTop, p.Height, grid.stride(), rows, 1)
			focusedRow := focusedRowOf(p.host.focusSig.Get())
			extra := -1
			if focusedRow >= 0 && (focusedRow < first || focusedRow >= end) {
				extra = focusedRow
			}
			return shelfWindowKey{first: first, end: end, extraRow: extra}
		}, func(w shelfWindowKey) {
			drawRow := func(row int) {
				start := row * grid.cols
				limit := min(start+grid.cols, spec.count)
				top := float32(row) * grid.stride()
				ui.Row().Key("shelf-row/"+spec.key+"/"+strconv.Itoa(row)).Style(s.Position(s.Absolute), s.Top(top), s.Left(shelfCollectionLeft), s.Right(shelfCollectionRight), s.Height(grid.cardH), s.Gap(grid.gapX)).Children(func() {
					for i := start; i < limit; i++ {
						spec.renderCard(i, spec.itemFocus(i), region, cardWidth)
					}
				})
			}
			for row := w.first; row < w.end; row++ {
				drawRow(row)
			}
			if w.extraRow >= 0 {
				for row := max(0, w.extraRow-1); row < min(rows, w.extraRow+2); row++ {
					if row < w.first || row >= w.end {
						drawRow(row)
					}
				}
			}
		})
	})
}

func (p *PageContext) restoreShelfCollectionFocus(spec shelfCollectionSpec) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	if strings.HasPrefix(string(focus), "rail/") || focus == spec.backFocus {
		return
	}
	if focus == spec.retryFocus {
		if spec.loadErr != "" && spec.retryMore != nil {
			return
		}
		if spec.count > 0 {
			p.State.Focus = spec.itemFocus(spec.count - 1)
		} else {
			p.State.Focus = spec.backFocus
		}
		p.host.reveal = true
		p.host.syncFocusSignals(true)
		return
	}
	if strings.HasPrefix(string(focus), spec.itemPrefix) {
		for i := 0; i < spec.count; i++ {
			if spec.itemFocus(i) == focus {
				return
			}
		}
	}
	if spec.count > 0 {
		p.State.Focus = spec.itemFocus(0)
	} else {
		p.State.Focus = spec.backFocus
	}
	p.host.reveal = true
	p.host.syncFocusSignals(true)
}

func (p *PageContext) shelfCollectionRegions(spec shelfCollectionSpec, headerRegion, gridRegion, statusRegion string) {
	if spec.count > 0 {
		p.region(headerRegion, focusEdges{
			app.Down: {Focus: spec.itemFocus(0), Region: gridRegion},
		})
		gridEdges := focusEdges{
			app.Up: {Focus: spec.backFocus, Region: headerRegion},
		}
		if spec.loadErr != "" && spec.retryMore != nil {
			gridEdges[app.Down] = focusDestination{Focus: spec.retryFocus, Region: statusRegion}
			p.region(statusRegion, focusEdges{app.Up: {Region: gridRegion}})
		}
		p.region(gridRegion, gridEdges)
		return
	}
	p.region(headerRegion, nil)
}

func (p *PageContext) prepareShelfCollectionArtwork(spec shelfCollectionSpec, scrollY float32, rows int) {
	if p.host.Catalog == nil || spec.count == 0 || spec.artworkURLs == nil {
		return
	}
	grid := spec.grid
	visFirst, visEnd := visibleItemRange(scrollY-shelfCollectionGridTop, p.Height, grid.stride(), rows, 0)
	overFirst, overEnd := visibleItemRange(scrollY-shelfCollectionGridTop, p.Height, grid.stride(), rows, 1)
	urls := make([]string, 0, (overEnd-overFirst)*grid.cols*2)
	seen := make(map[string]struct{}, (overEnd-overFirst)*grid.cols*2)
	add := func(u string) {
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		urls = append(urls, u)
	}
	collectRange := func(first, end int, secondary bool) {
		for row := first; row < end; row++ {
			for col := 0; col < grid.cols; col++ {
				idx := row*grid.cols + col
				if idx >= spec.count {
					break
				}
				list := spec.artworkURLs(idx)
				if !secondary {
					if len(list) > 0 {
						add(list[0])
					}
				} else if len(list) > 1 {
					for _, u := range list[1:] {
						add(u)
					}
				}
			}
		}
	}
	collectRange(visFirst, visEnd, false)
	collectRange(visFirst, visEnd, true)
	collectRange(overFirst, overEnd, false)
	collectRange(overFirst, overEnd, true)
	p.host.Catalog.PrepareArtwork(urls)
}
