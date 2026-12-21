package tvui

import (
	"context"

	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	creatorFollowFocus  app.FocusID = "creator/follow"
	creatorPrivateFocus app.FocusID = "creator/private"
	creatorRetryFocus   app.FocusID = "creator/retry"
	creatorMoreRetry    app.FocusID = "creator/more-retry"

	creatorHeaderRegion  = "creator/header"
	creatorTabsRegion    = "creator/tabs"
	creatorContentRegion = "creator/content"

	creatorCoverHeight = 600
	creatorOverviewMin = 490
	creatorInset       = 110
	creatorContentTop  = 603
	creatorVideoCols   = 4
	creatorVideoGapX   = 30
	creatorVideoGapY   = 35
	creatorVideoCover  = 208
	creatorVideoHeight = 281
	creatorPostCols    = 2
	creatorPostGap     = 32
	creatorPostCover   = 235
)

func creatorTabFocus(tab provider.CreatorTab) app.FocusID {
	return app.FocusID("creator/tab/" + string(tab))
}

func creatorVideoFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("creator/video/" + string(ref.Kind) + "/" + ref.ID)
}

func creatorPostFocus(id string) app.FocusID {
	return app.FocusID("creator/post/" + id)
}

func creatorCollectionCardFocus(collectionID string, ref provider.MediaRef) app.FocusID {
	return app.FocusID("creator/col/" + collectionID + "/" + string(ref.Kind) + "/" + ref.ID)
}

type creatorPage struct{}

type creatorTabData struct {
	loaded      bool
	loading     bool
	appending   bool
	stalled     bool
	failure     provider.ErrorCode
	nextCursor  string
	items       []provider.MediaItem
	posts       []provider.CreatorPost
	collections []provider.CreatorCollection
	cancel      context.CancelFunc
}

func (d *creatorTabData) cancelLoad() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.loading = false
	d.appending = false
}

func (d *creatorTabData) canLoadMore() bool {
	return d.loaded && !d.loading && d.failure == "" && d.nextCursor != "" && !d.stalled
}

type creatorState struct {
	seed              provider.Creator
	profile           provider.CreatorProfile
	profileLoaded     bool
	profileLoading    bool
	profileFailure    provider.ErrorCode
	profileCancel     context.CancelFunc
	account           string
	tab               provider.CreatorTab
	videos            creatorTabData
	posts             creatorTabData
	collections       creatorTabData
	followPending     context.CancelFunc
	signInAction      func()
	afterLoad         func()
	feedback          videoDetailFeedback
	entrance          videoDetailEntrance
	collectionScrolls map[string]*ui.ScrollState
}

func (s *creatorState) close() {
	if s == nil {
		return
	}
	if s.profileCancel != nil {
		s.profileCancel()
		s.profileCancel = nil
	}
	if s.followPending != nil {
		s.followPending()
		s.followPending = nil
	}
	s.videos.cancelLoad()
	s.posts.cancelLoad()
	s.collections.cancelLoad()
	s.signInAction = nil
	s.afterLoad = nil
}

func (s *creatorState) tabData(tab provider.CreatorTab) *creatorTabData {
	switch tab {
	case provider.CreatorTabVideos:
		return &s.videos
	case provider.CreatorTabPosts:
		return &s.posts
	case provider.CreatorTabCollections:
		return &s.collections
	default:
		return nil
	}
}

func (s *creatorState) visibleTabs() []provider.CreatorTab {
	if len(s.profile.Tabs) != 0 {
		return s.profile.Tabs
	}
	if !s.profileLoaded {
		return []provider.CreatorTab{provider.CreatorTabVideos}
	}
	return []provider.CreatorTab{provider.CreatorTabVideos, provider.CreatorTabAbout}
}

func (v *View) canOpenCreator(creator *provider.Creator) bool {
	if creator == nil || strings.TrimSpace(creator.ID) == "" {
		return false
	}
	entry, _ := v.State.Current()
	return entry.Capabilities.Has(provider.ReadCreator)
}

func (p *PageContext) canOpenCreator(creator *provider.Creator) bool {
	return p.host.canOpenCreator(creator)
}

func (p *PageContext) openCreator(creator provider.Creator) {
	if !p.canOpenCreator(&creator) {
		return
	}
	view := p.host
	if p.State.Page == app.Creator && view.creator != nil && view.creator.seed.ID == creator.ID {
		return
	}
	layers := p.State.Layers()
	if !p.State.Push(app.Route{Page: app.Creator}) {
		return
	}
	if view.creator != nil {
		view.creatorStack = append(view.creatorStack, view.creator)
	}
	state := &creatorState{
		seed:    creator,
		profile: provider.CreatorProfile{Creator: creator},
		tab:     provider.CreatorTabVideos,
	}
	if len(layers) == 1 {
		state.entrance.from = layers[0]
	}
	view.creator = state
	entry, _ := p.State.Current()
	if !entry.Capabilities.Has(provider.FollowCreator) {
		if entry.Capabilities.Has(provider.ReadPrivateMessages) && view.PrivateMessages != nil {
			view.State.Focus = creatorPrivateFocus
		} else {
			view.State.Focus = creatorTabFocus(provider.CreatorTabVideos)
		}
	}
	view.reveal = true
	view.loadCreatorInitial(state)
}

func (v *View) closeAllCreators() {
	if v.creator != nil {
		v.creator.close()
		v.creator = nil
	}
	for _, saved := range v.creatorStack {
		saved.close()
	}
	v.creatorStack = nil
}

func (v *View) leaveCreator() {
	needed := v.State.RouteCount(app.Creator)
	have := len(v.creatorStack)
	if v.creator != nil {
		have++
	}
	for have > needed {
		if v.creator != nil {
			v.creator.close()
			v.creator = nil
		}
		if len(v.creatorStack) > 0 {
			last := len(v.creatorStack) - 1
			v.creator = v.creatorStack[last]
			v.creatorStack[last] = nil
			v.creatorStack = v.creatorStack[:last]
		}
		have--
	}
}

func syncCreator(v *View) {
	state := v.creator
	if state == nil {
		return
	}
	currentAccount := ""
	if v.Auth != nil {
		currentAccount = v.Auth.Accounts().CurrentID
	}
	if state.account != currentAccount {
		if state.followPending != nil {
			state.followPending()
			state.followPending = nil
		}
		state.afterLoad = nil
		v.loadCreatorInitial(state)
	}
}

func (v *View) loadCreatorInitial(state *creatorState) {
	if state == nil || v.Catalog == nil {
		return
	}
	if state.profileCancel != nil {
		state.profileCancel()
	}
	state.videos.cancelLoad()
	state.posts.cancelLoad()
	state.collections.cancelLoad()
	if v.Auth != nil {
		state.account = v.Auth.Accounts().CurrentID
	}
	state.profileLoading = true
	state.profileFailure = ""
	state.videos = creatorTabData{loading: state.tab == provider.CreatorTabVideos}
	state.posts = creatorTabData{loading: state.tab == provider.CreatorTabPosts}
	state.collections = creatorTabData{loading: state.tab == provider.CreatorTabCollections}
	tab := state.tab
	if tab == "" {
		tab = provider.CreatorTabVideos
		state.tab = tab
	}
	req := provider.CreatorRequest{
		CreatorID:      state.seed.ID,
		Tab:            tab,
		IncludeProfile: true,
	}
	state.profileCancel = v.Catalog.ReadCreator(req, func(page provider.CreatorPage, err error) {
		state.profileCancel = nil
		state.profileLoading = false
		if data := state.tabData(tab); data != nil {
			data.loading = false
		}
		if err != nil {
			code := provider.CodeOf(err)
			state.profileFailure = code
			state.afterLoad = nil
			if data := state.tabData(tab); data != nil {
				data.failure = code
			}
			v.NotifyCreator()
			return
		}
		if page.Profile != nil {
			mergeCreatorProfile(&state.profile, *page.Profile)
			state.profileLoaded = true
		}
		if data := state.tabData(tab); data != nil {
			applyCreatorTabPage(data, tab, page, false, "")
		}
		tabs := state.visibleTabs()
		if !slices.Contains(tabs, state.tab) && len(tabs) != 0 {
			state.tab = tabs[0]
		}
		resume := state.afterLoad
		state.afterLoad = nil
		if resume != nil && v.State.Page == app.Creator && v.creator == state {
			v.dispatch(resume)
		} else {
			v.NotifyCreator()
		}
	})
}

func mergeCreatorProfile(dst *provider.CreatorProfile, src provider.CreatorProfile) {
	if src.Creator.AvatarURL == "" {
		src.Creator.AvatarURL = dst.Creator.AvatarURL
	}
	if src.BackdropURL == "" {
		src.BackdropURL = dst.BackdropURL
	}
	if src.Category == "" {
		src.Category = dst.Category
	}
	*dst = src
}

func applyCreatorTabPage(data *creatorTabData, tab provider.CreatorTab, page provider.CreatorPage, appendPage bool, requestedCursor string) {
	nextCursor := page.NextCursor
	if nextCursor == requestedCursor {
		nextCursor = ""
	}
	data.loaded = true
	data.loading = false
	data.appending = false
	data.failure = ""
	data.nextCursor = nextCursor
	var added bool
	switch tab {
	case provider.CreatorTabVideos:
		if !appendPage {
			data.items = slices.Clone(page.Items)
			added = len(data.items) > 0
		} else {
			seen := make(map[provider.MediaRef]struct{}, len(data.items)+len(page.Items))
			for _, item := range data.items {
				seen[item.Ref] = struct{}{}
			}
			for _, item := range page.Items {
				if _, exists := seen[item.Ref]; exists {
					continue
				}
				seen[item.Ref] = struct{}{}
				data.items = append(data.items, item)
				added = true
			}
		}
	case provider.CreatorTabPosts:
		if !appendPage {
			data.posts = slices.Clone(page.Posts)
			added = len(data.posts) > 0
		} else {
			seen := make(map[string]struct{}, len(data.posts)+len(page.Posts))
			for _, post := range data.posts {
				seen[post.ID] = struct{}{}
			}
			for _, post := range page.Posts {
				if _, exists := seen[post.ID]; exists {
					continue
				}
				seen[post.ID] = struct{}{}
				data.posts = append(data.posts, post)
				added = true
			}
		}
	case provider.CreatorTabCollections:
		if !appendPage {
			data.collections = slices.Clone(page.Collections)
			added = len(data.collections) > 0
		} else {
			seen := make(map[string]struct{}, len(data.collections)+len(page.Collections))
			for _, col := range data.collections {
				seen[col.ID] = struct{}{}
			}
			for _, col := range page.Collections {
				if _, exists := seen[col.ID]; exists {
					continue
				}
				seen[col.ID] = struct{}{}
				data.collections = append(data.collections, col)
				added = true
			}
		}
	}
	data.stalled = appendPage && !added
}

func (v *View) loadCreatorTab(state *creatorState, tab provider.CreatorTab, appendPage bool) {
	if state == nil || v.Catalog == nil {
		return
	}
	data := state.tabData(tab)
	if data == nil {
		return
	}
	if appendPage && !data.canLoadMore() {
		return
	}
	if !appendPage && data.loading {
		return
	}
	cursor := ""
	if appendPage {
		cursor = data.nextCursor
	}
	data.cancelLoad()
	data.loading = true
	data.appending = appendPage
	data.failure = ""
	data.stalled = false
	req := provider.CreatorRequest{
		CreatorID: state.seed.ID,
		Tab:       tab,
		Cursor:    cursor,
	}
	data.cancel = v.Catalog.ReadCreator(req, func(page provider.CreatorPage, err error) {
		data.cancel = nil
		data.loading = false
		if err != nil {
			data.failure = provider.CodeOf(err)
			v.NotifyCreator()
			return
		}
		if page.Profile != nil {
			mergeCreatorProfile(&state.profile, *page.Profile)
			state.profileLoaded = true
		}
		applyCreatorTabPage(data, tab, page, appendPage, cursor)
		v.NotifyCreator()
	})
}

func (v *View) selectCreatorTab(tab provider.CreatorTab, direction app.Direction) {
	state := v.creator
	if state == nil {
		return
	}
	state.tab = tab
	v.moveFocus(creatorTabFocus(tab), direction, false)
	if data := state.tabData(tab); data != nil && !data.loaded && !data.loading {
		v.loadCreatorTab(state, tab, false)
	}
	v.Notify()
}

func (p *PageContext) toggleCreatorFollow() {
	state := p.host.creator
	if state == nil {
		return
	}
	entry, _ := p.State.Current()
	if !entry.Capabilities.Has(provider.FollowCreator) {
		return
	}
	if p.host.Auth != nil && p.host.Auth.Accounts().CurrentID == "" {
		p.openCreatorSignIn(func() {
			if p.host.creator == state && !state.profile.Creator.Following {
				p.performCreatorFollow(state, true)
			}
		})
		return
	}
	p.performCreatorFollow(state, !state.profile.Creator.Following)
}

func (p *PageContext) openCreatorSignIn(action func()) bool {
	p.host.openSignIn()
	if !isSignInPage(p.State.Page) || p.host.creator == nil {
		return false
	}
	p.host.creator.signInAction = action
	return true
}

func (v *View) resumeCreatorAfterSignIn(action func()) {
	if v.State.Page != app.Creator || v.creator == nil || v.Auth == nil || v.Auth.Accounts().CurrentID == "" {
		return
	}
	syncCreator(v)
	state := v.creator
	if state.profileLoading {
		state.afterLoad = action
	} else if state.profileFailure == "" {
		v.dispatch(action)
	}
}

func (p *PageContext) performCreatorFollow(state *creatorState, enabled bool) {
	if state.followPending != nil || p.host.Catalog == nil {
		return
	}
	text := p.Assets.Text.Detail
	req := provider.CreatorFollowRequest{CreatorID: state.seed.ID, Enabled: enabled}
	state.followPending = p.host.Catalog.FollowCreator(req, func(result provider.CreatorFollowResult, err error) {
		state.followPending = nil
		if err != nil {
			if provider.CodeOf(err) == provider.NeedsSignIn && p.State.Page == app.Creator {
				p.openCreatorSignIn(func() {
					if p.host.creator == state && state.profile.Creator.Following != enabled {
						p.performCreatorFollow(state, enabled)
					}
				})
				return
			}
			state.feedback = videoDetailFeedback{text: p.videoOperationError(err, text.UpdateFailed)}
			p.host.NotifyCreator()
			p.host.NotifyFeedback()
			return
		}
		p.host.syncCreatorFollowing(state.profile.Creator, result.Following)
		if result.Following {
			state.feedback = videoDetailFeedback{text: text.Followed}
		} else {
			state.feedback = videoDetailFeedback{text: text.Unfollowed}
		}
		p.host.NotifyCreator()
		p.host.NotifyFeedback()
	})
}

func (v *View) syncCreatorFollowing(creator provider.Creator, following bool) {
	creatorID := creator.ID
	if creatorID == "" {
		return
	}
	updateCreator := func(s *creatorState) {
		if s != nil && s.seed.ID == creatorID {
			s.seed.Following = following
			s.profile.Creator.Following = following
		}
	}
	updateCreator(v.creator)
	for _, s := range v.creatorStack {
		updateCreator(s)
	}
	syncItemFollowing := func(item *provider.MediaItem) {
		if item.Creator != nil && item.Creator.ID == creatorID {
			copied := *item.Creator
			copied.Following = following
			item.Creator = &copied
		}
		for i := range item.Creators {
			if item.Creators[i].ID == creatorID {
				item.Creators[i].Following = following
			}
		}
	}
	updateDetail := func(d *videoDetailState) {
		syncItemFollowing(&d.seed)
		syncItemFollowing(&d.item)
		for i := range d.previous {
			syncItemFollowing(&d.previous[i].seed)
			syncItemFollowing(&d.previous[i].item)
		}
	}
	updateDetail(&v.videoDetail)
	for i := range v.videoDetailStack {
		updateDetail(&v.videoDetailStack[i])
	}
	if v.Following != nil {
		v.Following.SyncFollow(creator, following)
	}
	if v.Live != nil {
		v.Live.SyncFollow(creatorID, following)
	}
	for i := range v.player.items {
		syncItemFollowing(&v.player.items[i].item)
	}
}

func (creatorPage) Render(p *PageContext) {
	v := p.host
	type creatorPageKey struct {
		creatorRev uint64
		authRev    uint64
		theme      pageThemeKey
		localeRev  uint64
	}
	ui.DynamicOn(func() creatorPageKey {
		return creatorPageKey{
			creatorRev: v.creatorSig.Get(),
			authRev:    v.authSig.Get(),
			theme:      p.pageTheme(),
			localeRev:  v.localeSig.Get().rev,
		}
	}, func(creatorPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderCreator()
	})
}

func (p *PageContext) renderCreator() {
	state := p.host.creator
	if state == nil {
		return
	}
	entry, _ := p.State.Current()
	canFollow := entry.Capabilities.Has(provider.FollowCreator)
	canPrivate := entry.Capabilities.Has(provider.ReadPrivateMessages) && p.host.PrivateMessages != nil
	headerFocus := app.FocusID("")
	if canFollow {
		headerFocus = creatorFollowFocus
	} else if canPrivate {
		headerFocus = creatorPrivateFocus
	}
	tabs := state.visibleTabs()
	if !slices.Contains(tabs, state.tab) && len(tabs) != 0 {
		state.tab = tabs[0]
	}
	if p.active && ((p.State.Focus == creatorFollowFocus && !canFollow) || (p.State.Focus == creatorPrivateFocus && !canPrivate)) {
		if headerFocus != "" {
			p.State.Focus = headerFocus
		} else if len(tabs) != 0 {
			p.State.Focus = creatorTabFocus(state.tab)
		}
		p.host.reveal = true
	}

	p.prepareCreatorArtwork(state)
	p.region(creatorHeaderRegion, focusEdges{app.Down: {Focus: creatorTabFocus(state.tab)}})
	p.region(creatorTabsRegion, focusEdges{app.Up: {Focus: headerFocus}})
	p.region(creatorContentRegion, focusEdges{app.Up: {Focus: creatorTabFocus(state.tab)}})

	ui.Box().Key("creator-page").Style(style.Width(style.Fill), style.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.creatorArtwork(state)
		ui.Column().Style(style.Width(style.Fill), style.ZIndex(1)).Children(func() {
			p.creatorOverview(state, canFollow, canPrivate)
			p.creatorTabs(state, tabs, headerFocus)
			ui.Column().Style(style.Width(style.Fill), style.Margin(35, 0, 0, 0)).Children(func() {
				p.creatorSection(state)
			})
		})
	})
}

func (p *PageContext) prepareCreatorArtwork(state *creatorState) {
	if p.host.Catalog == nil {
		return
	}
	covers := make([]string, 0, 24)
	if state.profile.Creator.AvatarURL != "" {
		covers = append(covers, state.profile.Creator.AvatarURL)
	}
	switch state.tab {
	case provider.CreatorTabVideos:
		items := state.videos.items
		if len(items) != 0 {
			firstRow, endRow := creatorVisibleVideoRows(ui.Untrack(p.scroll().Y), p.Height, len(items))
			start := firstRow * creatorVideoCols
			end := min(len(items), endRow*creatorVideoCols)
			for _, item := range items[start:end] {
				if item.CoverURL != "" {
					covers = append(covers, item.CoverURL)
				}
			}
		}
	case provider.CreatorTabPosts:
		for _, post := range state.posts.posts[:min(len(state.posts.posts), 12)] {
			if post.Item != nil && post.Item.CoverURL != "" {
				covers = append(covers, post.Item.CoverURL)
			} else if post.ImageURL != "" {
				covers = append(covers, post.ImageURL)
			}
		}
	case provider.CreatorTabCollections:
		for _, col := range state.collections.collections[:min(len(state.collections.collections), 6)] {
			for _, item := range col.Items[:min(len(col.Items), 6)] {
				if item.CoverURL != "" {
					covers = append(covers, item.CoverURL)
				}
			}
		}
	}
	p.host.Catalog.PrepareArtwork(covers)
	if state.profile.BackdropURL != "" {
		p.host.Catalog.PrepareBackdrops([]string{state.profile.BackdropURL})
	}
}

func (p *PageContext) creatorArtwork(state *creatorState) {
	canvas := p.Theme.Colors.Surface.Canvas
	artMemo := ui.NewMemo(func() ui.ImageSource {
		p.host.artworkSig.Get()
		if state.profile.BackdropURL != "" {
			if img := p.catalogBitmap(catalogImageKey{location: state.profile.BackdropURL, backdrop: true}); img != nil {
				return img
			}
		}
		if state.profile.Creator.AvatarURL != "" {
			if img := p.catalogCover(state.profile.Creator.AvatarURL); img != nil {
				return img
			}
		}
		return nil
	})
	ui.Box().Key("creator-cover").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(creatorCoverHeight), style.Overflow(style.Clip)).Children(func() {
		ui.Show(func() bool { return artMemo.Get() != nil }, func() {
			ui.Image(artMemo).Fit(ui.Cover).ObjectPosition(0.5, 0.4).Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(0.55))
		})
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 90, Stops: []ui.GradientStop{
				{Color: withAlpha(canvas, 0xd9)},
				{Color: withAlpha(canvas, 0), At: 1},
			},
		}))
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 180, Stops: []ui.GradientStop{
				{Color: withAlpha(canvas, 0)},
				{Color: withAlpha(canvas, 0), At: 0.05},
				{Color: paint(canvas), At: 1},
			},
		}))
	})
}

func (p *PageContext) openCreatorPrivateMessage(creator provider.Creator) {
	if p.host.PrivateMessages == nil || strings.TrimSpace(creator.ID) == "" {
		return
	}
	if p.host.Auth == nil || p.host.Auth.Accounts().CurrentID == "" {
		p.openCreatorSignIn(func() {
			p.host.openCreatorPrivateMessages(creator)
		})
		return
	}
	p.host.openCreatorPrivateMessages(creator)
}

func (p *PageContext) creatorOverview(state *creatorState, canFollow, canPrivate bool) {
	profile := state.profile
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text
	ui.Row().Key("creator-overview").Style(style.Width(style.Fill), style.MinHeight(creatorOverviewMin), style.Padding(135, creatorInset, 65, creatorInset), style.Gap(35), style.Align(style.Center)).Children(func() {
		ui.Box().Key("creator-avatar").Style(style.Width(155), style.Height(155), style.NoShrink(true), style.Radius(77.5), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.BorderWidth(2), style.BorderColor(withAlpha(colors.Accent.Soft, 0x66)), style.Background(paint(colors.Surface.Raised))).Children(func() {
			avatar := p.coverImage(profile.Creator.AvatarURL)
			ui.Show(func() bool { return avatar() != nil }, func() {
				ui.Image(avatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			}, func() {
				if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(profile.Creator.Name)); r != utf8.RuneError {
					ui.Text(string(r)).Style(style.FontSize(54), style.FontWeight(500), style.TextColor(paint(colors.Text.Primary)))
				} else {
					ui.Icon(p.Assets.Icon("user")).Style(style.Width(56), style.Height(56), style.TextColor(paint(colors.Text.Secondary)))
				}
			})
		})

		ui.Column().Key("creator-heading").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(text.Creator.Eyebrow).Style(style.FontSize(15), style.LetterSpacing(3), style.TextColor(paint(colors.Accent.Soft)))
			ui.Text(profile.Creator.Name).Style(style.Width(style.Fill), style.Margin(20, 0, 18, 0), style.FontSize(56), style.FontWeight(500), style.LetterSpacing(1), style.LineHeight(1.2), style.MaxLines(2)).
				Role(ui.RoleHeading).Level(1)
			if profile.Bio != "" {
				ui.Text(profile.Bio).Style(style.Width(style.Fill), style.Margin(0, 0, 23, 0), style.FontSize(22), style.LineHeight(1.5), style.MaxLines(2), style.TextColor(paint(colors.Text.Secondary)))
			}
			if profile.Followers != nil || profile.Works != nil {
				ui.Row().Key("creator-metrics").Style(style.Gap(32), style.Align(style.Baseline)).Children(func() {
					if profile.Followers != nil {
						ui.Row().Style(style.Gap(9), style.Align(style.Baseline)).Children(func() {
							ui.Text(catalogViews(*profile.Followers, text.Home)).Style(style.FontSize(23), style.FontWeight(450), style.TextColor(paint(colors.Text.Primary)))
							ui.Text(text.Creator.Followers).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Muted)))
						})
					}
					if profile.Works != nil {
						ui.Row().Style(style.Gap(9), style.Align(style.Baseline)).Children(func() {
							ui.Text(strconv.FormatInt(*profile.Works, 10)).Style(style.FontSize(23), style.FontWeight(450), style.TextColor(paint(colors.Text.Primary)))
							ui.Text(text.Creator.Works).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Muted)))
						})
					}
				})
			}
		})

		if canFollow || canPrivate {
			ui.Row().Key("creator-actions").Style(style.Gap(14), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				actionStyle := buttonAppearance{
					height: 57, padding: 27, radius: 12, fontSize: 21, fontWeight: 550, iconSize: 24, iconGap: 13,
					focusShadow: true, background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
				}
				if canFollow {
					label, icon := text.Detail.Follow, "detail/plus"
					if profile.Creator.Following {
						label, icon = text.Detail.Followed, "detail/check"
					}
					p.styledButton(label, icon, creatorFollowFocus, creatorHeaderRegion, func() {
						p.dispatch(p.toggleCreatorFollow)
					}, actionStyle).Style(style.Align(style.Center), style.Justify(style.Center))
				}
				if canPrivate {
					p.styledButton(text.Activity.PrivateTab, "detail/comment", creatorPrivateFocus, creatorHeaderRegion, func() {
						p.dispatch(func() { p.openCreatorPrivateMessage(profile.Creator) })
					}, actionStyle).Style(style.Align(style.Center), style.Justify(style.Center))
				}
			})
		}
	})
}

func (p *PageContext) creatorTabLabel(tab provider.CreatorTab) string {
	return p.sourceCreatorTabLabel(tab)
}

func (p *PageContext) creatorTabs(state *creatorState, tabs []provider.CreatorTab, headerFocus app.FocusID) {
	d := p.uiColors()
	ui.Column().Key("creator-tabs-wrap").Style(style.Width(style.Fill), style.Padding(0, creatorInset, 0, creatorInset)).Children(func() {
		ui.Row().Key("creator-tabs").Style(style.Width(style.Fill), style.Gap(18), style.Padding(0, 0, 15, 0)).Children(func() {
			for i, t := range tabs {
				pos, tab := i, t
				label := p.creatorTabLabel(tab)
				id := creatorTabFocus(tab)
				selected := state.tab == tab
				ink := p.animateFocusColor(func() style.Color {
					th := p.currentTheme()
					if selected || p.isFocused(id) {
						return paint(th.Colors.Text.Primary)
					}
					return paint(th.Colors.Text.Muted)
				})
				btn := ui.Button("").Key(string(id)).Label(label).Style(
					style.Width(98), style.Height(62), style.Padding(0, 0), style.Radius(30),
					style.BorderWidth(0), style.BorderColor(style.Transparent),
					style.Align(style.Center), style.Justify(style.Center),
					ui.Animate(&focusColorTransition),
					style.Background(func() style.Color {
						th := p.currentTheme()
						if p.isFocused(id) {
							return withAlpha(th.Colors.Text.Primary, 0x13)
						}
						if selected {
							return withAlpha(th.Colors.Text.Primary, 0x12)
						}
						return style.Transparent
					}),
					style.TextColor(ink.Get),
				).Role(ui.RoleTab).AccessSelected(selected).
					OnClick(func() {
						p.dispatch(func() { p.host.selectCreatorTab(tab, app.Down) })
					})
				p.bindDirection(btn, id, creatorTabsRegion, func(direction app.Direction) bool {
					switch direction {
					case app.Left, app.Right:
						next := pos + 1
						if direction == app.Left {
							next = pos - 1
						}
						if next >= 0 && next < len(tabs) {
							p.host.selectCreatorTab(tabs[next], direction)
						}
						return true
					case app.Up:
						if headerFocus != "" {
							p.host.moveFocus(headerFocus, app.Up, true)
							return true
						}
						return true
					case app.Down:
						if target := creatorFirstContentFocus(state); target != "" && p.host.focus.item(target) != nil {
							p.host.moveFocus(target, app.Down, true)
							return true
						}
						if state.tab == provider.CreatorTabAbout {
							scroll := p.scroll()
							if scroll.MaxY()-scroll.Y() > 20 {
								scroll.ScrollTo(scroll.X(), min(scroll.MaxY(), scroll.Y()+p.Height/2), focusScroll)
								return true
							}
						}
						return false
					default:
						return false
					}
				})
				btn.Children(func() {
					ui.Text(label).Style(
						style.FontSize(24), style.FontWeight(400), style.LetterSpacing(1), style.Y(-1),
						style.Dynamic(func() style.Attr {
							stroke := float32(24 * videoDetailTextStroke)
							if selected || p.isFocused(id) {
								stroke = 24 * 0.023
							}
							c := ink.Get()
							return style.Of(style.TextColor(c), ui.TextStroke(stroke, c))
						}),
					)
					p.tabUnderline(selected, id, 3)
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))
	})
}

func creatorFirstContentFocus(state *creatorState) app.FocusID {
	if state.profileFailure != "" && !state.profileLoaded {
		return creatorRetryFocus
	}
	switch state.tab {
	case provider.CreatorTabVideos:
		if len(state.videos.items) != 0 {
			return creatorVideoFocus(state.videos.items[0].Ref)
		}
		if state.videos.failure != "" {
			return creatorRetryFocus
		}
	case provider.CreatorTabPosts:
		if len(state.posts.posts) != 0 {
			return creatorPostFocus(state.posts.posts[0].ID)
		}
		if state.posts.failure != "" {
			return creatorRetryFocus
		}
	case provider.CreatorTabCollections:
		for _, col := range state.collections.collections {
			if len(col.Items) != 0 {
				return creatorCollectionCardFocus(col.ID, col.Items[0].Ref)
			}
		}
		if state.collections.failure != "" {
			return creatorRetryFocus
		}
	}
	return ""
}

func (p *PageContext) creatorSection(state *creatorState) {
	text := p.Assets.Text
	if state.profileLoading && !state.profileLoaded {
		ui.Column().Style(style.Width(style.Fill), style.Padding(0, creatorInset, 0, creatorInset)).Children(func() {
			p.videoDetailText(text.Creator.Loading)
		})
		return
	}
	if state.profileFailure != "" && !state.profileLoaded {
		ui.Column().Style(style.Width(style.Fill), style.Padding(0, creatorInset, 0, creatorInset), style.Gap(20)).Children(func() {
			p.videoDetailText(p.creatorFailureMessage(state.profileFailure))
			p.button(text.Retry, creatorRetryFocus, creatorContentRegion, func() {
				p.host.loadCreatorInitial(state)
			})
		})
		return
	}
	switch state.tab {
	case provider.CreatorTabVideos:
		p.creatorVideosSection(state)
	case provider.CreatorTabPosts:
		p.creatorPostsSection(state)
	case provider.CreatorTabCollections:
		p.creatorCollectionsSection(state)
	case provider.CreatorTabAbout:
		p.creatorAboutSection(state)
	}
}

func (p *PageContext) creatorFailureMessage(code provider.ErrorCode) string {
	switch code {
	case provider.RateLimited:
		return p.Assets.Text.Home.RateLimited
	case provider.NeedsSignIn:
		return p.Assets.Text.Auth.AccountExpired
	default:
		return p.Assets.Text.Creator.LoadFailed
	}
}

func creatorVisibleVideoRows(scrollY, viewportHeight float32, count int) (int, int) {
	if count == 0 {
		return 0, 0
	}
	totalRows := (count + creatorVideoCols - 1) / creatorVideoCols
	return visibleItemRange(max(0, scrollY-creatorContentTop), viewportHeight, float32(creatorVideoHeight+creatorVideoGapY), totalRows, 1)
}

func (p *PageContext) creatorItemWithOwner(state *creatorState, item provider.MediaItem) provider.MediaItem {
	if item.Creator == nil && state.profile.Creator.ID != "" {
		owner := state.profile.Creator
		item.Creator = &owner
	}
	return item
}

func (p *PageContext) creatorVideosSection(state *creatorState) {
	data, text, colors := &state.videos, p.Assets.Text, p.Theme.Colors
	ui.Column().Key("creator-videos").Style(style.Width(style.Fill), style.Padding(0, creatorInset, 70, creatorInset)).Children(func() {
		if len(data.items) == 0 {
			if data.loading {
				p.videoDetailText(text.LoadingTitle)
				return
			}
			if data.failure != "" {
				p.videoDetailText(p.creatorFailureMessage(data.failure))
				p.button(text.Retry, creatorRetryFocus, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabVideos, false)
				}).Style(style.Margin(20, 0, 0, 0))
				return
			}
			p.videoDetailText(p.sourceCreatorEmptyVideos())
			return
		}

		contentWidth := max(400, p.Width-2*creatorInset)
		cardWidth := (contentWidth - float32(creatorVideoCols-1)*creatorVideoGapX) / creatorVideoCols
		stride := float32(creatorVideoHeight + creatorVideoGapY)
		count := len(data.items)
		slots := count
		if data.appending && data.loading {
			slots += creatorVideoCols
		}
		totalRows := (slots + creatorVideoCols - 1) / creatorVideoCols
		lastRow := (count - 1) / creatorVideoCols
		scroll := p.scroll()
		paging := data.canLoadMore() || (data.appending && data.loading)
		appendFailed := data.appending && data.failure != ""
		gridHeight := max(0, float32(totalRows)*stride-creatorVideoGapY)
		size := catalogCardSize{width: cardWidth, height: creatorVideoHeight, cover: creatorVideoCover, title: 21}

		type creatorVideoWindow struct {
			firstRow, endRow, focusedRow int
		}
		windowMemo := ui.NewMemo(func() creatorVideoWindow {
			firstRow, endRow := creatorVisibleVideoRows(scroll.Y(), p.Height, slots)
			focusedRow := -1
			focus := p.host.focusSig.Get()
			for i, item := range data.items {
				if focus == creatorVideoFocus(item.Ref) {
					focusedRow = i / creatorVideoCols
					break
				}
			}
			return creatorVideoWindow{firstRow: firstRow, endRow: endRow, focusedRow: focusedRow}
		})
		ui.Watch(windowMemo.Get, func(w, _ creatorVideoWindow) {
			p.prepareCreatorArtwork(state)
			if p.active && data.canLoadMore() && (w.endRow >= lastRow || (w.focusedRow >= 0 && w.focusedRow >= lastRow-1)) {
				p.host.loadCreatorTab(state, provider.CreatorTabVideos, true)
			}
		})

		ui.Box().Key("creator-video-grid").Style(style.Width(contentWidth), style.Height(gridHeight)).Children(func() {
			virtualFor(func() []int {
				w := windowMemo.Get()
				return virtualWindowIndices(w.firstRow, w.endRow, w.focusedRow, 0, totalRows)
			}, func(row int) {
				start := row * creatorVideoCols
				end := min(start+creatorVideoCols, slots)
				atTop := row == 0
				atTail := row == lastRow
				ui.Row().Key("creator-video-row/"+strconv.Itoa(row)).Style(style.Position(style.Absolute), style.Left(0), style.Top(float32(row)*stride), style.Width(contentWidth), style.Height(creatorVideoHeight), style.Gap(creatorVideoGapX)).Children(func() {
					for index := start; index < end; index++ {
						if index >= count {
							p.catalogSkeleton(size)
							continue
						}
						item := p.creatorItemWithOwner(state, data.items[index])
						var dir func(app.Direction) bool
						if atTop || (atTail && (paging || appendFailed)) {
							dir = func(key app.Direction) bool {
								if key == app.Up && atTop {
									p.host.moveFocus(creatorTabFocus(provider.CreatorTabVideos), app.Up, true)
									return true
								}
								if key == app.Down && atTail {
									if paging {
										p.host.loadCreatorTab(state, provider.CreatorTabVideos, true)
										return true
									}
									if appendFailed {
										p.host.moveFocus(creatorMoreRetry, app.Down, true)
										return true
									}
								}
								return false
							}
						}
						p.catalogCardInList(creatorVideoFocus(item.Ref), creatorContentRegion, item, data.items, index, size, dir)
					}
				})
			})
		})

		if appendFailed {
			ui.Row().Key("creator-videos-more-failed").Style(style.Width(style.Fill), style.Margin(24, 0, 0, 0), style.Gap(18), style.Align(style.Center)).Children(func() {
				p.button(text.Retry, creatorMoreRetry, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabVideos, true)
				})
				ui.Text(text.Creator.MoreFailed).Style(style.FontSize(19), style.TextColor(paint(colors.Status.Error.Foreground)))
			})
		}
	})
}

func (p *PageContext) creatorPostsSection(state *creatorState) {
	data, text, colors := &state.posts, p.Assets.Text, p.Theme.Colors
	ui.Column().Key("creator-posts").Style(style.Width(style.Fill), style.Padding(0, creatorInset, 70, creatorInset)).Children(func() {
		if len(data.posts) == 0 {
			if data.loading {
				p.videoDetailText(text.LoadingTitle)
				return
			}
			if data.failure != "" {
				p.videoDetailText(p.creatorFailureMessage(data.failure))
				p.button(text.Retry, creatorRetryFocus, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabPosts, false)
				}).Style(style.Margin(20, 0, 0, 0))
				return
			}
			p.videoDetailText(text.Creator.NoPosts)
			return
		}

		contentWidth := max(400, p.Width-2*creatorInset)
		cardWidth := (contentWidth - creatorPostGap) / creatorPostCols
		count := len(data.posts)
		totalRows := (count + creatorPostCols - 1) / creatorPostCols
		lastRow := totalRows - 1
		focusedRow := -1
		for i, post := range data.posts {
			if p.State.Focus == creatorPostFocus(post.ID) {
				focusedRow = i / creatorPostCols
				break
			}
		}
		if p.active && data.canLoadMore() && focusedRow >= 0 && focusedRow >= lastRow-1 {
			p.host.loadCreatorTab(state, provider.CreatorTabPosts, true)
		}

		paging := data.canLoadMore() || (data.appending && data.loading)
		appendFailed := data.appending && data.failure != ""
		ui.Column().Key("creator-post-rows").Style(style.Width(contentWidth), style.Gap(creatorPostGap)).Children(func() {
			for row := 0; row < totalRows; row++ {
				start := row * creatorPostCols
				end := min(start+creatorPostCols, count)
				atTop := row == 0
				atTail := row == lastRow
				ui.Row().Key("creator-post-row/"+strconv.Itoa(row)).Style(style.Width(contentWidth), style.Gap(creatorPostGap), style.Align(style.Stretch)).Children(func() {
					for index := start; index < end; index++ {
						var dir func(app.Direction) bool
						if atTop || (atTail && (paging || appendFailed)) {
							dir = func(key app.Direction) bool {
								if key == app.Up && atTop {
									p.host.moveFocus(creatorTabFocus(provider.CreatorTabPosts), app.Up, true)
									return true
								}
								if key == app.Down && atTail {
									if paging {
										p.host.loadCreatorTab(state, provider.CreatorTabPosts, true)
										return true
									}
									if appendFailed {
										p.host.moveFocus(creatorMoreRetry, app.Down, true)
										return true
									}
								}
								return false
							}
						}
						p.creatorPostCard(state, data.posts[index], cardWidth, dir)
					}
				})
			}
		})

		if data.appending && data.loading {
			ui.Text(text.LoadingTitle).Style(style.Margin(24, 0, 0, 0), style.FontSize(20), style.TextColor(paint(colors.Text.Muted)))
		} else if appendFailed {
			ui.Row().Key("creator-posts-more-failed").Style(style.Width(style.Fill), style.Margin(24, 0, 0, 0), style.Gap(18), style.Align(style.Center)).Children(func() {
				p.button(text.Retry, creatorMoreRetry, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabPosts, true)
				})
				ui.Text(text.Creator.MoreFailed).Style(style.FontSize(19), style.TextColor(paint(colors.Status.Error.Foreground)))
			})
		}
	})
}

func (p *PageContext) creatorPostTime(post provider.CreatorPost) string {
	if post.PublishedLabel != "" {
		return post.PublishedLabel
	}
	if post.PublishedAt > 0 {
		return time.Unix(post.PublishedAt, 0).Local().Format("2006.01.02 15:04")
	}
	return ""
}

func (p *PageContext) creatorPostCard(state *creatorState, post provider.CreatorPost, width float32, direction func(app.Direction) bool) {
	colors, d := p.Theme.Colors, p.uiColors()
	id := creatorPostFocus(post.ID)
	innerWidth := width - 56
	renderHeaderAndBody := func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(43), style.Height(43), style.NoShrink(true), style.Radius(21.5), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.Background(paint(colors.Surface.Raised))).Children(func() {
				avatar := p.coverImage(state.profile.Creator.AvatarURL)
				ui.Show(func() bool { return avatar() != nil }, func() {
					ui.Image(avatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				}, func() {
					ui.Icon(p.Assets.Icon("user")).Style(style.Width(20), style.Height(20), style.TextColor(paint(colors.Text.Secondary)))
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(state.profile.Creator.Name).Style(style.FontSize(19), style.FontWeight(400), style.SingleLine(true), style.TextColor(paint(colors.Text.Primary)))
				if when := p.creatorPostTime(post); when != "" {
					ui.Text(when).Style(style.Margin(7, 0, 0, 0), style.FontSize(14), style.SingleLine(true), style.TextColor(paint(colors.Text.Muted)))
				}
			})
		})
		if post.Body != "" {
			maxLines := 2
			if post.Item == nil && post.ImageURL == "" {
				maxLines = 5
			}
			ui.Text(post.Body).Style(style.Width(style.Fill), style.Margin(24, 0, 24, 0), style.FontSize(23), style.LineHeight(1.8), style.MaxLines(maxLines), style.TextColor(paint(colors.Text.Secondary)))
		} else {
			ui.Box().Style(style.Height(20))
		}
	}

	if post.Item != nil {
		item := p.creatorItemWithOwner(state, *post.Item)
		size := catalogCardSize{width: innerWidth, height: creatorPostCover + 73, cover: creatorPostCover, title: 21}
		ui.Column().Key("creator-post-box/"+post.ID).Style(style.Width(width), style.Padding(28), style.Radius(17), style.Background(d.subtleFill), style.BorderWidth(1), style.BorderColor(d.subtleBorder)).Children(func() {
			renderHeaderAndBody()
			p.catalogCard(id, creatorContentRegion, item, size, direction)
		})
		return
	}

	label := post.Body
	if label == "" {
		label = state.profile.Creator.Name
	}
	btn := ui.Button("").Key(string(id)).Label(label).Style(
		style.Width(width), style.Padding(28), style.Radius(17),
		style.Dynamic(func() style.Attr {
			th := p.currentTheme()
			dd := deriveColors(th)
			if p.isFocused(id) {
				return style.Of(style.Background(dd.subtleHoverFill), style.BorderWidth(3), style.BorderColor(paint(th.Colors.Focus.Ring)))
			}
			return style.Of(style.Background(dd.subtleFill), style.BorderWidth(1), style.BorderColor(dd.subtleBorder))
		}),
	)
	p.bindDirection(btn, id, creatorContentRegion, direction)
	btn.Children(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			renderHeaderAndBody()
			if post.ImageURL != "" {
				ui.Box().Style(style.Width(style.Fill), style.Height(creatorPostCover), style.Radius(13), style.Overflow(style.Clip), style.Background(d.coverFill)).Children(func() {
					img := p.coverImage(post.ImageURL)
					ui.Show(func() bool { return img() != nil }, func() {
						ui.Image(img).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
					})
				})
			}
		})
	})
}

func (p *PageContext) creatorCollectionsSection(state *creatorState) {
	data, text, colors := &state.collections, p.Assets.Text, p.Theme.Colors
	ui.Column().Key("creator-collections").Style(style.Width(style.Fill), style.Padding(0, creatorInset, 70, creatorInset), style.Gap(44)).Children(func() {
		if len(data.collections) == 0 {
			if data.loading {
				p.videoDetailText(text.LoadingTitle)
				return
			}
			if data.failure != "" {
				p.videoDetailText(p.creatorFailureMessage(data.failure))
				p.button(text.Retry, creatorRetryFocus, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabCollections, false)
				}).Style(style.Margin(20, 0, 0, 0))
				return
			}
			p.videoDetailText(p.sourceCreatorEmptyCollections())
			return
		}

		if state.collectionScrolls == nil {
			state.collectionScrolls = make(map[string]*ui.ScrollState)
		}
		lastIdx := len(data.collections) - 1
		paging := data.canLoadMore() || (data.appending && data.loading)
		appendFailed := data.appending && data.failure != ""

		for colIndex, col := range data.collections {
			if len(col.Items) == 0 {
				continue
			}
			colCount := int64(len(col.Items))
			if col.Count != nil && *col.Count > 0 {
				colCount = *col.Count
			}
			scroll := state.collectionScrolls[col.ID]
			if scroll == nil {
				scroll = ui.NewScrollState()
				state.collectionScrolls[col.ID] = scroll
			}
			atTop := colIndex == 0
			atTail := colIndex == lastIdx
			ui.Column().Key("creator-col/" + col.ID).Style(style.Width(style.Fill)).Children(func() {
				ui.Text(col.Title).Style(style.FontSize(29), style.FontWeight(450), style.SingleLine(true)).Role(ui.RoleHeading).Level(2)
				ui.Textf(text.Creator.CollectionWorks, colCount).Style(style.Margin(15, 0, 28, 0), style.FontSize(18), style.TextColor(paint(colors.Text.Muted)))
				p.creatorCollectionStrip(state, col, scroll, atTop, atTail, paging, appendFailed)
			})
		}

		if data.appending && data.loading {
			ui.Text(text.LoadingTitle).Style(style.FontSize(20), style.TextColor(paint(colors.Text.Muted)))
		} else if appendFailed {
			ui.Row().Key("creator-cols-more-failed").Style(style.Width(style.Fill), style.Gap(18), style.Align(style.Center)).Children(func() {
				p.button(text.Retry, creatorMoreRetry, creatorContentRegion, func() {
					p.host.loadCreatorTab(state, provider.CreatorTabCollections, true)
				})
				ui.Text(text.Creator.MoreFailed).Style(style.FontSize(19), style.TextColor(paint(colors.Status.Error.Foreground)))
			})
		}
	})
}

func (p *PageContext) creatorCollectionStrip(state *creatorState, col provider.CreatorCollection, scroll *ui.ScrollState, atTop, atTail, paging, appendFailed bool) {
	items := col.Items
	cardWidth := homeShelfCardSize.width
	gap := float32(27)
	stride := cardWidth + gap
	viewport := max(400, p.Width-2*creatorInset)
	stripWidth := float32(len(items))*stride - gap + 20
	type colStripWindow struct {
		first, end, focused int
	}
	colWindow := ui.NewMemo(func() colStripWindow {
		first, end := visibleItemRange(scroll.X(), viewport, stride, len(items), 2)
		focused := -1
		focus := p.host.focusSig.Get()
		for i, item := range items {
			if focus == creatorCollectionCardFocus(col.ID, item.Ref) {
				focused = i
				break
			}
		}
		return colStripWindow{first: first, end: end, focused: focused}
	})
	if atTail && p.active && state.collections.canLoadMore() {
		ui.Watch(func() bool {
			return colWindow.Get().focused >= 0
		}, func(need, _ bool) {
			if need {
				p.host.loadCreatorTab(state, provider.CreatorTabCollections, true)
			}
		})
	}
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Height(homeCardHeight+8)).Key("creator-col-strip/" + col.ID).
		TrackScroll(scroll).Children(func() {
		ui.Box().Style(style.Width(stripWidth), style.Height(homeCardHeight+8)).Children(func() {
			virtualFor(func() []int {
				w := colWindow.Get()
				return virtualWindowIndices(w.first, w.end, w.focused, 1, len(items))
			}, func(i int) {
				item := p.creatorItemWithOwner(state, items[i])
				id := creatorCollectionCardFocus(col.ID, item.Ref)
				var dir func(app.Direction) bool
				if atTop || (atTail && (paging || appendFailed)) {
					dir = func(key app.Direction) bool {
						if key == app.Up && atTop {
							p.host.moveFocus(creatorTabFocus(provider.CreatorTabCollections), app.Up, true)
							return true
						}
						if key == app.Down && atTail {
							if paging {
								p.host.loadCreatorTab(state, provider.CreatorTabCollections, true)
								return true
							}
							if appendFailed {
								p.host.moveFocus(creatorMoreRetry, app.Down, true)
								return true
							}
						}
						return false
					}
				}
				ui.Box().Key("creator-col-card/"+string(id)).
					Style(style.Position(style.Absolute), style.Top(4), style.Left(4+float32(i)*stride), style.Width(cardWidth), style.Height(homeCardHeight)).Children(func() {
					p.catalogCard(id, creatorContentRegion, item, homeShelfCardSize, dir)
				})
			})
		})
	})
}

func (p *PageContext) creatorAboutSection(state *creatorState) {
	profile := state.profile
	text, colors, d := p.Assets.Text.Creator, p.Theme.Colors, p.uiColors()
	bio := profile.Bio
	if bio == "" {
		bio = text.EmptyBio
	}
	var rows []provider.CreatorAttribute
	if profile.Location != "" {
		rows = append(rows, provider.CreatorAttribute{Label: text.Location, Value: profile.Location})
	}
	if profile.Category != "" {
		rows = append(rows, provider.CreatorAttribute{Label: text.Category, Value: profile.Category})
	}
	rows = append(rows, profile.Attributes...)
	if profile.Works != nil {
		rows = append(rows, provider.CreatorAttribute{Label: text.Works, Value: strconv.FormatInt(*profile.Works, 10)})
	}
	width := min(float32(1100), max(400, p.Width-2*creatorInset))
	ui.Column().Key("creator-about").Style(style.Width(style.Fill), style.Padding(0, creatorInset, 70, creatorInset)).Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			ui.Text(profile.Creator.Name).Style(style.FontSize(35), style.FontWeight(450), style.Margin(0, 0, 22, 0)).
				Role(ui.RoleHeading).Level(2)
			ui.Text(bio).Style(style.Width(style.Fill), style.FontSize(26), style.LineHeight(1.8), style.Margin(0, 0, 32, 0), style.TextColor(paint(colors.Text.Secondary)))
			for idx, row := range rows {
				ui.Column().Key("creator-about-row/" + strconv.Itoa(idx)).Style(style.Width(style.Fill)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(24, 10, 24, 10), style.Gap(24), style.Align(style.Center)).Children(func() {
						ui.Text(row.Label).Style(style.NoShrink(true), style.FontSize(23), style.TextColor(paint(colors.Text.Muted)))
						ui.Spacer().Style(style.Grow(1))
						ui.Text(row.Value).Style(style.Shrink(1), style.TextAlign(style.End), style.FontSize(22), style.FontWeight(400), style.TextColor(paint(colors.Text.Primary)))
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))
				})
			}
		})
	})
}
