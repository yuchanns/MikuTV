package tvui

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type seriesAllKind string

const (
	seriesAllPicks   seriesAllKind = "picks"
	seriesAllTracked seriesAllKind = "tracked"
)

const (
	seriesToolIndexFocus    app.FocusID = "series/tool/index"
	seriesToolCalendarFocus app.FocusID = "series/tool/calendar"
	seriesHeroPlayFocus     app.FocusID = "series/hero/play"
	seriesHeroDetailFocus   app.FocusID = "series/hero/detail"
	seriesHeroTrackFocus    app.FocusID = "series/hero/track"
	seriesPicksAllFocus     app.FocusID = "series/all/picks"
	seriesTrackedAllFocus   app.FocusID = "series/all/tracked"
	seriesRetryFocus        app.FocusID = "series/retry"
	seriesAllBackFocus      app.FocusID = "series-all/back"
	seriesAllRetryFocus     app.FocusID = "series-all/retry"

	seriesHeaderRegion  = "series/header"
	seriesToolsRegion   = "series/tools"
	seriesHeroRegion    = "series/hero"
	seriesPicksRegion   = "series/picks"
	seriesTrackedRegion = "series/tracked"
	seriesStatusRegion  = "series/status"

	seriesHeaderHeight   float32 = 102
	seriesHeroHeight     float32 = 440
	seriesArtHeight      float32 = 780
	seriesPosterWidth    float32 = 245
	seriesPosterCoverH   float32 = 290
	seriesPosterHeight   float32 = 372
	seriesPosterGap      float32 = 27
	seriesPosterStride   float32 = seriesPosterWidth + seriesPosterGap
	seriesShelfHeaderH   float32 = 40
	seriesShelfHeaderGap float32 = 25
)

type seriesViewState struct {
	picksScroll   *ui.ScrollState
	trackedScroll *ui.ScrollState
	featuredRef   provider.MediaRef
	allSection    seriesAllKind
	filterKey     string
	filterScroll  *ui.ScrollState
	trackPending  context.CancelFunc
	signInAction  func()
	feedback      videoDetailFeedback
}

func (s *seriesViewState) picksScrollState() *ui.ScrollState {
	if s.picksScroll == nil {
		s.picksScroll = ui.NewScrollState()
	}
	return s.picksScroll
}

func (s *seriesViewState) trackedScrollState() *ui.ScrollState {
	if s.trackedScroll == nil {
		s.trackedScroll = ui.NewScrollState()
	}
	return s.trackedScroll
}

func (s *seriesViewState) filterScrollState() *ui.ScrollState {
	if s.filterScroll == nil {
		s.filterScroll = ui.NewScrollState()
	}
	return s.filterScroll
}

func seriesGenreFocus(value string) app.FocusID {
	if value == "" {
		return app.ContentAction
	}
	return app.FocusID("series/genre/" + url.PathEscape(value))
}

func seriesCardFocus(shelf string, ref provider.MediaRef) app.FocusID {
	return app.FocusID("series/" + shelf + "/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func seriesAllItemFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("series-all/item/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func syncSeriesHub(v *View) {
	if v.Series != nil {
		v.Series.EnsureHub()
	}
}

func (v *View) selectSeriesGenre(genre string) {
	if v.Series == nil {
		return
	}
	v.series.picksScroll = ui.NewScrollState()
	v.setCatalogFocus(v.activeScroll, seriesGenreFocus(genre), true)
	v.series.featuredRef = provider.MediaRef{}
	v.Series.SelectGenre(genre)
	v.Notify()
}

func (v *View) backFromSeries() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	genre := ""
	if v.Series != nil {
		genre = v.Series.Hub().Genre
	}
	tab := seriesGenreFocus(genre)
	if target := v.focus.item(tab); target == nil || target.group != seriesHeaderRegion {
		return false
	}
	onTab := v.State.Focus == tab
	if onTab && scroll.Y() == 0 {
		return false
	}
	if scroll.Y() > 0 && (!onTab || !scroll.Scrolling()) {
		scroll.ScrollTo(0, 0, homeReturnScroll)
	}
	if !onTab {
		v.moveFocus(tab, app.Up, false)
	}
	return true
}

type seriesPage struct{}

func (seriesPage) Render(p *PageContext) {
	if p.Location.Page != app.Series {
		p.Outlet()
		return
	}
	v := p.host
	type seriesPageKey struct {
		seriesRev  uint64
		entryID    string
		entriesRev uint64
		colors     uiColors
		localeRev  uint64
	}
	ui.DynamicOn(func() seriesPageKey {
		return seriesPageKey{
			seriesRev:  v.seriesSig.Get(),
			entryID:    v.entrySig.Get(),
			entriesRev: v.entriesSig.Get(),
			colors:     p.colors(),
			localeRev:  v.localeSig.Get().rev,
		}
	}, func(seriesPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderSeriesHub()
	})
}

func (p *PageContext) renderSeriesHub() {
	catalog := p.host.Series
	entry, _ := p.State.Current()
	if catalog == nil || !entry.Capabilities.Has(provider.BrowseSeries) {
		p.renderUnavailableContent()
		return
	}
	snap := catalog.Hub()
	p.restoreSeriesHubFocus(snap)
	featured := p.seriesFeaturedEntry(snap)
	p.prepareSeriesHubArtwork(snap, featured)
	p.seriesHubRegions(snap, featured != nil)

	featuredRef := ui.NewMemo(func() provider.MediaRef {
		focus := p.host.focusSig.Get()
		entry := p.seriesFeaturedEntryFor(focus, snap)
		if entry == nil {
			return provider.MediaRef{}
		}
		return entry.Item.Ref
	})
	ui.Watch(featuredRef.Get, func(_, _ provider.MediaRef) {
		p.prepareSeriesHubArtwork(snap, p.seriesFeaturedEntryFor(p.host.focusSig.Peek(), snap))
	})

	ui.Box().Key("series-page").Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		ui.Show(func() bool {
			return featuredRef.Get().ID != "" && p.scroll().Y() < seriesArtHeight
		}, func() {
			ui.DynamicOn(featuredRef.Get, func(_ provider.MediaRef) {
				if cur := p.seriesFeaturedEntryFor(p.host.focusSig.Peek(), snap); cur != nil {
					p.seriesBackdrop(*cur)
				}
			})
		})
		ui.Column().Key("series-content").Style(s.Width(s.Fill), s.Padding(0, 0, screenBottomInset, 0), s.ZIndex(1)).Children(func() {
			p.seriesHeader(snap)
			switch {
			case snap.Phase == app.CatalogIdle || (snap.Phase == app.CatalogLoading && !snap.Loaded):
				p.seriesStateBlock("series", p.Assets.Text.Series.Loading, "", "", "", "", seriesStatusRegion, nil)
				return
			case snap.Phase == app.CatalogFailed && !snap.Loaded:
				p.seriesStateBlock("series", p.Assets.Text.Series.LoadFailed, p.requestError(snap.Error), p.Assets.Text.Retry, "refresh", seriesRetryFocus, seriesStatusRegion, func() {
					catalog.RetryHub()
				})
				return
			case snap.Phase == app.CatalogCanceled && !snap.Loaded:
				p.seriesStateBlock("series", p.Assets.Text.CanceledTitle, "", p.Assets.Text.Retry, "refresh", seriesRetryFocus, seriesStatusRegion, func() {
					catalog.RetryHub()
				})
				return
			}
			ui.DynamicOn(featuredRef.Get, func(_ provider.MediaRef) {
				if cur := p.seriesFeaturedEntryFor(p.host.focusSig.Peek(), snap); cur != nil {
					p.seriesHero(*cur)
				}
			})
			p.seriesPosterShelf("picks", p.Assets.Text.Series.PicksTitle, p.Assets.Text.Series.PicksNote,
				snap.Items, p.host.series.picksScrollState(), seriesPicksAllFocus, seriesPicksRegion,
				snap.CanLoadMore(), catalog.LoadMoreHub, func() { p.openSeriesAll(seriesAllPicks) })
			if len(snap.Tracked) != 0 {
				p.seriesPosterShelf("tracked", p.Assets.Text.Series.TrackedTitle, p.Assets.Text.Series.TrackedNote,
					snap.Tracked, p.host.series.trackedScrollState(), seriesTrackedAllFocus, seriesTrackedRegion,
					false, nil, func() { p.openSeriesAll(seriesAllTracked) })
			}
		})
	})
}

func (p *PageContext) restoreSeriesHubFocus(snap app.SeriesHubSnapshot) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	tab := seriesGenreFocus(snap.Genre)
	if focus == seriesRetryFocus && snap.Phase != app.CatalogFailed && snap.Phase != app.CatalogCanceled {
		p.State.Focus = tab
		p.host.reveal = true
		return
	}
	if strings.HasPrefix(string(focus), "series/picks/") {
		for _, entry := range snap.Items {
			if seriesCardFocus("picks", entry.Item.Ref) == focus {
				return
			}
		}
		if len(snap.Items) != 0 {
			p.State.Focus = seriesCardFocus("picks", snap.Items[0].Item.Ref)
		} else {
			p.State.Focus = tab
		}
		p.host.reveal = true
		return
	}
	if strings.HasPrefix(string(focus), "series/tracked/") {
		for _, entry := range snap.Tracked {
			if seriesCardFocus("tracked", entry.Item.Ref) == focus {
				return
			}
		}
		p.State.Focus = tab
		p.host.reveal = true
	}
}

func (p *PageContext) seriesHubRegions(snap app.SeriesHubSnapshot, hasHero bool) {
	tab := seriesGenreFocus(snap.Genre)
	hasTools := snap.Loaded && (snap.SupportsIndex || snap.SupportsCalendar)
	headerEdges := focusEdges{}
	if hasTools {
		toolTarget := seriesToolIndexFocus
		if !snap.SupportsIndex {
			toolTarget = seriesToolCalendarFocus
		}
		headerEdges[app.Right] = focusDestination{Focus: toolTarget, Region: seriesToolsRegion}
	}
	hasStatus := snap.Phase == app.CatalogIdle ||
		(snap.Phase == app.CatalogLoading && !snap.Loaded) ||
		(snap.Phase == app.CatalogFailed && !snap.Loaded) ||
		(snap.Phase == app.CatalogCanceled && !snap.Loaded)
	if hasStatus {
		headerEdges[app.Down] = focusDestination{Region: seriesStatusRegion}
		p.region(seriesHeaderRegion, headerEdges)
		if hasTools {
			p.region(seriesToolsRegion, focusEdges{app.Left: {Focus: tab, Region: seriesHeaderRegion}, app.Down: {Region: seriesStatusRegion}})
		}
		p.region(seriesStatusRegion, focusEdges{app.Up: {Focus: tab, Region: seriesHeaderRegion}})
		return
	}

	visibleSeriesCard := func(shelf string, items []provider.SeriesEntry, scrollX float32) app.FocusID {
		if len(items) == 0 {
			return ""
		}
		first, _ := visibleItemRange(scrollX-4, p.Width-103, seriesPosterStride, len(items), 0)
		if first >= len(items) {
			first = len(items) - 1
		}
		return seriesCardFocus(shelf, items[first].Item.Ref)
	}

	picksDest := focusDestination{
		Region: seriesPicksRegion,
		Resolve: func() app.FocusID {
			return visibleSeriesCard("picks", snap.Items, p.host.series.picksScrollState().X())
		},
	}
	belowHeader := picksDest
	if hasHero {
		belowHeader = focusDestination{Focus: seriesHeroPlayFocus, Region: seriesHeroRegion}
	}
	headerEdges[app.Down] = belowHeader
	p.region(seriesHeaderRegion, headerEdges)
	if hasTools {
		p.region(seriesToolsRegion, focusEdges{
			app.Left: {Focus: tab, Region: seriesHeaderRegion},
			app.Down: belowHeader,
		})
	}
	if hasHero {
		p.region(seriesHeroRegion, focusEdges{
			app.Up:   {Focus: tab, Region: seriesHeaderRegion},
			app.Down: picksDest,
		})
	}
	abovePicks := focusDestination{Focus: tab, Region: seriesHeaderRegion}
	if hasHero {
		abovePicks = focusDestination{Focus: seriesHeroPlayFocus, Region: seriesHeroRegion}
	}
	picksEdges := focusEdges{app.Up: abovePicks}
	if len(snap.Tracked) != 0 {
		trackedDest := focusDestination{
			Region: seriesTrackedRegion,
			Resolve: func() app.FocusID {
				return visibleSeriesCard("tracked", snap.Tracked, p.host.series.trackedScrollState().X())
			},
		}
		picksEdges[app.Down] = trackedDest
		p.region(seriesTrackedRegion, focusEdges{app.Up: picksDest})
	}
	p.region(seriesPicksRegion, picksEdges)
}

func (p *PageContext) seriesFeaturedEntry(snap app.SeriesHubSnapshot) *provider.SeriesEntry {
	return p.seriesFeaturedEntryFor(p.State.Focus, snap)
}

func (p *PageContext) seriesFeaturedEntryFor(focus app.FocusID, snap app.SeriesHubSnapshot) *provider.SeriesEntry {
	find := func(ref provider.MediaRef) *provider.SeriesEntry {
		if ref.ID == "" {
			return nil
		}
		if snap.Hero != nil && snap.Hero.Item.Ref == ref {
			copyEntry := *snap.Hero
			return &copyEntry
		}
		for i := range snap.Items {
			if snap.Items[i].Item.Ref == ref {
				copyEntry := snap.Items[i]
				return &copyEntry
			}
		}
		for i := range snap.Tracked {
			if snap.Tracked[i].Item.Ref == ref {
				copyEntry := snap.Tracked[i]
				return &copyEntry
			}
		}
		return nil
	}
	if strings.HasPrefix(string(focus), "series/picks/") {
		for i := range snap.Items {
			if seriesCardFocus("picks", snap.Items[i].Item.Ref) == focus {
				p.host.series.featuredRef = snap.Items[i].Item.Ref
				if snap.Hero != nil && snap.Hero.Item.Ref == snap.Items[i].Item.Ref {
					copyEntry := *snap.Hero
					return &copyEntry
				}
				copyEntry := snap.Items[i]
				return &copyEntry
			}
		}
	}
	if strings.HasPrefix(string(focus), "series/tracked/") {
		for i := range snap.Tracked {
			if seriesCardFocus("tracked", snap.Tracked[i].Item.Ref) == focus {
				p.host.series.featuredRef = snap.Tracked[i].Item.Ref
				if snap.Hero != nil && snap.Hero.Item.Ref == snap.Tracked[i].Item.Ref {
					copyEntry := *snap.Hero
					return &copyEntry
				}
				copyEntry := snap.Tracked[i]
				return &copyEntry
			}
		}
	}
	if entry := find(p.host.series.featuredRef); entry != nil {
		return entry
	}
	if snap.Hero != nil {
		copyEntry := *snap.Hero
		return &copyEntry
	}
	if len(snap.Items) != 0 {
		copyEntry := snap.Items[0]
		return &copyEntry
	}
	return nil
}

func (p *PageContext) prepareSeriesHubArtwork(snap app.SeriesHubSnapshot, featured *provider.SeriesEntry) {
	if p.host.Catalog == nil {
		return
	}
	backdrops := make([]string, 0, 6)
	addBackdrop := func(entry *provider.SeriesEntry) {
		if entry == nil {
			return
		}
		if entry.Item.BackdropURL != "" {
			backdrops = append(backdrops, entry.Item.BackdropURL)
		} else if entry.Item.CoverURL != "" {
			backdrops = append(backdrops, entry.Item.CoverURL)
		}
	}
	addBackdrop(featured)
	if snap.Hero != nil && (featured == nil || snap.Hero.Item.Ref != featured.Item.Ref) {
		addBackdrop(snap.Hero)
	}
	addNeighbors := func(items []provider.SeriesEntry) {
		if featured == nil {
			return
		}
		for i := range items {
			if items[i].Item.Ref == featured.Item.Ref {
				if i+1 < len(items) {
					addBackdrop(&items[i+1])
				}
				if i > 0 {
					addBackdrop(&items[i-1])
				}
				return
			}
		}
	}
	addNeighbors(snap.Items)
	addNeighbors(snap.Tracked)
	if len(backdrops) != 0 {
		p.host.Catalog.PrepareBackdrops(backdrops)
	}
	urls := make([]string, 0, 24)
	if featured != nil && featured.Item.CoverURL != "" {
		urls = append(urls, featured.Item.CoverURL)
	}
	if snap.Hero != nil && snap.Hero.Item.CoverURL != "" {
		urls = append(urls, snap.Hero.Item.CoverURL)
	}
	viewport := p.Width - 103
	if len(snap.Items) != 0 {
		first, end := visibleItemRange(ui.Untrack(p.host.series.picksScrollState().X), viewport, seriesPosterStride, len(snap.Items), 2)
		for i := first; i < end; i++ {
			if u := snap.Items[i].Item.CoverURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	if len(snap.Tracked) != 0 {
		first, end := visibleItemRange(ui.Untrack(p.host.series.trackedScrollState().X), viewport, seriesPosterStride, len(snap.Tracked), 2)
		for i := first; i < end; i++ {
			if u := snap.Tracked[i].Item.CoverURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	p.host.Catalog.PrepareArtwork(urls)
}

func (p *PageContext) seriesBackdrop(hero provider.SeriesEntry) {
	canvas := p.Theme.Colors.Surface.Canvas
	backdropLoc := hero.Item.BackdropURL
	if backdropLoc == "" {
		backdropLoc = hero.Item.CoverURL
	}
	artMemo := ui.NewMemo(func() ui.ImageSource {
		p.host.artworkSig.Get()
		if backdropLoc != "" {
			if img := p.catalogBitmap(catalogImageKey{location: backdropLoc, backdrop: true}); img != nil {
				return img
			}
		}
		if hero.Item.CoverURL != "" {
			if img := p.catalogCover(hero.Item.CoverURL); img != nil {
				return img
			}
		}
		return nil
	})
	ui.Box().Key("series-backdrop").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(seriesArtHeight), s.Overflow(s.Clip)).Children(func() {
		ui.Show(func() bool { return artMemo.Get() != nil }, func() {
			ui.Image(artMemo).Fit(ui.Cover).ObjectPosition(0.6, 0.4).Key("series-backdrop-img").Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.88))
		})
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: paint(canvas), At: 0},
				{Color: withAlpha(canvas, 0xdd), At: 0.28},
				{Color: withAlpha(canvas, 0x22), At: 0.70},
			},
		}))
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 0,
			Stops: []ui.GradientStop{
				{Color: paint(canvas), At: 0},
				{Color: withAlpha(canvas, 0xee), At: 0.12},
				{Color: s.Transparent, At: 0.65},
			},
		}))
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: withAlpha(canvas, 0x80), At: 0},
				{Color: s.Transparent, At: 0.24},
			},
		}))
	})
}

func seriesGenreWidth(label string) float32 {
	runes := utf8.RuneCountInString(label)
	switch {
	case runes <= 2:
		return 98
	case runes == 3:
		return 123
	default:
		return 148
	}
}

func (p *PageContext) seriesHeader(snap app.SeriesHubSnapshot) {
	colors, text := p.Theme.Colors, p.Assets.Text.Series
	genres := snap.Genres
	if len(genres) == 0 {
		genres = []provider.SeriesFilterOption{{Value: "", Label: p.Assets.Text.Search.KindAll}}
	}
	ui.Box().Key("series-header").Style(s.Width(s.Fill), s.Height(seriesHeaderHeight)).Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(45), s.Left(78), s.Height(61), s.Gap(18), s.Align(s.Center)).Children(func() {
			d := p.uiColors()
			for _, genre := range genres {
				genre := genre
				id := seriesGenreFocus(genre.Value)
				selected := genre.Value == snap.Genre
				baseBg, baseInk := s.Transparent, paint(colors.Text.Muted)
				if selected {
					baseBg, baseInk = withAlpha(colors.Text.Primary, 0x12), paint(colors.Text.Primary)
				}
				w := seriesGenreWidth(genre.Label)
				val := genre.Value
				btn := ui.Button("").Key(string(id)).Label(genre.Label).Style(
					s.Width(w), s.Height(61), s.Padding(0, 0), s.Radius(30),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if p.isFocused(id) {
							bw, bc := float32(0), s.Transparent
							if !p.Theme.Dark {
								bw, bc = 1, d.focusBorder
							}
							return s.Of(s.Background(d.tabSubtleFocusFill), s.TextColor(paint(colors.Text.Primary)), s.BorderWidth(bw), s.BorderColor(bc))
						}
						return s.Of(s.Background(baseBg), s.TextColor(baseInk), s.BorderWidth(0), s.BorderColor(s.Transparent))
					}),
					ui.Animate(&focusColorTransition),
				).Role(ui.RoleTab).AccessSelected(selected).
					OnClick(func() { p.dispatch(func() { p.host.selectSeriesGenre(val) }) })
				p.bind(btn, id, seriesHeaderRegion)
				btn.Children(func() {
					ui.Text(genre.Label).Style(s.FontSize(24), s.LetterSpacing(1))
					ui.Box().Style(
						s.Position(s.Absolute), s.Bottom(2), s.Left((w-15)/2), s.Radius(2), s.Width(15), s.Height(3),
						s.Background(func() s.Color {
							if selected || p.isFocused(id) {
								return paint(colors.Accent.Primary)
							}
							return s.Transparent
						}),
					)
				})
			}
		})
		showIndex := snap.Loaded && snap.SupportsIndex
		showCalendar := snap.Loaded && snap.SupportsCalendar
		if showIndex || showCalendar {
			ui.Row().Style(s.Position(s.Absolute), s.Top(51), s.Right(69), s.Height(44), s.Gap(6), s.Align(s.Center)).Children(func() {
				if showIndex {
					p.seriesToolButton(text.Index, "search", seriesToolIndexFocus, func() {
						p.State.Push(app.Route{Page: app.SeriesIndex})
					})
				}
				if showCalendar {
					p.seriesToolButton(text.Calendar, "history", seriesToolCalendarFocus, func() {
						p.State.Push(app.Route{Page: app.SeriesCalendar})
					})
				}
			})
		}
	})
}

func (p *PageContext) seriesToolButton(label, icon string, id app.FocusID, action func()) {
	colors := p.Theme.Colors
	btn := ui.Button("").Key(string(id)).Label(label).Style(
		s.Height(44), s.Padding(0, 14), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Align(s.Center), s.Justify(s.Center),
		s.Dynamic(func() s.Attr {
			if p.isFocused(id) {
				return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(paint(colors.Accent.Soft)))
		}),
		ui.Animate(&focusColorTransition),
	).
		OnClick(func() { p.dispatch(action) })
	p.bind(btn, id, seriesToolsRegion)
	btn.Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(p.Assets.Icon(icon)).Style(s.Width(20), s.Height(20))
			ui.Text(label).Style(s.FontSize(19), s.FontWeight(450), s.SingleLine(true))
		})
	})
}

func (p *PageContext) seriesHero(hero provider.SeriesEntry) {
	colors, text, d := p.Theme.Colors, p.Assets.Text, p.uiColors()
	eyebrow := hero.Eyebrow
	if eyebrow == "" {
		eyebrow = text.Series.Eyebrow
	}
	ui.Box().Key("series-hero").Style(s.Width(s.Fill), s.Height(seriesHeroHeight)).Children(func() {
		ui.Column().Style(s.Position(s.Absolute), s.Top(46), s.Left(103), s.Width(860)).Children(func() {
			ui.Row().Style(s.Height(22), s.Gap(15), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(24), s.Height(1), s.Background(paint(colors.Accent.Soft)))
				ui.Text(eyebrow).Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(4), s.TextColor(paint(colors.Text.Secondary)))
			})
			ui.Text(hero.Item.Title).Style(s.Margin(14, 0, 14, 0), s.FontSize(72), s.FontWeight(650), s.LetterSpacing(2), s.LineHeight(1.18), s.SingleLine(true))
			ui.Row().Style(s.Height(30), s.Gap(16), s.Align(s.Center)).Children(func() {
				badge := hero.Status
				if badge == "" {
					badge = hero.Badge
				}
				if badge != "" {
					ui.Text(badge).Style(s.Padding(3, 8), s.Radius(4), s.BorderWidth(1), s.BorderColor(withAlpha(colors.Text.Primary, 0x40)), s.FontSize(13), s.FontWeight(600), s.LetterSpacing(1), s.TextColor(paint(colors.Text.Primary)))
				}
				if hero.Item.Category != "" {
					ui.Text(hero.Item.Category).Style(s.FontSize(19), s.TextColor(d.secondaryText))
				}
				if hero.Score != "" {
					if hero.Item.Category != "" {
						ui.Box().Style(s.Width(3), s.Height(3), s.Radius(1.5), s.Background(d.secondaryText))
					}
					ui.Text(hero.Score+text.Series.RatingSuffix).Style(s.FontSize(19), s.TextColor(d.secondaryText))
				}
			})
			if hero.Item.Subtitle != "" {
				ui.Text(hero.Item.Subtitle).Style(s.Margin(16, 0, 24, 0), s.MaxWidth(690), s.FontSize(21), s.LineHeight(1.7), s.MaxLines(2), s.TextColor(paint(colors.Text.Secondary)))
			} else {
				ui.Box().Style(s.Height(24))
			}
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				primaryStyle := p.playButtonAppearance()
				primaryStyle.padding = 27
				secondaryStyle := buttonAppearance{
					height: 62, padding: 27, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 22, iconGap: 13,
					background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
				}
				p.styledButton(text.Home.Play, "play", seriesHeroPlayFocus, seriesHeroRegion, func() {
					if p.canPlay(hero.Item.Ref) {
						p.startDetailPlayback(hero.Item, nil)
					} else {
						p.openVideoDetail(hero.Item)
					}
				}, primaryStyle)
				p.styledButton(text.Home.Details, "info", seriesHeroDetailFocus, seriesHeroRegion, func() {
					p.openVideoDetail(hero.Item)
				}, secondaryStyle)
				trackIcon := "plus"
				if hero.Tracked {
					trackIcon = "check"
				}
				p.styledButton(p.sourceSeriesTrackLabel(hero.Tracked), trackIcon, seriesHeroTrackFocus, seriesHeroRegion, func() {
					p.toggleSeriesTrack(hero)
				}, secondaryStyle)
			})
		})
	})
}

func (p *PageContext) seriesPosterShelf(key, title, note string, items []provider.SeriesEntry, scroll *ui.ScrollState, seeAllFocus app.FocusID, region string, canLoadMore bool, loadMore, onSeeAll func()) {
	colors, text := p.Theme.Colors, p.Assets.Text
	ui.Column().Key("series-shelf/"+key).Style(s.Width(s.Fill), s.Padding(25, 0, 34, 103)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 79, 0, 0), s.Height(seriesShelfHeaderH), s.Gap(18), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(27), s.FontWeight(550), s.LetterSpacing(1.5))
			if note != "" {
				ui.Text(note).Style(s.FontSize(15), s.LetterSpacing(0.5), s.TextColor(paint(colors.Text.Secondary)), s.Y(5))
			}
			ui.Spacer().Style(s.Grow(1))
			p.styledButton(text.Home.SeeAll, "", seeAllFocus, region, onSeeAll, buttonAppearance{
				height: 40, radius: 8, fontSize: 17,
				background: s.Transparent, foreground: paint(colors.Text.Muted),
			}).Style(s.Width(92), s.Align(s.Center), s.Justify(s.Center))
		})
		ui.Box().Style(s.Height(seriesShelfHeaderGap))
		if len(items) == 0 {
			ui.Text(text.EmptyTitle).Style(s.Margin(20, 0, 0, 4), s.FontSize(22), s.TextColor(paint(colors.Text.Secondary)))
			return
		}
		viewport := p.Width - 103
		totalWidth := float32(4) + float32(len(items))*seriesPosterStride - seriesPosterGap + 83

		type shelfWindowKey struct {
			first   int
			end     int
			focused int
		}
		windowMemo := ui.NewMemo(func() shelfWindowKey {
			first, end := visibleItemRange(scroll.X()-4, viewport, seriesPosterStride, len(items), 2)
			focused := -1
			focus := p.host.focusSig.Get()
			for i, entry := range items {
				if focus == seriesCardFocus(key, entry.Item.Ref) {
					focused = i
					break
				}
			}
			return shelfWindowKey{first: first, end: end, focused: focused}
		})
		ui.Watch(windowMemo.Get, func(k shelfWindowKey, _ shelfWindowKey) {
			if p.host.Series != nil {
				snap := p.host.Series.Hub()
				p.prepareSeriesHubArtwork(snap, p.seriesFeaturedEntryFor(p.host.focusSig.Peek(), snap))
			}
			if p.active && canLoadMore && loadMore != nil {
				nearEnd := (k.focused >= 0 && k.focused >= len(items)-4) ||
					k.end >= len(items)
				if nearEnd {
					loadMore()
				}
			}
		})

		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(seriesPosterHeight+6)).Key("series-strip/" + key).
			TrackScroll(scroll).Children(func() {
			ui.Box().Style(s.Width(max(totalWidth, viewport)), s.Height(seriesPosterHeight+6)).Children(func() {
				virtualFor(func() []int {
					k := windowMemo.Get()
					return virtualWindowIndices(k.first, k.end, k.focused, 1, len(items))
				}, func(i int) {
					entry := items[i]
					id := seriesCardFocus(key, entry.Item.Ref)
					ui.Box().Key("series-slot/"+string(id)).
						Style(s.Position(s.Absolute), s.Top(6), s.Left(4+float32(i)*seriesPosterStride), s.Width(seriesPosterWidth), s.Height(seriesPosterHeight)).Children(func() {
						p.seriesCard(id, region, entry, seriesPosterWidth, seriesPosterCoverH, seriesPosterHeight, 23, 16)
					})
				})
			})
		})
	})
}

func (p *PageContext) seriesCard(id app.FocusID, region string, entry provider.SeriesEntry, width, coverH, height, titleSize, metaSize float32) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Series
	card := ui.Button("").Key(string(id)).Style(s.Width(width), s.Height(height), s.NoShrink(true), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).Label(entry.Item.Title).
		OnClick(func() { p.dispatch(func() { p.openVideoDetail(entry.Item) }) })
	p.bind(card, id, region)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			coverBox := ui.Box().Key("series-cover").Style(s.Width(s.Fill), s.Height(coverH), s.Radius(13), s.Overflow(s.Clip), s.Background(d.coverFill))
			coverBox.Children(func() {
				coverImg := p.coverImage(entry.Item.CoverURL)
				ui.Show(func() bool { return coverImg() != nil }, func() {
					zoom := ui.AnimateTo(func() float32 {
						if p.isFocused(id) {
							return 1.035
						}
						return 1
					}, ui.Animation{Duration: focusDuration})
					ui.Image(coverImg).Fit(ui.Cover).Key("series-photo").Style(
						s.Width(s.Fill), s.Height(s.Fill),
						s.Scale(zoom.Get),
					)
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: s.Transparent, At: 0.55}},
					}))
				})
				tag := entry.Badge
				if tag == "" {
					tag = entry.Status
				}
				if tag != "" {
					ui.Text(tag).Style(s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(1), s.Padding(4, 7), s.FontSize(11), s.LetterSpacing(1), s.Radius(4), s.BorderWidth(1), s.BorderColor(d.badgeBorder), s.Background(d.badgeFill), s.TextColor(paint(colors.Playback.Foreground)))
				}
				corner := entry.Status
				if corner == "" || corner == tag {
					if entry.Score != "" {
						corner = entry.Score + text.RatingSuffix
					} else {
						corner = ""
					}
				}
				if corner != "" {
					ui.Text(corner).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(12), s.ZIndex(1), s.FontSize(14), s.LetterSpacing(0.5), s.TextColor(paint(colors.Playback.Foreground)))
				}
				ringColor := ui.AnimateColorTo(func() s.Color {
					if p.isFocused(id) {
						return paint(colors.Focus.Ring)
					}
					return s.Transparent
				}, ui.Animation{Duration: focusDuration, NonMotion: true})
				ui.Box().Key("series-focus").Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1), s.Radius(13),
					s.BorderWidth(4), s.BorderColor(ringColor.Get),
				)
			})
			ui.Text(entry.Item.Title).Style(s.Width(s.Fill), s.Margin(16, 0, 9, 0), s.FontSize(titleSize), s.FontWeight(500), s.LetterSpacing(0.3), s.SingleLine(true))
			p.seriesCardMeta(entry, metaSize)
		})
	})
}

func (p *PageContext) seriesCardMeta(entry provider.SeriesEntry, fontSize float32) {
	ink := paint(p.Theme.Colors.Text.Secondary)
	var parts []string
	if entry.Item.Category != "" {
		parts = append(parts, entry.Item.Category)
	}
	if entry.Score != "" {
		parts = append(parts, entry.Score+p.Assets.Text.Series.RatingSuffix)
	} else if entry.Status != "" {
		parts = append(parts, entry.Status)
	}
	if len(parts) == 0 {
		return
	}
	ui.Text(strings.Join(parts, " \u00b7 ")).Style(s.Width(s.Fill), s.FontSize(fontSize), s.SingleLine(true), s.TextColor(ink))
}

func (p *PageContext) seriesStateBlock(icon, title, note, action, actionIcon string, focus app.FocusID, region string, run func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	style := buttonAppearance{
		height: 62, padding: 27, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 22, iconGap: 13,
		background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(110, 83, 40, 103), s.Align(s.Center)).Children(func() {
		ui.Icon(p.Assets.Icon(icon)).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
		ui.Text(title).Style(s.Margin(28, 0, 16, 0), s.FontSize(36), s.FontWeight(450), s.LineHeight(1.39))
		if note != "" {
			ui.Text(note).Style(s.Margin(0, 0, 32, 0), s.FontSize(21), s.LineHeight(1.5), s.TextColor(paint(colors.Text.Muted)))
		}
		if action != "" && run != nil {
			p.styledButton(action, actionIcon, focus, region, run, style).Style(s.AlignSelf(s.Center))
		}
	})
}

func (p *PageContext) openSeriesAll(kind seriesAllKind) {
	if p.State.Push(app.Route{Page: app.SeriesAll}) {
		p.host.series.allSection = kind
		if catalog := p.host.Series; catalog != nil {
			snap := catalog.Hub()
			items := snap.Items
			if kind == seriesAllTracked {
				items = snap.Tracked
			}
			if len(items) != 0 {
				p.State.Focus = seriesAllItemFocus(items[0].Item.Ref)
				p.host.reveal = true
			}
		}
	}
}

type seriesAllPage struct{}

func (seriesAllPage) Render(p *PageContext) {
	v := p.host
	type seriesAllKey struct {
		seriesRev uint64
		colors    uiColors
		localeRev uint64
	}
	ui.DynamicOn(func() seriesAllKey {
		return seriesAllKey{
			seriesRev: v.seriesSig.Get(),
			colors:    p.colors(),
			localeRev: v.localeSig.Get().rev,
		}
	}, func(seriesAllKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderSeriesAll()
	})
}

func (p *PageContext) renderSeriesAll() {
	catalog := p.host.Series
	text := p.Assets.Text
	kind := p.host.series.allSection
	title := text.Series.PicksTitle
	if kind == seriesAllTracked {
		title = text.Series.TrackedTitle
	}
	var items []provider.SeriesEntry
	var canLoadMore, loading bool
	var loadErr string
	var loadMore, retryMore func()
	if catalog != nil {
		snap := catalog.Hub()
		if kind == seriesAllTracked {
			items = snap.Tracked
		} else {
			items = snap.Items
			canLoadMore = snap.CanLoadMore()
			loading = snap.Appending && snap.Phase == app.CatalogLoading
			if snap.Appending && snap.Phase == app.CatalogFailed {
				loadErr = string(snap.Error)
			}
			loadMore = catalog.LoadMoreHub
			retryMore = catalog.RetryHub
		}
	}
	p.renderShelfCollection(shelfCollectionSpec{
		key:         "series-all/" + string(kind),
		title:       title,
		countFormat: text.Series.WorksCount,
		count:       len(items),
		grid:        shelfPosterGrid,
		backFocus:   seriesAllBackFocus,
		retryFocus:  seriesAllRetryFocus,
		itemPrefix:  "series-all/item/",
		itemFocus: func(index int) app.FocusID {
			return seriesAllItemFocus(items[index].Item.Ref)
		},
		artworkURLs: func(index int) []string {
			return []string{items[index].Item.CoverURL}
		},
		renderCard: func(index int, id app.FocusID, region string, cardWidth float32) {
			p.seriesCard(id, region, items[index], cardWidth, shelfPosterGrid.coverH, shelfPosterGrid.cardH, 21, 15)
		},
		emptyIcon:   "series",
		emptyNote:   text.EmptyNote,
		canLoadMore: canLoadMore,
		loading:     loading,
		loadErr:     loadErr,
		moreFailed:  text.Series.MoreFailed,
		loadMore:    loadMore,
		retryMore:   retryMore,
	})
}
