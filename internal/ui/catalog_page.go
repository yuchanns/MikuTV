package tvui

import (
	"fmt"
	"log"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	homeRefresh           app.FocusID = "home/refresh"
	homeRetry             app.FocusID = "home/retry"
	homeTabRetry          app.FocusID = "home/tab-retry"
	homeEnd               app.FocusID = "home/end"
	homeHeader                        = "home/header"
	homeFeedRefresh                   = "home/feed-refresh"
	homeHero                          = "home/hero"
	homePager                         = "home/pager"
	homeFilters                       = "home/filters"
	homeCards                         = "home/cards"
	homeHeaderHeight                  = 102
	homeHeroHeight                    = 598
	homeArtHeight                     = 875
	homeShelfTop                      = 18
	homeShelfHeading                  = 71
	homeShelfGap                      = 27
	homeRefreshWidth                  = 102
	homeRefreshHeight                 = 40
	homeRefreshRight                  = 79
	homeFeedHeadingHeight             = 45
	homeCoverHeight                   = 184
	homeShelfCoverWidth               = 329
	homeCardHeight                    = 260
	homeShelfHeight                   = homeShelfTop + homeShelfHeading + homeCardHeight + 33
	homeDiscoveryHeight               = 360
	homeColumns                       = 5
	homeFeatureInterval               = 8 * time.Second
	maxCatalogBitmaps                 = 128
)

var homeTabs = [...]string{"", "popular", "ranking", "regions"}
var homeHistory = provider.AccountQuery{Section: provider.AccountHistory}
var homeReturnScroll = ui.Animation{Duration: 550 * time.Millisecond, Ease: ui.EaseInOut}

type catalogPage struct{}

type catalogImageKey struct {
	location string
	backdrop bool
}

type catalogImage struct {
	art      *app.CatalogArtwork
	source   *ui.Bitmap
	lastUsed uint64
}

type catalogHome struct {
	entry        string
	tab          string
	filter       string
	filters      []provider.CatalogFilter
	feedRevision uint64
	layout       catalogLayout
	featured     []provider.MediaItem
	selected     int
	featureStep  float32
	featureInfo  catalogFeatureInfo
	heroPreview  catalogHeroPreview
	lastCard     app.FocusID
	rotateAt     time.Time
	hold         catalogHold
	images       map[catalogImageKey]catalogImage
	imageClock   uint64
	shelfScrolls map[string]*ui.ScrollState
	rowScrolls   map[string]*ui.ScrollState
	action       catalogAction
}

type catalogShelf struct {
	id, title, note string
	items           []provider.MediaItem
}

func syncHome(v *View) {
	if v.Activity.HistorySync() {
		v.Activity.Ensure(homeHistory)
	}
}

func (v *View) backFromHome() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	tab := homeTabID(v.home.tab)
	if target := v.focus.item(tab); target == nil || target.group != homeHeader {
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

func (catalogPage) Render(p *PageContext) {
	if p.Location.Page != app.Home {
		p.Outlet()
		return
	}
	v := p.host
	catalog := v.Catalog
	home := &v.home
	type catalogPageKey struct {
		entryID     string
		canBrowse   bool
		tab         string
		filter      string
		feedRev     uint64
		phase       app.CatalogPhase
		appending   bool
		canLoadMore bool
		errCode     provider.ErrorCode
		colCount    int
		itemTotal   int
		shelfItems  int
		hasContinue bool
		filterCount int
		theme       pageThemeKey
		localeRev   uint64
	}
	ui.DynamicOn(func() catalogPageKey {
		v.catalogSig.Get()
		v.entriesSig.Get()
		entry, _ := p.State.Current()
		canBrowse := entry.Capabilities.Has(provider.BrowseCatalog)
		var current app.CatalogSnapshot
		if canBrowse && catalog != nil {
			current = catalog.Snapshot()
		}
		var itemTotal, shelfItems int
		for _, col := range current.Page.Collections {
			itemTotal += len(col.Items)
		}
		for _, sh := range current.Page.Shelves {
			shelfItems += len(sh.Items)
		}
		var hasContinue bool
		if home.tab == "" && v.Activity != nil {
			v.activitySig.Get()
			hasContinue = len(p.continueHistoryItems()) > 0
		}
		return catalogPageKey{
			entryID:     v.entrySig.Get(),
			canBrowse:   canBrowse,
			tab:         home.tab,
			filter:      home.filter,
			feedRev:     current.FeedRevision,
			phase:       current.Phase,
			appending:   current.Appending,
			canLoadMore: current.CanLoadMore(),
			errCode:     current.Error,
			colCount:    len(current.Page.Collections),
			itemTotal:   itemTotal,
			shelfItems:  shelfItems,
			hasContinue: hasContinue,
			filterCount: len(current.Page.Filters),
			theme:       p.pageTheme(),
			localeRev:   v.localeSig.Get().rev,
		}
	}, func(k catalogPageKey) {
		cp := *p
		cp.Theme = v.Theme
		if !k.canBrowse {
			cp.renderUnavailableContent()
			return
		}
		cp.renderCatalogBody()
	})
}

func (p *PageContext) renderCatalogBody() {
	v := p.host
	catalog := v.Catalog
	home := &v.home
	current := catalog.Snapshot()
	if current.Phase == app.CatalogIdle {
		current.Phase = app.CatalogLoading
	}
	if current.Page.Filters != nil {
		home.filters = current.Page.Filters
	}
	if home.feedRevision != current.FeedRevision {
		home.feedRevision, home.featured = current.FeedRevision, nil
		home.rowScrolls = nil
		home.featureInfo.reset()
		v.stopHomePreview()
		home.heroPreview.reset()
		home.rotateAt = time.Time{}
	}
	picks := firstCatalogItems(current.Page.Collections)
	var shelves []catalogShelf
	top := float32(homeHeaderHeight + homeDiscoveryHeight)
	grid := discoveryGridMetrics
	if home.tab == "" {
		if !(current.Phase == app.CatalogFailed && current.Error == provider.NeedsSignIn) {
			shelves = p.homeShelves(current.Page.Shelves, picks)
		}
		top = homeHeaderHeight + homeHeroHeight + float32(len(shelves))*homeShelfHeight
		grid = homeGridMetrics(p.Width)
		if grid.columns != home.layout.grid.columns {
			home.rowScrolls = nil
		}
	} else if home.tab == "ranking" {
		grid = rankingGridMetrics
	}
	home.layout.update(current, top, grid)
	p.restoreCatalogFocus(current, shelves)

	scroll := p.scroll()
	loadingTail := current.Appending && current.Phase == app.CatalogLoading
	emptyFeed := home.tab == "" && len(home.layout.sections) == 0 && !(current.Phase == app.CatalogFailed && current.Error == provider.NeedsSignIn)
	p.catalogRegions(shelves, emptyFeed)

	var continueItems *ui.Memo[[]provider.MediaItem]
	if home.tab == "" && len(shelves) > 0 && shelves[0].id == "continue" {
		continueItems = ui.NewMemoFunc(func() []provider.MediaItem {
			if v.Activity != nil {
				v.activitySig.Get()
			}
			items := v.continueHistoryItems()
			return items[:min(homeShelfLimit, len(items))]
		}, mediaItemSliceEqual)
	}

	// Watch focus, area, quantized scroll row/hero bands, active scope, preview, timer, and
	// Continue Watching history changes without firing per-pixel during 60fps smooth scrolls
	// or re-publishing TopShelf on scroll/focus/artwork ticks.
	type homeSyncKey struct {
		focus           app.FocusID
		area            app.FocusArea
		scrollRow       int
		scrolled        bool
		heroPreviewBand bool
		heroInfoBand    bool
		active          bool
		preview         app.InlinePreviewState
		timerRev        uint64
		continueItems   []provider.MediaItem
	}
	homeSyncEqual := func(a, b homeSyncKey) bool {
		return a.focus == b.focus &&
			a.area == b.area &&
			a.scrollRow == b.scrollRow &&
			a.scrolled == b.scrolled &&
			a.heroPreviewBand == b.heroPreviewBand &&
			a.heroInfoBand == b.heroInfoBand &&
			a.active == b.active &&
			a.preview == b.preview &&
			a.timerRev == b.timerRev &&
			mediaItemSliceEqual(a.continueItems, b.continueItems)
	}
	topShelfSynced := false
	var syncedContinue []provider.MediaItem
	ui.WatchFunc(func() homeSyncKey {
		y := scroll.Y()
		stride := max(grid.stride(), 1)
		var cont []provider.MediaItem
		if continueItems != nil {
			cont = continueItems.Get()
		}
		return homeSyncKey{
			focus:           v.focusSig.Get(),
			area:            v.areaSig.Get(),
			scrollRow:       int(y / stride),
			scrolled:        y > 0,
			heroPreviewBand: y < homeHeroPreviewMaxScroll,
			heroInfoBand:    y < homeHeroHeight,
			active:          p.active && (p.scope == nil || v.activeScopeSig.Get() == p.scope),
			preview:         v.pbPreviewSig.Get(),
			timerRev:        v.homeTimerSig.Get(),
			continueItems:   cont,
		}
	}, func(k homeSyncKey, prev homeSyncKey) {
		syncCtx := *p
		syncCtx.active = k.active
		scrollY := ui.Untrack(scroll.Y)
		prefetch := grid.stride()
		if continueItems != nil {
			shelves[0].items = k.continueItems
			if !mediaItemSliceEqual(k.continueItems, prev.continueItems) {
				syncCtx.catalogRegions(shelves, emptyFeed)
				syncCtx.restoreCatalogFocus(current, shelves)
				if len(prev.continueItems) > 0 && k.active && home.hold.key == ui.KeyUnknown {
					curIdx := slices.IndexFunc(k.continueItems, func(it provider.MediaItem) bool {
						return catalogCardFocus("continue", it.Ref) == k.focus
					})
					if curIdx >= 0 {
						prevIdx := slices.IndexFunc(prev.continueItems, func(it provider.MediaItem) bool {
							return catalogCardFocus("continue", it.Ref) == k.focus
						})
						if prevIdx >= 0 && curIdx != prevIdx {
							v.reveal = true
							v.syncFocusSignals(true)
						}
					}
				}
			}
		}
		var prevFeat [3]provider.MediaItem
		prevCount := copy(prevFeat[:], home.featured)
		prevSelected := home.selected
		if home.hold.key == ui.KeyUnknown {
			syncCtx.selectCatalogFeature(current, shelves, picks, scrollY)
			syncCtx.syncCatalogFeatureInfo(current, scrollY)
			syncCtx.syncCatalogHeroPreview(current, scrollY)
		} else {
			home.featureInfo.stop()
			v.stopHomePreview()
			prefetch *= 4
		}
		featuredChanged := len(home.featured) != prevCount || home.selected != prevSelected ||
			!mediaItemSliceEqual(prevFeat[:prevCount], home.featured)
		if featuredChanged {
			bumpSignal(v.homeFeatureSig)
		}
		if home.hold.key == ui.KeyUnknown && (!topShelfSynced || (continueItems != nil && !mediaItemSliceEqual(k.continueItems, syncedContinue))) {
			topShelfSynced = true
			syncedContinue = k.continueItems
			v.SyncTopShelf()
		}
		_, onCard := home.layout.byFocus[k.focus]
		nearEnd := (scrollY > 0 || onCard) && scrollY+p.Height >= home.layout.end-prefetch
		if k.active && current.CanLoadMore() && (nearEnd || len(home.layout.sections) == 0) {
			catalog.LoadMore()
		}
		viewport := syncCtx.catalogViewport(loadingTail, scrollY, k.focus)
		syncCtx.prepareCatalogArtwork(viewport, shelves, scrollY, k.focus)
	}, homeSyncEqual)

	ui.Box().Key("home-feed").Style(style.Width(style.Fill), style.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.catalogBackdrop()
		ui.Column().Key("home-feed-content").Style(style.Width(style.Fill), style.ZIndex(1)).Children(func() {
			p.catalogHeader()
			ui.Column().Key("home-tab/"+home.tab).Style(style.Width(style.Fill), menuTransition.attr(v.reduceMotionEnabled())).Children(func() {
				if home.tab == "" {
					p.catalogHero(current)
					for idx, shelf := range shelves {
						var shelfContinue *ui.Memo[[]provider.MediaItem]
						if shelf.id == "continue" {
							shelfContinue = continueItems
						}
						p.catalogShelf(shelf, idx, shelfContinue)
					}
				} else {
					p.catalogDiscovery(current)
				}
				if emptyFeed {
					ui.Box().Key("catalog-empty-feed").Style(style.Width(style.Fill), style.Height(homeShelfTop+homeShelfHeading)).Children(func() {
						p.catalogGridHeading(p.Assets.Text.Home.Recommendations, true, current)
					})
				}
				for idx, section := range home.layout.sections {
					refresh := home.tab == "" && idx == 0
					p.catalogGrid(section, idx, loadingTail, idx == len(home.layout.sections)-1, refresh, current)
				}
				p.catalogFooter(current)
			})
		})
	})
}

func firstCatalogGroup(groups []provider.Collection) (provider.Collection, bool) {
	for _, group := range groups {
		if len(group.Items) > 0 {
			return group, true
		}
	}
	return provider.Collection{}, false
}

func firstCatalogItems(groups []provider.Collection) []provider.MediaItem {
	group, _ := firstCatalogGroup(groups)
	return group.Items
}

func homeTabID(tab string) app.FocusID {
	if tab == "" {
		return app.ContentAction
	}
	return app.FocusID("home/tab/" + tab)
}

func homeFilterID(filter string) app.FocusID {
	return app.FocusID("home/filter/" + filter)
}

func homeFeatureID(index int) app.FocusID {
	return app.FocusID("home/feature/" + strconv.Itoa(index))
}

func catalogCardFocus(collection string, ref provider.MediaRef) app.FocusID {
	return app.FocusID("home/card/" + url.PathEscape(collection) + "/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func (v *View) continueHistoryItems() []provider.MediaItem {
	if v == nil || v.Activity == nil || !v.Activity.HistorySync() {
		return nil
	}
	var history []provider.MediaItem
	for _, row := range v.Activity.Snapshot(homeHistory).Page.Rows {
		if row.Finished {
			continue
		}
		if item := row.Item; item != nil && item.ProgressSeconds != nil && *item.ProgressSeconds > 0 &&
			(item.DurationSeconds == nil || *item.DurationSeconds <= 0 || *item.ProgressSeconds < *item.DurationSeconds) {
			history = append(history, *item)
		}
	}
	return history
}

func (p *PageContext) continueHistoryItems() []provider.MediaItem {
	return p.host.continueHistoryItems()
}

func (v *View) clearHomeContinueFeature() {
	if v == nil {
		return
	}
	v.stopHomePreview()
	v.home.featured = nil
	v.home.selected = 0
	v.home.featureInfo.reset()
	v.home.heroPreview.reset()
	v.home.rotateAt = time.Time{}
	bumpSignal(v.homeFeatureSig)
}

func ptrInt64Equal(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func mediaItemEqual(a, b provider.MediaItem) bool {
	if a.Ref != b.Ref || a.Title != b.Title || a.Subtitle != b.Subtitle ||
		a.CoverURL != b.CoverURL || a.BackdropURL != b.BackdropURL ||
		a.Category != b.Category || a.Quality != b.Quality ||
		!ptrInt64Equal(a.RankScore, b.RankScore) ||
		!ptrInt64Equal(a.DurationSeconds, b.DurationSeconds) ||
		!ptrInt64Equal(a.Views, b.Views) ||
		!ptrInt64Equal(a.ProgressSeconds, b.ProgressSeconds) {
		return false
	}
	if a.Creator != nil || b.Creator != nil {
		if a.Creator == nil || b.Creator == nil || !reflect.DeepEqual(a.Creator, b.Creator) {
			return false
		}
	}
	if len(a.Creators) != len(b.Creators) {
		return false
	}
	if len(a.Creators) > 0 && !reflect.DeepEqual(a.Creators, b.Creators) {
		return false
	}
	if a.VideoDetails == nil && b.VideoDetails == nil {
		return true
	}
	if a.VideoDetails == nil || b.VideoDetails == nil {
		return false
	}
	return reflect.DeepEqual(a.VideoDetails, b.VideoDetails)
}

func mediaItemSliceEqual(a, b []provider.MediaItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !mediaItemEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (p *PageContext) homeShelves(sourceShelves []provider.Collection, picks []provider.MediaItem) []catalogShelf {
	text := p.Assets.Text.Home
	history := p.continueHistoryItems()
	followingTitle := p.sourceCreatorGroupTitle()
	var followingItems []provider.MediaItem
	if group, ok := firstCatalogGroup(sourceShelves); ok {
		followingItems = group.Items
		if title := strings.TrimSpace(group.Title); title != "" {
			followingTitle = title
		}
	}
	picksTitle, picksNote := p.sourceHomePicks()
	shelves := make([]catalogShelf, 0, 3)
	if len(history) > 0 {
		shelves = append(shelves, catalogShelf{id: "continue", title: p.sourceHomeContinueTitle(), note: text.ContinueNote, items: history})
	}
	shelves = append(shelves,
		catalogShelf{id: "picks", title: picksTitle, note: picksNote, items: picks},
		catalogShelf{id: "following", title: followingTitle, note: text.FollowingNote, items: followingItems},
	)
	return shelves
}

func (p *PageContext) catalogRegions(shelves []catalogShelf, emptyFeed bool) {
	home := &p.host.home
	if home.tab != "" {
		next := focusDestination{Region: homeCards}
		previous := focusDestination{Focus: homeTabID(home.tab)}
		if len(home.filters) != 0 {
			filter := home.filter
			if filter == "" {
				filter = home.filters[0].ID
			}
			next = focusDestination{Focus: homeFilterID(filter), Region: homeFilters}
			previous = next
		}
		p.region(homeHeader, focusEdges{app.Down: next})
		p.region(homeFilters, focusEdges{app.Up: {Focus: homeTabID(home.tab)}, app.Down: {Region: homeCards}})
		p.region(homeCards, focusEdges{app.Up: previous})
		return
	}
	shelfDest := func(s catalogShelf) focusDestination {
		d := focusDestination{Region: s.id}
		if len(s.items) > 0 {
			d.Focus = catalogCardFocus(s.id, s.items[0].Ref)
		}
		return d
	}
	var firstShelf focusDestination
	if len(shelves) > 0 {
		firstShelf = shelfDest(shelves[0])
	}
	p.region(homeHeader, focusEdges{app.Down: {Focus: homePlayAction, Region: homeHero}})
	p.region(homeHero, focusEdges{
		app.Up: {Focus: app.ContentAction}, app.Down: firstShelf, app.Right: {Region: homePager},
	})
	p.region(homePager, focusEdges{
		app.Up: {Focus: app.ContentAction}, app.Down: firstShelf, app.Left: {Focus: homeLaterAction, Region: homeHero},
	})
	previous := focusDestination{Focus: homePlayAction, Region: homeHero}
	for idx, shelf := range shelves {
		next := focusDestination{Region: homeCards}
		if idx+1 < len(shelves) {
			next = shelfDest(shelves[idx+1])
		} else if emptyFeed {
			next = focusDestination{Region: homeFeedRefresh}
		}
		p.region(shelf.id, focusEdges{app.Up: previous, app.Down: next})
		previous = shelfDest(shelf)
	}
	p.region(homeCards, focusEdges{app.Up: previous})
	refresh := focusEdges{app.Up: previous}
	if len(home.layout.sections) != 0 {
		cards := home.layout.sections[0].cards
		refresh[app.Down] = focusDestination{Focus: cards[min(len(cards), home.layout.grid.columns)-1]}
	}
	p.region(homeFeedRefresh, refresh)
}

func (p *PageContext) restoreCatalogFocus(current app.CatalogSnapshot, shelves []catalogShelf) {
	if !p.active {
		return
	}
	home := &p.host.home
	focus := p.State.Focus
	switch {
	case focus == homeEnd && !p.catalogHasEndRefresh(current), focus == homeRetry && !catalogAppendFailed(current):
		if _, exists := home.layout.byFocus[home.lastCard]; exists {
			p.setHomeFocus(home.lastCard, false)
		} else {
			p.setHomeFocus(homeTabID(home.tab), true)
		}
	case strings.HasPrefix(string(focus), "home/card/"):
		if _, exists := home.layout.byFocus[focus]; exists {
			home.lastCard = focus
			return
		}
		for _, shelf := range shelves {
			for _, item := range shelf.items[:min(homeShelfLimit, len(shelf.items))] {
				if catalogCardFocus(shelf.id, item.Ref) == focus {
					return
				}
			}
		}
		p.setHomeFocus(homeTabID(home.tab), true)
	case strings.HasPrefix(string(focus), "home/feature/") && home.tab != "":
		p.setHomeFocus(homeTabID(home.tab), true)
	}
}

func (p *PageContext) setHomeFocus(focus app.FocusID, top bool) {
	p.host.setCatalogFocus(p.scroll(), focus, top)
}

func (v *View) setCatalogFocus(scroll *ui.ScrollState, focus app.FocusID, top bool) {
	v.dispatching++
	position := app.Position{Focus: focus}
	if scroll != nil {
		if top {
			scroll.ScrollTo(0, 0)
			position.X, position.Y = 0, 0
		} else {
			position.X, position.Y = scroll.X(), scroll.Y()
		}
	}
	v.State.RecordPosition(position)
	v.dispatching--
	v.reveal = true
	v.syncFocusSignals(true)
}

func (p *PageContext) selectCatalogFeature(current app.CatalogSnapshot, shelves []catalogShelf, picks []provider.MediaItem, scrollY float32) {
	c := ui.Current()
	home := &p.host.home
	if home.tab != "" || len(picks) == 0 {
		home.featured, home.selected = nil, 0
		home.featureInfo.reset()
		home.rotateAt = time.Time{}
		return
	}
	selectGroup := func(items []provider.MediaItem, index int) {
		start := min(index/3*3, max(0, len(items)-3))
		home.featured = slices.Clone(items[start:min(start+3, len(items))])
		for ref := range home.featureInfo.loaded {
			if !slices.ContainsFunc(home.featured, func(item provider.MediaItem) bool { return item.Ref == ref }) {
				delete(home.featureInfo.loaded, ref)
			}
		}
		home.selected = index - start
	}
	catalogHasRef := func(ref provider.MediaRef) bool {
		for _, shelf := range shelves {
			if slices.ContainsFunc(shelf.items[:min(homeShelfLimit, len(shelf.items))], func(item provider.MediaItem) bool { return item.Ref == ref }) {
				return true
			}
		}
		for _, sec := range home.layout.sections {
			if slices.ContainsFunc(sec.group.Items, func(item provider.MediaItem) bool { return item.Ref == ref }) {
				return true
			}
		}
		return slices.ContainsFunc(picks, func(item provider.MediaItem) bool { return item.Ref == ref })
	}
	if len(home.featured) > 0 && len(shelves) > 0 && shelves[0].id == "continue" {
		for i, feat := range home.featured {
			if idx := slices.IndexFunc(shelves[0].items, func(item provider.MediaItem) bool { return item.Ref == feat.Ref }); idx >= 0 {
				home.featured[i] = shelves[0].items[idx]
			}
		}
	}
	if len(home.featured) == 0 || home.selected < 0 || home.selected >= len(home.featured) || !catalogHasRef(home.featured[home.selected].Ref) {
		selectGroup(picks, 0)
	}
	if !p.active {
		home.rotateAt = time.Time{}
		return
	}
	if p.host.hoverPreviewEnabled() {
		if position, ok := home.layout.byFocus[p.State.Focus]; ok {
			selectGroup(home.layout.sections[position.section].group.Items, position.item)
		} else if slot, ok := strings.CutPrefix(string(p.State.Focus), "home/feature/"); ok {
			if index, err := strconv.Atoi(slot); err == nil && index >= 0 && index < len(home.featured) {
				home.selected = index
			}
		} else {
			for _, shelf := range shelves {
				for idx, item := range shelf.items[:min(homeShelfLimit, len(shelf.items))] {
					if p.State.Focus == catalogCardFocus(shelf.id, item.Ref) {
						selectGroup(shelf.items, idx)
					}
				}
			}
		}
	} else if slot, ok := strings.CutPrefix(string(p.State.Focus), "home/feature/"); ok {
		if index, err := strconv.Atoi(slot); err == nil && index >= 0 && index < len(home.featured) {
			home.selected = index
		}
	}
	now := c.Now()
	previewActive := p.host.Playback != nil && p.host.Playback.InlinePreviewState().Active
	if catalogSelectionPinned(p.State.Focus) || previewActive || scrollY > 8 || len(home.featured) < 2 ||
		current.Phase != app.CatalogReady || p.host.reduceMotionEnabled() {
		home.rotateAt = time.Time{}
		return
	}
	if home.rotateAt.IsZero() {
		home.rotateAt = now.Add(homeFeatureInterval)
	} else if !now.Before(home.rotateAt) {
		home.featureStep = 1
		home.selected = (home.selected + 1) % len(home.featured)
		home.rotateAt = now.Add(homeFeatureInterval)
	}
	cancel := c.After(home.rotateAt.Sub(now), func() {
		bumpSignal(p.host.homeTimerSig)
	})
	ui.OnCleanup(cancel)
}

func catalogSelectionPinned(focus app.FocusID) bool {
	key := string(focus)
	return strings.HasPrefix(key, "home/card/") || strings.HasPrefix(key, "home/feature/")
}

func (p *PageContext) catalogHeader() {
	home, text := &p.host.home, p.Assets.Text
	titles := [...]string{text.Home.ForYou, text.Home.Popular, text.Home.Ranking, text.Home.Regions}
	widths := [...]float32{148, 148, 123, 148}
	ui.Box().Key("home-navigation").Style(style.Width(style.Fill), style.Height(homeHeaderHeight)).Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(45), style.Left(78), style.Height(61), style.Gap(18), style.Align(style.Center)).Children(func() {
			for i, t := range homeTabs {
				idx, tab := i, t
				id := homeTabID(tab)
				selected := tab == home.tab
				button := ui.Button("").Key(string(id)).Label(titles[idx]).Style(
					style.Width(widths[idx]), style.Height(61), style.Padding(0, 0), style.Radius(30),
					style.Align(style.Center), style.Justify(style.Center),
					ui.Animate(&focusColorTransition),
					style.Dynamic(func() style.Attr {
						th := p.currentTheme()
						colors, d := th.Colors, deriveColors(th)
						bg, ink := style.Transparent, paint(colors.Text.Muted)
						borderW, borderColor := float32(0), style.Transparent
						if selected {
							bg, ink = withAlpha(colors.Text.Primary, 0x12), paint(colors.Text.Primary)
						}
						if p.isFocused(id) {
							bg, ink = d.tabSubtleFocusFill, paint(colors.Text.Primary)
							if !th.Dark {
								borderW, borderColor = 1, d.focusBorder
							}
						}
						return style.Of(style.BorderWidth(borderW), style.BorderColor(borderColor), style.Background(bg), style.TextColor(ink))
					}),
				).Role(ui.RoleTab).AccessSelected(selected).
					OnClick(func() { p.dispatch(func() { p.host.showHomeTab(tab, "") }) })
				p.bind(button, id, homeHeader)
				button.Children(func() {
					ui.Text(titles[idx]).Style(style.FontSize(24), style.LetterSpacing(1))
					p.tabUnderline(selected, id, 0)
				})
			}
		})
	})
}

func (p *PageContext) catalogGridHeading(title string, refresh bool, current app.CatalogSnapshot) {
	ui.Row().Key("catalog-grid-heading").Style(style.Position(style.Absolute), style.Top(homeShelfTop), style.Left(103), style.Right(homeRefreshRight), style.Height(homeFeedHeadingHeight), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.FontSize(32), style.FontWeight(600), style.LetterSpacing(1.5))
		if refresh {
			p.catalogRefreshControl(current)
		}
	})
}

func (p *PageContext) catalogRefreshControl(current app.CatalogSnapshot) {
	text, catalog := p.Assets.Text, p.host.Catalog
	label, icon, action := text.Home.Refresh, "refresh", func() { p.refreshHome(homeRefresh) }
	if !current.Appending {
		switch current.Phase {
		case app.CatalogLoading:
			label, icon, action = text.LoadingTitle, "", func() {}
		case app.CatalogFailed, app.CatalogCanceled:
			label, action = text.Retry, catalog.Retry
		}
	}
	if current.Phase == app.CatalogFailed && !current.Appending {
		p.catalogError(text.Home.RefreshFailed, current.Error)
	}
	button := ui.Button("").Key(string(homeRefresh)).Label(label).Style(
		style.Width(homeRefreshWidth), style.Height(homeRefreshHeight), style.NoShrink(true),
		style.Padding(0, 12), style.BorderWidth(0), style.BorderColor(style.Transparent),
		style.Background(style.Transparent), style.Align(style.Center), style.Justify(style.Center),
		ui.Animate(&focusColorTransition),
		style.TextColor(func() style.Color {
			th := p.currentTheme()
			if p.isFocused(homeRefresh) {
				return paint(th.Colors.Accent.Soft)
			}
			return paint(th.Colors.Text.Secondary)
		}),
	).OnClick(func() { p.dispatch(action) })
	p.bind(button, homeRefresh, homeFeedRefresh)
	button.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(9), style.Align(style.Center)).Children(func() {
			if icon != "" {
				ui.Icon(p.Assets.Icon(icon)).Style(style.Width(18), style.Height(18))
			}
			ui.Text(label).Style(style.SingleLine(true), style.NoShrink(true), style.FontSize(17), style.FontWeight(400))
		})
	})
}

func (v *View) showHomeTab(tab, filter string) {
	home := &v.home
	if home.tab == tab && home.filter == filter {
		return
	}
	if home.tab != tab {
		home.filters = nil
	}
	v.stopHomePreview()
	home.heroPreview.reset()
	home.tab, home.filter, home.featured = tab, filter, nil
	home.lastCard = ""
	home.rotateAt = time.Time{}
	if filter == "" {
		v.setCatalogFocus(v.activeScroll, homeTabID(tab), true)
	}
	v.Catalog.Show(tab, filter)
	v.Notify()
}

func (p *PageContext) refreshHome(focus app.FocusID) {
	p.host.home.featured = nil
	p.host.home.featureStep = 1
	p.host.home.rotateAt = time.Time{}
	p.setHomeFocus(focus, focus == homeTabID(""))
	p.host.Catalog.Refresh()
}

func (p *PageContext) catalogDiscovery(current app.CatalogSnapshot) {
	home, text := &p.host.home, p.Assets.Text
	colors := p.Theme.Colors
	_, picksNote := p.sourceHomePicks()
	eyebrow, title, note := text.Home.PopularEyebrow, text.Home.Popular, picksNote
	switch home.tab {
	case "ranking":
		eyebrow, title, note = text.Home.RankingEyebrow, text.Home.Ranking, p.sourceHomeRankingNote()
	case "regions":
		eyebrow, title = text.Home.RegionsEyebrow, text.Home.Regions
	}
	ui.Box().Key("catalog-discovery").Style(style.Width(style.Fill), style.Height(homeDiscoveryHeight)).Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(69), style.Left(103), style.Height(22), style.Gap(15), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(24), style.Height(1), style.Background(paint(colors.Accent.Soft)))
			ui.Text(eyebrow).Style(style.FontSize(16), style.FontWeight(500), style.LetterSpacing(3), style.TextColor(paint(colors.Text.Secondary)))
		})
		ui.Text(title).Style(style.Position(style.Absolute), style.Top(110), style.Left(103), style.FontSize(54), style.FontWeight(550), style.LetterSpacing(2))
		ui.Text(note).Style(style.Position(style.Absolute), style.Top(208), style.Left(103), style.FontSize(23), style.TextColor(paint(colors.Text.Muted)))
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Position(style.Absolute), style.Top(277), style.Left(103), style.Right(homeGridRight), style.Height(49)).Key("catalog-filters").
			Children(func() {
				ui.Row().Style(style.Gap(15), style.Align(style.Center)).Children(func() {
					for _, filter := range home.filters {
						p.catalogFilter(filter)
					}
				})
			})
	})
	if len(current.Page.Collections) == 0 {
		ui.Column().Key("catalog-discovery-status").Style(style.Width(style.Fill), style.Padding(homeShelfTop, 83, 0, 103), style.Gap(20)).Children(func() {
			entry, _ := p.State.Current()
			if current.Phase == app.CatalogFailed && current.Error == provider.NeedsSignIn && entry.Capabilities.Has(provider.SignIn) {
				ui.Text(text.Activity.SignInNeeded).Style(style.FontSize(25), style.TextColor(paint(colors.Text.Secondary)))
				p.button(p.signInActionLabel(), homeTabRetry, homeCards, func() {
					p.host.openSignIn()
				})
				return
			}
			p.catalogStatus(current)
			if catalogPageFailed(current) {
				p.button(text.Retry, homeTabRetry, homeCards, func() {
					p.setHomeFocus(homeTabID(home.tab), true)
					p.host.Catalog.Retry()
				})
			}
		})
	}
}

func (p *PageContext) catalogFilter(filter provider.CatalogFilter) {
	home := &p.host.home
	id := homeFilterID(filter.ID)
	selected := filter.ID == home.filter || (home.filter == "" && filter.ID == home.filters[0].ID)
	button := ui.Button(filter.Title).Key(string(id)).Label(filter.Title).Role(ui.RoleTab).AccessSelected(selected).
		Style(
			style.Height(49), style.MinWidth(90), style.Padding(0, 25), style.Radius(25),
			style.FontSize(19), style.Align(style.Center), style.Justify(style.Center),
			style.NoShrink(true), style.BorderWidth(1),
			ui.Animate(&focusColorTransition),
			style.Dynamic(func() style.Attr {
				th := p.currentTheme()
				colors, d := th.Colors, deriveColors(th)
				if selected || p.isFocused(id) {
					return style.Of(
						style.Background(paint(colors.Focus.Background)),
						style.TextColor(paint(colors.Focus.Foreground)),
						style.BorderColor(style.Transparent),
					)
				}
				return style.Of(
					style.Background(d.subtleFill),
					style.TextColor(paint(colors.Text.Secondary)),
					style.BorderColor(paint(colors.Border.Subtle)),
				)
			}),
		).
		OnClick(func() { p.dispatch(func() { p.host.showHomeTab(home.tab, filter.ID) }) })
	p.bind(button, id, homeFilters)
}

func (p *PageContext) catalogStatus(current app.CatalogSnapshot) {
	text := p.Assets.Text
	title := text.EmptyTitle
	switch current.Phase {
	case app.CatalogLoading:
		title = text.LoadingTitle
	case app.CatalogFailed:
		title = text.FailedTitle
	case app.CatalogCanceled:
		title = text.CanceledTitle
	}
	ui.Text(title).Style(style.FontSize(25), style.TextColor(paint(p.Theme.Colors.Text.Secondary)))
}

func (p *PageContext) catalogError(label string, code provider.ErrorCode) {
	if code == provider.RateLimited {
		label = p.Assets.Text.Home.RateLimited
	}
	ui.Text(label).Style(style.FontSize(20), style.TextColor(paint(p.Theme.Colors.Status.Error.Foreground)))
}

func catalogAppendFailed(current app.CatalogSnapshot) bool {
	return current.Appending && (current.Phase == app.CatalogFailed || current.Phase == app.CatalogCanceled)
}

func catalogPageFailed(current app.CatalogSnapshot) bool {
	return !current.Appending && (current.Phase == app.CatalogFailed || current.Phase == app.CatalogCanceled)
}

func (p *PageContext) catalogHasEndRefresh(current app.CatalogSnapshot) bool {
	home := &p.host.home
	return home.tab == "" && current.Phase == app.CatalogReady && !current.CanLoadMore() && len(home.layout.sections) != 0
}

func (p *PageContext) catalogFooter(current app.CatalogSnapshot) {
	text := p.Assets.Text
	failed := catalogAppendFailed(current)
	if !failed && !p.catalogHasEndRefresh(current) {
		return
	}
	id, label, action := homeEnd, text.Refresh, func() { p.refreshHome(homeTabID("")) }
	if failed {
		id, label, action = homeRetry, text.Retry, p.host.Catalog.Retry
	}
	grid := p.host.home.layout.grid
	ui.Row().Key("catalog-tail").Style(style.Width(style.Fill), style.Padding(27, homeGridRight, 0, grid.left), style.Gap(23), style.Align(style.Center)).Children(func() {
		card := ui.Button("").Key(string(id)).Label(label).Style(
			style.Width(grid.width(p.Width)), style.Height(grid.cover), style.Radius(13),
			style.BorderWidth(3), style.Align(style.Center), style.Justify(style.Center),
			ui.Animate(&focusColorTransition),
			style.Dynamic(func() style.Attr {
				th := p.currentTheme()
				if p.isFocused(id) {
					return style.Of(style.Background(paint(th.Colors.Surface.Raised)), style.BorderColor(paint(th.Colors.Focus.Ring)))
				}
				return style.Of(style.Background(paint(th.Colors.Surface.Panel)), style.BorderColor(style.Transparent))
			}),
		).OnClick(func() { p.dispatch(action) })
		p.bind(card, id, homeCards)
		card.Children(func() {
			ui.Row().Style(style.Gap(13), style.Align(style.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("refresh")).Style(style.Width(24), style.Height(24))
				ui.Text(label).Style(style.FontSize(24), style.FontWeight(550))
			})
		})
		if failed && current.Phase == app.CatalogFailed {
			p.catalogError(text.Home.MoreFailed, current.Error)
		}
	})
}

func (p *PageContext) prepareCatalogArtwork(rows []catalogWindow, shelves []catalogShelf, scroll float32, focus app.FocusID) {
	home := &p.host.home
	locations := make([]string, 0, 64)
	seen := make(map[string]struct{}, 64)
	includeLocation := func(location string) {
		if _, ok := seen[location]; location != "" && !ok {
			seen[location] = struct{}{}
			locations = append(locations, location)
		}
	}
	includeCovers := func(items []provider.MediaItem) {
		for _, item := range items {
			includeLocation(item.CoverURL)
		}
	}
	includeAvatars := func(items []provider.MediaItem) {
		for _, item := range items {
			if item.Creator != nil {
				includeLocation(item.Creator.AvatarURL)
			}
		}
	}
	var backdrops []string
	heroVisible := home.tab == "" && scroll < homeArtHeight && len(home.featured) != 0
	var visibleSlices [][]provider.MediaItem
	if heroVisible {
		selected := home.featured[home.selected]
		visibleSlices = append(visibleSlices, home.featured[home.selected:home.selected+1])
		if selected.BackdropURL != "" {
			backdrops = append(backdrops, selected.BackdropURL)
		}
		next := home.featured[(home.selected+1)%len(home.featured)].BackdropURL
		if next != "" && next != selected.BackdropURL {
			backdrops = append(backdrops, next)
		}
	}
	for idx, shelf := range shelves {
		top := float32(homeHeaderHeight + homeHeroHeight + idx*homeShelfHeight)
		if top+homeShelfHeight >= scroll && top < scroll+p.Height {
			items := shelf.items[:min(homeShelfLimit, len(shelf.items))]
			first := 0
			for idx, item := range items {
				if catalogCardFocus(shelf.id, item.Ref) == focus {
					first = max(0, idx-homeColumns+2)
					break
				}
			}
			visibleSlices = append(visibleSlices, items[first:min(first+homeColumns+1, len(items))])
		}
	}
	for _, section := range home.layout.sections {
		items := section.group.Items
		grid := section.grid
		if grid.podium != 0 && section.top+grid.heading >= scroll && section.top < scroll+p.Height {
			visibleSlices = append(visibleSlices, items[:min(grid.podium, len(items))])
		}
		first, end := section.visibleRows(scroll, p.Height, len(items), 0)
		visibleSlices = append(visibleSlices, items[min(grid.firstItem(first), len(items)):min(grid.firstItem(end), len(items))])
	}
	// Prioritize all visible covers before tiny creator avatars, then overscan covers/avatars.
	for _, batch := range visibleSlices {
		includeCovers(batch)
	}
	for _, batch := range visibleSlices {
		includeAvatars(batch)
	}
	var overscanSlices [][]provider.MediaItem
	if heroVisible {
		overscanSlices = append(overscanSlices, home.featured)
	}
	for idx, window := range rows {
		section := home.layout.sections[idx]
		items, grid := section.group.Items, section.grid
		if window.focused >= 0 {
			start := min(grid.firstItem(max(0, window.focused-1)), len(items))
			end := min(grid.firstItem(window.focused+2), len(items))
			overscanSlices = append(overscanSlices, items[start:end])
		}
		overscanSlices = append(overscanSlices, items[min(grid.firstItem(window.first), len(items)):min(grid.firstItem(window.end), len(items))])
	}
	for idx, shelf := range shelves {
		if p.catalogShelfVisible(idx, scroll) {
			overscanSlices = append(overscanSlices, shelf.items[:min(homeShelfLimit, len(shelf.items))])
		}
	}
	for _, batch := range overscanSlices {
		includeCovers(batch)
	}
	for _, batch := range overscanSlices {
		includeAvatars(batch)
	}
	p.host.Catalog.PrepareArtwork(locations)
	p.host.Catalog.PrepareBackdrops(backdrops)
	p.pruneCatalogBitmaps()
}

func (v *View) pruneCatalogBitmaps() {
	home := &v.home
	if home.images == nil {
		return
	}
	maps.DeleteFunc(home.images, func(key catalogImageKey, cached catalogImage) bool {
		return v.catalogArtwork(key) != cached.art
	})
	for len(home.images) > maxCatalogBitmaps {
		var oldestKey catalogImageKey
		var oldestUse uint64
		first := true
		for k, entry := range home.images {
			if first || entry.lastUsed < oldestUse {
				oldestKey, oldestUse, first = k, entry.lastUsed, false
			}
		}
		delete(home.images, oldestKey)
	}
}

func (p *PageContext) pruneCatalogBitmaps() {
	p.host.pruneCatalogBitmaps()
}

func (p *PageContext) catalogCover(location string) *ui.Bitmap {
	return p.catalogBitmap(catalogImageKey{location: location})
}

func (v *View) catalogArtwork(key catalogImageKey) *app.CatalogArtwork {
	if v.Catalog == nil || key.location == "" {
		return nil
	}
	if key.backdrop {
		return v.Catalog.BackdropArtwork(key.location)
	}
	return v.Catalog.Artwork(key.location)
}

func (p *PageContext) catalogArtwork(key catalogImageKey) *app.CatalogArtwork {
	return p.host.catalogArtwork(key)
}

func (p *PageContext) catalogBitmap(key catalogImageKey) *ui.Bitmap {
	art := p.catalogArtwork(key)
	if art == nil {
		return nil
	}
	home := &p.host.home
	if home.images == nil {
		home.images = make(map[catalogImageKey]catalogImage)
	}
	home.imageClock++
	cached := home.images[key]
	if cached.art == art {
		cached.lastUsed = home.imageClock
		home.images[key] = cached
		return cached.source
	}
	cached = catalogImage{art: art, source: ui.NewBitmap(art.Image), lastUsed: home.imageClock}
	home.images[key] = cached
	if key.backdrop && p.host.Trace {
		size := art.Image.Bounds().Size()
		log.Printf("catalog backdrop: %dx%d", size.X, size.Y)
	}
	if key.backdrop || len(home.images) > maxCatalogBitmaps {
		p.pruneCatalogBitmaps()
	}
	return cached.source
}

func catalogDuration(seconds int64) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func catalogViews(count int64, text homeLabels) string {
	scale, unit := int64(10000), text.TenThousand
	if count >= 100000000 {
		scale, unit = 100000000, text.HundredMillion
	}
	if count < scale {
		return strconv.FormatInt(count, 10)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(count)/float64(scale)), ".0") + " " + unit
}
