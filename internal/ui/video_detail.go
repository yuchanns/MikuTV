package tvui

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const (
	videoDetailPlay      app.FocusID = "video-detail/play"
	videoDetailLater     app.FocusID = "video-detail/later"
	videoDetailTrack     app.FocusID = "video-detail/track"
	videoDetailCreatorID app.FocusID = "video-detail/creator"
	videoDetailFollow    app.FocusID = "video-detail/follow"
	videoDetailLike      app.FocusID = "video-detail/like"
	videoDetailFavorite  app.FocusID = "video-detail/favorite"
	videoDetailRetry     app.FocusID = "video-detail/retry"
	videoDetailControls              = "video-detail"
	videoDetailArtHeight             = 770
	videoDetailInset                 = 110
	videoDetailTabsTop               = 669
	videoDetailFont                  = "system-ui, PingFang SC"
	videoDetailMore      app.FocusID = "video-detail/description"

	videoDetailMetadataTop = 272
)

func videoDetailActionFocus(id string) app.FocusID {
	return app.FocusID("video-detail/action/" + id)
}

func videoDetailCreatorFocus(index int) app.FocusID {
	if index <= 0 {
		return videoDetailCreatorID
	}
	return app.FocusID(fmt.Sprintf("video-detail/creator/%d", index))
}

const videoDetailTextStroke = 0.018

var videoDetailNumbers = message.NewPrinter(language.English)

type videoDetailPage struct{}

type videoDetailEntrance struct {
	from  app.Location
	until time.Time
}

type videoDetailState struct {
	seed, item       provider.MediaItem
	entrance         videoDetailEntrance
	tab              videoDetailTab
	part             int
	partSet          bool
	resumed          bool
	episodeChunk     int
	episodeReverse   bool
	expanded         bool
	previous         []videoDetailLocation
	account          string
	cancel           context.CancelFunc
	operation        context.CancelFunc
	loading          bool
	revealSection    bool
	failure          provider.ErrorCode
	confirm          *provider.ActionSpec
	discussion       *videoDiscussionState
	creatorScroll    *ui.ScrollState
	relatedScroll    *ui.ScrollState
	segmentScroll    *ui.ScrollState
	segmentViewport  ui.Element
	episodeBarScroll *ui.ScrollState
	draft            videoCommentDraft
	feedback         videoDetailFeedback
	signInAction     func()
	afterLoad        func()
	playAfterLoad    func()
	synopsisReady    bool
	synopsisBody     string
	synopsisWidth    float32
	synopsisLang     string
	synopsis         videoDetailSynopsis
	queue            []playbackItem
	queueIndex       int
}

type videoDetailLocation struct {
	seed, item       provider.MediaItem
	tab              videoDetailTab
	part             int
	partSet          bool
	resumed          bool
	episodeChunk     int
	episodeReverse   bool
	expanded         bool
	position         app.Position
	discussion       *videoDiscussionState
	creatorScroll    *ui.ScrollState
	relatedScroll    *ui.ScrollState
	segmentScroll    *ui.ScrollState
	episodeBarScroll *ui.ScrollState
	queue            []playbackItem
	queueIndex       int
}

func (s *videoDetailState) actionSpec(id string) (provider.ActionSpec, bool) {
	if s.item.VideoDetails == nil {
		return provider.ActionSpec{}, false
	}
	for _, action := range s.item.VideoDetails.Actions {
		if action.ID == id {
			return action, true
		}
	}
	return provider.ActionSpec{}, false
}

func (s *videoDetailState) close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.cancelOperation()
	s.discussion.cancelLoad()
	*s = videoDetailState{}
}

func (p *PageContext) canOpenVideoDetail(ref provider.MediaRef) bool {
	entry, _ := p.State.Current()
	return ref.Kind.Valid() && entry.Capabilities.Has(provider.GetCatalogItem)
}

func (p *PageContext) openVideoDetail(item provider.MediaItem) {
	p.openVideoDetailInQueue(item, nil, 0)
}

func (p *PageContext) playbackQueueFromList(item provider.MediaItem, list []provider.MediaItem, index int) ([]playbackItem, int) {
	entry, ok := p.State.Current()
	if !ok || !entry.Capabilities.Has(provider.PlaybackModes) || len(list) <= 1 || item.Ref.Kind != provider.Video {
		return nil, -1
	}
	queue := make([]playbackItem, 0, len(list))
	clickedIdx := -1
	for i, cand := range list {
		if cand.Ref.Kind != provider.Video || !p.canPlay(cand.Ref) {
			continue
		}
		if i == index || (clickedIdx < 0 && cand.Ref == item.Ref) {
			clickedIdx = len(queue)
			queue = append(queue, playbackItem{item: item})
			continue
		}
		queue = append(queue, playbackItem{item: cand})
	}
	if clickedIdx < 0 || len(queue) <= 1 {
		return nil, -1
	}
	return queue, clickedIdx
}

func (p *PageContext) openMediaFromList(item provider.MediaItem, list []provider.MediaItem, index int) {
	if queue, clickedIdx := p.playbackQueueFromList(item, list, index); len(queue) > 1 {
		p.openVideoDetailInQueue(item, queue, clickedIdx)
		return
	}
	p.openVideoDetail(item)
}

func (p *PageContext) openVideoDetailInQueue(item provider.MediaItem, queue []playbackItem, queueIndex int) {
	if p.State.Page == app.VideoDetail {
		p.openRelatedVideoDetail(item, queue, queueIndex)
		return
	}
	layers := p.State.Layers()
	if !p.State.Push(app.Route{Page: app.VideoDetail}) {
		return
	}
	view := p.host
	if view.videoDetail.seed.Ref.ID != "" && view.State.RouteCount(app.VideoDetail) > 1 {
		saved := view.videoDetail
		if saved.cancel != nil {
			saved.cancel()
			saved.cancel = nil
		}
		saved.cancelOperation()
		saved.discussion.cancelLoad()
		saved.feedback = videoDetailFeedback{}
		view.videoDetailStack = append(view.videoDetailStack, saved)
		view.videoDetail = videoDetailState{}
	} else {
		view.videoDetail.close()
	}
	view.videoDetail.seed = item
	if len(queue) > 1 && queueIndex >= 0 && queueIndex < len(queue) {
		view.videoDetail.queue = queue
		view.videoDetail.queueIndex = queueIndex
	}
	if len(layers) == 1 {
		view.videoDetail.entrance.from = layers[0]
	}
	view.reveal = true
	view.loadVideoDetail()
}

func (v *View) closeAllVideoDetails() {
	v.clearCommentLightbox()
	v.videoDetail.close()
	for i := range v.videoDetailStack {
		v.videoDetailStack[i].close()
	}
	v.videoDetailStack = nil
}

func (v *View) leaveVideoDetail() {
	v.stopCatalogHold()
	v.clearCommentLightbox()
	v.videoDetail.playAfterLoad = nil
	needed := v.State.RouteCount(app.VideoDetail)
	have := len(v.videoDetailStack)
	if v.videoDetail.seed.Ref.ID != "" {
		have++
	}
	for have > needed {
		v.videoDetail.close()
		if len(v.videoDetailStack) > 0 {
			last := len(v.videoDetailStack) - 1
			v.videoDetail = v.videoDetailStack[last]
			v.videoDetailStack[last] = videoDetailState{}
			v.videoDetailStack = v.videoDetailStack[:last]
		}
		have--
	}
}

func (v *View) renderPageEntrance(entrance *videoDetailEntrance, width, height float32) {
	c := ui.Current()
	if entrance == nil || entrance.from.Page == "" {
		return
	}
	if v.reduceMotionEnabled() {
		*entrance = videoDetailEntrance{}
		return
	}
	now := c.Now()
	if entrance.until.IsZero() {
		entrance.until = now.Add(videoDetailTransition.transition.Animation.Duration)
	}
	if remaining := entrance.until.Sub(now); remaining > 0 {
		v.renderUnderlayPage(entrance.from, width, height)
		cancel := c.After(remaining, func() {
			*entrance = videoDetailEntrance{}
			v.Notify()
		})
		ui.OnCleanup(cancel)
		return
	}
	*entrance = videoDetailEntrance{}
}

func syncVideoDetail(v *View) {
	if v.videoDetail.account != v.Auth.Accounts().CurrentID {
		v.videoDetail.previous, v.videoDetail.afterLoad = nil, nil
		v.videoDetail.part, v.videoDetail.partSet, v.videoDetail.resumed = 0, false, false
		v.videoDetail.episodeChunk, v.videoDetail.episodeReverse = 0, false
		v.videoDetail.cancelOperation()
		v.videoDetail.discussion.cancelLoad()
		v.videoDetail.discussion = nil
		v.loadVideoDetail()
	}
}

func (v *View) historySyncEnabled(entryID, owner string) bool {
	if owner == "" {
		return false
	}
	if setting, ok := v.Preferences.(app.HistorySyncStore); ok {
		return setting.HistorySync(entryID, owner)
	}
	if v.Activity != nil {
		return v.Activity.HistorySync()
	}
	return true
}

func (v *View) lastPlaybackPart(owner string, ref provider.MediaRef) (string, float64, bool) {
	if ref.ID == "" {
		return "", 0, false
	}
	if v.Playback != nil {
		return v.Playback.LastPlaybackPart(owner, ref)
	}
	if store, ok := v.Preferences.(app.PlaybackLastPartStore); ok {
		return store.LastPlaybackPart(owner, ref)
	}
	return "", 0, false
}

func matchPlayablePart(episodes []provider.VideoSegment, partID string) int {
	if partID == "" {
		return -1
	}
	for i, ep := range episodes {
		if !ep.Unavailable && ep.PartID == partID {
			return i
		}
	}
	return -1
}

func (v *View) resolveDefaultEpisode(seedKind provider.MediaKind, item provider.MediaItem, episodes []provider.VideoSegment) (int, bool) {
	if len(episodes) == 0 {
		return 0, false
	}
	pluginPart := ""
	if item.VideoDetails != nil {
		pluginPart = strings.TrimSpace(item.VideoDetails.DefaultPartID)
		if pluginPart == "" && seedKind == provider.Episode && item.Ref.Kind == provider.Episode && item.Ref.ID != "" &&
			item.VideoDetails.SegmentKind == provider.VideoParts {
			// A history entry can refer to an episode beyond a partial list.
			// Keep that ref intact unless a listed part gives us its availability.
			idx := slices.IndexFunc(episodes, func(ep provider.VideoSegment) bool { return ep.PartID == item.Ref.ID })
			if idx < 0 {
				return -1, false
			}
			if !episodes[idx].Unavailable {
				return idx, true
			}
		}
	}
	owner := ""
	if v.Auth != nil {
		owner = v.Auth.Accounts().CurrentID
	}
	pluginIndex := matchPlayablePart(episodes, pluginPart)
	if pluginIndex >= 0 && (seedKind == provider.Episode || v.historySyncEnabled(item.Ref.EntryID, owner)) {
		return pluginIndex, true
	}
	if part, _, ok := v.lastPlaybackPart(owner, item.Ref); ok {
		if idx := matchPlayablePart(episodes, part); idx >= 0 {
			return idx, true
		}
	}
	if pluginIndex >= 0 {
		return pluginIndex, true
	}
	return firstPlayableEpisode(episodes), false
}

func (p *PageContext) openRelatedVideoDetail(item provider.MediaItem, queue []playbackItem, queueIndex int) {
	view, scroll := p.host, p.scroll()
	detail := &view.videoDetail
	if item.Ref == detail.item.Ref {
		return
	}
	detail.feedback, detail.afterLoad = videoDetailFeedback{}, nil
	detail.cancelOperation()
	detail.discussion.cancelLoad()
	detail.previous = append(detail.previous, videoDetailLocation{
		seed: detail.seed, item: detail.item, tab: detail.tab,
		part: detail.part, partSet: detail.partSet, resumed: detail.resumed,
		episodeChunk: detail.episodeChunk, episodeReverse: detail.episodeReverse,
		expanded: detail.expanded, position: view.State.Position,
		discussion: detail.discussion, creatorScroll: detail.creatorScroll,
		relatedScroll: detail.relatedScroll, segmentScroll: detail.segmentScroll,
		episodeBarScroll: detail.episodeBarScroll,
		queue:            detail.queue, queueIndex: detail.queueIndex,
	})
	detail.seed, detail.tab, detail.part = item, videoDetailOverview, 0
	detail.partSet, detail.resumed, detail.episodeChunk, detail.episodeReverse = false, false, 0, false
	detail.expanded = false
	detail.discussion, detail.creatorScroll, detail.relatedScroll, detail.segmentScroll, detail.episodeBarScroll = nil, nil, nil, nil, nil
	if len(queue) > 1 && queueIndex >= 0 && queueIndex < len(queue) {
		detail.queue, detail.queueIndex = queue, queueIndex
	} else {
		detail.queue, detail.queueIndex = nil, 0
	}
	view.State.RecordPosition(app.Position{Focus: videoDetailPlay})
	scroll.ScrollTo(0, 0)
	view.reveal = true
	view.loadVideoDetail()
}

func (v *View) backFromVideoDetail() bool {
	if v.closeCommentLightbox() {
		return true
	}
	detail := &v.videoDetail
	if detail.expanded {
		v.setVideoSynopsisExpanded(false)
		return true
	}
	if detail.tab == videoDetailComments && detail.discussion != nil && detail.discussion.root != nil {
		v.closeVideoThread()
		return true
	}
	if len(detail.previous) == 0 {
		return false
	}
	if detail.cancel != nil {
		detail.cancel()
	}
	detail.cancelOperation()
	detail.discussion.cancelLoad()
	detail.feedback, detail.afterLoad = videoDetailFeedback{}, nil
	detail.playAfterLoad = nil
	last := len(detail.previous) - 1
	parent := detail.previous[last]
	detail.previous[last] = videoDetailLocation{}
	detail.previous = detail.previous[:last]
	detail.seed, detail.item, detail.tab = parent.seed, parent.item, parent.tab
	detail.expanded, detail.part = parent.expanded, parent.part
	detail.partSet, detail.resumed = parent.partSet, parent.resumed
	detail.episodeChunk, detail.episodeReverse = parent.episodeChunk, parent.episodeReverse
	detail.discussion, detail.creatorScroll, detail.relatedScroll, detail.segmentScroll, detail.episodeBarScroll = parent.discussion, parent.creatorScroll, parent.relatedScroll, parent.segmentScroll, parent.episodeBarScroll
	detail.queue, detail.queueIndex = parent.queue, parent.queueIndex
	detail.cancel, detail.loading, detail.failure = nil, false, ""
	v.State.RecordPosition(parent.position)
	if scroll := v.activeScroll; scroll != nil {
		scroll.ScrollTo(parent.position.X, parent.position.Y)
	}
	v.reveal = true
	return true
}

func (v *View) loadVideoDetail() {
	detail := &v.videoDetail
	if detail.cancel != nil {
		detail.cancel()
	}
	detail.account = v.Auth.Accounts().CurrentID
	detail.playAfterLoad = nil
	detail.item, detail.loading, detail.failure = detail.seed, true, ""
	if v.State.Focus == videoDetailRetry {
		v.State.Focus = videoDetailOverview.focusID()
		v.reveal = true
	}
	detail.cancel = v.Catalog.ReadVideoDetail(detail.seed.Ref, func(item provider.MediaItem, err error) {
		detail.loading, detail.cancel = false, nil
		// An account action takes priority if sign-in completed during the load.
		resume := detail.afterLoad
		if resume == nil {
			resume = detail.playAfterLoad
		}
		detail.afterLoad, detail.playAfterLoad = nil, nil
		if err != nil {
			detail.failure = provider.CodeOf(err)
			v.NotifyVideoDetail()
			return
		}
		if item.CoverURL == "" {
			item.CoverURL = detail.seed.CoverURL
		}
		if item.BackdropURL == "" {
			item.BackdropURL = detail.seed.BackdropURL
		}
		if item.Category == "" {
			item.Category = detail.seed.Category
		}
		if item.Quality == "" {
			item.Quality = detail.seed.Quality
		}
		detail.item = item
		episodes := videoEpisodes(item.VideoDetails)
		if len(episodes) > 0 {
			if !detail.partSet {
				detail.part, detail.resumed = v.resolveDefaultEpisode(detail.seed.Ref.Kind, item, episodes)
			} else if detail.part < 0 || detail.part >= len(episodes) || episodes[detail.part].Unavailable {
				detail.part = firstPlayableEpisode(episodes)
			}
			detail.syncEpisodeChunk(len(episodes))
		} else {
			detail.part, detail.resumed, detail.episodeChunk = 0, false, 0
		}
		if v.Trace && item.VideoDetails != nil {
			log.Printf("video detail episodes: kind=%s count=%d current=%d",
				item.VideoDetails.SegmentKind, len(videoEpisodes(item.VideoDetails)), detail.episodeIndex()+1)
		}
		if v.State.Page == app.VideoDetail {
			// The loaded title can move the focused control below the viewport.
			v.reveal = true
			if detail.tab == videoDetailComments {
				v.context(v.State.Location, v.focus.currentScope(), true, 1920, 1080).ensureVideoDiscussionHot(detail)
			}
		}
		if resume != nil && v.State.Page == app.VideoDetail {
			v.dispatch(resume)
		} else {
			v.NotifyVideoDetail()
		}
	})
}

func (videoDetailPage) Render(p *PageContext) {
	v := p.host
	type videoDetailPageKey struct {
		detailRev  uint64
		authRev    uint64
		entriesRev uint64
		theme      pageThemeKey
		localeRev  uint64
	}
	ui.DynamicOn(func() videoDetailPageKey {
		return videoDetailPageKey{
			detailRev:  v.videoDetailSig.Get(),
			authRev:    v.authSig.Get(),
			entriesRev: v.entriesSig.Get(),
			theme:      p.pageTheme(),
			localeRev:  v.localeSig.Get().rev,
		}
	}, func(videoDetailPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderVideoDetail()
	})
}

func (p *PageContext) renderVideoDetail() {
	detail := &p.host.videoDetail
	item := detail.item
	catalog := p.host.Catalog
	covers := []string{item.CoverURL}
	for _, creator := range item.DetailCreators() {
		if creator.AvatarURL != "" {
			covers = append(covers, creator.AvatarURL)
		}
	}
	if sections := item.VideoDetails; detail.tab == videoDetailRelated && sections != nil {
		covers = p.videoDetailRelatedArtwork(covers, sections.Related)
	}
	var commentBackdrops []string
	if detail.tab == videoDetailComments {
		covers = detail.videoDiscussion().artwork(covers, item.VideoDetails)
		commentBackdrops = detail.videoDiscussion().backdrops(nil, item.VideoDetails)
	}
	catalog.PrepareArtworkWithBackdrops(covers, commentBackdrops)
	backdrops := p.host.lightboxBackdropURLs()
	if item.BackdropURL != "" {
		backdrops = append(backdrops, item.BackdropURL)
	}
	if len(backdrops) > 0 {
		catalog.PrepareBackdrops(backdrops)
	}

	p.region(videoDetailControls, nil)
	entry, _ := p.State.Current()
	if p.active && p.State.Focus == videoDetailPlay && !entry.Capabilities.Has(provider.ResolvePlayback) {
		if p.canEditWatchLater(entry) {
			p.State.Focus = videoDetailLater
		} else {
			p.State.Focus = videoDetailOverview.focusID()
		}
		p.host.reveal = true
	}
	synopsis := videoDetailSynopsis{full: item.Subtitle}
	if detail.tab == videoDetailOverview && !detail.loading && detail.failure == "" && !detail.expanded {
		synopsis = detail.cachedSynopsisLocalized(item.Subtitle, videoSynopsisWidth(p.Width), p.langTagPeek(), p.uiFontPeek())
	}
	ui.Box().Key("video-detail").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.videoDetailArtwork(item)
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, videoDetailInset, 0, videoDetailInset), mygostyle.ZIndex(1)).Children(func() {
			p.videoDetailSummary(detail)
			p.videoDetailTabs(detail, synopsis.truncated)
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Margin(58, 0, 0, 0)).Children(func() {
				p.videoDetailSection(detail, synopsis)
			})
		})
	})
}

func (p *PageContext) videoDetailArtwork(item provider.MediaItem) {
	canvas := p.Theme.Colors.Surface.Canvas
	artMemo := ui.NewMemo(func() ui.ImageSource {
		p.host.artworkSig.Get()
		if item.BackdropURL != "" {
			if img := p.catalogBitmap(catalogImageKey{location: item.BackdropURL, backdrop: true}); img != nil {
				return img
			}
		}
		if img := p.catalogCover(item.CoverURL); img != nil {
			return img
		}
		return nil
	})
	ui.Box().Key("video-detail-art").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Height(videoDetailArtHeight), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
		ui.Show(func() bool { return artMemo.Get() != nil }, func() {
			ui.Image(artMemo).Fit(ui.Cover).ObjectPosition(0.5, 0.3).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
		})
		ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 90, Stops: []ui.GradientStop{
				{Color: withAlpha(canvas, 0xf5)},
				{Color: withAlpha(canvas, 0x99), At: 0.44},
				{Color: withAlpha(canvas, 0x22), At: 1},
			},
		}))
		ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), ui.GradientFill(ui.LinearGradient{
			Angle: 180, Stops: []ui.GradientStop{
				{Color: withAlpha(canvas, 0)},
				{Color: withAlpha(canvas, 0), At: 0.15},
				{Color: paint(canvas), At: 1},
			},
		}))
	})
}

func (p *PageContext) videoDetailSummary(detail *videoDetailState) {
	const (
		kickerTop       = 115
		kickerHeight    = 23
		titleTop        = 153
		titleFontSize   = 68
		titleWeight     = 550
		titleLineHeight = 1.3
		titleHeight     = titleFontSize * titleLineHeight
	)
	item := detail.item
	firstParagraph, _, _ := strings.Cut(item.Title, "\n")
	firstLineHeight := ui.ShapeText(firstParagraph, mygostyle.Of(
		mygostyle.Font(p.uiFontPeek()),
		mygostyle.FontSize(titleFontSize),
		mygostyle.FontWeight(mygostyle.Weight(titleWeight)),
	), 0).Height
	// Native fallback fonts can exceed the designed height of a single line.
	titleGap := max(0, videoDetailMetadataTop-titleTop-max(titleHeight, firstLineHeight))
	if episode := detail.episodeIndex(); episode >= 0 {
		if duration := videoEpisodes(item.VideoDetails)[episode].DurationSeconds; duration != nil {
			item.DurationSeconds = duration
		}
	}
	colors := p.Theme.Colors
	ui.Column().Key("video-detail-summary").Style(mygostyle.Width(mygostyle.Fill), mygostyle.MaxWidth(900)).Children(func() {
		ui.Row().Style(mygostyle.Margin(kickerTop, 0, titleTop-kickerTop-kickerHeight, 0), mygostyle.Height(kickerHeight), mygostyle.Gap(15), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Box().Style(mygostyle.Width(24), mygostyle.Height(1), mygostyle.Background(paint(colors.Accent.Soft)))
			kicker := p.Assets.Text.Detail.Kicker
			switch item.Ref.Kind {
			case provider.Series, provider.Episode:
				kicker = p.Assets.Text.Detail.SeriesKicker
			case provider.Course:
				kicker = p.Assets.Text.Detail.CourseKicker
			}
			if item.Category != "" {
				kicker = item.Category + " / " + kicker
			}
			ui.Text(kicker).Style(mygostyle.FontSize(16), mygostyle.FontWeight(500), mygostyle.LetterSpacing(5), mygostyle.TextColor(paint(colors.Text.Secondary)))
		})
		ui.Text(item.Title).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinHeight(titleHeight), mygostyle.Margin(0, 0, titleGap, 0), mygostyle.FontSize(titleFontSize), mygostyle.FontWeight(mygostyle.Weight(
			titleWeight)), mygostyle.LetterSpacing(2), mygostyle.LineHeight(titleLineHeight)).
			Role(ui.RoleHeading).Level(1)
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(videoDetailTabsTop-videoDetailMetadataTop)).Children(func() {
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Height(26), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				p.catalogHeroMetadata(item)
			})
			if creators := item.DetailCreators(); len(creators) > 0 {
				p.videoDetailCreators(detail, creators)
			}
			if item.Subtitle != "" {
				ui.Text(item.Subtitle).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(392-videoDetailMetadataTop), mygostyle.Left(0), mygostyle.Width(min(690, p.Width-2*videoDetailInset)), mygostyle.FontSize(21), mygostyle.LineHeight(1.8), mygostyle.MaxLines(2), mygostyle.TextColor(paint(colors.Text.Secondary)))
			}
			p.videoDetailActions(detail)
			p.videoDetailStats(item)
			p.videoDetailEpisodeIndicator(detail)
		})
	})
}

func (p *PageContext) videoDetailEpisodeIndicator(detail *videoDetailState) {
	episodes := videoEpisodes(detail.item.VideoDetails)
	if len(episodes) <= 1 {
		return
	}
	epIdx := detail.episodeIndex()
	if epIdx < 0 || epIdx >= len(episodes) {
		return
	}
	ep := episodes[epIdx]
	colors := p.Theme.Colors
	maxW := min(float32(760), p.Width-2*videoDetailInset)
	ui.Row().Key("video-detail-episode-indicator").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Left(0),
		mygostyle.Top(614-videoDetailMetadataTop),
		mygostyle.MaxWidth(maxW),
		mygostyle.Height(28),
		mygostyle.Gap(10),
		mygostyle.Align(mygostyle.Center),
	).Children(func() {
		ui.Icon(p.Assets.Icon("detail/play")).Style(
			mygostyle.Width(16), mygostyle.Height(16), mygostyle.NoShrink(true),
			mygostyle.TextColor(paint(colors.Accent.Soft)),
		)
		ui.Text(ep.Title).Style(
			mygostyle.Shrink(1), mygostyle.FontSize(18), mygostyle.FontWeight(500),
			mygostyle.SingleLine(true), mygostyle.TextColor(paint(colors.Text.Primary)),
		)
		ui.Textf("%d / %d", epIdx+1, len(episodes)).Style(
			mygostyle.NoShrink(true), mygostyle.FontSize(15), mygostyle.FontFeatures("tnum"),
			mygostyle.TextColor(paint(colors.Text.Muted)),
		)
	})
}

func (p *PageContext) videoDetailCreators(detail *videoDetailState, creators []provider.Creator) {
	text, colors, d := p.Assets.Text.Detail, p.Theme.Colors, p.uiColors()
	entry, _ := p.State.Current()
	item := detail.item
	if detail.creatorScroll == nil {
		detail.creatorScroll = ui.NewScrollState()
	}

	primary := item.PrimaryCreator()
	showFollow := entry.Capabilities.Has(provider.FollowCreator) && primary != nil
	followIndex := -1
	if showFollow {
		for i := range creators {
			if creators[i].ID == primary.ID {
				followIndex = i
				break
			}
		}
	}

	hasVisibleNames := false
	rowIDs := make([]app.FocusID, 0, len(creators)+1)
	for i := range creators {
		if !creators[i].HideName && strings.TrimSpace(creators[i].Name) != "" {
			hasVisibleNames = true
		}
		if p.canOpenCreator(&creators[i]) {
			rowIDs = append(rowIDs, videoDetailCreatorFocus(i))
		}
		if i == followIndex {
			rowIDs = append(rowIDs, videoDetailFollow)
		}
	}
	if showFollow && followIndex < 0 {
		rowIDs = append(rowIDs, videoDetailFollow)
	}

	rowDirection := func(id app.FocusID) func(app.Direction) bool {
		pos := slices.Index(rowIDs, id)
		return func(direction app.Direction) bool {
			if direction != app.Left && direction != app.Right {
				return false
			}
			next := pos + 1
			if direction == app.Left {
				next = pos - 1
			}
			if next >= 0 && next < len(rowIDs) {
				p.host.moveFocus(rowIDs[next], direction, true)
			}
			return true
		}
	}

	renderFollow := func(followed bool) {
		follow := text.Follow
		if followed {
			follow = text.Followed
		}
		followStyle := buttonAppearance{
			height: 34, padding: 15, radius: 20, fontSize: 16, focusShadow: true,
			background: mygostyle.Transparent, foreground: paint(colors.Text.Secondary), border: d.strongBorder,
			direction: rowDirection(videoDetailFollow),
		}
		p.styledButton(follow, "", videoDetailFollow, videoDetailControls, func() {
			p.runVideoDetailAction(videoDetailFollow, follow)
		}, followStyle).Style(mygostyle.NoShrink(true), mygostyle.AlignSelf(mygostyle.Center))
	}

	rowGap := float32(14)
	if hasVisibleNames {
		rowGap = 18
	}
	rowWidth := min(float32(908), p.Width-2*videoDetailInset+8)
	ui.Box().Key("video-detail-creators").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(314-videoDetailMetadataTop), mygostyle.Left(-4), mygostyle.Width(rowWidth), mygostyle.Height(58)).Children(func() {
		ui.ScrollView().Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.ScrollX), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill)).Key("video-detail-creators-scroll").TrackScroll(detail.creatorScroll).Children(func() {
			ui.Row().Style(mygostyle.Height(58), mygostyle.Padding(4, 4, 4, 4), mygostyle.Gap(rowGap), mygostyle.Align(mygostyle.Center)).Children(func() {
				for i := range creators {
					creator := creators[i]
					id := videoDetailCreatorFocus(i)
					canOpen := p.canOpenCreator(&creator)
					showName := !creator.HideName && strings.TrimSpace(creator.Name) != ""

					drawPortrait := func() {
						ui.Box().Style(mygostyle.Width(42), mygostyle.Height(42), mygostyle.Radius(21), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(paint(colors.Surface.Raised))).Children(func() {
							portrait := p.coverImage(creator.AvatarURL)
							ui.Show(func() bool { return portrait() != nil }, func() {
								ui.Image(portrait).Fit(ui.Cover).ObjectPosition(0.5, 0.25).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
							}, func() {
								if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(creator.Name)); r != utf8.RuneError {
									ui.Text(string(r)).Style(mygostyle.FontSize(18), mygostyle.FontWeight(500), mygostyle.TextColor(paint(colors.Text.Primary)))
								} else {
									ui.Icon(p.Assets.Icon("user")).Style(mygostyle.Width(20), mygostyle.Height(20), mygostyle.TextColor(paint(colors.Text.Secondary)))
								}
							})
						})
					}

					ui.Row().Key(fmt.Sprintf("video-detail-creator-slot/%d/%s", i, creator.ID)).Style(mygostyle.Gap(10), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center)).Children(func() {
						if canOpen {
							selected := creator
							label := strings.TrimSpace(creator.Name)
							if label == "" {
								label = p.Assets.Text.Creator.Eyebrow
							}
							button := ui.Button("").Key(string(id)).Label(label).Style(
								mygostyle.Width(50), mygostyle.Height(50), mygostyle.Padding(0, 0),
								mygostyle.Radius(25), mygostyle.Background(mygostyle.Transparent),
								mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.NoShrink(true),
								ui.Animate(&focusColorShadowTransition),
								mygostyle.Dynamic(func() mygostyle.Attr {
									th := p.currentTheme()
									isFoc := p.isFocused(id)
									ringWidth, ringColor := float32(2), withAlpha(th.Colors.Text.Primary, 0x1a)
									if isFoc {
										ringWidth, ringColor = 3, paint(th.Colors.Focus.Ring)
									}
									attrs := []mygostyle.Attr{mygostyle.BorderWidth(ringWidth), mygostyle.BorderColor(ringColor)}
									if th.Dark {
										sc := mygostyle.Transparent
										if isFoc {
											sc = withAlpha(th.Colors.Overlay.Shadow, 0x55)
										}
										attrs = append(attrs, mygostyle.Shadow(mygostyle.BoxShadow{Y: 8, Blur: 36, Color: sc}))
									}
									return mygostyle.Of(attrs...)
								}),
							).OnClick(func() { p.dispatch(func() { p.openCreator(selected) }) })
							p.bindDirection(button, id, videoDetailControls, rowDirection(id))
							button.Children(drawPortrait)
						} else {
							drawPortrait()
						}
						if showName {
							ui.Text(creator.Name).Style(mygostyle.FontSize(19), mygostyle.FontWeight(500), mygostyle.SingleLine(true), mygostyle.MaxWidth(220), mygostyle.TextColor(func() mygostyle.Color {
								th := p.currentTheme()
								if canOpen && p.isFocused(id) {
									return paint(th.Colors.Text.Primary)
								}
								return paint(th.Colors.Text.Secondary)
							}))
						}
					})

					if i == followIndex {
						renderFollow(primary.Following || creator.Following)
					}
				}
				if showFollow && followIndex < 0 {
					renderFollow(primary.Following)
				}
			})
		})
	})
}

func (p *PageContext) playVideoDetail() {
	detail := &p.host.videoDetail
	if detail.loading && (detail.seed.Ref.Kind == provider.Series || detail.seed.Ref.Kind == provider.Episode) {
		// Repeated presses request the same start on the resolved item.
		detail.playAfterLoad = p.playVideoDetail
		return
	}
	if p.canPlay(detail.item.Ref) {
		p.startDetailPlayback(detail.item, nil)
	}
}

func (p *PageContext) videoDetailActions(detailState *videoDetailState) {
	item := detailState.item
	text := p.Assets.Text
	entry, _ := p.State.Current()
	play, icon := text.Home.Play, "play-filled"
	if detailState.resumed && len(videoEpisodes(item.VideoDetails)) > 1 && text.Detail.ContinuePlay != "" {
		play = text.Detail.ContinuePlay
	}
	if detail := item.VideoDetails; detail != nil {
		switch detail.Access {
		case provider.VideoAccessPreview:
			play, icon = p.sourceDetailPreviewAction(), "lock"
		case provider.VideoAccessRestricted:
			play, icon = p.sourceDetailAccessAction(), "lock"
		}
	}
	ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(492-videoDetailMetadataTop), mygostyle.Left(0), mygostyle.Gap(16)).Children(func() {
		if entry.Capabilities.Has(provider.ResolvePlayback) {
			style := p.playButtonAppearance()
			style.focusShadow = true
			style.minWidth = 179
			style.padding = 24
			style.direction = func(direction app.Direction) bool {
				if direction == app.Up && p.host.focus.item(videoDetailCreatorID) != nil {
					p.host.moveFocus(videoDetailCreatorID, app.Up, true)
					return true
				}
				return false
			}
			p.styledButton(play, icon, videoDetailPlay, videoDetailControls, p.playVideoDetail, style).
				Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		}
		if entry.Capabilities.Has(provider.EditVideo) {
			if p.canEditWatchLater(entry) {
				laterIcon := "detail/plus"
				if item.VideoDetails != nil && item.VideoDetails.Engagement.WatchLater {
					laterIcon = "detail/check"
				}
				p.videoDetailButton(text.Home.Later, laterIcon, videoDetailLater, 185)
			}
			if item.VideoDetails != nil {
				for _, action := range item.VideoDetails.Actions {
					if action.Slot == provider.ActionSlotHero {
						p.videoDetailActionButton(action, 185)
					}
				}
			}
		}
		if item.Ref.Kind == provider.Series && entry.Capabilities.Has(provider.TrackSeries) {
			tracked := item.VideoDetails != nil && item.VideoDetails.Engagement.Tracked
			trackIcon := "detail/plus"
			if tracked {
				trackIcon = "detail/check"
			}
			d := p.uiColors()
			p.styledButton(p.sourceSeriesTrackLabel(tracked), trackIcon, videoDetailTrack, videoDetailControls, func() {
				p.toggleSeriesTrack(provider.SeriesEntry{Item: item, Tracked: tracked})
			}, buttonAppearance{
				height: 62, minWidth: 165, padding: 24, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 28, iconGap: 13, focusShadow: true,
				background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
			}).Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		}
	})
}

func (p *PageContext) videoDetailButton(label, icon string, id app.FocusID, width float32) {
	d := p.uiColors()
	foreground := d.secondaryText
	if info := p.host.videoDetail.item.VideoDetails; info != nil {
		state := info.Engagement
		switch {
		case id == videoDetailLike && state.Liked:
			icon = "like-filled"
		case id == videoDetailFavorite && state.Favorite:
			icon = "star-filled"
		}
	}
	p.styledButton(label, icon, id, videoDetailControls, func() { p.runVideoDetailAction(id, label) }, buttonAppearance{
		height: 62, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 28, iconGap: 13, focusShadow: true,
		background: d.secondaryFill, foreground: foreground, border: d.secondaryBorder,
	}).Style(mygostyle.Width(width), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
}

func (p *PageContext) videoDetailActionButton(action provider.ActionSpec, width float32) {
	d := p.uiColors()
	icon := action.Icon
	if action.Active && action.ActiveIcon != "" {
		icon = action.ActiveIcon
	}
	id := videoDetailActionFocus(action.ID)
	p.styledButton(action.Label, icon, id, videoDetailControls, func() { p.runVideoCustomAction(action) }, buttonAppearance{
		height: 62, minWidth: width, padding: 20, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 28, iconGap: 13, focusShadow: true,
		background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
	}).Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
}

func (p *PageContext) videoDetailStats(item provider.MediaItem) {
	text, colors := p.Assets.Text, p.Theme.Colors
	ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(577-videoDetailMetadataTop), mygostyle.Height(26), mygostyle.Gap(25), mygostyle.Align(mygostyle.Center)).Children(func() {
		if item.Views != nil {
			ui.Text(catalogViews(*item.Views, text.Home)+text.Home.Plays).Style(mygostyle.FontSize(17), mygostyle.TextColor(paint(colors.Text.Muted)))
		}
		if info := item.VideoDetails; info != nil {
			if info.Comments != nil {
				ui.Text(videoDetailNumbers.Sprintf("%d", *info.Comments)+text.Detail.CommentCount).
					Style(mygostyle.FontSize(17), mygostyle.TextColor(paint(colors.Text.Muted)))
			}
			if info.PublishedAt > 0 {
				ui.Text(time.Unix(info.PublishedAt, 0).Local().Format("2006.01.02")).Style(mygostyle.FontSize(17), mygostyle.TextColor(paint(colors.Text.Muted)))
			}
		}
	})
}

func (p *PageContext) videoDetailFailure(code provider.ErrorCode) string {
	text := p.Assets.Text
	switch code {
	case provider.NeedsSignIn:
		return text.Detail.SignIn
	case provider.Denied:
		return text.Detail.Denied
	case provider.Expired:
		return text.Detail.Unavailable
	case provider.RateLimited:
		return text.Home.RateLimited
	default:
		return p.sourceDetailLoadFailed()
	}
}
