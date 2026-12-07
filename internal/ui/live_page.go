package tvui

import (
	"net/url"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type liveAllKind string

const (
	liveAllRooms     liveAllKind = "rooms"
	liveAllFollowing liveAllKind = "following"
)

const (
	liveHeroPlayFocus     app.FocusID = "live/hero/play"
	liveHeroInfoFocus     app.FocusID = "live/hero/info"
	liveRoomsAllFocus     app.FocusID = "live/all/rooms"
	liveFollowingAllFocus app.FocusID = "live/all/following"
	liveRetryFocus        app.FocusID = "live/retry"
	liveAllBackFocus      app.FocusID = "live-all/back"
	liveAllRetryFocus     app.FocusID = "live-all/retry"

	liveHeaderRegion    = "live/header"
	liveHeroRegion      = "live/hero"
	liveRoomsRegion     = "live/rooms"
	liveFollowingRegion = "live/following"
	liveStatusRegion    = "live/status"

	liveHeaderHeight   float32 = 102
	liveHeroHeight     float32 = 440
	liveArtHeight      float32 = 780
	liveShelfHeaderH   float32 = 40
	liveShelfHeaderGap float32 = 25
	liveShelfCardPad   float32 = 6
)

type liveViewState struct {
	headerScroll    *ui.ScrollState
	roomsScroll     *ui.ScrollState
	followingScroll *ui.ScrollState
	featuredRef     provider.MediaRef
	allSection      liveAllKind
}

func (s *liveViewState) headerScrollState() *ui.ScrollState {
	if s.headerScroll == nil {
		s.headerScroll = ui.NewScrollState()
	}
	return s.headerScroll
}

func (s *liveViewState) roomsScrollState() *ui.ScrollState {
	if s.roomsScroll == nil {
		s.roomsScroll = ui.NewScrollState()
	}
	return s.roomsScroll
}

func (s *liveViewState) followingScrollState() *ui.ScrollState {
	if s.followingScroll == nil {
		s.followingScroll = ui.NewScrollState()
	}
	return s.followingScroll
}

func liveAreaFocus(id string) app.FocusID {
	if id == "" {
		return app.ContentAction
	}
	return app.FocusID("live/area/" + url.PathEscape(id))
}

func liveRoomCardFocus(shelf string, ref provider.MediaRef) app.FocusID {
	return app.FocusID("live/" + shelf + "/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func liveAllItemFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("live-all/item/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func syncLive(v *View) {
	if v.Live != nil {
		v.Live.EnsureLoaded()
	}
}

func (v *View) selectLiveArea(area string) {
	if v.Live == nil {
		return
	}
	v.live.roomsScroll = ui.NewScrollState()
	v.live.featuredRef = provider.MediaRef{}
	v.setCatalogFocus(v.activeScroll, liveAreaFocus(area), true)
	v.Live.SelectArea(area)
	v.Notify()
}

func (v *View) backFromLive() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	area := ""
	if v.Live != nil {
		area = v.Live.Snapshot().Area
	}
	tab := liveAreaFocus(area)
	if target := v.focus.item(tab); target == nil || target.group != liveHeaderRegion {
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

type livePage struct{}

func (livePage) Render(p *PageContext) {
	if p.Location.Page != app.Live {
		p.Outlet()
		return
	}
	v := p.host
	type livePageKey struct {
		liveRev    uint64
		entryID    string
		entriesRev uint64
		colors     uiColors
		localeRev  uint64
	}
	ui.DynamicOn(func() livePageKey {
		return livePageKey{
			liveRev:    v.liveSig.Get(),
			entryID:    v.entrySig.Get(),
			entriesRev: v.entriesSig.Get(),
			colors:     p.colors(),
			localeRev:  v.localeSig.Get().rev,
		}
	}, func(livePageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderLive()
	})
}

func (p *PageContext) renderLive() {
	catalog := p.host.Live
	entry, _ := p.State.Current()
	if catalog == nil || !entry.Capabilities.Has(provider.BrowseLive) {
		p.renderUnavailableContent()
		return
	}
	snap := catalog.Snapshot()
	p.restoreLiveFocus(snap)
	featured := p.liveFeaturedItem(snap)
	p.prepareLiveArtwork(snap, featured)
	p.liveRegions(snap)

	featuredRef := ui.NewMemo(func() provider.MediaRef {
		focus := p.host.focusSig.Get()
		item := p.liveFeaturedItemFor(focus, snap)
		if item == nil {
			return provider.MediaRef{}
		}
		return item.Ref
	})
	ui.Watch(featuredRef.Get, func(ref, _ provider.MediaRef) {
		if ref.ID != "" {
			p.host.live.featuredRef = ref
		}
		p.prepareLiveArtwork(snap, p.liveFeaturedItemFor(p.host.focusSig.Peek(), snap))
	})

	ui.Box().Key("live-page").Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		ui.Show(func() bool {
			return featuredRef.Get().ID != "" && p.scroll().Y() < liveArtHeight
		}, func() {
			ui.DynamicOn(featuredRef.Get, func(_ provider.MediaRef) {
				if cur := p.liveFeaturedItemFor(p.host.focusSig.Peek(), snap); cur != nil {
					p.liveBackdrop(*cur)
				}
			})
		})
		ui.Column().Key("live-content").Style(s.Width(s.Fill), s.Padding(0, 0, screenBottomInset, 0), s.ZIndex(1)).Children(func() {
			p.liveHeader(snap)
			switch {
			case snap.Phase == app.CatalogIdle || (snap.Phase == app.CatalogLoading && !snap.Loaded):
				p.liveStateBlock("live", p.Assets.Text.Live.Loading, "", "", "", "", nil)
				return
			case snap.Phase == app.CatalogFailed && !snap.Loaded:
				p.liveStateBlock("live", p.Assets.Text.Live.LoadFailed, p.requestError(snap.Error), p.Assets.Text.Retry, "refresh", liveRetryFocus, func() {
					catalog.Retry()
				})
				return
			case snap.Phase == app.CatalogCanceled && !snap.Loaded:
				p.liveStateBlock("live", p.Assets.Text.CanceledTitle, "", p.Assets.Text.Retry, "refresh", liveRetryFocus, func() {
					catalog.Retry()
				})
				return
			}
			ui.DynamicOn(featuredRef.Get, func(_ provider.MediaRef) {
				if cur := p.liveFeaturedItemFor(p.host.focusSig.Peek(), snap); cur != nil {
					p.liveHero(*cur)
				}
			})
			if len(snap.Rooms) == 0 && snap.Phase == app.CatalogReady {
				p.liveEmptyArea()
			} else {
				p.liveRoomShelf("rooms", p.Assets.Text.Live.RecommendedTitle, p.Assets.Text.Live.RecommendedNote,
					snap.Rooms, p.host.live.roomsScrollState(), liveRoomsAllFocus, liveRoomsRegion,
					snap.CanLoadMoreRooms(), snap.RoomsError, catalog.LoadMoreRooms, func() { p.openLiveAll(liveAllRooms) })
			}
			if len(snap.FollowingRooms) != 0 {
				p.liveRoomShelf("following", p.Assets.Text.Live.FollowingTitle, p.Assets.Text.Live.FollowingNote,
					snap.FollowingRooms, p.host.live.followingScrollState(), liveFollowingAllFocus, liveFollowingRegion,
					snap.CanLoadMoreFollowing(), snap.FollowingError, catalog.LoadMoreFollowing, func() { p.openLiveAll(liveAllFollowing) })
			}
		})
	})
}

func (p *PageContext) restoreLiveFocus(snap app.LiveSnapshot) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	tab := liveAreaFocus(snap.Area)
	if focus == liveRetryFocus && snap.Phase != app.CatalogFailed && snap.Phase != app.CatalogCanceled {
		p.State.Focus = tab
		p.host.reveal = true
		return
	}
	if strings.HasPrefix(string(focus), "live/rooms/") {
		for _, room := range snap.Rooms {
			if liveRoomCardFocus("rooms", room.Ref) == focus {
				return
			}
		}
		if len(snap.Rooms) != 0 {
			p.State.Focus = liveRoomCardFocus("rooms", snap.Rooms[0].Ref)
		} else {
			p.State.Focus = tab
		}
		p.host.reveal = true
		return
	}
	if strings.HasPrefix(string(focus), "live/following/") {
		for _, room := range snap.FollowingRooms {
			if liveRoomCardFocus("following", room.Ref) == focus {
				return
			}
		}
		if len(snap.FollowingRooms) != 0 {
			p.State.Focus = liveRoomCardFocus("following", snap.FollowingRooms[0].Ref)
		} else {
			p.State.Focus = tab
		}
		p.host.reveal = true
	}
}

func (p *PageContext) liveRegions(snap app.LiveSnapshot) {
	tab := liveAreaFocus(snap.Area)
	hasStatus := snap.Phase == app.CatalogIdle ||
		(snap.Phase == app.CatalogLoading && !snap.Loaded) ||
		(snap.Phase == app.CatalogFailed && !snap.Loaded) ||
		(snap.Phase == app.CatalogCanceled && !snap.Loaded)
	if hasStatus {
		p.region(liveHeaderRegion, focusEdges{app.Down: {Region: liveStatusRegion}})
		p.region(liveStatusRegion, focusEdges{app.Up: {Focus: tab, Region: liveHeaderRegion}})
		return
	}

	stride := homeShelfCardSize.width + homeShelfGap
	visibleRoomCard := func(shelf string, items []provider.MediaItem, scrollX float32) app.FocusID {
		if len(items) == 0 {
			return ""
		}
		first, _ := visibleItemRange(scrollX-4, p.Width-103, stride, len(items), 0)
		if first >= len(items) {
			first = len(items) - 1
		}
		return liveRoomCardFocus(shelf, items[first].Ref)
	}

	roomsDest := focusDestination{}
	if len(snap.Rooms) != 0 {
		roomsDest = focusDestination{
			Region: liveRoomsRegion,
			Resolve: func() app.FocusID {
				return visibleRoomCard("rooms", snap.Rooms, p.host.live.roomsScrollState().X())
			},
		}
	}
	followingDest := focusDestination{}
	if len(snap.FollowingRooms) != 0 {
		followingDest = focusDestination{
			Region: liveFollowingRegion,
			Resolve: func() app.FocusID {
				return visibleRoomCard("following", snap.FollowingRooms, p.host.live.followingScrollState().X())
			},
		}
	}
	belowHeader := roomsDest
	if belowHeader.Region == "" {
		belowHeader = followingDest
	}
	if snap.Hero != nil {
		belowHeader = focusDestination{Focus: liveHeroPlayFocus, Region: liveHeroRegion}
	}
	headerEdges := focusEdges{}
	if belowHeader.Region != "" {
		headerEdges[app.Down] = belowHeader
	}
	p.region(liveHeaderRegion, headerEdges)

	if snap.Hero != nil {
		heroEdges := focusEdges{app.Up: {Focus: tab, Region: liveHeaderRegion}}
		if roomsDest.Region != "" {
			heroEdges[app.Down] = roomsDest
		} else if followingDest.Region != "" {
			heroEdges[app.Down] = followingDest
		}
		p.region(liveHeroRegion, heroEdges)
	}

	if roomsDest.Region != "" {
		aboveRooms := focusDestination{Focus: tab, Region: liveHeaderRegion}
		if snap.Hero != nil {
			aboveRooms = focusDestination{Focus: liveHeroPlayFocus, Region: liveHeroRegion}
		}
		roomsEdges := focusEdges{app.Up: aboveRooms}
		if followingDest.Region != "" {
			roomsEdges[app.Down] = followingDest
		}
		p.region(liveRoomsRegion, roomsEdges)
	}

	if followingDest.Region != "" {
		aboveFollowing := roomsDest
		if aboveFollowing.Region == "" {
			if snap.Hero != nil {
				aboveFollowing = focusDestination{Focus: liveHeroPlayFocus, Region: liveHeroRegion}
			} else {
				aboveFollowing = focusDestination{Focus: tab, Region: liveHeaderRegion}
			}
		}
		p.region(liveFollowingRegion, focusEdges{app.Up: aboveFollowing})
	}
}

func (p *PageContext) liveFeaturedItem(snap app.LiveSnapshot) *provider.MediaItem {
	return p.liveFeaturedItemFor(p.State.Focus, snap)
}

func (p *PageContext) liveFeaturedItemFor(focus app.FocusID, snap app.LiveSnapshot) *provider.MediaItem {
	find := func(ref provider.MediaRef) *provider.MediaItem {
		if ref.ID == "" {
			return nil
		}
		if snap.Hero != nil && snap.Hero.Ref == ref {
			copyItem := *snap.Hero
			return &copyItem
		}
		for i := range snap.Rooms {
			if snap.Rooms[i].Ref == ref {
				copyItem := snap.Rooms[i]
				return &copyItem
			}
		}
		for i := range snap.FollowingRooms {
			if snap.FollowingRooms[i].Ref == ref {
				copyItem := snap.FollowingRooms[i]
				return &copyItem
			}
		}
		return nil
	}
	if strings.HasPrefix(string(focus), "live/rooms/") {
		for i := range snap.Rooms {
			if liveRoomCardFocus("rooms", snap.Rooms[i].Ref) == focus {
				p.host.live.featuredRef = snap.Rooms[i].Ref
				if snap.Hero != nil && snap.Hero.Ref == snap.Rooms[i].Ref {
					copyItem := *snap.Hero
					return &copyItem
				}
				copyItem := snap.Rooms[i]
				return &copyItem
			}
		}
	}
	if strings.HasPrefix(string(focus), "live/following/") {
		for i := range snap.FollowingRooms {
			if liveRoomCardFocus("following", snap.FollowingRooms[i].Ref) == focus {
				p.host.live.featuredRef = snap.FollowingRooms[i].Ref
				if snap.Hero != nil && snap.Hero.Ref == snap.FollowingRooms[i].Ref {
					copyItem := *snap.Hero
					return &copyItem
				}
				copyItem := snap.FollowingRooms[i]
				return &copyItem
			}
		}
	}
	if item := find(p.host.live.featuredRef); item != nil {
		return item
	}
	if snap.Hero != nil {
		copyItem := *snap.Hero
		return &copyItem
	}
	if len(snap.Rooms) != 0 {
		copyItem := snap.Rooms[0]
		return &copyItem
	}
	return nil
}

func (p *PageContext) prepareLiveArtwork(snap app.LiveSnapshot, featured *provider.MediaItem) {
	if p.host.Catalog == nil {
		return
	}
	var backdrops []string
	addBackdrop := func(item *provider.MediaItem) {
		if item == nil {
			return
		}
		if item.BackdropURL != "" {
			backdrops = append(backdrops, item.BackdropURL)
		} else if item.CoverURL != "" {
			backdrops = append(backdrops, item.CoverURL)
		}
	}
	addBackdrop(featured)
	if snap.Hero != nil && (featured == nil || snap.Hero.Ref != featured.Ref) {
		addBackdrop(snap.Hero)
	}
	if len(backdrops) != 0 {
		p.host.Catalog.PrepareBackdrops(backdrops)
	}
	if featured != nil && featured.CoverURL != "" {
		p.host.Catalog.PrepareArtwork([]string{featured.CoverURL})
	}
	if snap.Hero != nil && snap.Hero.CoverURL != "" {
		p.host.Catalog.PrepareArtwork([]string{snap.Hero.CoverURL})
	}
	urls := make([]string, 0, 20)
	viewport := p.Width - 103
	stride := homeShelfCardSize.width + homeShelfGap
	if len(snap.Rooms) != 0 {
		first, end := visibleItemRange(ui.Untrack(p.host.live.roomsScrollState().X), viewport, stride, len(snap.Rooms), 2)
		for i := first; i < end; i++ {
			if u := snap.Rooms[i].CoverURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	if len(snap.FollowingRooms) != 0 {
		first, end := visibleItemRange(ui.Untrack(p.host.live.followingScrollState().X), viewport, stride, len(snap.FollowingRooms), 2)
		for i := first; i < end; i++ {
			if u := snap.FollowingRooms[i].CoverURL; u != "" {
				urls = append(urls, u)
			}
		}
	}
	p.host.Catalog.PrepareArtwork(urls)
}

func (p *PageContext) liveBackdrop(hero provider.MediaItem) {
	canvas := p.Theme.Colors.Surface.Canvas
	backdropLoc := hero.BackdropURL
	if backdropLoc == "" {
		backdropLoc = hero.CoverURL
	}
	artMemo := ui.NewMemo(func() ui.ImageSource {
		p.host.artworkSig.Get()
		if backdropLoc != "" {
			if img := p.catalogBitmap(catalogImageKey{location: backdropLoc, backdrop: true}); img != nil {
				return img
			}
		}
		if hero.CoverURL != "" {
			if img := p.catalogCover(hero.CoverURL); img != nil {
				return img
			}
		}
		return nil
	})
	ui.Box().Key("live-backdrop").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(liveArtHeight), s.Overflow(s.Clip)).Children(func() {
		ui.Show(func() bool { return artMemo.Get() != nil }, func() {
			ui.Image(artMemo).Fit(ui.Cover).ObjectPosition(0.6, 0.35).Key("live-backdrop-img").Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.86))
		})
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: paint(canvas), At: 0},
				{Color: withAlpha(canvas, 0xdd), At: 0.32},
				{Color: s.Transparent, At: 0.78},
			},
		}))
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 0,
			Stops: []ui.GradientStop{
				{Color: paint(canvas), At: 0},
				{Color: withAlpha(canvas, 0xee), At: 0.14},
				{Color: s.Transparent, At: 0.75},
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

func liveAreaWidth(label string) float32 {
	runes := utf8.RuneCountInString(label)
	switch {
	case runes <= 2:
		return 98
	case runes == 3:
		return 123
	case runes == 4:
		return 148
	default:
		return 168
	}
}

func (p *PageContext) liveHeader(snap app.LiveSnapshot) {
	colors, d := p.Theme.Colors, p.uiColors()
	areas := snap.Areas
	if len(areas) == 0 {
		areas = []provider.LiveArea{{ID: "", Label: p.Assets.Text.Search.KindAll}}
	}
	ui.Box().Key("live-header").Style(s.Width(s.Fill), s.Height(liveHeaderHeight)).Children(func() {
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Position(s.Absolute), s.Top(45), s.Left(78), s.Right(48), s.Height(61)).Key("live-area-tabs").
			TrackScroll(p.host.live.headerScrollState()).Children(func() {
			ui.Row().Style(s.Height(61), s.Gap(18), s.Padding(0, 24, 0, 0), s.Align(s.Center)).Children(func() {
				for _, area := range areas {
					area := area
					id := liveAreaFocus(area.ID)
					selected := area.ID == snap.Area
					baseBg, baseInk := s.Transparent, paint(colors.Text.Muted)
					if selected {
						baseBg, baseInk = withAlpha(colors.Text.Primary, 0x12), paint(colors.Text.Primary)
					}
					w := liveAreaWidth(area.Label)
					val := area.ID
					btn := ui.Button("").Key(string(id)).Label(area.Label).Style(
						s.Width(w), s.Height(61), s.NoShrink(true), s.Padding(0, 0), s.Radius(30),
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
						OnClick(func() { p.dispatch(func() { p.host.selectLiveArea(val) }) })
					p.bind(btn, id, liveHeaderRegion)
					btn.Children(func() {
						ui.Text(area.Label).Style(s.FontSize(24), s.LetterSpacing(1), s.SingleLine(true))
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
		})
	})
}

func (p *PageContext) liveHero(hero provider.MediaItem) {
	colors, text, d := p.Theme.Colors, p.Assets.Text, p.uiColors()
	ui.Box().Key("live-hero").Style(s.Width(s.Fill), s.Height(liveHeroHeight)).Children(func() {
		ui.Column().Style(s.Position(s.Absolute), s.Top(46), s.Left(103), s.Width(920)).Children(func() {
			ui.Row().Style(s.Height(22), s.Gap(15), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(24), s.Height(1), s.Background(paint(colors.Accent.Soft)))
				ui.Text(text.Live.Eyebrow).Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(4), s.TextColor(paint(colors.Text.Secondary)))
			})
			ui.Text(hero.Title).Style(s.Margin(14, 0, 14, 0), s.FontSize(72), s.FontWeight(650), s.LetterSpacing(2), s.LineHeight(1.18), s.SingleLine(true))
			ui.Row().Style(s.Height(32), s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Padding(5, 10), s.Gap(6), s.Align(s.Center), s.Radius(5), s.Background(paint(colors.Accent.Primary))).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(paint(colors.Accent.Foreground)))
					ui.Text(text.Live.LiveNow).Style(s.FontSize(13), s.FontWeight(650), s.LetterSpacing(0.8), s.TextColor(paint(colors.Accent.Foreground)))
				})
				if hero.Category != "" {
					ui.Text(hero.Category).Style(s.FontSize(19), s.TextColor(d.secondaryText))
				}
				if hero.Views != nil && *hero.Views > 0 {
					if hero.Category != "" {
						ui.Box().Style(s.Width(3), s.Height(3), s.Radius(1.5), s.Background(d.secondaryText))
					}
					ui.Text(catalogViews(*hero.Views, text.Home)+" "+text.Live.Viewers).Style(s.FontSize(19), s.TextColor(d.secondaryText))
				}
			})
			subtitle := hero.Subtitle
			if subtitle == "" && hero.Creator != nil {
				subtitle = hero.Creator.Name
			}
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Margin(16, 0, 24, 0), s.MaxWidth(690), s.FontSize(21), s.LineHeight(1.7), s.MaxLines(2), s.TextColor(paint(colors.Text.Secondary)))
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
				p.styledButton(text.Live.EnterRoom, "play", liveHeroPlayFocus, liveHeroRegion, func() {
					p.openLivePlayback(hero, false)
				}, primaryStyle)
				p.styledButton(text.Home.Details, "info", liveHeroInfoFocus, liveHeroRegion, func() {
					p.openLivePlayback(hero, true)
				}, secondaryStyle)
			})
		})
	})
}

func (p *PageContext) liveRoomShelf(key, title, note string, items []provider.MediaItem, scroll *ui.ScrollState, seeAllFocus app.FocusID, region string, canLoadMore bool, loadErr provider.ErrorCode, loadMore, onSeeAll func()) {
	colors, text := p.Theme.Colors, p.Assets.Text
	ui.Column().Key("live-shelf/"+key).Style(s.Width(s.Fill), s.Padding(25, 0, 34, 103)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 79, 0, 0), s.Height(liveShelfHeaderH), s.Gap(18), s.Align(s.Center)).Children(func() {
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
		ui.Box().Style(s.Height(liveShelfHeaderGap))
		cardWidth := homeShelfCardSize.width
		viewport := p.Width - 103
		stride := cardWidth + homeShelfGap
		totalWidth := float32(4) + float32(len(items))*stride - homeShelfGap + 83

		type liveWindowKey struct {
			first   int
			end     int
			focused int
		}
		windowMemo := ui.NewMemo(func() liveWindowKey {
			first, end := visibleItemRange(scroll.X()-4, viewport, stride, len(items), 2)
			focused := -1
			focus := p.host.focusSig.Get()
			for i, item := range items {
				if focus == liveRoomCardFocus(key, item.Ref) {
					focused = i
					break
				}
			}
			return liveWindowKey{first: first, end: end, focused: focused}
		})
		ui.Watch(windowMemo.Get, func(k liveWindowKey, _ liveWindowKey) {
			if p.host.Live != nil {
				snap := p.host.Live.Snapshot()
				p.prepareLiveArtwork(snap, p.liveFeaturedItemFor(p.host.focusSig.Peek(), snap))
			}
			if p.active && canLoadMore && loadMore != nil {
				nearEnd := (k.focused >= 0 && k.focused >= len(items)-3) ||
					k.end >= len(items)
				if nearEnd {
					loadMore()
				}
			}
		})

		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(homeCardHeight+liveShelfCardPad)).Key("live-strip/" + key).
			TrackScroll(scroll).Children(func() {
			ui.Box().Style(s.Width(max(totalWidth, viewport)), s.Height(homeCardHeight+liveShelfCardPad)).Children(func() {
				virtualFor(func() []int {
					k := windowMemo.Get()
					return virtualWindowIndices(k.first, k.end, k.focused, 1, len(items))
				}, func(i int) {
					item := items[i]
					id := liveRoomCardFocus(key, item.Ref)
					ui.Box().Key("live-slot/"+string(id)).
						Style(s.Position(s.Absolute), s.Top(liveShelfCardPad), s.Left(4+float32(i)*stride), s.Width(cardWidth), s.Height(homeCardHeight)).Children(func() {
						p.liveRoomCard(id, region, item, homeShelfCardSize)
					})
				})
			})
		})
		if loadErr != "" {
			ui.Text(text.Live.MoreFailed).Style(s.Margin(8, 0, 0, 4), s.FontSize(18), s.TextColor(paint(colors.Status.Error.Foreground)))
		}
	})
}

func (p *PageContext) liveRoomCard(id app.FocusID, region string, item provider.MediaItem, size catalogCardSize) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text
	card := ui.Button("").Key(string(id)).Style(s.Width(size.width), s.Height(size.height), s.NoShrink(true), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).Label(item.Title).
		OnClick(func() { p.dispatch(func() { p.openLivePlayback(item, false) }) })
	p.bind(card, id, region)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			cover := ui.Box().Key("live-cover").Style(s.Width(s.Fill), s.Height(size.cover), s.Radius(13), s.Overflow(s.Clip), s.Background(d.coverFill))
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
						s.Width(s.Fill), s.Height(s.Fill),
						s.Scale(zoom.Get),
					)
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: s.Transparent, At: 0.55}},
					}))
				})
				ui.Row().Style(s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(1), s.Padding(4, 8), s.Gap(6), s.Align(s.Center), s.Radius(4), s.Background(paint(colors.Accent.Primary))).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(paint(colors.Accent.Foreground)))
					ui.Text(text.Following.LiveBadge).Style(s.FontSize(11), s.FontWeight(650), s.LetterSpacing(1), s.TextColor(paint(colors.Accent.Foreground)))
				})
				if item.Views != nil && *item.Views > 0 {
					ui.Text(catalogViews(*item.Views, text.Home)).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(12), s.ZIndex(1), s.FontSize(14), s.LetterSpacing(0.7), s.TextColor(paint(colors.Playback.Foreground)))
				}
				ringColor := ui.AnimateColorTo(func() s.Color {
					if p.isFocused(id) {
						return paint(colors.Focus.Ring)
					}
					return s.Transparent
				}, ui.Animation{Duration: focusDuration, NonMotion: true})
				ui.Box().Key("live-focus").Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1), s.Radius(13),
					s.BorderWidth(4), s.BorderColor(ringColor.Get),
				)
			})
			ui.Text(item.Title).Style(s.Width(s.Fill), s.Margin(16, 0, 9, 0), s.FontSize(size.title), s.FontWeight(500), s.LetterSpacing(0.3), s.SingleLine(true))
			p.followingLiveMetadata(item)
		})
	})
}

func (p *PageContext) liveEmptyArea() {
	colors, text := p.Theme.Colors, p.Assets.Text.Live
	ui.Column().Style(s.Width(s.Fill), s.Padding(80, 83, 40, 103), s.Align(s.Center)).Children(func() {
		ui.Icon(p.Assets.Icon("live")).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
		ui.Text(text.EmptyArea).Style(s.Margin(28, 0, 14, 0), s.FontSize(34), s.FontWeight(450), s.LineHeight(1.39))
		ui.Text(text.EmptyAreaNote).Style(s.FontSize(21), s.LineHeight(1.5), s.TextColor(paint(colors.Text.Muted)))
	})
}

func (p *PageContext) liveStateBlock(icon, title, note, action, actionIcon string, focus app.FocusID, run func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	style := buttonAppearance{
		height: 62, padding: 27, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 24, iconGap: 13,
		background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(80, 83, 40, 103), s.Align(s.Center)).Children(func() {
		ui.Icon(p.Assets.Icon(icon)).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
		ui.Text(title).Style(s.Margin(28, 0, 16, 0), s.FontSize(36), s.FontWeight(450), s.LineHeight(1.39))
		if note != "" {
			ui.Text(note).Style(s.Margin(0, 0, 32, 0), s.FontSize(21), s.LineHeight(1.5), s.TextColor(paint(colors.Text.Muted)))
		}
		if action != "" && run != nil {
			p.styledButton(action, actionIcon, focus, liveStatusRegion, run, style).Style(s.AlignSelf(s.Center))
		}
	})
}

func (p *PageContext) openLiveAll(kind liveAllKind) {
	if p.State.Push(app.Route{Page: app.LiveAll}) {
		p.host.live.allSection = kind
		if catalog := p.host.Live; catalog != nil {
			snap := catalog.Snapshot()
			items := snap.Rooms
			if kind == liveAllFollowing {
				items = snap.FollowingRooms
			}
			if len(items) != 0 {
				p.State.Focus = liveAllItemFocus(items[0].Ref)
				p.host.reveal = true
			}
		}
	}
}

type liveAllPage struct{}

func (liveAllPage) Render(p *PageContext) {
	v := p.host
	type liveAllKey struct {
		liveRev   uint64
		colors    uiColors
		localeRev uint64
	}
	ui.DynamicOn(func() liveAllKey {
		return liveAllKey{
			liveRev:   v.liveSig.Get(),
			colors:    p.colors(),
			localeRev: v.localeSig.Get().rev,
		}
	}, func(liveAllKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderLiveAll()
	})
}

func (p *PageContext) renderLiveAll() {
	catalog := p.host.Live
	text := p.Assets.Text
	kind := p.host.live.allSection
	title := text.Live.RecommendedTitle
	if kind == liveAllFollowing {
		title = text.Live.FollowingTitle
	}
	var items []provider.MediaItem
	var canLoadMore, loading bool
	var loadErr string
	var loadMore func()
	if catalog != nil {
		snap := catalog.Snapshot()
		if kind == liveAllFollowing {
			items = snap.FollowingRooms
			canLoadMore = snap.CanLoadMoreFollowing()
			loading = snap.FollowingLoading
			loadErr = string(snap.FollowingError)
			loadMore = catalog.LoadMoreFollowing
		} else {
			items = snap.Rooms
			canLoadMore = snap.CanLoadMoreRooms()
			loading = snap.RoomsLoading
			loadErr = string(snap.RoomsError)
			loadMore = catalog.LoadMoreRooms
		}
	}
	p.renderShelfCollection(shelfCollectionSpec{
		key:         "live-all/" + string(kind),
		title:       title,
		countFormat: text.Activity.FolderCount,
		count:       len(items),
		grid:        shelfVideoGrid,
		backFocus:   liveAllBackFocus,
		retryFocus:  liveAllRetryFocus,
		itemPrefix:  "live-all/item/",
		itemFocus: func(index int) app.FocusID {
			return liveAllItemFocus(items[index].Ref)
		},
		artworkURLs: func(index int) []string {
			return []string{items[index].CoverURL}
		},
		renderCard: func(index int, id app.FocusID, region string, cardWidth float32) {
			size := catalogCardSize{
				width:  cardWidth,
				height: shelfVideoGrid.cardH,
				cover:  shelfVideoGrid.coverH,
				title:  21,
			}
			p.liveRoomCard(id, region, items[index], size)
		},
		emptyIcon:   "live",
		emptyNote:   text.Live.EmptyArea,
		canLoadMore: canLoadMore,
		loading:     loading,
		loadErr:     loadErr,
		moreFailed:  text.Live.MoreFailed,
		loadMore:    loadMore,
		retryMore:   loadMore,
	})
}
