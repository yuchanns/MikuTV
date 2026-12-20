package tvui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	seriesIndexBackFocus  app.FocusID = "series-index/back"
	seriesIndexResetFocus app.FocusID = "series-index/reset"
	seriesIndexEmptyReset app.FocusID = "series-index/empty-reset"
	seriesIndexRetryFocus app.FocusID = "series-index/retry"
	seriesIndexMoreRetry  app.FocusID = "series-index/more-retry"

	seriesIndexHeaderRegion  = "series-index/header"
	seriesIndexFiltersRegion = "series-index/filters"
	seriesIndexGridRegion    = "series-index/grid"
	seriesIndexStatusRegion  = "series-index/status"

	seriesIndexCols      = 4
	seriesIndexGapX      = 30
	seriesIndexGapY      = 35
	seriesIndexCoverH    = 218
	seriesIndexCardH     = 294
	seriesIndexRowStride = seriesIndexCardH + seriesIndexGapY
	seriesIndexGridTop   = 515
)

func seriesIndexFilterFocus(key string) app.FocusID {
	return app.FocusID("series-index/filter/" + url.PathEscape(key))
}

func seriesIndexCardFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("series-index/card/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func seriesFilterOptionFocus(index int) app.FocusID {
	return app.FocusID("series-filter-opt/" + strconv.Itoa(index))
}

func syncSeriesIndex(v *View) {
	if v.Series != nil {
		v.Series.EnsureIndex()
	}
}

func (v *View) backFromSeriesIndex() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	if scroll.Y() > 0 {
		scroll.ScrollTo(0, 0, homeReturnScroll)
		if v.State.Focus != seriesIndexBackFocus {
			v.moveFocus(seriesIndexBackFocus, app.Up, false)
		}
		return true
	}
	return false
}

type seriesIndexPage struct{}

func (seriesIndexPage) Render(p *PageContext) {
	v := p.host
	type seriesIndexKey struct {
		seriesRev uint64
		theme     pageThemeKey
		localeRev uint64
	}
	ui.DynamicOn(func() seriesIndexKey {
		return seriesIndexKey{
			seriesRev: v.seriesSig.Get(),
			theme:     p.pageTheme(),
			localeRev: v.localeSig.Get().rev,
		}
	}, func(seriesIndexKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderSeriesIndex()
	})
}

func (p *PageContext) renderSeriesIndex() {
	catalog := p.host.Series
	if catalog == nil {
		return
	}
	snap := catalog.Index()
	p.restoreSeriesIndexFocus(snap)
	p.seriesIndexRegions(snap)

	text, colors := p.Assets.Text, p.Theme.Colors
	rows := (len(snap.Items) + seriesIndexCols - 1) / seriesIndexCols
	scroll := p.scroll()

	ui.Column().Key("series-index-page").Style(s.Width(s.Fill), s.Padding(seriesHeaderHeight, 0, screenBottomInset, 0), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.seriesSubpageHeading(seriesIndexBackFocus, seriesIndexHeaderRegion, text.Series.Index, text.Series.IndexNote)
		p.seriesIndexFilterBar(snap)
		ui.Row().Style(s.Width(s.Fill), s.Padding(42, 83, 25, 103), s.Gap(20), s.Align(s.Center)).Children(func() {
			ui.Text(text.Series.Results).Style(s.FontSize(26), s.FontWeight(500))
			if snap.Loaded {
				ui.Textf(text.Series.WorksCount, snap.DisplayTotal()).Style(s.FontSize(18), s.TextColor(paint(colors.Text.Muted)), s.Y(2))
			}
		})
		switch {
		case snap.Phase == app.CatalogIdle || (snap.Phase == app.CatalogLoading && len(snap.Items) == 0):
			p.seriesStateBlock("search", text.Series.Loading, "", "", "", "", seriesIndexStatusRegion, nil)
			return
		case snap.Phase == app.CatalogFailed && len(snap.Items) == 0:
			p.seriesStateBlock("search", text.Series.LoadFailed, p.requestError(snap.Error), text.Retry, "refresh", seriesIndexRetryFocus, seriesIndexStatusRegion, func() {
				catalog.RetryIndex()
			})
			return
		case snap.Phase == app.CatalogCanceled && len(snap.Items) == 0:
			p.seriesStateBlock("search", text.CanceledTitle, "", text.Retry, "refresh", seriesIndexRetryFocus, seriesIndexStatusRegion, func() {
				catalog.RetryIndex()
			})
			return
		case len(snap.Items) == 0:
			p.seriesStateBlock("search", text.Series.NoFilterResults, text.Series.NoFilterNote,
				text.Series.Reset, "refresh", seriesIndexEmptyReset, seriesIndexStatusRegion, func() {
					catalog.ResetIndexFilters()
				})
			return
		}
		p.seriesIndexGrid(snap, scroll, rows, catalog)
		if snap.Appending && snap.Phase == app.CatalogLoading {
			ui.Row().Style(s.Width(s.Fill), s.Padding(20, 83, 12, 103), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(text.LoadingTitle).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Muted)))
			})
		} else if snap.Appending && snap.Phase == app.CatalogFailed {
			ui.Row().Style(s.Width(s.Fill), s.Padding(20, 83, 12, 103), s.Gap(18), s.Align(s.Center)).Children(func() {
				ui.Text(text.Series.MoreFailed).Style(s.FontSize(20), s.TextColor(paint(colors.Status.Error.Foreground)))
				p.button(text.Retry, seriesIndexMoreRetry, seriesIndexStatusRegion, func() {
					catalog.RetryIndex()
				})
			})
		}
	})
}

func (p *PageContext) seriesSubpageHeading(backFocus app.FocusID, region, title, note string) {
	colors := p.Theme.Colors
	ui.Column().Style(s.Width(s.Fill), s.Padding(37, 83, 0, 103)).Children(func() {
		backBtn := ui.Button("").Key(string(backFocus)).Label(p.sourceSearchSeriesLabel()).
			Style(
				s.Height(40), s.Padding(0, 10), s.Radius(8), s.BorderWidth(0), s.BorderColor(s.Transparent), s.AlignSelf(s.Start),
				s.Dynamic(func() s.Attr {
					if p.isFocused(backFocus) {
						return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(paint(colors.Text.Secondary)))
				}),
				ui.Animate(&focusColorTransition),
			).
			OnClick(func() { p.dispatch(func() { p.State.Back() }) })
		p.bind(backBtn, backFocus, region)
		backBtn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("back")).Style(s.Width(20), s.Height(20))
				ui.Text(p.sourceSearchSeriesLabel()).Style(s.FontSize(19))
			})
		})
		ui.Text(title).Style(s.Margin(14, 0, 16, 0), s.FontSize(51), s.FontWeight(550), s.LetterSpacing(1))
		ui.Text(note).Style(s.FontSize(22), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Muted)))
	})
}

func (p *PageContext) seriesIndexFilterBar(snap app.SeriesIndexSnapshot) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Series
	ui.Row().Key("series-index-filters").Style(s.Width(s.Fill), s.Padding(37, 83, 0, 103), s.Gap(14), s.Align(s.Center)).Children(func() {
		for _, group := range snap.FilterGroups {
			activeLabel := seriesActiveFilterLabel(group, snap.Filters[group.Key])
			label := group.Label + " \u00b7 " + activeLabel
			id := seriesIndexFilterFocus(group.Key)
			baseBg, baseFg, baseBorder := d.subtleFill, paint(colors.Text.Secondary), paint(colors.Border.Subtle)
			if snap.Filters[group.Key] != "" {
				baseBg = withAlpha(colors.Accent.Primary, 0x18)
				baseFg = paint(colors.Accent.Soft)
				baseBorder = withAlpha(colors.Accent.Primary, 0x55)
			}
			groupKey := group.Key
			btn := ui.Button("").Key(string(id)).Label(label).Style(
				s.Height(51), s.Padding(0, 19), s.Radius(25), s.BorderWidth(1), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if p.isFocused(id) {
						return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)), s.BorderColor(s.Transparent))
					}
					return s.Of(s.Background(baseBg), s.TextColor(baseFg), s.BorderColor(baseBorder))
				}),
				ui.Animate(&focusColorTransition),
			).
				OnClick(func() {
					p.dispatch(func() {
						p.openSeriesFilterModal(groupKey)
					})
				})
			p.bind(btn, id, seriesIndexFiltersRegion)
			btn.Children(func() {
				ui.Row().Style(s.Gap(11), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(19), s.SingleLine(true))
					ui.Icon(p.Assets.Icon("down")).Style(s.Width(18), s.Height(18))
				})
			})
		}
		resetBtn := ui.Button("").Key(string(seriesIndexResetFocus)).Label(text.Reset).
			Style(
				s.Height(46), s.Padding(0, 14), s.Margin(0, 0, 0, 12), s.Radius(10),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if p.isFocused(seriesIndexResetFocus) {
						return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(paint(colors.Text.Secondary)))
				}),
				ui.Animate(&focusColorTransition),
			).
			OnClick(func() {
				p.dispatch(func() {
					p.host.Series.ResetIndexFilters()
				})
			})
		p.bind(resetBtn, seriesIndexResetFocus, seriesIndexFiltersRegion)
		resetBtn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("refresh")).Style(s.Width(18), s.Height(18))
				ui.Text(text.Reset).Style(s.FontSize(18), s.SingleLine(true))
			})
		})
	})
}

func seriesActiveFilterLabel(group provider.SeriesFilterGroup, value string) string {
	for _, opt := range group.Options {
		if opt.Value == value {
			return opt.Label
		}
	}
	if len(group.Options) != 0 {
		return group.Options[0].Label
	}
	return value
}

func (p *PageContext) restoreSeriesIndexFocus(snap app.SeriesIndexSnapshot) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	fallback := seriesIndexBackFocus
	if len(snap.FilterGroups) != 0 {
		fallback = seriesIndexFilterFocus(snap.FilterGroups[0].Key)
	}
	if (focus == seriesIndexRetryFocus && snap.Phase != app.CatalogFailed && snap.Phase != app.CatalogCanceled) ||
		(focus == seriesIndexEmptyReset && len(snap.Items) != 0) {
		p.State.Focus = fallback
		p.host.reveal = true
		return
	}
	if strings.HasPrefix(string(focus), "series-index/card/") {
		for _, entry := range snap.Items {
			if seriesIndexCardFocus(entry.Item.Ref) == focus {
				return
			}
		}
		if len(snap.Items) != 0 {
			p.State.Focus = seriesIndexCardFocus(snap.Items[0].Item.Ref)
		} else {
			p.State.Focus = fallback
		}
		p.host.reveal = true
	}
}

func (p *PageContext) seriesIndexRegions(snap app.SeriesIndexSnapshot) {
	hasFilters := len(snap.FilterGroups) != 0
	hasGrid := len(snap.Items) != 0
	belowHeader := focusDestination{Region: seriesIndexStatusRegion}
	if hasFilters {
		belowHeader = focusDestination{Focus: seriesIndexFilterFocus(snap.FilterGroups[0].Key), Region: seriesIndexFiltersRegion}
	} else if hasGrid {
		belowHeader = focusDestination{Focus: seriesIndexCardFocus(snap.Items[0].Item.Ref), Region: seriesIndexGridRegion}
	}
	p.region(seriesIndexHeaderRegion, focusEdges{app.Down: belowHeader})
	belowFilters := focusDestination{Region: seriesIndexStatusRegion}
	if hasGrid {
		belowFilters = focusDestination{Focus: seriesIndexCardFocus(snap.Items[0].Item.Ref), Region: seriesIndexGridRegion}
	}
	if hasFilters {
		p.region(seriesIndexFiltersRegion, focusEdges{
			app.Up:   {Focus: seriesIndexBackFocus, Region: seriesIndexHeaderRegion},
			app.Down: belowFilters,
		})
	}
	aboveGrid := focusDestination{Focus: seriesIndexBackFocus, Region: seriesIndexHeaderRegion}
	if hasFilters {
		aboveGrid = focusDestination{Region: seriesIndexFiltersRegion}
	}
	if hasGrid {
		p.region(seriesIndexGridRegion, focusEdges{
			app.Up:   aboveGrid,
			app.Down: {Region: seriesIndexStatusRegion},
		})
		p.region(seriesIndexStatusRegion, focusEdges{app.Up: {Region: seriesIndexGridRegion}})
	} else {
		p.region(seriesIndexStatusRegion, focusEdges{app.Up: aboveGrid})
	}
}

func (p *PageContext) prepareSeriesIndexArtwork(snap app.SeriesIndexSnapshot, scrollY float32) {
	if p.host.Catalog == nil || len(snap.Items) == 0 {
		return
	}
	rows := (len(snap.Items) + seriesIndexCols - 1) / seriesIndexCols
	first, end := visibleItemRange(scrollY-seriesIndexGridTop, p.Height, seriesIndexRowStride, rows, 1)
	urls := make([]string, 0, (end-first)*seriesIndexCols)
	for row := first; row < end; row++ {
		for col := 0; col < seriesIndexCols; col++ {
			idx := row*seriesIndexCols + col
			if idx >= len(snap.Items) {
				break
			}
			if u := snap.Items[idx].Item.CoverURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	p.host.Catalog.PrepareArtwork(urls)
}

func (p *PageContext) seriesIndexGrid(snap app.SeriesIndexSnapshot, scroll *ui.ScrollState, rows int, catalog *app.SeriesCatalog) {
	total := len(snap.Items)
	cardWidth := (p.Width - 103 - 83 - float32(seriesIndexCols-1)*seriesIndexGapX) / seriesIndexCols
	gridHeight := float32(rows)*seriesIndexRowStride - seriesIndexGapY

	type indexWindowKey struct {
		first      int
		end        int
		focusedRow int
	}
	windowMemo := ui.NewMemo(func() indexWindowKey {
		scrollY := scroll.Y()
		first, end := visibleItemRange(scrollY-seriesIndexGridTop, p.Height, seriesIndexRowStride, rows, 1)
		focusedRow := -1
		focus := p.host.focusSig.Get()
		for i, entry := range snap.Items {
			if focus == seriesIndexCardFocus(entry.Item.Ref) {
				focusedRow = i / seriesIndexCols
				break
			}
		}
		return indexWindowKey{first: first, end: end, focusedRow: focusedRow}
	})
	ui.Watch(windowMemo.Get, func(k indexWindowKey, _ indexWindowKey) {
		scrollY := ui.Untrack(scroll.Y)
		p.prepareSeriesIndexArtwork(snap, scrollY)
		if p.active && snap.CanLoadMore() && rows > 0 && k.end >= rows-1 {
			catalog.LoadMoreIndex()
		}
	})

	ui.Box().Key("series-index-grid").Style(s.Width(s.Fill), s.Height(max(gridHeight, 0))).Children(func() {
		virtualFor(func() []int {
			k := windowMemo.Get()
			return virtualWindowIndices(k.first, k.end, k.focusedRow, 1, rows)
		}, func(row int) {
			start := row * seriesIndexCols
			limit := min(start+seriesIndexCols, total)
			top := float32(row) * seriesIndexRowStride
			ui.Row().Key("series-index-row/"+strconv.Itoa(row)).Style(s.Position(s.Absolute), s.Top(top), s.Left(103), s.Right(83), s.Height(seriesIndexCardH), s.Gap(seriesIndexGapX)).Children(func() {
				for i := start; i < limit; i++ {
					entry := snap.Items[i]
					p.seriesCard(seriesIndexCardFocus(entry.Item.Ref), seriesIndexGridRegion, entry,
						cardWidth, seriesIndexCoverH, seriesIndexCardH, 21, 15)
				}
			})
		})
	})
}

func (p *PageContext) openSeriesFilterModal(key string) {
	if p.host.Series == nil {
		return
	}
	p.host.series.filterKey = key
	p.host.series.filterScroll = ui.NewScrollState()
	snap := p.host.Series.Index()
	selectedIdx := 0
	for _, group := range snap.FilterGroups {
		if group.Key != key {
			continue
		}
		cur := snap.Filters[key]
		for i, opt := range group.Options {
			if opt.Value == cur {
				selectedIdx = i
				break
			}
		}
		break
	}
	if p.State.Push(app.Route{Page: app.SeriesIndexFilter}) {
		p.State.Focus = seriesFilterOptionFocus(selectedIdx)
		p.host.reveal = true
	}
}

type seriesIndexFilterPage struct{}

func (seriesIndexFilterPage) Render(p *PageContext) {
	v := p.host
	type seriesFilterKey struct {
		seriesRev uint64
		theme     pageThemeKey
		localeRev uint64
	}
	ui.DynamicOn(func() seriesFilterKey {
		return seriesFilterKey{
			seriesRev: v.seriesSig.Get(),
			theme:     p.pageTheme(),
			localeRev: v.localeSig.Get().rev,
		}
	}, func(seriesFilterKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderSeriesIndexFilter()
	})
}

func (p *PageContext) renderSeriesIndexFilter() {
	catalog := p.host.Series
	if catalog == nil {
		return
	}
	snap := catalog.Index()
	var group provider.SeriesFilterGroup
	found := false
	for _, g := range snap.FilterGroups {
		if g.Key == p.host.series.filterKey {
			group = g
			found = true
			break
		}
	}
	const region = "series-index-filter-modal"
	p.region(region, nil)
	if !found || len(group.Options) == 0 {
		p.button(p.Assets.Text.Close, app.CloseModal, region, func() { p.State.Back() })
		return
	}
	modalText := p.Assets.Text.Modal
	curVal := snap.Filters[group.Key]
	if curVal == "" && len(group.Options) != 0 {
		curVal = group.Options[0].Value
	}
	eyebrow := "FILTER"
	if key := strings.ToUpper(strings.ReplaceAll(group.Key, "_", " ")); key != "" {
		eyebrow = "FILTER \u00b7 " + key
	}
	meta := fmt.Sprintf(modalText.CurrentPrefix, seriesActiveFilterLabel(group, curVal))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.drawerHeader(eyebrow, group.Label, meta, p.Assets.Text.Series.IndexNote)
		ui.List(group.Options, func(opt provider.SeriesFilterOption) string { return opt.Value }, func(opt provider.SeriesFilterOption, row ui.ListRow) {
			idx := ui.Untrack(row.Index)
			val := opt.Value
			p.drawerOptionRow(seriesFilterOptionFocus(idx), region, opt.Label, "", opt.Value == curVal, func() {
				p.State.Back()
				catalog.SetIndexFilter(group.Key, val)
			})
		}).Keep(func() []int {
			focus := p.host.focusSig.Get()
			if raw, ok := strings.CutPrefix(string(focus), "series-filter-opt/"); ok {
				if idx, err := strconv.Atoi(raw); err == nil && idx >= 0 && idx < len(group.Options) {
					return []int{idx}
				}
			}
			return nil
		}).TrackScroll(p.host.series.filterScrollState()).Key("series-filter-options").Style(s.Width(s.Fill), s.Grow(1), s.Padding(0, 0, 12, 0))
		p.drawerFooter(modalText.HintSelect, modalText.HintApply)
	})
}
