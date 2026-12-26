package tvui

import (
	"context"
	"fmt"
	"log"
	"math/rand/v2"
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
	playerToggle       app.FocusID = "player/toggle"
	playerPrevious     app.FocusID = "player/previous"
	playerNext         app.FocusID = "player/next"
	playerTimeline     app.FocusID = "player/timeline"
	playerWake         app.FocusID = "player/wake"
	playerCreator      app.FocusID = "player/creator"
	playerInfo         app.FocusID = "player/info"
	playerLike         app.FocusID = "player/like"
	playerComments     app.FocusID = "player/comments"
	playerFavorite     app.FocusID = "player/favorite"
	playerDanmaku      app.FocusID = "player/danmaku"
	playerMediaMode    app.FocusID = "player/media-mode"
	playerLoopMode     app.FocusID = "player/loop-mode"
	playerSubtitles    app.FocusID = "player/subtitles"
	playerAudio        app.FocusID = "player/audio"
	playerQuality      app.FocusID = "player/quality"
	playerLine         app.FocusID = "player/line"
	playerLiveFollow   app.FocusID = "player/live-follow"
	playerRoomFollow   app.FocusID = "player/room-follow"
	playerSpeed        app.FocusID = "player/speed"
	playerStatus       app.FocusID = "player/status"
	playerStatusLine   app.FocusID = "player/status/line"
	playerBuffer       app.FocusID = "player/buffering"
	playerControls                 = "player-controls"
	playerScrubGroup               = "player-timeline"
	playerPanelGroup               = "player-panel"
	playerChapterGroup             = "player-chapters"
	playerInset                    = float32(90)
	playerDrawerWidth              = float32(565)
	playerIdle                     = 6500 * time.Millisecond
)

type playbackItem struct {
	item   provider.MediaItem
	partID string
	label  string
	status string
	locked bool
}

type playbackView struct {
	origin             app.Location
	items              []playbackItem
	index              int
	keepQueue          bool
	loopMode           app.PlaybackLoopMode
	shuffleOrder       []int
	metadata           context.CancelFunc
	followPending      context.CancelFunc
	openInfoOnReady    bool
	version            uint64
	visible            bool
	hideAt             time.Time
	panel              app.FocusID
	returnFocus        app.FocusID
	controlFocus       app.FocusID
	panelScroll        *ui.ScrollState
	episodeReverse     bool
	liveChatScroll     *ui.ScrollState
	liveChatAutoFollow bool
	liveChatLastRev    uint64
	scrubbing          bool
	scrubPosition      float64
	scrubWasPlaying    bool
	selectingChapter   bool
	chapterIndex       int
	announced          string
	bufferSince        time.Time
	feedback           playbackFeedback
	feedbackFocus      app.FocusID
	accessVisible      bool
	branchVisible      bool
	stepping           bool
	blurredState       *app.PlaybackState
	showAccessHelp     bool
	loginAttempted     bool
	speedSince         time.Time
	speedSampleAt      time.Time
	speedDisplayed     float64
	lastFrameAt        time.Time
	hasPlanAudioOnly   bool
	lastAudioOnly      bool
	background         bool
	nowPlayingAt       time.Time
	nowPlayingPos      float64
	nowPlayingArt      *app.CatalogArtwork
	nowPlayingArtJPG   []byte
	nowPlayingKey      nowPlayingSyncKey
	trick              playbackTrickState
	content            playbackContent
	discussion         videoDetailState

	relatedOpen          bool
	relatedScroll        *ui.ScrollState
	relatedIndex         int
	relatedEpisodeScroll *ui.ScrollState
	relatedEpisodeIndex  int
	relatedReturnFocus   app.FocusID
}

func (s *playbackView) panelScrollState() *ui.ScrollState {
	if s.panelScroll == nil {
		s.panelScroll = ui.NewScrollState()
	}
	return s.panelScroll
}

func (s *playbackView) liveChatScrollState() *ui.ScrollState {
	if s.liveChatScroll == nil {
		s.liveChatScroll = ui.NewScrollState()
	}
	return s.liveChatScroll
}

func (v *View) leavePlayback() {
	v.stopCatalogHold()
	// Sign-in, text entry, and the folder editor are shown over this route.
	for _, location := range v.State.Layers() {
		if location.Page == app.Player {
			return
		}
	}
	// Back restores the old grid cell, which would select its chunk again on render.
	detail := &v.videoDetail
	if v.State.Page == app.VideoDetail && detail.tab == videoDetailEpisodes &&
		strings.HasPrefix(string(v.State.Focus), "video-detail/segment/") &&
		!v.player.keepQueue && detail.partSet && detail.item.Ref == v.player.current().item.Ref &&
		detail.item.VideoDetails != nil && detail.item.VideoDetails.SegmentKind == provider.VideoParts {
		if index := detail.episodeIndex(); index >= 0 {
			v.State.Focus, v.reveal = videoSegmentFocus(index), true
		}
	}
	if v.canContinueAudioInBackground() {
		s := &v.player
		s.background = true
		s.panel = ""
		s.controlFocus = ""
		s.scrubbing = false
		s.selectingChapter = false
		s.closeRelatedTrayState()
		v.clearCommentLightbox()
		s.trick.reset()
		s.content.closeChooser()
		if s.content.draft != nil {
			if s.content.draft.cancel != nil {
				s.content.draft.cancel()
			}
			s.content.draft = nil
		}
		v.Playback.SetFullscreen(false)
		return
	}
	v.closePlayback()
}

// A series can own the player while it is still choosing the first episode.
func (v *View) hasPlaybackSession() bool {
	return v.Playback != nil && (v.Playback.Active() || v.player.metadata != nil)
}

func (v *View) closePlayback() {
	if !v.player.background && (v.State == nil || v.State.Page == app.Player) {
		v.clearCommentLightbox()
	}
	if v.player.metadata != nil {
		v.player.metadata()
	}
	if v.player.followPending != nil {
		v.player.followPending()
	}
	v.player.content.close()
	v.player.discussion.discussion.cancelLoad()
	v.player.discussion.cancelOperation()
	v.player = playbackView{}
	if v.LiveChat != nil {
		v.LiveChat.Leave()
	}
	if v.Playback != nil {
		v.Playback.Close()
	}
	if v.Activity != nil {
		v.Activity.MarkHistoryDirty()
	}
}

func (p *PageContext) canPlay(ref provider.MediaRef) bool {
	entry, _ := p.State.Current()
	return p.host.Playback != nil && ref.EntryID == entry.ID && ref.Kind.Valid() &&
		entry.Capabilities.Has(provider.ResolvePlayback)
}

func (p *PageContext) startDetailPlayback(item provider.MediaItem, start *float64) {
	targetRef := item.Ref
	partID := ""
	targetIndex := -1
	fallback := 0
	detail := &p.host.videoDetail
	if detail.item.Ref == item.Ref {
		// An unlisted episode must resolve by its own ref. Building a queue
		// from the partial list would silently select the first listed part.
		if detail.part < 0 {
			p.openPlayback([]playbackItem{{item: item}}, 0, false, start)
			return
		}
		fallback = detail.part
		if idx := detail.episodeIndex(); idx >= 0 {
			episodes := videoEpisodes(item.VideoDetails)
			if idx < len(episodes) && !episodes[idx].Unavailable {
				targetIndex = idx
				partID = episodes[idx].PartID
				if episodes[idx].Ref != nil {
					targetRef = *episodes[idx].Ref
				}
			}
		}
	}
	p.startDetailTargetPlayback(item, targetRef, partID, targetIndex, fallback, start)
}

func (p *PageContext) startDetailSegmentPlayback(item provider.MediaItem, segment provider.VideoSegment, index int) {
	targetRef := item.Ref
	if segment.Ref != nil {
		targetRef = *segment.Ref
	}
	p.startDetailTargetPlayback(item, targetRef, segment.PartID, index, index, nil)
}

func (p *PageContext) startDetailTargetPlayback(item provider.MediaItem, targetRef provider.MediaRef, partID string, targetIndex, fallback int, start *float64) {
	detail := &p.host.videoDetail
	items, selected := playbackEpisodes(item, nil, targetRef, partID, targetIndex, fallback)
	if len(items) == 1 && detail.item.Ref == item.Ref && targetRef == item.Ref && len(detail.queue) > 1 &&
		detail.queueIndex >= 0 && detail.queueIndex < len(detail.queue) &&
		detail.queue[detail.queueIndex].item.Ref == item.Ref {
		queued := slices.Clone(detail.queue)
		queued[detail.queueIndex].item = item
		p.openPlayback(queued, detail.queueIndex, true, start)
		return
	}
	keepQueue := len(items) > 1 && item.VideoDetails != nil && item.VideoDetails.SegmentKind == provider.VideoCollection
	p.openPlayback(items, selected, keepQueue, start)
}

func playbackEpisodes(item provider.MediaItem, segments []provider.VideoSegment, targetRef provider.MediaRef, partID string, targetIndex, fallback int) ([]playbackItem, int) {
	if len(segments) == 0 && item.VideoDetails != nil {
		detail := item.VideoDetails
		if detail.SegmentKind == provider.VideoParts || detail.SegmentKind == provider.VideoCollection {
			segments = detail.Segments
		}
	}
	if targetRef.ID == "" {
		targetRef = item.Ref
	}
	items := make([]playbackItem, 0, len(segments))
	selected := -1
	for i, segment := range segments {
		if segment.Unavailable || segment.Ref == nil && segment.PartID == "" {
			continue
		}
		row := playbackItem{item: item, partID: segment.PartID, label: segment.Title, status: segment.Status, locked: segment.Locked}
		if segment.Ref != nil && *segment.Ref != item.Ref {
			row.item = provider.MediaItem{Ref: *segment.Ref, Title: segment.Title, CoverURL: segment.CoverURL, DurationSeconds: segment.DurationSeconds}
		} else if segment.CoverURL != "" {
			row.item.CoverURL = segment.CoverURL
		}
		matched := false
		switch {
		case targetIndex >= 0:
			matched = i == targetIndex
		case row.item.Ref == targetRef:
			sameRef := selected >= 0 && items[selected].item.Ref == targetRef
			if row.partID == partID {
				matched = !sameRef || items[selected].partID != partID
			} else if partID == "" || row.partID == "" {
				matched = !sameRef
			}
		case selected < 0 && partID != "" && row.partID == partID:
			matched = segment.Ref == nil || targetRef == item.Ref
		}
		if matched {
			selected = len(items)
		}
		items = append(items, row)
	}
	if len(items) == 0 || selected < 0 && partID != "" {
		targetItem := item
		if targetRef != item.Ref {
			targetItem = provider.MediaItem{Ref: targetRef}
		}
		return []playbackItem{{item: targetItem, partID: partID}}, 0
	}
	if selected < 0 {
		selected = min(max(0, fallback), len(items)-1)
	} else if partID != "" {
		items[selected].partID = partID
	}
	return items, selected
}

func (p *PageContext) playWatchLater(rows []provider.AccountRow) {
	items := make([]playbackItem, 0, len(rows))
	for _, row := range rows {
		if row.Ref == nil || !p.canPlay(*row.Ref) {
			continue
		}
		items = append(items, playbackItem{item: provider.MediaItem{
			Ref: *row.Ref, Title: row.Title, CoverURL: row.CoverURL, DurationSeconds: row.DurationSeconds,
		}})
	}
	p.openPlayback(items, 0, true, nil)
}

func isLivePlayback(state app.PlaybackState, item playbackItem) bool {
	return state.Resolution.Plan.Live || item.item.Ref.Kind == provider.Live
}

func (p *PageContext) openLivePlayback(item provider.MediaItem, openInfo bool) {
	if !p.canPlay(item.Ref) {
		return
	}
	p.openPlayback([]playbackItem{{item: item}}, 0, true, nil)
	if p.State.Page == app.Player {
		p.host.player.openInfoOnReady = openInfo
	}
}

func (p *PageContext) openPlayback(items []playbackItem, index int, keepQueue bool, start *float64) {
	p.host.stopHomePreview()
	origin := p.State.Location
	if index < 0 || index >= len(items) || !p.canPlay(items[index].item.Ref) || !p.State.Push(app.Route{Page: app.Player}) {
		return
	}
	v := p.host
	if v.hasPlaybackSession() {
		v.closePlayback()
	}
	v.player = playbackView{origin: origin, items: items, keepQueue: keepQueue}
	v.startPlaybackItem(index, start)
}

func (v *View) startPlaybackItem(index int, start *float64) {
	s := &v.player
	if index < 0 || index >= len(s.items) {
		return
	}
	if s.metadata != nil {
		s.metadata()
		s.metadata = nil
	}
	if s.followPending != nil {
		s.followPending()
		s.followPending = nil
	}
	s.content.clearTracks()
	s.discussion.discussion.cancelLoad()
	s.discussion.cancelOperation()
	s.discussion = videoDetailState{}
	s.index = index
	loopMode := v.playbackLoopMode()
	wrapNav := len(s.items) > 1 && (loopMode == app.PlaybackLoopRepeatAll || loopMode == app.PlaybackLoopShuffle)
	if !s.background && ((!wrapNav && index == 0 && v.State.Focus == playerPrevious) || (!wrapNav && index == len(s.items)-1 && v.State.Focus == playerNext) ||
		(v.State.Focus == playerCreator && !v.canOpenCreator(s.items[index].item.Creator))) {
		v.State.Focus, v.reveal = playerToggle, true
	}
	s.visible, s.hideAt, s.scrubbing, s.selectingChapter = true, time.Time{}, false, false
	if !s.background && (v.State == nil || v.State.Page == app.Player) && (s.relatedOpen || v.commentLightbox != nil) {
		v.clearCommentLightbox()
		if v.State != nil {
			v.State.Focus, v.State.Area, v.reveal = playerToggle, app.ContentArea, true
		}
	}
	s.closeRelatedTrayState()
	s.hasPlanAudioOnly, s.lastAudioOnly = false, false
	s.trick.reset()
	s.showAccessHelp = false
	s.resetNetworkSpeed()
	item, part := s.items[index].item, s.items[index].partID
	if !s.keepQueue && v.videoDetail.item.VideoDetails != nil && v.videoDetail.item.VideoDetails.SegmentKind == provider.VideoParts {
		episodes := videoEpisodes(v.videoDetail.item.VideoDetails)
		updatedPart := -1
		if v.videoDetail.item.Ref == item.Ref {
			if part != "" {
				if idx := slices.IndexFunc(episodes, func(seg provider.VideoSegment) bool {
					return !seg.Unavailable && seg.PartID == part
				}); idx >= 0 {
					updatedPart = idx
				}
			} else if v.videoDetail.part >= 0 && index < len(episodes) && !episodes[index].Unavailable {
				updatedPart = index
			}
		} else if s.origin.Page == app.VideoDetail {
			if idx := slices.IndexFunc(episodes, func(seg provider.VideoSegment) bool {
				return !seg.Unavailable && seg.Ref != nil && *seg.Ref == item.Ref && (part == "" || seg.PartID == part)
			}); idx >= 0 {
				updatedPart = idx
			}
		}
		if updatedPart >= 0 {
			v.videoDetail.part = updatedPart
			v.videoDetail.partSet = true
			v.videoDetail.resumed = true
			v.videoDetail.syncEpisodeChunk(len(episodes))
			v.NotifyVideoDetail()
		}
	}
	// The series hero is a summary. Choose a valid episode before the first
	// playback request so the provider cannot start its default episode first.
	if s.origin.Page == app.Series && item.Ref.Kind == provider.Series && item.VideoDetails == nil &&
		!s.keepQueue && len(s.items) == 1 && part == "" && !v.Playback.Active() {
		owner := v.Auth.Accounts().CurrentID
		s.metadata = v.Catalog.ReadVideoDetail(item.Ref, func(detail provider.MediaItem, err error) {
			s.metadata = nil
			if v.Auth.Accounts().CurrentID != owner {
				v.startPlaybackItem(index, start)
				return
			}
			if err == nil && detail.Ref == item.Ref {
				v.selectSeriesEpisode(detail)
			}
			v.beginCurrentPlayback(start)
			v.NotifyPlayback()
		})
		return
	}
	v.beginCurrentPlayback(start)
	if item.VideoDetails != nil && item.Ref.Kind != provider.Live {
		return
	}
	s.metadata = v.Catalog.ReadVideoDetail(item.Ref, func(metadata provider.MediaItem, err error) {
		if v.Playback == nil || !v.Playback.Active() || s.current().item.Ref != item.Ref {
			return
		}
		s.metadata = nil
		if err == nil {
			if !s.keepQueue && len(s.items) == 1 && metadata.VideoDetails != nil &&
				(metadata.VideoDetails.SegmentKind == provider.VideoParts || metadata.VideoDetails.SegmentKind == provider.VideoCollection) {
				partID := s.items[0].partID
				if partID == "" {
					if target := v.Playback.State().Target; target.Ref == metadata.Ref || (item.Ref.Kind == provider.Episode && metadata.Ref.Kind == provider.Series && metadata.Ref.ID != "" && target.Ref == item.Ref) {
						partID = target.PartID
					}
				}
				if partID == "" && metadata.VideoDetails.DefaultPartID != "" {
					partID = metadata.VideoDetails.DefaultPartID
				}
				if built, selected := playbackEpisodes(metadata, nil, metadata.Ref, partID, -1, 0); len(built) > 1 && built[selected].item.Ref == metadata.Ref {
					s.items = built
					s.index = selected
					s.keepQueue = metadata.VideoDetails.SegmentKind == provider.VideoCollection
				}
			}
			canonicalEpisode := item.Ref.Kind == provider.Episode && metadata.Ref.Kind == provider.Series && metadata.Ref.ID != ""
			var resolvedEpPart string
			if canonicalEpisode {
				if target := v.Playback.State().Target; target.Ref == item.Ref || target.Ref == metadata.Ref {
					resolvedEpPart = target.PartID
				}
				if resolvedEpPart == "" && metadata.VideoDetails != nil {
					resolvedEpPart = metadata.VideoDetails.DefaultPartID
				}
			}
			for i := range s.items {
				isCanonicalEp := canonicalEpisode && s.items[i].item.Ref == item.Ref
				if (metadata.Ref.ID != "" && s.items[i].item.Ref == metadata.Ref) || isCanonicalEp {
					updated := metadata
					if isCanonicalEp {
						if s.items[i].partID == "" && resolvedEpPart != "" {
							s.items[i].partID = resolvedEpPart
						}
						if s.items[i].partID == "" {
							updated.Ref = s.items[i].item.Ref
						}
					}
					if updated.Ref.Kind == provider.Live {
						if updated.Views == nil {
							updated.Views = s.items[i].item.Views
						}
						if updated.CoverURL == "" {
							updated.CoverURL = s.items[i].item.CoverURL
						}
						if updated.BackdropURL == "" {
							updated.BackdropURL = s.items[i].item.BackdropURL
						}
						if updated.Creator == nil {
							updated.Creator = s.items[i].item.Creator
						}
					} else if s.items[i].partID != "" {
						if segCover := segmentCoverFor(metadata.VideoDetails, updated.Ref, s.items[i].partID); segCover != "" {
							updated.CoverURL = segCover
						} else if prev := s.items[i].item.CoverURL; prev != "" && (len(s.items) > 1 || updated.CoverURL == "") {
							updated.CoverURL = prev
						}
					}
					s.items[i].item = updated
				}
			}
			s.discussion.item = metadata
		}
		v.NotifyPlayback()
	})
}

func (v *View) selectSeriesEpisode(detail provider.MediaItem) {
	s := &v.player
	s.items[s.index].item = detail
	episodes := videoEpisodes(detail.VideoDetails)
	if len(episodes) == 0 {
		return
	}
	if detail.VideoDetails.SegmentKind == provider.VideoCollection {
		// Collections retain the current title even when a different entry has history.
		queue, selected := playbackEpisodes(detail, episodes, detail.Ref, "", -1, 0)
		if len(queue) > 1 && queue[selected].item.Ref == detail.Ref {
			s.items, s.index, s.keepQueue = queue, selected, true
		}
		return
	}
	idx, _ := v.resolveDefaultEpisode(detail.Ref.Kind, detail, episodes)
	if idx >= 0 && !episodes[idx].Unavailable {
		s.items, s.index = playbackEpisodes(detail, episodes, detail.Ref, episodes[idx].PartID, idx, 0)
	}
}

func (v *View) beginCurrentPlayback(start *float64) {
	s := &v.player
	current := s.current()
	item, part := current.item, current.partID
	s.discussion.seed, s.discussion.item = item, item
	owner := v.Auth.Accounts().CurrentID
	syncSource := false
	if setting, ok := v.Preferences.(app.HistorySyncStore); ok && owner != "" {
		syncSource = setting.HistorySync(item.Ref.EntryID, owner)
	}
	if v.PlaybackSettings != nil {
		v.Playback.SetPreferences(v.PlaybackSettings)
	}
	v.Playback.SetOnReported(func() {
		if v.Activity == nil {
			return
		}
		v.Activity.MarkHistoryDirty()
		if v.State.Page == app.Library {
			query := libraryQuery(v)
			if query.Section == provider.AccountHistory {
				v.Activity.RefreshHistoryIfDirty(query)
			}
		}
	})
	v.Playback.Start(provider.PlaybackTarget{Ref: item.Ref, PartID: part}, owner, syncSource, start)
	if v.Activity != nil {
		v.Activity.MarkHistoryDirty()
	}
	if v.LiveChat != nil {
		if item.Ref.Kind == provider.Live {
			s.liveChatAutoFollow = true
			s.liveChatScroll = ui.NewScrollState()
			s.liveChatLastRev = 0
			v.LiveChat.Connect(item.Ref, "")
		} else {
			v.LiveChat.Leave()
		}
	}
}

func segmentCoverFor(detail *provider.VideoDetails, ref provider.MediaRef, partID string) string {
	if detail == nil || partID == "" {
		return ""
	}
	for _, seg := range detail.Segments {
		if seg.CoverURL == "" || seg.PartID != partID {
			continue
		}
		if seg.Ref == nil || *seg.Ref == ref {
			return seg.CoverURL
		}
	}
	return ""
}

func playbackCanSwitchMediaKind(state app.PlaybackState, liveMode bool) bool {
	if liveMode {
		return false
	}
	kinds := state.Resolution.Plan.AvailableKinds
	return slices.Contains(kinds, provider.PlaybackMediaAudio) && slices.Contains(kinds, provider.PlaybackMediaVideo)
}

func (v *View) supportsPlaybackModes(liveMode bool) bool {
	if liveMode || len(v.player.items) <= 1 {
		return false
	}
	entry, ok := v.State.Current()
	return ok && entry.Capabilities.Has(provider.PlaybackModes)
}

func (v *View) playbackLoopMode() app.PlaybackLoopMode {
	if !v.supportsPlaybackModes(false) {
		return app.PlaybackLoopSequential
	}
	if v.PlaybackSettings != nil {
		return v.PlaybackSettings.Preferences().LoopMode
	}
	return v.player.loopMode
}

func (v *View) cyclePlaybackLoopMode() {
	order := [...]app.PlaybackLoopMode{
		app.PlaybackLoopSequential,
		app.PlaybackLoopRepeatAll,
		app.PlaybackLoopRepeatOne,
		app.PlaybackLoopShuffle,
	}
	cur := v.playbackLoopMode()
	next := order[0]
	for i, m := range order {
		if m == cur {
			next = order[(i+1)%len(order)]
			break
		}
	}
	v.player.loopMode = next
	if next == app.PlaybackLoopShuffle {
		v.player.shuffleOrder = nil
	}
	if v.PlaybackSettings != nil {
		_ = v.PlaybackSettings.Update(func(cfg *app.PlaybackPreferences) { cfg.LoopMode = next })
	}
	_, label := playbackLoopModePresentation(next, v.Assets.Text.Playback)
	v.player.content.notice(label)
}

func playbackLoopModePresentation(mode app.PlaybackLoopMode, text playbackLabels) (icon, label string) {
	switch mode {
	case app.PlaybackLoopRepeatAll:
		return "mode-repeat", text.ModeRepeatAll
	case app.PlaybackLoopRepeatOne:
		return "mode-repeat-one", text.ModeRepeatOne
	case app.PlaybackLoopShuffle:
		return "mode-shuffle", text.ModeShuffle
	default:
		return "mode-sequential", text.ModeSequential
	}
}

func (s *playbackView) ensureShuffleOrder() []int {
	n := len(s.items)
	if n <= 1 {
		s.shuffleOrder = nil
		return nil
	}
	if len(s.shuffleOrder) == n {
		return s.shuffleOrder
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	cur := min(max(0, s.index), n-1)
	order[0], order[cur] = order[cur], order[0]
	if n > 2 {
		tail := order[1:]
		rand.Shuffle(len(tail), func(i, j int) { tail[i], tail[j] = tail[j], tail[i] })
	}
	s.shuffleOrder = order
	return order
}

func (s *playbackView) stepIndex(dir int, mode app.PlaybackLoopMode) (int, bool) {
	n := len(s.items)
	if n == 0 || dir == 0 {
		return 0, false
	}
	switch mode {
	case app.PlaybackLoopRepeatAll:
		return (s.index + dir%n + n) % n, true
	case app.PlaybackLoopShuffle:
		order := s.ensureShuffleOrder()
		if len(order) != n {
			return 0, false
		}
		pos := slices.Index(order, s.index)
		if pos < 0 {
			pos = 0
		}
		return order[(pos+dir%n+n)%n], true
	default:
		next := s.index + dir
		if next < 0 || next >= n {
			return 0, false
		}
		return next, true
	}
}

func (v *View) nextRelatedPlaybackItem() (provider.MediaItem, bool) {
	s := &v.player
	entry, ok := v.State.Current()
	if !ok || !entry.Capabilities.Has(provider.ResolvePlayback) {
		return provider.MediaItem{}, false
	}
	for _, cand := range s.relatedItems() {
		if cand.Ref.EntryID != entry.ID || !cand.Ref.Kind.Valid() || cand.Ref.Kind == provider.Live {
			continue
		}
		seen := false
		for _, existing := range s.items {
			if existing.item.Ref == cand.Ref {
				seen = true
				break
			}
		}
		if !seen {
			return cand, true
		}
	}
	return provider.MediaItem{}, false
}

func (v *View) stepPlayback(dir int, ended bool) bool {
	s := &v.player
	if len(s.items) == 0 {
		return false
	}
	mode := v.playbackLoopMode()
	if ended && mode == app.PlaybackLoopRepeatOne {
		v.Playback.Seek(0)
		if !v.Playback.State().Playing {
			v.Playback.Toggle()
		}
		return true
	}
	next, ok := s.stepIndex(dir, mode)
	if !ok {
		if ended && dir > 0 && v.playbackPreferences().Autoplay {
			if rel, found := v.nextRelatedPlaybackItem(); found {
				s.items = append(s.items, playbackItem{item: rel})
				s.keepQueue = true
				next = len(s.items) - 1
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	if !s.background && v.State != nil && v.State.Page == app.Player {
		nextLive := s.items[next].item.Ref.Kind == provider.Live
		switch {
		case s.visible && s.panel == "" && !nextLive && (s.selectingChapter || strings.HasPrefix(string(v.State.Focus), "player/chapter/")):
			v.State.Focus, v.State.Area, v.reveal = playerTimeline, app.ContentArea, true
		case s.visible && s.panel == "" && !nextLive && (v.State.Focus == playerTimeline || v.State.Focus == playerPrevious || v.State.Focus == playerNext):
			v.State.Area, v.reveal = app.ContentArea, true
		default:
			v.State.Focus, v.State.Area, v.reveal = playerToggle, app.ContentArea, true
		}
	}
	s.panel, s.controlFocus = "", ""
	s.scrubbing, s.scrubWasPlaying, s.selectingChapter = false, false, false
	v.startPlaybackItem(next, nil)
	return true
}

func (v *View) advancePlaybackQueue(state app.PlaybackState, allowFocus bool) app.PlaybackState {
	s := &v.player
	liveMode := isLivePlayback(state, s.current())
	loopMode := v.playbackLoopMode()
	autoplay := v.playbackPreferences().Autoplay || (loopMode != app.PlaybackLoopSequential)
	if autoplay && !liveMode && state.Clock.Ended && state.Resolution.Plan.Access != provider.VideoAccessPreview &&
		state.Failure == "" && !playbackHasAccessDialog(state) && !playbackHasBranchChoices(state) && !playbackAutoAdvancingBranch(state) {
		if v.stepPlayback(1, true) {
			if allowFocus && loopMode != app.PlaybackLoopRepeatOne {
				v.State.Focus, v.reveal = playerToggle, true
			}
			state = v.Playback.State()
		}
	}
	if autoplay && !liveMode && loopMode != app.PlaybackLoopRepeatOne && state.Playing && state.Clock.HasFrame && !state.Loading && !state.Switching &&
		!state.Clock.Buffering && !state.Clock.Ended && state.Failure == "" &&
		state.Resolution.Plan.Access != provider.VideoAccessPreview &&
		state.Duration >= 30 &&
		state.Duration-state.Position <= 20 && state.Duration-state.Position > 1 {
		if nextIdx, ok := s.stepIndex(1, loopMode); ok {
			next := s.items[nextIdx]
			if !next.locked {
				v.Playback.PreloadNext(provider.PlaybackTarget{Ref: next.item.Ref, PartID: next.partID}, v.Playback.Owner())
			}
		} else if v.playbackPreferences().Autoplay {
			if rel, found := v.nextRelatedPlaybackItem(); found {
				v.Playback.PreloadNext(provider.PlaybackTarget{Ref: rel.Ref}, v.Playback.Owner())
			}
		}
	}
	return state
}

func (s *playbackView) current() playbackItem {
	if s.index < 0 || s.index >= len(s.items) {
		return playbackItem{}
	}
	return s.items[s.index]
}

func syncPlayback(v *View) {
	if v.Playback != nil && v.Playback.Active() && v.Playback.Owner() != v.Auth.Accounts().CurrentID {
		v.player.content.closeChooser()
		if v.player.content.draft != nil {
			if v.player.content.draft.cancel != nil {
				v.player.content.draft.cancel()
			}
			v.player.content.draft = nil
		}
		state := v.Playback.State()
		if state.Target.PartID != "" {
			v.player.items[v.player.index].partID = state.Target.PartID
		}
		v.startPlaybackItem(v.player.index, &state.Position)
	}
}

func (v *View) togglePlayback() {
	if v.player.scrubbing {
		v.player.scrubWasPlaying = true
		v.player.finishScrub(v, true)
		return
	}
	v.player.show(v)
	v.Playback.Toggle()
}

func (s *playbackView) show(v *View) {
	s.showAt(v, playerToggle)
}

func (s *playbackView) showAt(v *View, focus app.FocusID) {
	if s.trick.active() {
		v.exitPlaybackTrick(s.trick.wasPlaying)
	}
	s.trick.clearFeedback()
	s.trick.clearScrubTap()
	if !s.visible || v.State.Focus == playerWake {
		s.controlFocus = focus
		v.State.Focus = focus
		v.reveal = true
	}
	s.visible = true
	s.hideAt = v.trickNow().Add(playerIdle)
}

func (s *playbackView) restoreControl(v *View, focus app.FocusID) {
	s.controlFocus = focus
	s.show(v)
	v.State.Focus, v.reveal = focus, true
}

func (v *View) backFromPlayback() bool {
	if v.closeCommentLightbox() {
		return true
	}
	s := &v.player
	if s.backFromContent(v) {
		return true
	}
	if s.panel != "" {
		s.closePanel(v)
		return true
	}
	if s.relatedOpen {
		s.closeRelatedTray(v, playerToggle)
		return true
	}
	if s.trick.active() {
		v.exitPlaybackTrick(s.trick.wasPlaying)
		return true
	}
	if s.feedback != playbackFeedbackNone {
		return false
	}
	if s.selectingChapter {
		s.selectingChapter = false
		s.trick.clearScrubTap()
		v.State.Focus, v.reveal = playerTimeline, true
		return true
	}
	if s.scrubbing {
		s.finishScrub(v, false)
		return true
	}
	state := v.Playback.State()
	if playbackHasBranchOverlay(state) {
		v.Playback.DismissBranch()
		s.show(v)
		v.State.Focus, v.reveal = playerToggle, true
		return true
	}
	if playbackHasAccessDialog(state) {
		if s.showAccessHelp {
			s.showAccessHelp = false
			return true
		}
		if state.Limit != "" && state.Clock.HasFrame && !state.PreviewPending && !state.Clock.Ended &&
			state.Resolution.Plan.Access != provider.VideoAccessRestricted {
			v.dismissPlaybackLimit()
			return true
		}
		return false
	}
	if s.visible && state.Clock.HasFrame && !state.Clock.Ended && state.Failure == "" {
		s.trick.clearScrubTap()
		s.visible = false
		v.State.Focus, v.reveal = playerWake, true
		return true
	}
	return false
}

var (
	playbackShadeTransition = pageTransition{
		transition: ui.Transition{
			Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
			Opacity:   true,
			Position:  true,
		},
		enter: []style.Attr{style.Opacity(0)},
		exit:  []style.Attr{style.Opacity(0)},
	}
	playbackTopTransition = pageTransition{
		transition: ui.Transition{
			Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
			Opacity:   true,
			Pose:      true,
			Position:  true,
		},
		enter: []style.Attr{style.Y(-36), style.Opacity(0)},
		exit:  []style.Attr{style.Y(-36), style.Opacity(0)},
	}
	playbackControlsTransition = pageTransition{
		transition: ui.Transition{
			Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
			Opacity:   true,
			Pose:      true,
			Position:  true,
		},
		enter: []style.Attr{style.Y(96), style.Opacity(0)},
		exit:  []style.Attr{style.Y(112), style.Opacity(0)},
	}
)

type playbackShellState struct {
	feedback         playbackFeedback
	access           bool
	useOrigin        bool
	hasOrigin        bool
	branchVisible    bool
	hasChooser       bool
	hasDraft         bool
	panel            app.FocusID
	liveMode         bool
	audioOnly        bool
	drawerOpen       bool
	liveRoomOverlay  bool
	visible          bool
	relatedOpen      bool
	relatedCount     int
	hasEpisodes      bool
	showChapters     bool
	scrubbing        bool
	selectingChapter bool
	showSpeed        bool
	previewBanner    bool
	trickHUD         bool
	backdropBlur     float32
	externalBlur     float32
	hasBackdrop      bool
	hasFrame         bool
	active           bool
	width            float32
	height           float32
	surfaceWidth     float32
	revision         uint64
	itemIndex        int
	itemCount        int
	entryID          string
}

type playbackControlsKey struct {
	liveMode         bool
	audioOnly        bool
	hasRelatedTray   bool
	panelOpen        bool
	selectingChapter bool
	blocking         bool
	overlay          bool
	active           bool
	playing          bool
	itemIndex        int
	itemCount        int
	loopMode         app.PlaybackLoopMode
	creatorID        string
	creatorName      string
	creatorFollowing bool
	liked            bool
	favorite         bool
	branchChoices    bool
	hasSubtitles     bool
	audioTracks      int
	hasQualities     bool
	qualityLabel     string
	hasLines         bool
	rate             float64
	chaptersCount    int
	title            string
	surfaceWidth     float32
	entryID          string
	localeRev        uint64
}

type playbackPanelKey struct {
	panel            app.FocusID
	liveMode         bool
	audioOnly        bool
	revision         uint64
	selectedQuality  string
	selectedLine     string
	activeAudio      string
	failure          provider.ErrorCode
	rate             float64
	subtitle         string
	danmakuStatus    provider.ErrorCode
	danmakuRulesRev  uint64
	liveChatRev      uint64
	discussionRev    uint64
	creatorFollowing bool
	itemIndex        int
	itemCount        int
	episodeReverse   bool
	active           bool
	theme            pageThemeKey
	localeRev        uint64
}

type playbackAudioStageKey struct {
	liveMode    bool
	audioOnly   bool
	hasBackdrop bool
	hasFrame    bool
	blurred     bool
	audioDimmed bool
	coverURL    string
	backdropURL string
	artReady    bool
	title       string
	sub         string
	lyricIndex  int
	cuesCount   int
	loadingSub  bool
	compact     bool
	relatedOpen bool
	hudPeek     bool
	theme       pageThemeKey
}

type playbackPage struct{}

func (playbackPage) Render(p *PageContext) {
	c := ui.Current()
	v, s := p.host, &p.host.player
	if v.Playback == nil {
		return
	}

	shellSig := ui.NewSignal(playbackShellState{}).OwnedWrite()
	var runStep func(now time.Time, fromLoop, fromTimer bool) bool
	// Own frameLoop at playbackPage component scope so ui.Watch re-runs never dispose it.
	frameLoop := ui.OnFrame(func(f ui.Frame) bool {
		if runStep == nil {
			return false
		}
		return runStep(f.Now, true, false)
	})
	frameLoop.Stop()
	var timerCancel func()
	stopSchedule := func() {
		frameLoop.Stop()
		if timerCancel != nil {
			timerCancel()
			timerCancel = nil
		}
	}
	ui.OnCleanup(stopSchedule)

	scheduleNext := func(needFrame bool, nextAfter time.Duration) {
		if timerCancel != nil {
			timerCancel()
			timerCancel = nil
		}
		if needFrame {
			frameLoop.Start()
			return
		}
		frameLoop.Stop()
		if nextAfter > 0 {
			timerCancel = c.After(nextAfter, func() {
				timerCancel = nil
				runStep(c.Now(), false, true)
			})
		}
	}

	runStep = func(now time.Time, fromLoop, fromTimer bool) bool {
		if v.Playback == nil {
			return false
		}
		s.stepping = true
		defer func() { s.stepping = false }()
		sz := c.Size().Peek()
		winW, winH := sz.Width, sz.Height
		if winW <= 0 {
			winW = p.Width
		}
		if winH <= 0 {
			winH = p.Height
		}
		active := p.active && (p.scope == nil || v.activeScopeSig.Peek() == p.scope)
		prevFocus := v.State.Focus

		s.lastFrameAt = now
		v.Playback.Tick(now)
		state := v.Playback.State()
		liveMode := isLivePlayback(state, s.current())
		trickFrame, trickAfter := v.tickPlaybackTrick(now, state, liveMode)
		state = v.Playback.State()
		if active && !s.content.overlay() {
			state = v.advancePlaybackQueue(state, true)
		}
		if !playbackShowNetworkSpeed(state, s) {
			s.resetNetworkSpeed()
		}
		s.updatePlan(v, state)
		v.syncNowPlaying(now)
		item := s.current()
		plan := state.Resolution.Plan
		liveMode = isLivePlayback(state, item)
		if liveMode && s.openInfoOnReady && state.Clock.HasFrame && s.panel == "" && !playbackBlocking(state) {
			s.openInfoOnReady = false
			s.openPanel(v, playerInfo)
		}
		canShowRelated := s.canShowRelatedTray(v, state, liveMode)
		if s.relatedOpen && !canShowRelated {
			s.relatedOpen = false
		}
		if s.visible && s.hideAt.IsZero() && state.Clock.HasFrame {
			s.hideAt = now.Add(playerIdle)
		}
		if s.visible && state.Playing && state.Clock.HasFrame && !state.Clock.Buffering && !s.hideAt.IsZero() &&
			!now.Before(s.hideAt) && s.panel == "" && !s.content.overlay() && !s.scrubbing && !s.selectingChapter &&
			!s.relatedOpen && v.commentLightbox == nil && v.State.Focus != playerTimeline {
			s.visible = false
			v.State.Focus, v.reveal = playerWake, true
		}
		if s.visible || s.panel != "" || !state.Clock.HasFrame || state.AudioOnly {
			images := []string{item.item.CoverURL}
			if item.item.Creator != nil {
				images = append(images, item.item.Creator.AvatarURL)
			}
			for _, chapter := range plan.Chapters {
				images = append(images, chapter.ImageURL)
			}
			if s.scrubbing && len(plan.Chapters) == 0 {
				if _, location := playbackThumbnailTile(plan.Thumbnails, s.scrubPosition); location != "" {
					images = append(images, location)
				}
			}
			var commentBackdrops []string
			if s.panel == playerComments {
				images = s.discussion.videoDiscussion().artwork(images, item.item.VideoDetails)
				commentBackdrops = s.discussion.videoDiscussion().backdrops(nil, item.item.VideoDetails)
			}
			if s.visible && canShowRelated {
				images = s.appendRelatedArtwork(images)
			}
			v.Catalog.PrepareArtworkWithBackdrops(images, commentBackdrops)
			backdrops := v.lightboxBackdropURLs()
			if state.AudioOnly && item.item.BackdropURL != "" {
				backdrops = append(backdrops, item.item.BackdropURL)
			}
			if len(backdrops) > 0 {
				v.Catalog.PrepareBackdrops(backdrops)
			}
		}
		if v.Trace {
			s.trace(state)
		}

		surfaceWidth := winW
		drawerOpen := (!liveMode && s.panel == playerInfo) || s.panel == playerComments
		if drawerOpen && !playbackHasAccessDialog(state) && !state.AudioOnly {
			surfaceWidth -= playerDrawerWidth
		}

		var needFrame bool
		var nextAfter time.Duration
		minAfter := func(d time.Duration) {
			if d <= 0 {
				return
			}
			if nextAfter == 0 || d < nextAfter {
				nextAfter = d
			}
		}

		if trickFrame || s.trick.scanning() || s.content.needsAnimationFrame(v, state, now, surfaceWidth) ||
			(liveMode && s.content.needsLiveDanmakuFrame(v, state, now)) {
			needFrame = true
		} else {
			minAfter(trickAfter)
			if s.trick.hudVisible(now) {
				minAfter(100 * time.Millisecond)
			} else if !liveMode && state.Playing && !state.BranchPending && plan.Branch != nil && len(plan.Branch.Options) > 0 {
				minAfter(100 * time.Millisecond)
			} else if !liveMode && state.AudioOnly && state.Playing && len(s.content.cues) > 0 {
				minAfter(120 * time.Millisecond)
			} else if !liveMode && state.AudioOnly && !state.Playing && !state.AudioDimmed && !state.Loading && !state.Switching {
				minAfter(5 * time.Second)
			} else {
				minAfter(s.content.refresh(v, state))
			}
		}
		if s.visible && state.Playing && state.Clock.HasFrame && !state.Clock.Buffering && !s.hideAt.IsZero() &&
			now.Before(s.hideAt) && s.panel == "" && !s.content.overlay() && !s.scrubbing && !s.selectingChapter &&
			!s.relatedOpen && v.commentLightbox == nil && v.State.Focus != playerTimeline {
			minAfter(s.hideAt.Sub(now))
		}

		wasBlocking := s.feedback != playbackFeedbackNone || s.accessVisible || s.branchVisible
		var feedbackAfter time.Duration
		if s.metadata != nil && !v.Playback.Active() {
			state.Loading = true
		}
		s.feedback, feedbackAfter = s.feedbackFor(now, state)
		minAfter(feedbackAfter)

		contentModal := s.content.overlay()
		access := false
		branchVisible := false
		if s.feedback != playbackFeedbackNone {
			s.accessVisible = false
			s.branchVisible = false
			linePickerOpen := liveMode && s.feedback == playbackFeedbackFailed && s.panel == playerLine
			if s.feedback == playbackFeedbackBuffering && active && v.State.Focus != playerBuffer {
				s.feedbackFocus = v.State.Focus
				v.State.Focus, v.reveal = playerBuffer, true
			} else if s.feedback != playbackFeedbackBuffering && active && !linePickerOpen {
				s.panel, s.controlFocus = "", ""
				s.scrubbing, s.selectingChapter = false, false
				s.relatedOpen = false
				if v.State.Focus != playerStatus && v.State.Focus != playerStatusLine {
					v.State.Focus, v.reveal = playerStatus, true
				}
			}
		} else {
			access = playbackHasAccessDialog(state) && !contentModal && !isSignInPage(p.State.Page)
			branchVisible = playbackHasBranchOverlay(state) && !access && !contentModal && !isSignInPage(p.State.Page)
			if branchVisible && s.panel != "" {
				s.panel = ""
			}
			if (branchVisible || access || contentModal) && s.relatedOpen {
				s.relatedOpen = false
			}
			s.accessVisible = access
			s.branchVisible = branchVisible
			if active && wasBlocking && !access && !branchVisible {
				if v.State.Focus == playerBuffer {
					v.State.Focus = s.feedbackFocus
				}
				if v.State.Focus == "" || strings.HasPrefix(string(v.State.Focus), string(playerStatus)) ||
					strings.HasPrefix(string(v.State.Focus), string(playerBranchControl)+"/") {
					v.State.Focus = playerWake
					if s.visible {
						v.State.Focus = playerToggle
					}
				}
				v.reveal = true
				s.feedbackFocus = ""
			}
			if active && !access && !branchVisible && !contentModal && s.panel == "" && v.State.Focus == "" {
				v.State.Focus = playerWake
				if s.visible {
					v.State.Focus = playerToggle
				}
				v.reveal = true
			}
			if active && s.visible && !access && !branchVisible && !contentModal && s.panel == "" && s.controlFocus != "" {
				if s.controlFocus == v.FocusedID() {
					s.controlFocus = ""
				} else {
					v.State.Focus, v.reveal = s.controlFocus, true
				}
			}
			if branchVisible && active && plan.Branch != nil && len(plan.Branch.Options) > 0 && !isValidBranchFocus(v.State.Focus, len(plan.Branch.Options)) {
				v.State.Focus, v.reveal = playerBranchOptionID(defaultBranchOptionIndex(state)), true
			}
			if access && active && !strings.HasPrefix(string(v.State.Focus), string(playerStatus)) {
				v.State.Focus, v.reveal = playerStatus, true
			}
		}

		externalBlur := v.modalBlur(p.State.Route)
		backdropBlur := externalBlur
		liveRoomOverlay := liveMode && s.panel == playerInfo
		if access || contentModal || liveRoomOverlay {
			backdropBlur = 28
		}
		useOrigin := state.PreviewPending || !state.Clock.HasFrame &&
			(state.Limit == provider.PlaybackRegion || playbackHasWorkRestriction(state))
		if !access && !isSignInPage(p.State.Page) {
			s.showAccessHelp = false
		}

		showChapters := s.showingChapters(v, state, liveMode)
		drawerOpen = (!liveMode && s.panel == playerInfo) || s.panel == playerComments
		surfaceWidth = winW
		if drawerOpen && !access && !state.AudioOnly {
			surfaceWidth -= playerDrawerWidth
		}
		var hasBackdrop bool
		if s.feedback == playbackFeedbackNone && !(access && useOrigin && s.origin.Page != "") {
			if winW > 0 {
				v.Playback.SetViewport(float64(surfaceWidth / winW))
			}
			hasBackdrop = v.Playback.SetBackdropBlur(backdropBlur)
			if backdropBlur > 0 {
				if s.blurredState == nil || s.blurredState.Revision != state.Revision {
					copied := state
					s.blurredState = &copied
				}
			} else {
				s.blurredState = nil
			}
		}

		if v.State.Focus != prevFocus || v.reveal {
			v.syncFocusSignals(v.reveal)
		}

		shell := playbackShellState{
			feedback:         s.feedback,
			access:           access,
			useOrigin:        useOrigin,
			hasOrigin:        s.origin.Page != "",
			branchVisible:    branchVisible,
			hasChooser:       s.content.chooser != nil,
			hasDraft:         s.content.draft != nil,
			panel:            s.panel,
			liveMode:         liveMode,
			audioOnly:        state.AudioOnly,
			drawerOpen:       drawerOpen,
			liveRoomOverlay:  liveRoomOverlay,
			visible:          s.visible,
			relatedOpen:      s.relatedOpen,
			relatedCount:     len(s.relatedItems()),
			hasEpisodes:      s.hasEpisodeShelf(),
			showChapters:     showChapters,
			scrubbing:        s.scrubbing,
			selectingChapter: s.selectingChapter,
			showSpeed:        playbackShowNetworkSpeed(state, s),
			previewBanner:    !branchVisible && state.Resolution.Plan.Access == provider.VideoAccessPreview && !state.PreviewPending,
			trickHUD:         !access && !contentModal && s.panel == "" && s.trick.hudVisible(now),
			backdropBlur:     backdropBlur,
			externalBlur:     externalBlur,
			hasBackdrop:      hasBackdrop,
			hasFrame:         state.Clock.HasFrame,
			active:           active,
			width:            winW,
			height:           winH,
			surfaceWidth:     surfaceWidth,
			revision:         state.Revision,
			itemIndex:        s.index,
			itemCount:        len(s.items),
			entryID:          v.State.CurrentEntry,
		}
		shellSig.Set(shell)
		v.syncPlaybackSnapshot(fromLoop || fromTimer)
		if !fromLoop || !needFrame {
			scheduleNext(needFrame, nextAfter)
		}
		return needFrame
	}

	type watchKey struct {
		pbPulse     uint64
		catalog     uint64
		liveChat    uint64
		danmaku     uint64
		videoDetail uint64
		auth        uint64
		lightbox    uint64
		focus       app.FocusID
		top         app.Route
		modals      int
		activeScope *focusScope
		size        ui.Size
	}
	ui.Watch(func() watchKey {
		return watchKey{
			pbPulse:     v.pbPulseSig.Get(),
			catalog:     v.catalogSig.Get(),
			liveChat:    v.liveChatSig.Get(),
			danmaku:     v.danmakuSig.Get(),
			videoDetail: v.videoDetailSig.Get(),
			auth:        v.authSig.Get(),
			lightbox:    v.lightboxSig.Get(),
			focus:       v.focusSig.Get(),
			top:         v.topRouteSig.Get(),
			modals:      len(v.modalLayersSig.Get()),
			activeScope: v.activeScopeSig.Get(),
			size:        c.Size().Get(),
		}
	}, func(_ watchKey, _ watchKey) {
		runStep(c.Now(), false, false)
	})

	currentPage := func(sh playbackShellState) *PageContext {
		cp := *p
		cp.Theme = v.themeSig.Peek()
		cp.Width, cp.Height = sh.width, sh.height
		cp.active = sh.active
		return &cp
	}

	type modeKey struct {
		feedback  playbackFeedback
		useOrigin bool
		hasOrigin bool
		access    bool
	}
	ui.DynamicOn(func() modeKey {
		sh := shellSig.Get()
		return modeKey{
			feedback:  sh.feedback,
			useOrigin: sh.useOrigin,
			hasOrigin: sh.hasOrigin,
			access:    sh.access,
		}
	}, func(mk modeKey) {
		if mk.feedback != playbackFeedbackNone {
			ui.Dynamic(func() {
				sh := shellSig.Get()
				v.pbMediaSig.Get()
				v.pbHudSig.Get()
				v.artworkSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				if sh.feedback == playbackFeedbackNone {
					return
				}
				state := v.Playback.State()
				item := s.current()
				currentPage(sh).playbackFeedbackScreen(sh.feedback, state, item.item.CoverURL)
			})
			return
		}
		if mk.access && mk.useOrigin && mk.hasOrigin {
			ui.Box().Key("player").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0),
				style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
				style.Font(p.uiFont),
			).Lang(p.langTag).Children(func() {
				ui.Box().Key("playback-access-origin").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0),
					style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
					style.Background(style.Palette.Background),
				).IgnoreInput(true).AccessHidden(true).
					Blur(func() float64 { return float64(shellSig.Get().backdropBlur) }).Children(func() {
					sh := shellSig.Peek()
					v.renderUnderlayPage(s.origin, sh.width, sh.height)
				})
				ui.Dynamic(func() {
					sh := shellSig.Get()
					v.pbMediaSig.Get()
					v.pbHudSig.Get()
					v.authSig.Get()
					v.themeSig.Get()
					v.localeSig.Get()
					currentPage(sh).drawPlaybackAccess(v.Playback.State(), s.current())
				})
			})
			return
		}

		player := ui.Box().Key("player").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
			style.Font(p.uiFont),
		).Lang(p.langTag)
		player.Children(func() {
			video := ui.Box().Key("player-surface").Style(
				style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0),
				style.Width(func() style.Length { return style.Px(shellSig.Get().surfaceWidth) }),
				style.Overflow(style.Clip),
			).Blur(func() float64 {
				sh := shellSig.Get()
				if (sh.access || sh.hasChooser || sh.hasDraft || sh.liveRoomOverlay) && sh.externalBlur == 0 {
					return float64(sh.backdropBlur)
				}
				return 0
			})

			displayState := func(sh playbackShellState) app.PlaybackState {
				state := v.Playback.State()
				if sh.backdropBlur > 0 && s.blurredState != nil {
					return *s.blurredState
				}
				return state
			}

			surfaceCtx := func(sh playbackShellState) *PageContext {
				cp := currentPage(sh)
				cp.Width = sh.surfaceWidth
				return cp
			}

			video.Children(func() {
				// 1. Backdrop / Audio Stage (only updates on structural or active lyric line change)
				ui.DynamicOn(func() playbackAudioStageKey {
					sh := shellSig.Get()
					v.pbMediaSig.Get()
					v.pbClockSig.Get()
					v.pbOverlaySig.Get()
					v.artworkSig.Get()
					disp := displayState(sh)
					item := s.current()
					lyricIdx := -1
					if !sh.liveMode && disp.AudioOnly && len(s.content.cues) > 0 {
						lyricIdx = activeAudioLyricIndex(s.content.cues, disp.Position)
					}
					artReady := (item.item.CoverURL != "" && v.Catalog != nil && v.Catalog.Artwork(item.item.CoverURL) != nil) ||
						(item.item.BackdropURL != "" && v.Catalog != nil && v.Catalog.Artwork(item.item.BackdropURL) != nil)
					return playbackAudioStageKey{
						liveMode:    sh.liveMode,
						audioOnly:   disp.AudioOnly,
						hasBackdrop: sh.hasBackdrop,
						hasFrame:    sh.hasFrame,
						blurred:     sh.backdropBlur > 0,
						audioDimmed: disp.AudioDimmed,
						coverURL:    item.item.CoverURL,
						backdropURL: item.item.BackdropURL,
						artReady:    artReady,
						title:       item.item.Title,
						sub:         audioStageSubtitle(item),
						lyricIndex:  lyricIdx,
						cuesCount:   len(s.content.cues),
						loadingSub:  s.content.subtitleQuery != nil,
						compact:     sh.surfaceWidth < 1500,
						relatedOpen: sh.relatedOpen,
						hudPeek:     sh.visible && !sh.relatedOpen && s.canShowRelatedTray(v, disp, sh.liveMode),
						theme:       p.pageTheme(),
					}
				}, func(_ playbackAudioStageKey) {
					sh := shellSig.Peek()
					disp := displayState(sh)
					item := s.current()
					surf := surfaceCtx(sh)
					if !sh.liveMode && disp.AudioOnly {
						surf.renderAudioStage(disp, item)
					} else if !sh.hasBackdrop && (!sh.hasFrame || sh.backdropBlur > 0) {
						surf.playbackPoster(item.item.CoverURL)
					}
				})

				// 2. Shade & Top Header (animated Enter/Exit when s.visible toggles)
				ui.Show(func() bool {
					sh := shellSig.Get()
					return !sh.branchVisible && sh.visible
				}, func() {
					sh0 := shellSig.Peek()
					surfaceCtx(sh0).playbackShade(func() (bool, bool, bool, bool) {
						sh := shellSig.Get()
						disp := displayState(sh)
						canTray := s.canShowRelatedTray(v, disp, sh.liveMode)
						return sh.showChapters, disp.AudioOnly, sh.relatedOpen, canTray && !sh.relatedOpen
					})
					ui.Show(func() bool {
						return !shellSig.Get().relatedOpen
					}, func() {
						surfaceCtx(shellSig.Peek()).playbackTopShell(shellSig, displayState)
					})
				})

				// 3. Standalone Network Speed when controls are hidden
				ui.Show(func() bool {
					sh := shellSig.Get()
					return !sh.branchVisible && !sh.visible && sh.showSpeed
				}, func() {
					ui.Box().Key("player-network-speed").Style(style.Position(style.Absolute), style.Right(playerInset), style.Top(67), style.ZIndex(2)).IgnoreInput(true).Children(func() {
						surfaceCtx(shellSig.Peek()).playbackNetworkSpeed(v.Playback.State(), true)
					})
				})

				// 4. Text Layers (Danmaku, PGS, Subtitles, Toast) — isolated from playbackControls!
				ui.Show(func() bool {
					return shellSig.Get().backdropBlur == 0
				}, func() {
					ui.Dynamic(func() {
						sh := shellSig.Get()
						v.pbOverlaySig.Get()
						v.pbClockSig.Get()
						if sh.liveMode {
							v.liveChatSig.Get()
						}
						v.themeSig.Get()
						v.localeSig.Get()
						surfaceCtx(sh).playbackTextLayers(v.Playback.State())
					})
				})

				// 5. Preview Remaining Banner
				ui.Show(func() bool {
					return shellSig.Get().previewBanner
				}, func() {
					surfaceCtx(shellSig.Peek()).playbackPreviewBanner(displayState(shellSig.Peek()))
				})

				// 6. Controls / Chapters / SeekPreview / Related Peek & Grid / Wake / TrickHUD
				ui.Show(func() bool {
					sh := shellSig.Get()
					return !sh.branchVisible && sh.visible && !sh.relatedOpen
				}, func() {
					ui.DynamicOn(func() playbackControlsKey {
						sh := shellSig.Get()
						v.pbMediaSig.Get()
						v.pbPlayingSig.Get()
						v.catalogSig.Get()
						disp := displayState(sh)
						item := s.current()
						var creatorID, creatorName string
						var creatorFollowing bool
						if item.item.Creator != nil {
							creatorID = item.item.Creator.ID
							creatorName = item.item.Creator.Name
							creatorFollowing = item.item.Creator.Following
						}
						var liked, favorite bool
						if item.item.VideoDetails != nil {
							liked = item.item.VideoDetails.Engagement.Liked
							favorite = item.item.VideoDetails.Engagement.Favorite
						}
						return playbackControlsKey{
							liveMode:         sh.liveMode,
							audioOnly:        disp.AudioOnly,
							hasRelatedTray:   s.canShowRelatedTray(v, disp, sh.liveMode),
							panelOpen:        sh.panel != "",
							selectingChapter: sh.selectingChapter,
							blocking:         playbackBlocking(disp),
							overlay:          sh.hasChooser || sh.hasDraft,
							active:           sh.active,
							playing:          disp.Playing,
							itemIndex:        sh.itemIndex,
							itemCount:        sh.itemCount,
							loopMode:         v.playbackLoopMode(),
							creatorID:        creatorID,
							creatorName:      creatorName,
							creatorFollowing: creatorFollowing,
							liked:            liked,
							favorite:         favorite,
							branchChoices:    playbackHasBranchChoices(disp),
							hasSubtitles:     len(disp.Resolution.Plan.Subtitles) > 0 || s.content.subtitle != "",
							audioTracks:      len(disp.AudioTracks),
							hasQualities:     len(disp.Resolution.Plan.Qualities) > 0 || playbackQualityLabel(disp) != "",
							qualityLabel:     playbackQualityLabel(disp),
							hasLines:         len(disp.Resolution.Plan.Lines) > 0,
							rate:             v.Playback.Rate(),
							chaptersCount:    len(disp.Resolution.Plan.Chapters),
							title:            item.item.Title,
							surfaceWidth:     sh.surfaceWidth,
							entryID:          sh.entryID,
							localeRev:        v.localeSig.Get().rev,
						}
					}, func(_ playbackControlsKey) {
						sh := shellSig.Peek()
						disp := displayState(sh)
						surf := surfaceCtx(sh)
						surf.playbackControls(disp, s.current())
						surf.playbackRelatedPeek(disp)
					})

					ui.Show(func() bool {
						return shellSig.Get().showChapters
					}, func() {
						ui.Dynamic(func() {
							sh := shellSig.Get()
							v.pbHudSig.Get()
							v.pbMediaSig.Get()
							v.focusSig.Get()
							v.themeSig.Get()
							v.localeSig.Get()
							surfaceCtx(sh).playbackChapters(displayState(sh))
						})
					})

					ui.Show(func() bool {
						sh := shellSig.Get()
						return !sh.showChapters && sh.scrubbing
					}, func() {
						surfaceCtx(shellSig.Peek()).playbackSeekPreview(displayState(shellSig.Peek()), s.current().item.CoverURL)
					})
				})

				ui.Show(func() bool {
					sh := shellSig.Get()
					return !sh.branchVisible && sh.visible && sh.relatedOpen
				}, func() {
					ui.DynamicOn(func() playbackRelatedKey {
						sh := shellSig.Get()
						v.pbMediaSig.Get()
						v.catalogSig.Get()
						disp := displayState(sh)
						related := s.relatedItems()
						firstID := ""
						if len(related) > 0 {
							firstID = related[0].Ref.ID
						}
						return playbackRelatedKey{
							open:         sh.relatedOpen,
							hasEpisodes:  sh.hasEpisodes,
							episodeCount: sh.itemCount,
							episodeIndex: sh.itemIndex,
							relatedCount: len(related),
							firstRelID:   firstID,
							itemRef:      s.current().item.Ref,
							audioOnly:    disp.AudioOnly,
							active:       sh.active,
							width:        sh.surfaceWidth,
							height:       sh.height,
							theme:        p.pageTheme(),
							localeRev:    v.localeSig.Get().rev,
						}
					}, func(_ playbackRelatedKey) {
						sh := shellSig.Peek()
						surfaceCtx(sh).playbackRelatedOverlay(displayState(sh))
					})
				})

				ui.Show(func() bool {
					sh := shellSig.Get()
					return !sh.branchVisible && !sh.visible
				}, func() {
					ui.Show(func() bool {
						return shellSig.Get().trickHUD
					}, func() {
						ui.Dynamic(func() {
							sh := shellSig.Get()
							v.pbClockSig.Get()
							v.pbOverlaySig.Get()
							v.themeSig.Get()
							v.localeSig.Get()
							surfaceCtx(sh).playbackTrickHUD(displayState(sh), c.Now())
						})
					})
					ui.Show(func() bool {
						sh := shellSig.Get()
						v.pbMediaSig.Get()
						return sh.active && !sh.hasChooser && !sh.hasDraft && !playbackBlocking(v.Playback.State())
					}, func() {
						surfaceCtx(shellSig.Peek()).playbackWake()
					})
				})
			})

			// 7. Side Panel / Popover / Live Room Info Overlay
			ui.Show(func() bool {
				sh := shellSig.Get()
				return sh.panel != "" && !sh.access && !sh.branchVisible && !sh.hasChooser && !sh.hasDraft
			}, func() {
				ui.DynamicOn(func() playbackPanelKey {
					sh := shellSig.Get()
					v.pbMediaSig.Get()
					hud := v.pbHudSig.Get()
					st := v.Playback.State()
					item := s.current()
					var liveChatRev, discussionRev uint64
					if sh.liveMode && sh.panel == playerComments {
						v.liveChatSig.Get()
						if v.LiveChat != nil {
							liveChatRev = v.LiveChat.Snapshot().Revision
						}
					} else if sh.panel == playerComments {
						discussionRev = v.videoDetailSig.Get()
					}
					var danmakuRulesRev uint64
					if sh.panel == playerDanmaku {
						v.danmakuSig.Get()
						if v.DanmakuRules != nil {
							danmakuRulesRev = v.DanmakuRules.Snapshot().Revision
						}
					}
					var following bool
					if item.item.Creator != nil {
						following = item.item.Creator.Following
					}
					return playbackPanelKey{
						panel:            sh.panel,
						liveMode:         sh.liveMode,
						audioOnly:        st.AudioOnly,
						revision:         st.Revision,
						selectedQuality:  st.Selected,
						selectedLine:     st.SelectedLine,
						activeAudio:      st.ActiveAudio,
						failure:          st.Failure,
						rate:             v.Playback.Rate(),
						subtitle:         s.content.subtitle,
						danmakuStatus:    s.content.danmakuStatus,
						danmakuRulesRev:  danmakuRulesRev,
						liveChatRev:      liveChatRev,
						discussionRev:    discussionRev,
						creatorFollowing: following,
						itemIndex:        sh.itemIndex,
						itemCount:        sh.itemCount,
						episodeReverse:   hud.EpisodeReverse,
						active:           sh.active,
						theme:            p.pageTheme(),
						localeRev:        v.localeSig.Get().rev,
					}
				}, func(_ playbackPanelKey) {
					sh := shellSig.Peek()
					if sh.panel == "" {
						return
					}
					currentPage(sh).playbackPanel(v.Playback.State(), s.current())
				})
			})

			// 8. Branch Overlay
			ui.Show(func() bool {
				return shellSig.Get().branchVisible
			}, func() {
				ui.Dynamic(func() {
					sh := shellSig.Get()
					v.pbMediaSig.Get()
					v.themeSig.Get()
					v.localeSig.Get()
					currentPage(sh).drawPlaybackBranch(v.Playback.State())
				})
			})

			// 9. Access Overlay
			ui.Show(func() bool {
				return shellSig.Get().access
			}, func() {
				ui.Dynamic(func() {
					sh := shellSig.Get()
					v.pbMediaSig.Get()
					v.pbHudSig.Get()
					v.authSig.Get()
					v.themeSig.Get()
					v.localeSig.Get()
					currentPage(sh).drawPlaybackAccess(v.Playback.State(), s.current())
				})
			})

			// 10. Favorite Chooser Drawer
			ui.Show(func() bool {
				return shellSig.Get().hasChooser
			}, func() {
				ui.Dynamic(func() {
					sh := shellSig.Get()
					v.pbHudSig.Get()
					v.catalogSig.Get()
					v.themeSig.Get()
					v.localeSig.Get()
					if s.content.chooser == nil {
						return
					}
					currentPage(sh).drawFavoriteChooser(s.content.chooser)
				})
			})

			// 11. Danmaku / Live Chat Composer (retained while draft != nil)
			ui.Show(func() bool {
				return shellSig.Get().hasDraft
			}, func() {
				if s.content.draft == nil {
					return
				}
				currentPage(shellSig.Peek()).drawDanmakuComposer(s.content.draft)
			})
		})
	})
}

func (s *playbackView) updatePlan(v *View, state app.PlaybackState) {
	if state.Revision == s.version {
		return
	}
	s.version = state.Revision
	if state.LiveEnded && v.LiveChat != nil {
		v.LiveChat.Leave()
	}
	if s.content.resumeQuality && !state.Loading {
		s.content.resumeQuality = false
		if s.content.requestQuality != "" {
			v.Playback.ChooseQuality(s.content.requestQuality)
		}
	}
	plan := state.Resolution.Plan
	if s.hasPlanAudioOnly && s.lastAudioOnly != state.AudioOnly {
		s.content.clearSubtitle()
		s.content.subtitleChosen = false
	}
	s.hasPlanAudioOnly, s.lastAudioOnly = true, state.AudioOnly
	if !isLivePlayback(state, s.current()) && !s.content.subtitleChosen && len(plan.Subtitles) > 0 {
		if entry, ok := v.State.Current(); ok && entry.Capabilities.Has(provider.ReadSubtitles) {
			s.content.subtitleChosen = true
			if state.AudioOnly {
				chosen := plan.Subtitles[0]
				for _, track := range plan.Subtitles {
					if track.Default {
						chosen = track
						break
					}
				}
				s.content.setSubtitle(v, chosen)
			} else if sel, ok := v.Playback.SavedTrackSelection(); ok && sel.SubtitleSet {
				if sel.Subtitle != "" {
					for _, track := range plan.Subtitles {
						if track.ID == sel.Subtitle {
							s.content.setSubtitle(v, track)
							break
						}
					}
				}
			} else if pref := v.playbackPreferences().Subtitle; pref != app.PlaybackSubtitleOff {
				if matched, found := app.MatchPreferredSubtitle(pref, plan.Subtitles); found {
					s.content.setSubtitle(v, matched)
				} else if pref == app.PlaybackSubtitleAuto {
					langTag := "zh-CN"
					if v.Assets != nil {
						langTag = v.Assets.LangTag()
					}
					if defTrack, found := app.DefaultSubtitleTrack(plan.Subtitles, langTag); found {
						s.content.setSubtitle(v, defTrack)
					}
				}
			}
		}
	}
	if s.panel == playerAudio && len(state.AudioTracks) <= 1 {
		s.panel = ""
		if v.State.Focus == playerAudio || strings.HasPrefix(string(v.State.Focus), string(playerAudio)+"/") {
			v.State.Focus, v.reveal = playerToggle, true
		}
	}
	if state.Target.PartID == "" {
		return
	}
	current := s.current()
	if !s.keepQueue && len(plan.Episodes) > 0 {
		s.items, s.index = playbackEpisodes(current.item, plan.Episodes, current.item.Ref, state.Target.PartID, -1, s.index)
	} else if len(s.items) > 0 && s.index >= 0 && s.index < len(s.items) && current.partID != state.Target.PartID {
		if idx := slices.IndexFunc(s.items, func(it playbackItem) bool {
			return it.item.Ref == state.Target.Ref && it.partID == state.Target.PartID
		}); idx >= 0 {
			s.index = idx
		} else if !s.keepQueue && current.partID == "" {
			s.items[s.index].partID = state.Target.PartID
		}
	}
}

func (s *playbackView) trace(state app.PlaybackState) {
	status := fmt.Sprintf("ready=%t buffering=%t ended=%t err=%s native=%d range=%s playing=%t",
		state.Clock.HasFrame, state.Clock.Buffering, state.Clock.Ended, state.Failure, state.Clock.ErrorCode, state.VideoRange, state.Playing)
	if s.announced != status {
		s.announced = status
		log.Printf("player: %s position=%.2f duration=%.2f audio=%t hdr=%t awake=%t display-match=%t",
			status, state.Position, state.Duration, state.Clock.AudioActive, state.Clock.HDRVideo, state.Clock.IdleDisabled, state.Clock.MatchDisplay)
	}
}

func (p *PageContext) playbackPoster(cover string) {
	ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(paint(p.Theme.Colors.Surface.Canvas))).Children(func() {
		if art := p.catalogCover(cover); art != nil {
			ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		}
	})
}

func (p *PageContext) playbackShade(mode func() (chapters, audioOnly, relatedOpen, relatedPeek bool)) {
	ui.Box().Key("player-shade").Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(1),
		style.Dynamic(func() style.Attr {
			chapters, audioOnly, relatedOpen, relatedPeek := mode()
			colors := p.currentTheme().Colors
			base := colors.Overlay.PlayerBottom
			shade := ui.LinearGradient{
				Angle: 180, Stops: []ui.GradientStop{
					{Color: paint(colors.Overlay.PlayerTop)}, {At: .40, Color: style.Transparent},
					{At: .60, Color: style.Transparent}, {At: 1, Color: paint(base)},
				},
			}
			switch {
			case relatedOpen && audioOnly:
				shade.Stops = []ui.GradientStop{
					{Color: style.Transparent},
					{At: .34, Color: style.Transparent},
					{At: .43, Color: withAlpha(base, 0xc8)},
					{At: .72, Color: withAlpha(base, 0xe8)},
					{At: 1, Color: withAlpha(base, 0xf6)},
				}
			case relatedOpen:
				shade.Stops = []ui.GradientStop{
					{Color: withAlpha(colors.Overlay.PlayerTop, 0x38)},
					{At: .28, Color: withAlpha(base, 0x26)},
					{At: .44, Color: withAlpha(base, 0xc8)},
					{At: .72, Color: withAlpha(base, 0xe8)},
					{At: 1, Color: withAlpha(base, 0xf6)},
				}
			case chapters:
				shade.Stops = []ui.GradientStop{
					{Color: withAlpha(base, 0xc9)},
					{At: .25, Color: withAlpha(base, 0x20)},
					{At: .45, Color: withAlpha(base, 0xa6)},
					{At: .68, Color: withAlpha(base, 0xbd)},
					{At: 1, Color: withAlpha(base, 0xf5)},
				}
			case relatedPeek:
				topCol := paint(colors.Overlay.PlayerTop)
				if audioOnly {
					topCol = withAlpha(colors.Overlay.PlayerTop, 0x99)
				}
				shade.Stops = []ui.GradientStop{
					{Color: topCol},
					{At: .34, Color: style.Transparent},
					{At: .56, Color: withAlpha(base, 0x70)},
					{At: .80, Color: withAlpha(base, 0xd8)},
					{At: 1, Color: withAlpha(base, 0xf2)},
				}
			case audioOnly:
				shade.Stops = []ui.GradientStop{
					{Color: withAlpha(colors.Overlay.PlayerTop, 0x99)},
					{At: .24, Color: style.Transparent},
					{At: .68, Color: style.Transparent},
					{At: 1, Color: withAlpha(base, 0xe8)},
				}
			}
			return ui.GradientFill(shade)
		}),
		playbackShadeTransition.attr(p.host.reduceMotionEnabled()),
	).IgnoreInput(true)
}

func (p *PageContext) playbackTopShell(shellSig *ui.Signal[playbackShellState], displayState func(playbackShellState) app.PlaybackState) {
	v, s := p.host, &p.host.player
	topRow := ui.Row().Key("player-top").Style(
		style.Position(style.Absolute), style.Left(playerInset), style.Right(playerInset), style.Top(67), style.ZIndex(2),
		style.Gap(20), style.Justify(style.SpaceBetween), style.Align(style.Center),
		playbackTopTransition.attr(v.reduceMotionEnabled()),
	)
	fg := func() style.Color { return paint(p.currentTheme().Colors.Playback.Foreground) }
	sec := func() style.Color { return paint(p.currentTheme().Colors.Playback.Secondary) }
	topRow.Children(func() {
		ui.Column().Style(style.Gap(13), style.Shrink(1)).Children(func() {
			ui.Text(func() string {
				sh := shellSig.Get()
				v.pbMediaSig.Get()
				v.catalogSig.Get()
				disp := displayState(sh)
				item := s.current()
				title := item.item.Title
				if branch := disp.Resolution.Plan.Branch; branch != nil && branch.NodeTitle != "" && branch.NodeTitle != title {
					title += " · " + branch.NodeTitle
				} else if item.label != "" && item.label != title {
					title += " · " + item.label
				}
				return title
			}).Style(style.FontSize(29), style.FontWeight(450), style.MaxLines(1), style.TextColor(fg))
			ui.Text(func() string {
				sh := shellSig.Get()
				v.pbMediaSig.Get()
				v.catalogSig.Get()
				disp := displayState(sh)
				item := s.current()
				subtitleTag := item.item.Category
				if isLivePlayback(disp, item) {
					subtitleTag = p.text().Following.LiveBadge
				}
				if creator := item.item.Creator; creator != nil {
					if subtitleTag != "" {
						return creator.Name + " · " + subtitleTag
					}
					return creator.Name
				}
				return subtitleTag
			}).Style(style.FontSize(15), style.MaxLines(1), style.TextColor(sec))
		})
		badgeText := ui.NewMemo(func() string {
			sh := shellSig.Get()
			v.pbMediaSig.Get()
			disp := displayState(sh)
			if isLivePlayback(disp, s.current()) {
				return p.text().Following.LiveBadge
			}
			return playbackQualityLabel(disp)
		})
		ui.Show(func() bool {
			return shellSig.Get().showSpeed || badgeText.Get() != ""
		}, func() {
			ui.Row().Style(style.NoShrink(true), style.Gap(22), style.Align(style.Center)).Children(func() {
				ui.Show(func() bool { return shellSig.Get().showSpeed }, func() {
					p.playbackNetworkSpeed(v.Playback.State(), true)
				})
				ui.Show(func() bool { return badgeText.Get() != "" }, func() {
					ui.Text(badgeText).Style(
						style.NoShrink(true), style.MaxWidth(260), style.SingleLine(true),
						style.Padding(5, 8), style.Radius(4), style.FontSize(14), style.FontWeight(650),
						style.TextColor(fg), style.BorderWidth(1),
						style.BorderColor(func() style.Color {
							return withAlpha(p.currentTheme().Colors.Playback.Foreground, 0x65)
						}),
					)
				})
			})
		})
	})
}

func (p *PageContext) playbackControls(state app.PlaybackState, item playbackItem) {
	v, s, text := p.host, &p.host.player, p.Assets.Text.Playback
	liveMode := isLivePlayback(state, item)
	regions := focusEdges{}
	if !liveMode {
		regions[app.Up] = focusDestination{Focus: playerTimeline}
		p.region(playerScrubGroup, focusEdges{app.Down: {Focus: playerToggle}})
	}
	p.region(playerControls, regions)
	controls := *p
	controls.active = p.active && s.panel == "" && !s.selectingChapter && !playbackBlocking(state) && !s.content.overlay()
	controlHeight := float32(105)
	controlBottom := float32(68)
	if liveMode {
		controlHeight = 65
	} else if s.canShowRelatedTray(v, state, liveMode) && !s.relatedOpen {
		controlHeight = peekControlsH
		controlBottom = peekControlsBottom
	}
	ctrlBox := ui.Box().Key("player-controls").Style(
		style.Position(style.Absolute), style.Bottom(controlBottom), style.Left(playerInset), style.Right(playerInset),
		style.Height(controlHeight), style.ZIndex(2),
		playbackControlsTransition.attr(v.reduceMotionEnabled()),
	)
	ctrlBox.Children(func() {
		if !liveMode {
			controls.playbackTimeline(state, item.item.Title)
		}
		rowStyle := []style.Attr{
			style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0),
			style.Height(65), style.Gap(25), style.Align(style.Center), style.Justify(style.SpaceBetween),
		}
		if s.selectingChapter {
			rowStyle = append(rowStyle, ui.LiveOpacity(.35))
		}
		row := ui.Row().Style(rowStyle...)
		row.Children(func() {
			infoLabel := text.Info
			if liveMode {
				infoLabel = text.RoomInfo
			} else if state.AudioOnly && text.AudioInfo != "" {
				infoLabel = text.AudioInfo
			}
			ui.Row().Style(style.Height(65), style.Gap(14), style.Align(style.Center)).Children(func() {
				if creator := item.item.Creator; creator != nil {
					controls.playbackCreatorButton(*creator, infoLabel)
				}
				controls.playerButton(playerInfo, "info", infoLabel, "", false, func() { s.openPanel(v, playerInfo) })
			})
			ui.Row().Style(style.Height(65), style.Gap(15), style.NoShrink(true), style.Align(style.Center)).Children(func() {
				loopMode := v.playbackLoopMode()
				wrapNav := len(s.items) > 1 && (loopMode == app.PlaybackLoopRepeatAll || loopMode == app.PlaybackLoopShuffle)
				prevLabel, nextLabel := text.Previous, text.Next
				if state.AudioOnly {
					if text.AudioPrevious != "" {
						prevLabel = text.AudioPrevious
					}
					if text.AudioNext != "" {
						nextLabel = text.AudioNext
					}
				}
				if !liveMode {
					controls.playerButton(playerPrevious, "skip-back", prevLabel, "", !wrapNav && s.index == 0, func() {
						v.stepPlayback(-1, false)
					})
				}
				icon, label := "play", text.Play
				if state.Playing {
					icon, label = "pause", text.Pause
				}
				controls.playerButton(playerToggle, icon, label, "", false, v.togglePlayback)
				if !liveMode {
					controls.playerButton(playerNext, "skip-forward", nextLabel, "", !wrapNav && s.index+1 >= len(s.items), func() {
						v.stepPlayback(1, false)
					})
				}
			})
			ui.Row().Style(style.Height(65), style.Gap(15), style.NoShrink(true), style.Align(style.Center)).Children(func() {
				entry, _ := p.State.Current()
				if liveMode {
					if entry.Capabilities.Has(provider.LiveChat) {
						controls.playerButton(playerComments, "comment", text.LiveChatTitle, "", false, func() { s.openPanel(v, playerComments) })
					}
					if entry.Capabilities.Has(provider.FollowCreator) && item.item.Creator != nil {
						followIcon, followTitle := "plus", p.Assets.Text.Detail.Follow
						if item.item.Creator.Following {
							followIcon, followTitle = "check", p.Assets.Text.Detail.Followed
						}
						controls.playerButton(playerLiveFollow, followIcon, followTitle, "", false, p.toggleLiveFollow)
					}
					if entry.Capabilities.Has(provider.LiveChat) {
						controls.playerButton(playerDanmaku, "", text.Danmaku, text.Danmaku, false, func() { s.openPanel(v, playerDanmaku) })
					}
					if len(state.Resolution.Plan.Qualities) > 0 || playbackQualityLabel(state) != "" {
						controls.playerButton(playerQuality, "", text.LiveQuality, playbackQualityLabel(state), false, func() { s.openPanel(v, playerQuality) })
					}
					if len(state.Resolution.Plan.Lines) > 0 {
						controls.playerButton(playerLine, "", text.Line, text.Line, false, func() { s.openPanel(v, playerLine) })
					}
					return
				}
				if entry.Capabilities.Has(provider.EditVideo) {
					like := "like"
					if info := item.item.VideoDetails; info != nil && info.Engagement.Liked {
						like = "like-filled"
					}
					controls.playerButton(playerLike, like, p.Assets.Text.Detail.Like, "", false, func() { p.togglePlayerLike() })
				}
				if entry.Capabilities.Has(provider.ReadVideoComments) {
					controls.playerButton(playerComments, "comment", text.Comments, "", false, func() { s.openPanel(v, playerComments) })
				}
				if entry.Capabilities.Has(provider.EditVideoFavorites) {
					icon := "star"
					if info := item.item.VideoDetails; info != nil && info.Engagement.Favorite {
						icon = "star-filled"
					}
					controls.playerButton(playerFavorite, icon, p.Assets.Text.Detail.Favorite, "", false, p.openPlayerFavorites)
				}
				if playbackHasBranchChoices(state) {
					controls.playerButton(playerBranchControl, "", text.BranchButton, text.BranchButton, false, func() {
						v.Playback.OpenBranch()
					})
				}
				if entry.Capabilities.Has(provider.ReadDanmaku) {
					controls.playerButton(playerDanmaku, "", text.Danmaku, text.Danmaku, false, func() { s.openPanel(v, playerDanmaku) })
				}
				if playbackCanSwitchMediaKind(state, liveMode) {
					icon, label, targetKind := "stage-audio", text.SwitchToAudio, provider.PlaybackMediaAudio
					if state.AudioOnly {
						icon, label, targetKind = "stage-video", text.SwitchToVideo, provider.PlaybackMediaVideo
					}
					controls.playerButton(playerMediaMode, icon, label, "", false, func() {
						v.Playback.SwitchMediaKind(targetKind)
					})
				}
				if v.supportsPlaybackModes(liveMode) {
					mode := v.playbackLoopMode()
					modeIcon, modeTitle := playbackLoopModePresentation(mode, text)
					controls.playerButton(playerLoopMode, modeIcon, modeTitle, "", false, v.cyclePlaybackLoopMode)
				}
				if entry.Capabilities.Has(provider.ReadSubtitles) && (len(state.Resolution.Plan.Subtitles) > 0 || s.content.subtitle != "") {
					subTitle := text.Subtitles
					if state.AudioOnly && text.AudioLyrics != "" {
						subTitle = text.AudioLyrics
					}
					controls.playerButton(playerSubtitles, "captions", subTitle, "", false, func() { s.openPanel(v, playerSubtitles) })
				}
				if len(state.AudioTracks) > 1 {
					controls.playerButton(playerAudio, "", text.AudioTrack, text.AudioTrack, false, func() { s.openPanel(v, playerAudio) })
				}
				if len(state.Resolution.Plan.Qualities) > 0 || playbackQualityLabel(state) != "" {
					qualTitle := text.Quality
					if state.AudioOnly && text.AudioQuality != "" {
						qualTitle = text.AudioQuality
					}
					controls.playerButton(playerQuality, "", qualTitle, playbackQualityLabel(state), false, func() { s.openPanel(v, playerQuality) })
				}
				controls.playerButton(playerSpeed, "", text.Speed, playbackRateLabel(v.Playback.Rate()), false, func() { s.openPanel(v, playerSpeed) })
			})
		})
	})
}

func (p *PageContext) playbackOpenCreator(creator provider.Creator) {
	if !p.canOpenCreator(&creator) {
		return
	}
	p.State.Back()
	if p.State.Page != app.Creator || p.host.creator == nil || p.host.creator.seed.ID != creator.ID {
		p.openCreator(creator)
	}
}

func (p *PageContext) playbackCreatorButton(creator provider.Creator, infoLabel string) {
	if p.canOpenCreator(&creator) {
		selected := creator
		label := strings.TrimSpace(creator.Name)
		if label == "" {
			label = p.Assets.Text.Creator.Eyebrow
		}
		button := ui.Button("").Key(string(playerCreator)).Label(label).Style(
			style.Width(55), style.Height(55), style.Padding(0, 0), style.Radius(27.5),
			style.BorderWidth(3),
			style.BorderColor(func() style.Color {
				if p.isFocused(playerCreator) {
					return paint(p.currentTheme().Colors.Focus.Ring)
				}
				return style.Transparent
			}),
			style.Background(style.Transparent), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		).IgnoreInput(!p.active).
			OnClick(func() {
				p.dispatch(func() { p.playbackOpenCreator(selected) })
			})
		p.bindDirection(button, playerCreator, playerControls, func(direction app.Direction) bool {
			return p.handlePlayerControlDown(playerCreator, direction)
		})
		button.Children(func() {
			p.videoCommentAvatar(creator.Name, creator.AvatarURL, 49, nil, false)
		})
	} else {
		p.videoCommentAvatar(creator.Name, creator.AvatarURL, 49, nil, false)
	}
	name := strings.TrimSpace(creator.Name)
	fg := func() style.Color { return paint(p.currentTheme().Colors.Playback.Foreground) }
	sec := func() style.Color { return paint(p.currentTheme().Colors.Playback.Secondary) }
	if !creator.HideName && name != "" {
		ui.Column().Style(style.Width(115), style.Gap(5)).Children(func() {
			ui.Text(name).Style(style.Width(style.Fill), style.MaxLines(1), style.FontSize(19), style.TextColor(fg))
			ui.Text(infoLabel).Style(style.FontSize(13), style.TextColor(sec))
		})
	} else if infoLabel != "" {
		ui.Text(infoLabel).Style(style.FontSize(13), style.TextColor(sec))
	}
}

func (p *PageContext) playerButton(id app.FocusID, icon, title, label string, disabled bool, action func()) {
	width, height := float32(54), float32(54)
	if label != "" {
		width = 78
		if id == playerQuality {
			width = 97
		} else if id == playerBranchControl {
			width = 112
		}
	}
	if id == playerToggle || id == playerPrevious || id == playerNext {
		width, height = 65, 65
	}
	filled := icon == "like-filled" || icon == "star-filled"
	if filled {
		icon = strings.TrimSuffix(icon, "-filled")
	}
	activeLoop := id == playerLoopMode && icon != "mode-sequential"
	inkFn := func() style.Color {
		color := p.currentTheme().Colors
		if disabled {
			return withAlpha(color.Playback.Foreground, 0x40)
		}
		if p.isFocused(id) {
			return paint(color.Focus.Foreground)
		}
		if filled || activeLoop {
			return paint(color.Accent.Soft)
		}
		return paint(color.Playback.Foreground)
	}
	attrs := []style.Attr{
		style.Height(height), style.Radius(height / 2),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		style.TextColor(inkFn),
		style.Dynamic(func() style.Attr {
			color := p.currentTheme().Colors
			if !disabled && p.isFocused(id) {
				return style.Of(
					style.Background(paint(color.Focus.Background)),
					style.BorderWidth(3),
					style.BorderColor(paint(color.Focus.Ring)),
				)
			}
			bg, border, borderW := style.Transparent, style.Transparent, float32(0)
			if label != "" {
				border, borderW = withAlpha(color.Playback.Foreground, 0x25), 1
			}
			if id == playerToggle {
				bg = withAlpha(color.Playback.Foreground, 0x1b)
			} else if filled {
				bg = withAlpha(color.Playback.Foreground, 0x12)
			}
			return style.Of(
				style.Background(bg),
				style.BorderWidth(borderW),
				style.BorderColor(border),
			)
		}),
	}
	if label != "" {
		attrs = append(attrs, style.MinWidth(width), style.MaxWidth(260), style.Padding(0, 18))
	} else {
		attrs = append(attrs, style.Width(width), style.Padding(0, 0))
	}
	button := ui.Button("").Key(string(id)).Label(title).Style(attrs...).Disabled(disabled).IgnoreInput(!p.active)
	if !disabled {
		button.OnClick(func() {
			p.dispatch(func() { p.host.player.show(p.host); action() })
		})
		p.bindDirection(button, id, playerControls, func(direction app.Direction) bool {
			return p.handlePlayerControlDown(id, direction)
		})
	}
	button.Children(func() {
		if icon != "" {
			size := float32(25)
			ui.Icon(p.Assets.Icon(icon)).Style(style.Width(size), style.Height(size), style.TextColor(inkFn))
		}
		if label != "" {
			ui.Text(label).Style(style.FontSize(18), style.FontWeight(550), style.SingleLine(true), style.TextColor(inkFn))
		}
	})
}

func (p *PageContext) playbackTimeline(state app.PlaybackState, title string) {
	v, s := p.host, &p.host.player
	length := p.Width - 2*playerInset

	liveTimeline := func() (cur app.PlaybackState, pos, dur float64) {
		v.pbClockSig.Get()
		v.pbHudSig.Get()
		if v.Playback != nil {
			cur = v.Playback.State()
			if s.blurredState != nil {
				cur = *s.blurredState
			}
		} else {
			cur = state
		}
		if cur.Duration == 0 && state.Duration > 0 {
			cur = state
		}
		pos = cur.Position
		if s.scrubbing {
			pos = s.scrubPosition
		}
		dur = playbackTimelineDuration(cur, s.current().item)
		return cur, pos, dur
	}

	track := ui.Button("").Key(string(playerTimeline)).Label(func() string { return p.text().Playback.Progress }).
		Style(
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Height(12),
			style.Padding(0, 0), style.Radius(6), style.BorderWidth(0), style.BorderColor(style.Transparent),
			style.Background(func() style.Color { return paint(p.currentTheme().Colors.Playback.Track) }),
		).
		OnClick(func() {
			p.dispatch(func() {
				if s.scrubbing {
					s.finishScrub(v, true)
				}
			})
		})
	p.bindDirection(track, playerTimeline, playerScrubGroup, func(direction app.Direction) bool {
		cur := state
		if v.Playback != nil {
			cur = v.Playback.State()
		}
		curPos := cur.Position
		if s.scrubbing {
			curPos = s.scrubPosition
		}
		switch direction {
		case app.Left, app.Right:
			if cur.Duration <= 0 || cur.Loading || cur.Resolution.Plan.Access == provider.VideoAccessRestricted {
				return true
			}
			dir := 1
			if direction == app.Left {
				dir = -1
			}
			v.stepTimelineScrub(cur, dir)
			return true
		case app.Up:
			chapters := cur.Resolution.Plan.Chapters
			if len(chapters) > 0 {
				s.trick.clearScrubTap()
				s.chapterIndex = currentPlaybackChapter(chapters, curPos)
				s.selectingChapter = true
				p.State.Focus, v.reveal = playerChapterID(s.chapterIndex), true
			}
			return true
		case app.Down:
			s.trick.clearScrubTap()
			if s.scrubbing {
				s.finishScrub(v, false)
			}
		}
		return false
	})
	track.Children(func() {
		ui.Box().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Height(12),
			style.Width(func() style.Length {
				cur, _, dur := liveTimeline()
				return style.Px(length * playbackFraction(cur.Clock.BufferEnd, dur))
			}),
			style.Radius(6),
			style.Background(func() style.Color { return withAlpha(p.currentTheme().Colors.Playback.Foreground, 0x26) }),
		)
		ui.Box().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Height(12),
			style.Width(func() style.Length {
				_, pos, dur := liveTimeline()
				return style.Px(length * playbackFraction(pos, dur))
			}),
			style.Radius(6),
			style.Background(func() style.Color { return paint(p.currentTheme().Colors.Playback.Progress) }),
		)
		duration := playbackTimelineDuration(state, s.current().item)
		for _, part := range state.Resolution.Plan.Chapters {
			if part.Start > 0 && part.Start < state.Duration {
				x := length*playbackFraction(part.Start, duration) - 2
				ui.Box().Style(
					style.Position(style.Absolute), style.Left(x), style.Top(0),
					style.Background(func() style.Color { return withAlpha(p.currentTheme().Colors.Surface.Canvas, 0xe0) }),
					style.Width(4), style.Height(12),
				)
			}
		}
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Dynamic(func() style.Attr {
				colors := p.currentTheme().Colors
				_, pos, dur := liveTimeline()
				prog := playbackFraction(pos, dur)
				focused := p.isFocused(playerTimeline)
				thumb := float32(19)
				knobFill := paint(colors.Playback.Foreground)
				borderW := float32(0)
				borderCol := style.Transparent
				if focused {
					thumb = 26
					knobFill = paint(colors.Focus.Background)
					borderW = 2
					borderCol = paint(colors.Focus.Ring)
				}
				return style.Of(
					style.Left(length*prog-thumb/2),
					style.Top(6-thumb/2),
					style.Radius(thumb/2),
					style.Background(knobFill),
					style.Width(thumb),
					style.Height(thumb),
					style.BorderWidth(borderW),
					style.BorderColor(borderCol),
				)
			}),
		)
	})
	ui.Text(func() string {
		_, pos, dur := liveTimeline()
		return playbackTime(pos) + " / " + playbackTime(dur)
	}).Style(
		style.Position(style.Absolute), style.Right(0), style.Top(-35), style.FontSize(15),
		style.TextColor(func() style.Color { return paint(p.currentTheme().Colors.Playback.Secondary) }),
	)
	ui.Text(func() string {
		cur, pos, _ := liveTimeline()
		if chapters := cur.Resolution.Plan.Chapters; len(chapters) > 0 {
			return chapters[currentPlaybackChapter(chapters, pos)].Title
		}
		return title
	}).Style(
		style.Position(style.Absolute), style.Left(0), style.Top(-38), style.MaxWidth(length-160), style.MaxLines(1), style.FontSize(17),
		style.TextColor(func() style.Color { return paint(p.currentTheme().Colors.Playback.Foreground) }),
	)
}

func (s *playbackView) finishScrub(v *View, confirm bool) {
	s.trick.clearScrubTap()
	if confirm {
		v.Playback.Seek(s.scrubPosition)
	}
	s.scrubbing = false
	s.selectingChapter = false
	s.relatedOpen = false
	if s.scrubWasPlaying && !v.Playback.State().Playing {
		v.Playback.Toggle()
	}
	s.restoreControl(v, playerTimeline)
}

func (p *PageContext) playbackWake() {
	v := p.host
	if v.player.content.overlay() || playbackBlocking(v.Playback.State()) {
		return
	}
	button := ui.Button("").Key(string(playerWake)).Label(func() string { return p.text().Playback.ShowControls }).
		Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent)).
		OnClick(func() { p.dispatch(func() { v.player.show(v) }) })
	p.bindDirection(button, playerWake, playerControls, func(direction app.Direction) bool {
		if direction == app.Up && !isLivePlayback(v.Playback.State(), v.player.current()) {
			v.player.showAt(v, playerTimeline)
			return true
		}
		v.player.show(v)
		return true
	})
}

func playbackFraction(at, duration float64) float32 {
	if duration <= 0 {
		return 0
	}
	return float32(min(max(0, at/duration), 1))
}

func playbackTimelineDuration(state app.PlaybackState, item provider.MediaItem) float64 {
	plan := state.Resolution.Plan
	if plan.Access != provider.VideoAccessPreview {
		return state.Duration
	}
	for _, episode := range plan.Episodes {
		if state.Target.PartID != "" && episode.PartID == state.Target.PartID && episode.DurationSeconds != nil {
			return max(state.Duration, float64(*episode.DurationSeconds))
		}
	}
	if len(plan.Episodes) == 0 && item.DurationSeconds != nil {
		return max(state.Duration, float64(*item.DurationSeconds))
	}
	return state.Duration
}

func playbackTime(seconds float64) string {
	value := int64(max(0, seconds))
	if value >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", value/3600, value%3600/60, value%60)
	}
	return fmt.Sprintf("%02d:%02d", value/60, value%60)
}

func playbackQualityLabel(state app.PlaybackState) string {
	for _, quality := range state.Resolution.Plan.Qualities {
		if quality.ID == state.Resolution.Plan.Quality {
			return quality.Label
		}
	}
	return ""
}

func playbackAudioLabel(state app.PlaybackState) string {
	active := state.ActiveAudio
	if active == "" {
		active = state.DefaultAudio
	}
	for _, track := range state.AudioTracks {
		if track.ID == active {
			return track.Label
		}
	}
	if len(state.AudioTracks) > 0 {
		return state.AudioTracks[0].Label
	}
	return ""
}

func playbackRateLabel(rate float64) string {
	label := strconv.FormatFloat(rate, 'f', -1, 64)
	if !strings.Contains(label, ".") {
		label += ".0"
	}
	return label + "x"
}
