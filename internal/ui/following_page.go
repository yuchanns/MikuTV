package tvui

import (
	"net/url"
	"strings"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type followingTab string

const (
	followingViewAll  followingTab = "all"
	followingViewLive followingTab = "live"
)

type followingAllKind string

const (
	followingAllUpdates followingAllKind = "updates"
	followingAllLive    followingAllKind = "live"
)

const (
	followingTabAll        app.FocusID = app.ContentAction
	followingTabLive       app.FocusID = "following/tab/live"
	followingSignInFocus   app.FocusID = "following/sign-in"
	followingRetryFocus    app.FocusID = "following/retry"
	followingDiscoverFocus app.FocusID = "following/discover"
	followingUpdatesAll    app.FocusID = "following/all/updates"
	followingLiveAll       app.FocusID = "following/all/live"
	followingAllBackFocus  app.FocusID = "following-all/back"
	followingAllRetryFocus app.FocusID = "following-all/retry"

	followingHeaderRegion   = "following/header"
	followingCreatorsRegion = "following/creators"
	followingUpdatesRegion  = "following/updates"
	followingLiveRegion     = "following/live"
	followingStatusRegion   = "following/status"

	followingHeaderHeight    float32 = 102
	followingTitleHeight     float32 = 256
	followingCreatorsHeight  float32 = 230
	followingAvatarWidth     float32 = 138
	followingAvatarHeight    float32 = 151
	followingAvatarGap       float32 = 40
	followingAvatarStride    float32 = followingAvatarWidth + followingAvatarGap
	followingAvatarCircle    float32 = 92
	followingAvatarInner     float32 = 76
	followingShelfHeaderH    float32 = 40
	followingShelfHeaderGap  float32 = 25
	followingShelfBottomGap  float32 = 65
	followingShelfCardTopPad float32 = 6
)

type followingViewState struct {
	tab              followingTab
	creatorScroll    *ui.ScrollState
	updatesScroll    *ui.ScrollState
	liveScroll       *ui.ScrollState
	lastCreatorIndex int
	allSection       followingAllKind
}

func (s *followingViewState) creatorScrollState() *ui.ScrollState {
	if s.creatorScroll == nil {
		s.creatorScroll = ui.NewScrollState()
	}
	return s.creatorScroll
}

func (s *followingViewState) updatesScrollState() *ui.ScrollState {
	if s.updatesScroll == nil {
		s.updatesScroll = ui.NewScrollState()
	}
	return s.updatesScroll
}

func (s *followingViewState) liveScrollState() *ui.ScrollState {
	if s.liveScroll == nil {
		s.liveScroll = ui.NewScrollState()
	}
	return s.liveScroll
}

func (s *followingViewState) activeTab(supportsLive bool) followingTab {
	if s.tab == followingViewLive && supportsLive {
		return followingViewLive
	}
	return followingViewAll
}

func followingTabFocus(tab followingTab) app.FocusID {
	if tab == followingViewLive {
		return followingTabLive
	}
	return followingTabAll
}

func followingCreatorFocus(creatorID string) app.FocusID {
	return app.FocusID("following/creator/" + url.PathEscape(creatorID))
}

func followingUpdateFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("following/update/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func followingLiveFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("following/live/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func followingAllItemFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("following-all/item/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func syncFollowing(v *View) {
	if v.Following != nil {
		v.Following.EnsureLoaded()
	}
}

func followingSupportsLive(entry app.Entry, snapshot app.FollowingSnapshot) bool {
	if snapshot.Loaded {
		return snapshot.SupportsLive
	}
	return entry.Capabilities.Has(provider.BrowseLive)
}

func (v *View) showFollowingTab(tab followingTab) {
	if tab == followingViewLive && v.Following != nil {
		entry, _ := v.State.Current()
		if !followingSupportsLive(entry, v.Following.Snapshot()) {
			tab = followingViewAll
		}
	}
	if v.following.tab == tab {
		return
	}
	v.following.tab = tab
	v.setCatalogFocus(v.activeScroll, followingTabFocus(tab), true)
	v.Notify()
}

func (v *View) backFromFollowing() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	entry, _ := v.State.Current()
	var snap app.FollowingSnapshot
	if v.Following != nil {
		snap = v.Following.Snapshot()
	}
	supportsLive := followingSupportsLive(entry, snap)
	tab := followingTabFocus(v.following.activeTab(supportsLive))
	if target := v.focus.item(tab); target == nil || target.group != followingHeaderRegion {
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

type followingPage struct{}

func (followingPage) Render(p *PageContext) {
	if p.Location.Page != app.Following {
		p.Outlet()
		return
	}
	v := p.host
	type followingPageKey struct {
		entryID      string
		canBrowse    bool
		signedIn     bool
		supportsLive bool
		tab          followingTab
		feedRev      uint64
		phase        app.CatalogPhase
		errCode      provider.ErrorCode
		loaded       bool
		creatorsLen  int
		updatesLen   int
		liveLen      int
		creatorsErr  provider.ErrorCode
		updatesErr   provider.ErrorCode
		liveErr      provider.ErrorCode
		loadingMask  uint8
		theme        pageThemeKey
		localeRev    uint64
	}
	ui.DynamicOn(func() followingPageKey {
		v.followingSig.Get()
		v.authSig.Get()
		v.entriesSig.Get()
		entry, _ := p.State.Current()
		feed := v.Following
		canBrowse := feed != nil && entry.Capabilities.Has(provider.BrowseFollowing)
		var (
			signedIn     bool
			supportsLive bool
			tab          followingTab
			snap         app.FollowingSnapshot
			loadingMask  uint8
		)
		if canBrowse {
			signedIn = feed.SignedIn()
			snap = feed.Snapshot()
			supportsLive = followingSupportsLive(entry, snap)
			tab = v.following.activeTab(supportsLive)
			if snap.CreatorsLoading {
				loadingMask |= 1 << 0
			}
			if snap.CreatorsStalled {
				loadingMask |= 1 << 1
			}
			if snap.UpdatesLoading {
				loadingMask |= 1 << 2
			}
			if snap.UpdatesStalled {
				loadingMask |= 1 << 3
			}
			if snap.LiveLoading {
				loadingMask |= 1 << 4
			}
			if snap.LiveStalled {
				loadingMask |= 1 << 5
			}
		}
		return followingPageKey{
			entryID:      v.entrySig.Get(),
			canBrowse:    canBrowse,
			signedIn:     signedIn,
			supportsLive: supportsLive,
			tab:          tab,
			feedRev:      snap.Revision,
			phase:        snap.Phase,
			errCode:      snap.Error,
			loaded:       snap.Loaded,
			creatorsLen:  len(snap.Creators),
			updatesLen:   len(snap.Updates),
			liveLen:      len(snap.LiveRooms),
			creatorsErr:  snap.CreatorsError,
			updatesErr:   snap.UpdatesError,
			liveErr:      snap.LiveError,
			loadingMask:  loadingMask,
			theme:        p.pageTheme(),
			localeRev:    v.localeSig.Get().rev,
		}
	}, func(followingPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderFollowing()
	})
}

func (p *PageContext) renderFollowing() {
	feed := p.host.Following
	entry, _ := p.State.Current()
	if feed == nil || !entry.Capabilities.Has(provider.BrowseFollowing) {
		p.renderUnavailableContent()
		return
	}
	snapshot := feed.Snapshot()
	signedIn := feed.SignedIn()
	supportsLive := followingSupportsLive(entry, snapshot)
	view := &p.host.following
	activeTab := view.activeTab(supportsLive)
	if view.tab != activeTab {
		view.tab = activeTab
	}

	p.restoreFollowingFocus(snapshot, signedIn, activeTab, supportsLive)
	p.prepareFollowingArtwork(snapshot)
	p.followingRegions(snapshot, signedIn, activeTab, supportsLive)

	ui.Column().Key("following-page").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, screenBottomInset, 0), mygostyle.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.followingHeader(activeTab, supportsLive)
		if !signedIn {
			p.followingGuestState()
			return
		}
		p.followingTitle()
		switch {
		case snapshot.Phase == app.CatalogIdle || (snapshot.Phase == app.CatalogLoading && !snapshot.Loaded):
			p.followingLoadingState()
			return
		case snapshot.Phase == app.CatalogFailed && !snapshot.Loaded:
			p.followingFailedState(snapshot.Error)
			return
		case snapshot.Phase == app.CatalogCanceled && !snapshot.Loaded:
			p.followingCanceledState()
			return
		case len(snapshot.Creators) == 0 && len(snapshot.Updates) == 0 && len(snapshot.LiveRooms) == 0:
			p.followingEmptyCreators()
			return
		}
		if len(snapshot.Creators) != 0 {
			p.followingAvatarStrip(snapshot)
		}
		if activeTab == followingViewLive {
			p.followingLiveShelf(snapshot)
			return
		}
		p.followingUpdatesShelf(snapshot)
		if supportsLive {
			p.followingLiveShelf(snapshot)
		}
	})
}

func (p *PageContext) restoreFollowingFocus(snapshot app.FollowingSnapshot, signedIn bool, activeTab followingTab, supportsLive bool) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	tabFocus := followingTabFocus(activeTab)
	if !signedIn {
		if focus != followingTabAll && focus != followingTabLive && focus != followingSignInFocus && focus != app.RailFocus(app.Following) {
			p.setFollowingFocus(followingSignInFocus)
		}
		return
	}
	if focus == followingTabLive && !supportsLive {
		p.setFollowingFocus(followingTabAll)
		return
	}
	if focus == followingSignInFocus {
		p.setFollowingFocus(tabFocus)
		return
	}
	if focus == followingRetryFocus && snapshot.Phase != app.CatalogFailed && snapshot.Phase != app.CatalogCanceled {
		p.setFollowingFocus(tabFocus)
		return
	}
	if focus == followingDiscoverFocus && (len(snapshot.Creators) != 0 || len(snapshot.Updates) != 0 || len(snapshot.LiveRooms) != 0) {
		p.setFollowingFocus(tabFocus)
		return
	}
	if strings.HasPrefix(string(focus), "following/creator/") {
		for i, entry := range snapshot.Creators {
			if followingCreatorFocus(entry.Creator.ID) == focus {
				p.host.following.lastCreatorIndex = i
				return
			}
		}
		if len(snapshot.Creators) != 0 {
			idx := min(p.host.following.lastCreatorIndex, len(snapshot.Creators)-1)
			if idx < 0 {
				idx = 0
			}
			p.setFollowingFocus(followingCreatorFocus(snapshot.Creators[idx].Creator.ID))
			return
		}
		p.setFollowingFocus(tabFocus)
		return
	}
	if strings.HasPrefix(string(focus), "following/update/") {
		if activeTab != followingViewAll {
			p.setFollowingFocus(tabFocus)
			return
		}
		for _, item := range snapshot.Updates {
			if followingUpdateFocus(item.Ref) == focus {
				return
			}
		}
		if len(snapshot.Updates) != 0 {
			p.setFollowingFocus(followingUpdateFocus(snapshot.Updates[0].Ref))
			return
		}
		p.setFollowingFocus(tabFocus)
		return
	}
	if strings.HasPrefix(string(focus), "following/live/") {
		if !supportsLive {
			p.setFollowingFocus(tabFocus)
			return
		}
		for _, room := range snapshot.LiveRooms {
			if followingLiveFocus(room.Ref) == focus {
				return
			}
		}
		if len(snapshot.LiveRooms) != 0 {
			p.setFollowingFocus(followingLiveFocus(snapshot.LiveRooms[0].Ref))
			return
		}
		p.setFollowingFocus(tabFocus)
	}
}

func (p *PageContext) setFollowingFocus(focus app.FocusID) {
	p.State.Focus = focus
	p.host.reveal = true
}

func (p *PageContext) followingRegions(snapshot app.FollowingSnapshot, signedIn bool, activeTab followingTab, supportsLive bool) {
	tabFocus := followingTabFocus(activeTab)
	hasStatus := !signedIn ||
		snapshot.Phase == app.CatalogIdle ||
		(snapshot.Phase == app.CatalogLoading && !snapshot.Loaded) ||
		(snapshot.Phase == app.CatalogFailed && !snapshot.Loaded) ||
		(snapshot.Phase == app.CatalogCanceled && !snapshot.Loaded) ||
		(len(snapshot.Creators) == 0 && len(snapshot.Updates) == 0 && len(snapshot.LiveRooms) == 0)
	if hasStatus {
		p.region(followingHeaderRegion, focusEdges{app.Down: {Region: followingStatusRegion}})
		p.region(followingStatusRegion, focusEdges{app.Up: {Focus: tabFocus}})
		return
	}
	hasCreators := len(snapshot.Creators) != 0
	visibleCard := func(items []provider.MediaItem, scrollX float32, focusOf func(provider.MediaRef) app.FocusID) app.FocusID {
		if len(items) == 0 {
			return ""
		}
		stride := homeShelfCardSize.width + homeShelfGap
		first, _ := visibleItemRange(scrollX-4, p.Width-103, stride, len(items), 0)
		if first >= len(items) {
			first = len(items) - 1
		}
		return focusOf(items[first].Ref)
	}
	var firstShelf focusDestination
	if activeTab == followingViewLive {
		firstShelf = focusDestination{
			Region: followingLiveRegion,
			Resolve: func() app.FocusID {
				return visibleCard(snapshot.LiveRooms, p.host.following.liveScrollState().X(), followingLiveFocus)
			},
		}
	} else {
		firstShelf = focusDestination{
			Region: followingUpdatesRegion,
			Resolve: func() app.FocusID {
				return visibleCard(snapshot.Updates, p.host.following.updatesScrollState().X(), followingUpdateFocus)
			},
		}
	}
	if hasCreators {
		p.region(followingHeaderRegion, focusEdges{app.Down: {Region: followingCreatorsRegion}})
		p.region(followingCreatorsRegion, focusEdges{
			app.Up:   {Focus: tabFocus},
			app.Down: firstShelf,
		})
	} else {
		p.region(followingHeaderRegion, focusEdges{app.Down: firstShelf})
	}
	aboveFirstShelf := focusDestination{Focus: tabFocus}
	if hasCreators {
		aboveFirstShelf = focusDestination{Region: followingCreatorsRegion}
	}
	if activeTab == followingViewLive {
		p.region(followingLiveRegion, focusEdges{app.Up: aboveFirstShelf})
		return
	}
	updatesEdges := focusEdges{app.Up: aboveFirstShelf}
	if supportsLive {
		updatesEdges[app.Down] = focusDestination{
			Region: followingLiveRegion,
			Resolve: func() app.FocusID {
				return visibleCard(snapshot.LiveRooms, p.host.following.liveScrollState().X(), followingLiveFocus)
			},
		}
		p.region(followingLiveRegion, focusEdges{app.Up: {Region: followingUpdatesRegion}})
	}
	p.region(followingUpdatesRegion, updatesEdges)
}

func (p *PageContext) prepareFollowingArtwork(snapshot app.FollowingSnapshot) {
	if p.host.Catalog == nil {
		return
	}
	view := &p.host.following
	viewport := p.Width - 103
	urls := make([]string, 0, 48)
	var cardAvatars []string
	if len(snapshot.Creators) != 0 {
		first, end := visibleItemRange(ui.Untrack(view.creatorScrollState().X), viewport, followingAvatarStride, len(snapshot.Creators), 3)
		for i := first; i < end; i++ {
			if u := snapshot.Creators[i].Creator.AvatarURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	stride := homeShelfCardSize.width + homeShelfGap
	if len(snapshot.Updates) != 0 {
		first, end := visibleItemRange(ui.Untrack(view.updatesScrollState().X), viewport, stride, len(snapshot.Updates), 2)
		for i := first; i < end; i++ {
			item := snapshot.Updates[i]
			if item.CoverURL != "" {
				urls = append(urls, item.CoverURL)
			}
			if item.Creator != nil && item.Creator.AvatarURL != "" {
				cardAvatars = append(cardAvatars, item.Creator.AvatarURL)
			}
		}
	}
	if len(snapshot.LiveRooms) != 0 {
		first, end := visibleItemRange(ui.Untrack(view.liveScrollState().X), viewport, stride, len(snapshot.LiveRooms), 2)
		for i := first; i < end; i++ {
			room := snapshot.LiveRooms[i]
			if room.CoverURL != "" {
				urls = append(urls, room.CoverURL)
			}
		}
	}
	urls = append(urls, cardAvatars...)
	p.host.Catalog.PrepareArtwork(urls)
}

func (p *PageContext) followingHeader(activeTab followingTab, supportsLive bool) {
	text, colors := p.Assets.Text.Following, p.Theme.Colors
	type tabEntry struct {
		tab   followingTab
		id    app.FocusID
		label string
	}
	tabs := []tabEntry{{followingViewAll, followingTabAll, text.TabAll}}
	if supportsLive {
		tabs = append(tabs, tabEntry{followingViewLive, followingTabLive, text.TabLive})
	}
	ui.Box().Key("following-header").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(followingHeaderHeight)).Children(func() {
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(45), mygostyle.Left(78), mygostyle.Height(61), mygostyle.Gap(18), mygostyle.Align(mygostyle.Center)).Children(func() {
			d := p.uiColors()
			for _, item := range tabs {
				item := item
				selected := item.tab == activeTab
				baseBg, baseInk := mygostyle.Transparent, paint(colors.Text.Muted)
				if selected {
					baseBg, baseInk = withAlpha(colors.Text.Primary, 0x12), paint(colors.Text.Primary)
				}
				const tabWidth float32 = 148
				button := ui.Button("").Key(string(item.id)).Label(item.label).Style(
					mygostyle.Width(tabWidth), mygostyle.Height(61), mygostyle.Padding(0, 0), mygostyle.Radius(30),
					mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
					mygostyle.Dynamic(func() mygostyle.Attr {
						if p.isFocused(item.id) {
							bw, bc := float32(0), mygostyle.Transparent
							if !p.Theme.Dark {
								bw, bc = 1, d.focusBorder
							}
							return mygostyle.Of(
								mygostyle.Background(d.tabSubtleFocusFill),
								mygostyle.TextColor(paint(colors.Text.Primary)),
								mygostyle.BorderWidth(bw),
								mygostyle.BorderColor(bc),
							)
						}
						return mygostyle.Of(
							mygostyle.Background(baseBg),
							mygostyle.TextColor(baseInk),
							mygostyle.BorderWidth(0),
							mygostyle.BorderColor(mygostyle.Transparent),
						)
					}),
					ui.Animate(&focusColorTransition),
				).Role(ui.RoleTab).AccessSelected(selected).
					OnClick(func() { p.dispatch(func() { p.host.showFollowingTab(item.tab) }) })
				p.bind(button, item.id, followingHeaderRegion)
				button.Children(func() {
					ui.Text(item.label).Style(mygostyle.FontSize(24), mygostyle.LetterSpacing(1))
					ui.Box().Style(
						mygostyle.Position(mygostyle.Absolute), mygostyle.Bottom(2), mygostyle.Left((tabWidth-15)/2),
						mygostyle.Radius(2), mygostyle.Width(15), mygostyle.Height(3),
						mygostyle.Background(func() mygostyle.Color {
							if selected || p.isFocused(item.id) {
								return paint(colors.Accent.Primary)
							}
							return mygostyle.Transparent
						}),
					)
				})
			}
		})
	})
}

func (p *PageContext) followingTitle() {
	text, colors := p.Assets.Text.Following, p.Theme.Colors
	ui.Box().Key("following-title").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(followingTitleHeight)).Children(func() {
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(67), mygostyle.Left(103), mygostyle.Height(22), mygostyle.Gap(15), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Box().Style(mygostyle.Width(24), mygostyle.Height(1), mygostyle.Background(paint(colors.Accent.Soft)))
			ui.Text(text.Eyebrow).Style(mygostyle.FontSize(16), mygostyle.FontWeight(500), mygostyle.LetterSpacing(3), mygostyle.TextColor(paint(colors.Text.Secondary)))
		})
		ui.Text(text.Title).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(112), mygostyle.Left(103), mygostyle.FontSize(54), mygostyle.FontWeight(550), mygostyle.LetterSpacing(2))
		ui.Text(text.Subtitle).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(208), mygostyle.Left(103), mygostyle.FontSize(23), mygostyle.TextColor(paint(colors.Text.Muted)))
	})
}

func (p *PageContext) followingAvatarStrip(snapshot app.FollowingSnapshot) {
	view := &p.host.following
	creators := snapshot.Creators
	viewport := p.Width - 103
	scroll := view.creatorScrollState()
	totalWidth := float32(6) + float32(len(creators))*followingAvatarStride - followingAvatarGap + 83

	type stripWindowKey struct {
		first   int
		end     int
		focused int
	}
	windowMemo := ui.NewMemo(func() stripWindowKey {
		first, end := visibleItemRange(scroll.X()-6, viewport, followingAvatarStride, len(creators), 2)
		focusedIndex := -1
		focus := p.host.focusSig.Get()
		for i, entry := range creators {
			if focus == followingCreatorFocus(entry.Creator.ID) {
				focusedIndex = i
				break
			}
		}
		return stripWindowKey{first: first, end: end, focused: focusedIndex}
	})
	ui.Watch(windowMemo.Get, func(k stripWindowKey, _ stripWindowKey) {
		if k.focused >= 0 {
			view.lastCreatorIndex = k.focused
		}
		p.prepareFollowingArtwork(snapshot)
		if p.active && snapshot.CanLoadMoreCreators() {
			nearEnd := (k.focused >= 0 && k.focused >= len(creators)-5) ||
				k.end >= len(creators)-1
			if nearEnd {
				p.host.Following.LoadMoreCreators()
			}
		}
	})

	ui.Box().Key("following-creators").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(followingCreatorsHeight)).Children(func() {
		ui.ScrollView().Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.ScrollX), mygostyle.Position(mygostyle.Absolute), mygostyle.Top(27), mygostyle.Left(103), mygostyle.Right(0), mygostyle.Height(177)).Key("following-avatar-strip").
			TrackScroll(scroll).Children(func() {
			ui.Box().Style(mygostyle.Width(max(totalWidth, viewport)), mygostyle.Height(177)).Children(func() {
				virtualFor(func() []int {
					k := windowMemo.Get()
					return virtualWindowIndices(k.first, k.end, k.focused, 1, len(creators))
				}, func(i int) {
					entry := creators[i]
					id := followingCreatorFocus(entry.Creator.ID)
					ui.Box().Key("following-avatar-slot/"+entry.Creator.ID).
						Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(7), mygostyle.Left(6+float32(i)*followingAvatarStride), mygostyle.Width(followingAvatarWidth), mygostyle.Height(followingAvatarHeight)).Children(func() {
						p.followingAvatarButton(id, entry)
					})
				})
			})
		})
	})
}

func (p *PageContext) followingAvatarButton(id app.FocusID, entry provider.FollowingCreator) {
	colors, d := p.Theme.Colors, p.uiColors()
	creator := entry.Creator
	creator.Following = true
	button := ui.Button("").Key(string(id)).Label(creator.Name).
		Style(mygostyle.Width(followingAvatarWidth), mygostyle.Height(followingAvatarHeight), mygostyle.Padding(6, 0, 13, 0), mygostyle.BorderWidth(0), mygostyle.BorderColor(mygostyle.Transparent), mygostyle.Background(mygostyle.Transparent)).
		OnClick(func() { p.dispatch(func() { p.openCreator(creator) }) })
	p.bind(button, id, followingCreatorsRegion)
	button.Children(func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center)).Children(func() {
			ring := ui.Box().Key("avatar-ring/"+creator.ID).
				Style(
					mygostyle.Width(followingAvatarCircle), mygostyle.Height(followingAvatarCircle),
					mygostyle.Radius(followingAvatarCircle/2), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
					mygostyle.Margin(0, 0, 15, 0),
					ui.Animate(&focusColorTransition),
					mygostyle.BorderWidth(func() float32 {
						if p.isFocused(id) {
							return 4
						}
						return 3
					}),
					mygostyle.BorderColor(func() mygostyle.Color {
						th := p.currentTheme()
						if p.isFocused(id) {
							return paint(th.Colors.Focus.Ring)
						}
						return withAlpha(th.Colors.Text.Primary, 0x15)
					}),
				)
			ring.Children(func() {
				ui.Box().Style(mygostyle.Width(followingAvatarInner), mygostyle.Height(followingAvatarInner), mygostyle.Radius(followingAvatarInner/2), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(d.avatarStart)).Children(func() {
					portrait := p.coverImage(creator.AvatarURL)
					ui.Show(func() bool { return portrait() != nil }, func() {
						ui.Image(portrait).Fit(ui.Cover).Key("following-avatar-img/"+creator.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
					}, func() {
						ui.Icon(p.Assets.Icon("user")).Style(mygostyle.Width(34), mygostyle.Height(34), mygostyle.TextColor(paint(colors.Text.Secondary)))
					})
				})
			})
			ui.Text(creator.Name).Style(mygostyle.Width(mygostyle.Fill), mygostyle.TextAlign(mygostyle.Center), mygostyle.SingleLine(true), mygostyle.FontSize(18), mygostyle.TextColor(func() mygostyle.Color {
				th := p.currentTheme()
				if p.isFocused(id) {
					return paint(th.Colors.Text.Primary)
				}
				return p.colors().secondaryText
			}))
		})
	})
}

func (p *PageContext) followingUpdatesShelf(snapshot app.FollowingSnapshot) {
	text, colors := p.Assets.Text, p.Theme.Colors
	updates := snapshot.Updates
	scroll := p.host.following.updatesScrollState()
	ui.Column().Key("following-updates-shelf").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, followingShelfBottomGap, 103)).Children(func() {
		p.followingShelfHeader(text.Following.UpdatesTitle, p.sourceCreatorGroupTitle(), followingUpdatesAll, followingUpdatesRegion, func() {
			p.openFollowingAll(followingAllUpdates)
		})
		ui.Box().Style(mygostyle.Height(followingShelfHeaderGap))
		if len(updates) == 0 {
			ui.Text(text.Following.EmptyUpdates).Style(mygostyle.Margin(20, 0, 0, 4), mygostyle.FontSize(22), mygostyle.TextColor(paint(colors.Text.Secondary)))
			return
		}
		p.followingMediaStrip("updates", followingUpdatesRegion, updates, scroll, false, snapshot.CanLoadMoreUpdates(), func() {
			p.host.Following.LoadMoreUpdates()
		})
		if snapshot.UpdatesError != "" {
			ui.Text(text.Following.MoreFailed).Style(mygostyle.Margin(8, 0, 0, 4), mygostyle.FontSize(18), mygostyle.TextColor(paint(colors.Status.Error.Foreground)))
		}
	})
}

func (p *PageContext) followingLiveShelf(snapshot app.FollowingSnapshot) {
	text, colors := p.Assets.Text, p.Theme.Colors
	rooms := snapshot.LiveRooms
	scroll := p.host.following.liveScrollState()
	ui.Column().Key("following-live-shelf").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, followingShelfBottomGap, 103)).Children(func() {
		p.followingShelfHeader(text.Following.LiveTitle, text.Following.LiveNote, followingLiveAll, followingLiveRegion, func() {
			p.openFollowingAll(followingAllLive)
		})
		ui.Box().Style(mygostyle.Height(followingShelfHeaderGap))
		if len(rooms) == 0 {
			ui.Text(text.Following.EmptyLive).Style(mygostyle.Margin(20, 0, 0, 4), mygostyle.FontSize(22), mygostyle.TextColor(paint(colors.Text.Secondary)))
			return
		}
		p.followingMediaStrip("live", followingLiveRegion, rooms, scroll, true, snapshot.CanLoadMoreLive(), func() {
			p.host.Following.LoadMoreLive()
		})
		if snapshot.LiveError != "" {
			ui.Text(text.Following.MoreFailed).Style(mygostyle.Margin(8, 0, 0, 4), mygostyle.FontSize(18), mygostyle.TextColor(paint(colors.Status.Error.Foreground)))
		}
	})
}

func (p *PageContext) followingShelfHeader(title, note string, seeAllFocus app.FocusID, region string, onSeeAll func()) {
	colors, text := p.Theme.Colors, p.Assets.Text
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 79, 0, 0), mygostyle.Height(followingShelfHeaderH), mygostyle.Gap(18), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Text(title).Style(mygostyle.FontSize(27), mygostyle.FontWeight(550), mygostyle.LetterSpacing(1.5))
		if note != "" {
			ui.Text(note).Style(mygostyle.FontSize(15), mygostyle.LetterSpacing(0.5), mygostyle.TextColor(paint(colors.Text.Secondary)), mygostyle.Y(5))
		}
		ui.Spacer().Style(mygostyle.Grow(1))
		p.styledButton(text.Home.SeeAll, "", seeAllFocus, region, onSeeAll, buttonAppearance{
			height: 40, radius: 8, fontSize: 17,
			background: mygostyle.Transparent, foreground: paint(colors.Text.Muted),
		}).Style(mygostyle.Width(92), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
	})
}

func (p *PageContext) followingMediaStrip(key, region string, items []provider.MediaItem, scroll *ui.ScrollState, live, canLoadMore bool, loadMore func()) {
	cardWidth := homeShelfCardSize.width
	viewport := p.Width - 103
	stride := cardWidth + homeShelfGap
	focusOf := followingUpdateFocus
	if live {
		focusOf = followingLiveFocus
	}
	totalWidth := float32(4) + float32(len(items))*stride - homeShelfGap + 83

	type mediaWindowKey struct {
		first   int
		end     int
		focused int
	}
	windowMemo := ui.NewMemo(func() mediaWindowKey {
		first, end := visibleItemRange(scroll.X()-4, viewport, stride, len(items), 2)
		focused := -1
		focus := p.host.focusSig.Get()
		for i, item := range items {
			if focus == focusOf(item.Ref) {
				focused = i
				break
			}
		}
		return mediaWindowKey{first: first, end: end, focused: focused}
	})
	ui.Watch(windowMemo.Get, func(k mediaWindowKey, _ mediaWindowKey) {
		if p.host.Following != nil {
			p.prepareFollowingArtwork(p.host.Following.Snapshot())
		}
		if p.active && canLoadMore && loadMore != nil {
			nearEnd := (k.focused >= 0 && k.focused >= len(items)-3) ||
				k.end >= len(items)
			if nearEnd {
				loadMore()
			}
		}
	})

	ui.ScrollView().Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.ScrollX), mygostyle.Width(mygostyle.Fill), mygostyle.Height(homeCardHeight+followingShelfCardTopPad)).Key("following-strip/" + key).
		TrackScroll(scroll).Children(func() {
		ui.Box().Style(mygostyle.Width(max(totalWidth, viewport)), mygostyle.Height(homeCardHeight+followingShelfCardTopPad)).Children(func() {
			virtualFor(func() []int {
				k := windowMemo.Get()
				return virtualWindowIndices(k.first, k.end, k.focused, 1, len(items))
			}, func(i int) {
				item := items[i]
				id := focusOf(item.Ref)
				ui.Box().Key("following-card/"+string(id)).
					Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(followingShelfCardTopPad), mygostyle.Left(4+float32(i)*stride), mygostyle.Width(cardWidth), mygostyle.Height(homeCardHeight)).Children(func() {
					if live {
						p.followingLiveCard(id, region, item, homeShelfCardSize)
					} else {
						p.catalogCardInList(id, region, item, items, i, homeShelfCardSize, nil)
					}
				})
			})
		})
	})
}

func (p *PageContext) followingLiveCard(id app.FocusID, region string, item provider.MediaItem, size catalogCardSize) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text
	card := ui.Button("").Key(string(id)).Style(mygostyle.Width(size.width), mygostyle.Height(size.height), mygostyle.NoShrink(true), mygostyle.Padding(0, 0), mygostyle.BorderWidth(0), mygostyle.BorderColor(mygostyle.Transparent), mygostyle.Background(mygostyle.Transparent)).Label(item.Title).
		OnClick(func() {
			p.dispatch(func() {
				if p.canPlay(item.Ref) {
					p.openLivePlayback(item, false)
					return
				}
				p.host.setNotice(text.Search.DetailPending)
			})
		})
	p.bind(card, id, region)
	card.Children(func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill)).Children(func() {
			cover := ui.Box().Key("live-cover").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(size.cover), mygostyle.Radius(13), mygostyle.Overflow(mygostyle.Clip), mygostyle.Background(d.coverFill))
			cover.Children(func() {
				coverImg := p.coverImage(item.CoverURL)
				ui.Show(func() bool { return coverImg() != nil }, func() {
					zoom := ui.AnimateTo(func() float32 {
						if p.isFocused(id) {
							return 1.035
						}
						return 1
					}, ui.Animation{Duration: focusDuration})
					ui.Image(coverImg).Fit(ui.Cover).Key("live-photo").Style(
						mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
						mygostyle.Scale(zoom.Get),
					)
					ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: mygostyle.Transparent, At: 0.55}},
					}))
				})
				ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(12), mygostyle.Top(12), mygostyle.ZIndex(1), mygostyle.Padding(4, 8), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.Radius(4), mygostyle.Background(paint(colors.Accent.Primary))).Children(func() {
					ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Radius(3), mygostyle.Background(paint(colors.Accent.Foreground)))
					ui.Text(text.Following.LiveBadge).Style(mygostyle.FontSize(11), mygostyle.FontWeight(650), mygostyle.LetterSpacing(1), mygostyle.TextColor(paint(colors.Accent.Foreground)))
				})
				if item.Views != nil {
					ui.Text(catalogViews(*item.Views, text.Home)).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(13), mygostyle.Bottom(12), mygostyle.ZIndex(1), mygostyle.FontSize(14), mygostyle.LetterSpacing(0.7), mygostyle.TextColor(paint(colors.Playback.Foreground)))
				}
				ui.Box().Key("live-focus").Style(
					mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0),
					mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.ZIndex(1), mygostyle.Radius(13),
					mygostyle.BorderWidth(4),
					ui.Animate(&focusColorTransition),
					mygostyle.BorderColor(func() mygostyle.Color {
						th := p.currentTheme()
						if p.isFocused(id) {
							return paint(th.Colors.Focus.Ring)
						}
						return mygostyle.Transparent
					}),
				)
			})
			ui.Text(item.Title).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Margin(16, 0, 9, 0), mygostyle.FontSize(size.title), mygostyle.FontWeight(500), mygostyle.LetterSpacing(0.3), mygostyle.SingleLine(true))
			p.followingLiveMetadata(item)
		})
	})
}

func (p *PageContext) followingLiveMetadata(item provider.MediaItem) {
	ink := paint(p.Theme.Colors.Text.Secondary)
	var parts []string
	if item.Creator != nil && strings.TrimSpace(item.Creator.Name) != "" {
		parts = append(parts, item.Creator.Name)
	}
	if cat := strings.TrimSpace(item.Category); cat != "" {
		parts = append(parts, cat)
	} else if sub := strings.TrimSpace(item.Subtitle); sub != "" {
		parts = append(parts, sub)
	}
	if len(parts) == 0 {
		return
	}
	ui.Text(strings.Join(parts, " \u00b7 ")).Style(mygostyle.Width(mygostyle.Fill), mygostyle.FontSize(15), mygostyle.SingleLine(true), mygostyle.TextColor(ink))
}

func (p *PageContext) followingGuestState() {
	text := p.Assets.Text
	p.followingStateBlock("following", text.Following.GuestTitle, text.Following.GuestNote,
		p.signInActionLabel(), "user", followingSignInFocus, func() {
			p.host.openSignIn()
		})
}

func (p *PageContext) followingLoadingState() {
	text := p.Assets.Text
	p.followingStateBlock("following", text.Following.Loading, "", "", "", "", nil)
}

func (p *PageContext) followingFailedState(code provider.ErrorCode) {
	text := p.Assets.Text
	if code == provider.NeedsSignIn {
		p.followingStateBlock("following", text.Auth.AccountExpired, text.Following.GuestNote,
			p.signInActionLabel(), "user", followingSignInFocus, func() {
				p.host.openSignIn()
			})
		return
	}
	p.followingStateBlock("following", text.Following.LoadFailed, p.requestError(code), text.Retry, "refresh", followingRetryFocus, func() {
		p.host.Following.Retry()
	})
}

func (p *PageContext) followingCanceledState() {
	text := p.Assets.Text
	p.followingStateBlock("following", text.CanceledTitle, "", text.Retry, "refresh", followingRetryFocus, func() {
		p.host.Following.Retry()
	})
}

func (p *PageContext) followingEmptyCreators() {
	text := p.Assets.Text
	p.followingStateBlock("following", text.Following.EmptyCreatorsTitle, text.Following.EmptyCreatorsNote,
		text.Activity.DiscoverContent, "", followingDiscoverFocus, func() {
			p.State.Navigate(app.Route{Page: app.Home})
		})
}

func (p *PageContext) followingStateBlock(icon, title, note, action, actionIcon string, focus app.FocusID, run func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	style := buttonAppearance{
		height: 62, padding: 27, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 24, iconGap: 13,
		background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(80, 83, 40, 103), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Icon(p.Assets.Icon(icon)).Style(mygostyle.Width(65), mygostyle.Height(65), mygostyle.TextColor(paint(colors.Accent.Soft)))
		ui.Text(title).Style(mygostyle.Margin(28, 0, 16, 0), mygostyle.FontSize(36), mygostyle.FontWeight(450), mygostyle.LineHeight(1.39))
		if note != "" {
			ui.Text(note).Style(mygostyle.Margin(0, 0, 32, 0), mygostyle.FontSize(21), mygostyle.LineHeight(1.5), mygostyle.TextColor(paint(colors.Text.Muted)))
		}
		if action != "" && run != nil {
			p.styledButton(action, actionIcon, focus, followingStatusRegion, run, style).Style(mygostyle.AlignSelf(mygostyle.Center))
		}
	})
}

func (p *PageContext) openFollowingAll(kind followingAllKind) {
	if p.State.Push(app.Route{Page: app.FollowingAll}) {
		p.host.following.allSection = kind
		if feed := p.host.Following; feed != nil {
			snap := feed.Snapshot()
			items := snap.Updates
			if kind == followingAllLive {
				items = snap.LiveRooms
			}
			if len(items) != 0 {
				p.State.Focus = followingAllItemFocus(items[0].Ref)
				p.host.reveal = true
			}
		}
	}
}

type followingAllPage struct{}

func (followingAllPage) Render(p *PageContext) {
	v := p.host
	type followingAllKey struct {
		kind        followingAllKind
		feedRev     uint64
		itemsLen    int
		canLoadMore bool
		loading     bool
		loadErr     provider.ErrorCode
		theme       pageThemeKey
		localeRev   uint64
	}
	ui.DynamicOn(func() followingAllKey {
		v.followingSig.Get()
		kind := v.following.allSection
		var (
			feedRev     uint64
			itemsLen    int
			canLoadMore bool
			loading     bool
			loadErr     provider.ErrorCode
		)
		if v.Following != nil {
			snap := v.Following.Snapshot()
			feedRev = snap.Revision
			if kind == followingAllLive {
				itemsLen = len(snap.LiveRooms)
				canLoadMore = snap.CanLoadMoreLive()
				loading = snap.LiveLoading
				loadErr = snap.LiveError
			} else {
				itemsLen = len(snap.Updates)
				canLoadMore = snap.CanLoadMoreUpdates()
				loading = snap.UpdatesLoading
				loadErr = snap.UpdatesError
			}
		}
		return followingAllKey{
			kind:        kind,
			feedRev:     feedRev,
			itemsLen:    itemsLen,
			canLoadMore: canLoadMore,
			loading:     loading,
			loadErr:     loadErr,
			theme:       p.pageTheme(),
			localeRev:   v.localeSig.Get().rev,
		}
	}, func(followingAllKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderFollowingAll()
	})
}

func (p *PageContext) renderFollowingAll() {
	feed := p.host.Following
	text := p.Assets.Text
	kind := p.host.following.allSection
	title := text.Following.UpdatesTitle
	emptyNote := text.Following.EmptyUpdates
	emptyIcon := "following"
	if kind == followingAllLive {
		title = text.Following.LiveTitle
		emptyNote = text.Following.EmptyLive
		emptyIcon = "live"
	}
	var items []provider.MediaItem
	var canLoadMore, loading bool
	var loadErr string
	var loadMore func()
	if feed != nil {
		snap := feed.Snapshot()
		if kind == followingAllLive {
			items = snap.LiveRooms
			canLoadMore = snap.CanLoadMoreLive()
			loading = snap.LiveLoading
			loadErr = string(snap.LiveError)
			loadMore = feed.LoadMoreLive
		} else {
			items = snap.Updates
			canLoadMore = snap.CanLoadMoreUpdates()
			loading = snap.UpdatesLoading
			loadErr = string(snap.UpdatesError)
			loadMore = feed.LoadMoreUpdates
		}
	}
	p.renderShelfCollection(shelfCollectionSpec{
		key:         "following-all/" + string(kind),
		title:       title,
		countFormat: text.Activity.FolderCount,
		count:       len(items),
		grid:        shelfVideoGrid,
		backFocus:   followingAllBackFocus,
		retryFocus:  followingAllRetryFocus,
		itemPrefix:  "following-all/item/",
		itemFocus: func(index int) app.FocusID {
			return followingAllItemFocus(items[index].Ref)
		},
		artworkURLs: func(index int) []string {
			item := items[index]
			if kind != followingAllLive && item.Creator != nil && item.Creator.AvatarURL != "" {
				return []string{item.CoverURL, item.Creator.AvatarURL}
			}
			return []string{item.CoverURL}
		},
		renderCard: func(index int, id app.FocusID, region string, cardWidth float32) {
			size := catalogCardSize{
				width:  cardWidth,
				height: shelfVideoGrid.cardH,
				cover:  shelfVideoGrid.coverH,
				title:  21,
			}
			if kind == followingAllLive {
				p.followingLiveCard(id, region, items[index], size)
			} else {
				p.catalogCardInList(id, region, items[index], items, index, size, nil)
			}
		},
		emptyIcon:   emptyIcon,
		emptyNote:   emptyNote,
		canLoadMore: canLoadMore,
		loading:     loading,
		loadErr:     loadErr,
		moreFailed:  text.Following.MoreFailed,
		loadMore:    loadMore,
		retryMore:   loadMore,
	})
}
