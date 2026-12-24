package tvui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	playerRelatedRegion        = "player-related"
	playerRelatedEpisodeRegion = "player-related-episodes"

	relatedGridCols         = 3
	relatedSideMargin       = float32(96)
	relatedColGap           = float32(36)
	relatedAnchorTop        = float32(480)
	relatedAudioClipTop     = float32(456)
	relatedRowPitch         = float32(543)
	relatedPeekHeight       = float32(183)
	peekControlsH           = float32(138)
	peekControlsBottom      = float32(226)
	peekHUDReserve          = peekControlsH + peekControlsBottom + 38 + 12
	relatedEpisodeRowHeight = float32(316)
	relatedEpisodeRowGap    = float32(56)
	relatedEpisodeCardW     = float32(364)
	relatedEpisodeCardH     = float32(236)
	relatedEpisodeCardGap   = float32(28)
)

func playerRelatedCardID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("player/related/%d", index))
}

func playerRelatedEpisodeID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("player/related-ep/%d", index))
}

func parsePlayerRelatedCardID(id app.FocusID) (int, bool) {
	raw, ok := strings.CutPrefix(string(id), "player/related/")
	if !ok {
		return 0, false
	}
	idx, err := strconv.Atoi(raw)
	return idx, err == nil && idx >= 0
}

func parsePlayerRelatedEpisodeID(id app.FocusID) (int, bool) {
	raw, ok := strings.CutPrefix(string(id), "player/related-ep/")
	if !ok {
		return 0, false
	}
	idx, err := strconv.Atoi(raw)
	return idx, err == nil && idx >= 0
}

func (s *playbackView) relatedItems() []provider.MediaItem {
	cur := s.current().item
	if cur.VideoDetails != nil && len(cur.VideoDetails.Related) > 0 {
		return cur.VideoDetails.Related
	}
	if s.discussion.item.Ref == cur.Ref && s.discussion.item.VideoDetails != nil && len(s.discussion.item.VideoDetails.Related) > 0 {
		return s.discussion.item.VideoDetails.Related
	}
	return nil
}

func (s *playbackView) hasEpisodeShelf() bool {
	return len(s.items) > 1
}

func (s *playbackView) showingChapters(v *View, state app.PlaybackState, liveMode bool) bool {
	return !liveMode && len(state.Resolution.Plan.Chapters) > 0 &&
		(s.selectingChapter || (v != nil && v.State != nil && v.State.Focus == playerTimeline))
}

func (s *playbackView) canShowRelatedTray(v *View, state app.PlaybackState, liveMode bool) bool {
	if liveMode || playbackBlocking(state) || s.panel != "" || s.content.overlay() || s.showingChapters(v, state, liveMode) || s.scrubbing {
		return false
	}
	return len(s.relatedItems()) > 0 || s.hasEpisodeShelf()
}

func (s *playbackView) ensureRelatedScroll() *ui.ScrollState {
	if s.relatedScroll == nil {
		s.relatedScroll = ui.NewScrollState()
	}
	return s.relatedScroll
}

func (s *playbackView) ensureRelatedEpisodeScroll() *ui.ScrollState {
	if s.relatedEpisodeScroll == nil {
		s.relatedEpisodeScroll = ui.NewScrollState()
	}
	return s.relatedEpisodeScroll
}

func (s *playbackView) defaultRelatedEpisodeIndex() int {
	if len(s.items) == 0 {
		return 0
	}
	for idx := s.index + 1; idx < len(s.items); idx++ {
		if !s.items[idx].locked {
			return idx
		}
	}
	return min(max(0, s.index), len(s.items)-1)
}

func relatedGridOriginY(hasEpisodes bool) float32 {
	if !hasEpisodes {
		return 0
	}
	return relatedEpisodeRowHeight + relatedEpisodeRowGap
}

func (s *playbackView) scrollRelatedToTop() {
	if scroll := s.ensureRelatedScroll(); scroll != nil {
		scroll.ScrollTo(0, 0, focusScroll)
	}
}

func (s *playbackView) scrollRelatedToRow(hasEpisodes bool, row int) {
	y := relatedGridOriginY(hasEpisodes) + float32(max(0, row))*relatedRowPitch
	if scroll := s.ensureRelatedScroll(); scroll != nil {
		scroll.ScrollTo(0, y, focusScroll)
	}
}

func (s *playbackView) scrollRelatedEpisode(index int, viewportWidth float32) {
	if len(s.items) == 0 {
		return
	}
	scroll := s.ensureRelatedEpisodeScroll()
	stride := relatedEpisodeCardW + relatedEpisodeCardGap
	viewW := max(relatedEpisodeCardW, viewportWidth-2*relatedSideMargin)
	totalW := float32(len(s.items))*stride - relatedEpisodeCardGap
	maxX := max(float32(0), totalW-viewW)
	targetX := min(maxX, max(float32(0), float32(index)*stride-relatedEpisodeCardW*0.35))
	scroll.ScrollTo(targetX, 0, focusScroll)
}

func (s *playbackView) closeRelatedTrayState() {
	s.relatedOpen = false
	s.relatedReturnFocus = ""
	s.relatedScroll = nil
	s.relatedEpisodeScroll = nil
	s.relatedIndex = 0
	s.relatedEpisodeIndex = 0
}

func (p *PageContext) handlePlayerControlDown(id app.FocusID, direction app.Direction) bool {
	if direction != app.Down {
		return false
	}
	v, s := p.host, &p.host.player
	if v == nil || v.Playback == nil || s.relatedOpen {
		return false
	}
	state := v.Playback.State()
	if !s.canShowRelatedTray(v, state, isLivePlayback(state, s.current())) {
		return false
	}
	s.openRelatedTray(v, id, p.Width)
	return true
}

func (s *playbackView) openRelatedTray(v *View, returnFocus app.FocusID, viewportWidth float32) {
	related := s.relatedItems()
	hasEpisodes := s.hasEpisodeShelf()
	if !hasEpisodes && len(related) == 0 {
		return
	}
	if returnFocus == "" {
		returnFocus = playerToggle
	}
	s.relatedReturnFocus = returnFocus
	s.relatedOpen = true
	s.visible = true
	s.controlFocus = ""
	s.trick.clearFeedback()
	s.trick.clearScrubTap()
	scroll := s.ensureRelatedScroll()
	if hasEpisodes {
		epIdx := s.defaultRelatedEpisodeIndex()
		s.relatedEpisodeIndex = epIdx
		scroll.ScrollTo(0, 0)
		if viewportWidth <= 0 {
			viewportWidth = 1920
		}
		s.scrollRelatedEpisode(epIdx, viewportWidth)
		v.State.Focus = playerRelatedEpisodeID(epIdx)
		v.State.Area = app.ContentArea
		v.reveal = false
	} else {
		idx := min(max(0, s.relatedIndex), len(related)-1)
		s.relatedIndex = idx
		y := float32(idx/relatedGridCols) * relatedRowPitch
		scroll.ScrollTo(0, y)
		v.State.Focus = playerRelatedCardID(idx)
		v.State.Area = app.ContentArea
		v.reveal = false
	}
	v.prepareRelatedArtwork()
	v.NotifyPlayback()
}

func (s *playbackView) closeRelatedTray(v *View, restoreFocus app.FocusID) {
	if !s.relatedOpen {
		return
	}
	if restoreFocus == "" {
		restoreFocus = s.relatedReturnFocus
	}
	if restoreFocus == "" {
		restoreFocus = playerToggle
	}
	s.relatedOpen = false
	s.visible = true
	s.hideAt = v.trickNow().Add(playerIdle)
	s.controlFocus = restoreFocus
	v.State.Focus = restoreFocus
	v.State.Area = app.ContentArea
	v.reveal = true
	v.NotifyPlayback()
}

func (v *View) selectRelatedPlaybackItem(chosen provider.MediaItem) {
	s := &v.player
	if chosen.Ref.EntryID == "" {
		chosen.Ref.EntryID = s.current().item.Ref.EntryID
	}
	if chosen.Ref.EntryID == "" && v.State != nil {
		chosen.Ref.EntryID = v.State.CurrentEntry
	}
	items, selected := playbackEpisodes(chosen, nil, chosen.Ref, "", -1, 0)
	s.items = items
	s.keepQueue = len(items) > 1 && chosen.VideoDetails != nil && chosen.VideoDetails.SegmentKind == provider.VideoCollection
	v.State.Focus = playerToggle
	v.State.Area = app.ContentArea
	v.reveal = true
	v.startPlaybackItem(selected, nil)
	v.NotifyPlayback()
}

func (v *View) selectRelatedEpisode(index int) {
	s := &v.player
	if index < 0 || index >= len(s.items) {
		return
	}
	if s.items[index].locked {
		return
	}
	if index == s.index {
		s.closeRelatedTray(v, playerToggle)
		return
	}
	v.State.Focus = playerToggle
	v.State.Area = app.ContentArea
	v.reveal = true
	v.startPlaybackItem(index, nil)
	v.NotifyPlayback()
}

func (s *playbackView) appendRelatedArtwork(images []string) []string {
	if s.hasEpisodeShelf() {
		start := max(0, s.index)
		if s.relatedOpen {
			start = max(0, min(s.relatedEpisodeIndex-2, len(s.items)-10))
			if s.relatedEpisodeScroll != nil {
				stride := relatedEpisodeCardW + relatedEpisodeCardGap
				scrollStart := max(0, int((s.relatedEpisodeScroll.X()-relatedSideMargin)/stride)-1)
				if scrollStart > start {
					start = min(scrollStart, max(0, len(s.items)-10))
				}
			}
		}
		end := min(len(s.items), start+10)
		for i := start; i < end; i++ {
			if cov := s.items[i].item.CoverURL; cov != "" {
				images = append(images, cov)
			}
		}
	}
	related := s.relatedItems()
	if len(related) == 0 {
		return images
	}
	firstRow := 0
	if s.relatedOpen {
		activeRow := s.relatedIndex / relatedGridCols
		if s.relatedScroll != nil {
			scrollRow := int((s.relatedScroll.Y() - relatedGridOriginY(s.hasEpisodeShelf())) / relatedRowPitch)
			if scrollRow > activeRow {
				activeRow = scrollRow
			}
		}
		firstRow = max(0, activeRow-1)
	}
	// Preload visible row + next 2 rows (9 cards) so vertical scrolling stays instant.
	firstIdx := min(len(related), firstRow*relatedGridCols)
	lastIdx := min(len(related), (firstRow+3)*relatedGridCols)
	if !s.relatedOpen {
		firstIdx = 0
		lastIdx = min(len(related), relatedGridCols*2)
	}
	for _, it := range related[firstIdx:lastIdx] {
		if it.CoverURL != "" {
			images = append(images, it.CoverURL)
		}
		if it.Creator != nil && it.Creator.AvatarURL != "" {
			images = append(images, it.Creator.AvatarURL)
		}
	}
	return images
}

func (v *View) prepareRelatedArtwork() {
	if v == nil || v.Catalog == nil {
		return
	}
	s := &v.player
	cur := s.current()
	var images []string
	if cur.item.CoverURL != "" {
		images = append(images, cur.item.CoverURL)
	}
	if cur.item.Creator != nil && cur.item.Creator.AvatarURL != "" {
		images = append(images, cur.item.Creator.AvatarURL)
	}
	images = s.appendRelatedArtwork(images)
	if len(images) > 0 {
		v.Catalog.PrepareArtwork(images)
	}
}

func (p *PageContext) playbackEpisodeShelfHeading() string {
	s := &p.host.player
	text := p.Assets.Text.Playback
	if s.keepQueue {
		return text.Playlist
	}
	if s.current().item.Ref.Kind == provider.Course {
		return p.Assets.Text.Detail.CourseUnit
	}
	return text.Episodes
}

func playbackRelatedCardWidth(surfaceWidth float32) (cardW, thumbH float32) {
	if surfaceWidth <= 0 {
		surfaceWidth = 1920
	}
	avail := max(float32(900), surfaceWidth-2*relatedSideMargin-float32(relatedGridCols-1)*relatedColGap)
	cardW = avail / float32(relatedGridCols)
	thumbH = cardW * 9 / 16
	return cardW, thumbH
}

func isSquareArtwork(art *app.CatalogArtwork) bool {
	if art == nil || art.Image == nil {
		return false
	}
	b := art.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false
	}
	diff := w - h
	if diff < 0 {
		diff = -diff
	}
	return diff*10 <= max(w, h)
}

func (p *PageContext) renderRelatedThumbMedia(coverURL string, cardW, thumbH float32, focused func() bool) {
	colors := p.Theme.Colors
	coverImg := p.coverImage(coverURL)
	ui.Show(func() bool { return coverImg() != nil }, func() {
		art := p.catalogArtwork(catalogImageKey{location: coverURL})
		if isSquareArtwork(art) {
			// Square album artwork (e.g. NetEase Cloud Music): ambient wash + crisp centered square cover.
			ambient := cachedAudioAmbientBackdrop(art, p.Theme.Dark, colors.Surface.Canvas)
			if ambient != nil {
				ui.Image(ambient).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill))
			}
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
				style.Background(withAlpha(colors.Overlay.PlayerBottom, 0x5c)),
				style.Align(style.Center), style.Justify(style.Center),
			).Children(func() {
				sq := thumbH - 36
				ui.Box().Style(
					style.Width(sq), style.Height(sq), style.Radius(12), style.Overflow(style.Clip),
					style.Shadow(style.BoxShadow{Y: 10, Blur: 28, Color: withAlpha(colors.Overlay.Shadow, 0x88)}),
				).Children(func() {
					ui.Image(coverImg).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			})
			return
		}
		img := ui.Image(coverImg).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		if focused != nil {
			img.Style(
				ui.Animate(&cardZoomTransition),
				style.Scale(func() float32 {
					if focused() {
						return 1.03
					}
					return 1
				}),
			)
		}
	})
}

func (p *PageContext) renderRelatedCardStatic(item provider.MediaItem, cardW, thumbH float32, dimmed bool) {
	colors, d := p.Theme.Colors, p.uiColors()
	ui.Column().Style(style.Width(cardW), style.NoShrink(true)).Children(func() {
		ui.Box().Style(
			style.Width(cardW), style.Height(thumbH), style.Radius(14), style.Overflow(style.Clip),
			style.Background(paint(colors.Surface.Panel)),
		).Children(func() {
			p.renderRelatedThumbMedia(item.CoverURL, cardW, thumbH, nil)
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
				ui.GradientFill(ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: style.Transparent, At: 0.45},
						{Color: withAlpha(colors.Overlay.PlayerBottom, 0x8c), At: 1},
					},
				}),
			)
			if item.Quality != "" {
				ui.Text(item.Quality).Style(
					style.Position(style.Absolute), style.Left(14), style.Top(14), style.ZIndex(1),
					style.Padding(4, 9), style.Radius(6), style.FontSize(13), style.FontWeight(600),
					style.BorderWidth(1), style.BorderColor(d.badgeBorder),
					style.Background(d.badgeFill), style.TextColor(paint(colors.Playback.Foreground)),
				)
			}
			if item.DurationSeconds != nil && *item.DurationSeconds > 0 {
				ui.Text(catalogDuration(*item.DurationSeconds)).Style(
					style.Position(style.Absolute), style.Right(14), style.Bottom(12), style.ZIndex(1),
					style.Padding(4, 10), style.Radius(6), style.FontSize(15), style.FontWeight(550),
					style.Background(withAlpha(colors.Overlay.PlayerBottom, 0xc6)), style.TextColor(paint(colors.Playback.Foreground)),
				)
			}
			if dimmed {
				ui.Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
					style.Background(withAlpha(colors.Overlay.PlayerBottom, 0x38)),
				)
			}
		})
	})
}

// playbackRelatedPeek renders State 1: the top ~183px of Row 0 peeking below the
// bottom HUD control bar while controls are visible and the tray is not yet open.
func (p *PageContext) playbackRelatedPeek(state app.PlaybackState) {
	s := &p.host.player
	if !s.canShowRelatedTray(p.host, state, isLivePlayback(state, s.current())) || s.relatedOpen {
		return
	}
	hasEpisodes := s.hasEpisodeShelf()
	related := s.relatedItems()
	if !hasEpisodes && len(related) == 0 {
		return
	}
	cardW, thumbH := playbackRelatedCardWidth(p.Width)
	ui.Box().Key("player-related-peek").Style(
		style.Position(style.Absolute),
		style.Left(0), style.Right(0), style.Bottom(0),
		style.Height(relatedPeekHeight),
		style.Overflow(style.Clip),
		style.ZIndex(2),
	).IgnoreInput(true).Children(func() {
		if hasEpisodes {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(0, relatedSideMargin, 0, relatedSideMargin),
				style.Gap(14),
			).Children(func() {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Text(p.playbackEpisodeShelfHeading()).Style(
						style.FontSize(22), style.FontWeight(600),
						style.TextColor(withAlpha(p.Theme.Colors.Playback.Foreground, 0xd8)),
					)
					ui.Textf("%d / %d", min(max(1, s.index+1), len(s.items)), len(s.items)).Style(
						style.FontSize(16),
						style.TextColor(paint(p.Theme.Colors.Playback.Secondary)),
					)
				})
				ui.Row().Style(style.Gap(relatedEpisodeCardGap), style.Align(style.Start)).Children(func() {
					start := max(0, s.index)
					limit := min(len(s.items), start+5)
					for i := start; i < limit; i++ {
						p.renderRelatedEpisodeCardStatic(s.items[i], i)
					}
				})
			})
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(0, relatedSideMargin, 0, relatedSideMargin),
			style.Gap(relatedColGap),
			style.Align(style.Start),
		).Children(func() {
			limit := min(len(related), relatedGridCols)
			for i := range limit {
				p.renderRelatedCardStatic(related[i], cardW, thumbH, true)
			}
		})
	})
}

func (p *PageContext) renderRelatedEpisodeCardStatic(row playbackItem, index int) {
	s, colors := &p.host.player, p.Theme.Colors
	selected := index == s.index
	title := row.label
	if title == "" {
		title = row.item.Title
	}
	num := fmt.Sprintf("%02d", index+1)
	bg := withAlpha(colors.Surface.Panel, 0xc8)
	if selected {
		bg = withAlpha(colors.Surface.Raised, 0xe0)
	}
	ui.Box().Style(
		style.Width(relatedEpisodeCardW), style.Height(relatedEpisodeCardH),
		style.Radius(14), style.Overflow(style.Clip), style.NoShrink(true),
		style.Background(bg), style.BorderWidth(1),
		style.BorderColor(withAlpha(colors.Playback.Foreground, 0x26)),
	).Children(func() {
		if row.item.CoverURL != "" {
			p.renderRelatedThumbMedia(row.item.CoverURL, relatedEpisodeCardW, relatedEpisodeCardH, nil)
		}
		ui.Box().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: withAlpha(colors.Overlay.PlayerBottom, 0x46), At: 0},
					{Color: withAlpha(colors.Overlay.PlayerBottom, 0xd8), At: 1},
				},
			}),
		)
		ui.Column().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Padding(18, 20), style.Justify(style.SpaceBetween),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
				ui.Text(num).Style(style.FontSize(18), style.FontWeight(650), style.TextColor(withAlpha(colors.Playback.Foreground, 0xc8)))
				if selected {
					ui.Icon(p.Assets.Icon("play")).Style(style.Width(18), style.Height(18), style.TextColor(paint(colors.Accent.Soft)))
				}
			})
			ui.Text(title).Style(style.Width(style.Fill), style.FontSize(20), style.FontWeight(550), style.MaxLines(2), style.TextColor(withAlpha(colors.Playback.Foreground, 0xc8)))
		})
	})
}

type playbackRelatedKey struct {
	open         bool
	hasEpisodes  bool
	episodeCount int
	episodeIndex int
	relatedCount int
	firstRelID   string
	itemRef      provider.MediaRef
	audioOnly    bool
	active       bool
	width        float32
	height       float32
	theme        pageThemeKey
	localeRev    uint64
}

var playbackRelatedTransition = pageTransition{
	transition: ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Position:  true,
	},
	enter: []style.Attr{style.Y(64), style.Opacity(0)},
	exit:  []style.Attr{style.Y(64), style.Opacity(0)},
}

// playbackRelatedOverlay renders State 2: borderless fullscreen bottom-scrim vertical
// scroll tray with priority Row 0 episodes/queue shelf (when multi-part/queue) and
// a pure 3-column virtualized recommendations grid below (or directly at Row 0 for
// standalone videos / songs).
func (p *PageContext) playbackRelatedOverlay(state app.PlaybackState) {
	v, s := p.host, &p.host.player
	if !s.relatedOpen || !s.canShowRelatedTray(v, state, isLivePlayback(state, s.current())) {
		return
	}
	hasEpisodes := s.hasEpisodeShelf()
	related := s.relatedItems()
	if !hasEpisodes && len(related) == 0 {
		return
	}

	scroll := s.ensureRelatedScroll()
	gridOriginY := relatedGridOriginY(hasEpisodes)
	numGridRows := (len(related) + relatedGridCols - 1) / relatedGridCols
	cardW, thumbH := playbackRelatedCardWidth(p.Width)

	p.region(playerRelatedEpisodeRegion, focusEdges{
		app.Down: {Resolve: func() app.FocusID {
			if len(related) > 0 {
				return playerRelatedCardID(min(max(0, s.relatedIndex), len(related)-1))
			}
			return ""
		}},
	})
	p.region(playerRelatedRegion, focusEdges{
		app.Up: {Resolve: func() app.FocusID {
			if hasEpisodes && len(s.items) > 0 {
				return playerRelatedEpisodeID(min(max(0, s.relatedEpisodeIndex), len(s.items)-1))
			}
			return ""
		}},
	})

	maxAnchorTop := max(float32(120), p.Height-relatedEpisodeRowHeight-64)
	clipTop := float32(0)
	if state.AudioOnly {
		clipTop = min(relatedAudioClipTop, max(float32(0), maxAnchorTop-24))
	}
	anchorTop := min(relatedAnchorTop, maxAnchorTop) - clipTop
	viewH := max(float32(360), p.Height-clipTop)

	gridHeight := float32(0)
	if numGridRows > 0 {
		gridHeight = float32(numGridRows) * relatedRowPitch
	}
	maxScrollTarget := float32(0)
	if numGridRows > 0 {
		maxScrollTarget = gridOriginY + float32(numGridRows-1)*relatedRowPitch
	}
	bottomPad := max(float32(160), viewH-anchorTop-relatedRowPitch+160)
	if numGridRows == 0 {
		bottomPad = max(float32(160), viewH-anchorTop-relatedEpisodeRowHeight)
	}
	totalContentH := max(anchorTop+gridOriginY+gridHeight+bottomPad, maxScrollTarget+viewH)

	ui.Box().Key("player-related-overlay").Style(
		style.Position(style.Absolute),
		style.Left(0), style.Right(0), style.Top(clipTop), style.Bottom(0),
		style.Overflow(style.Clip),
		style.ZIndex(3),
		playbackRelatedTransition.attr(v.reduceMotionEnabled()),
	).Children(func() {
		ui.ScrollView().Key("player-related-scroll").Style(
			style.Width(style.Fill), style.Height(style.Fill),
		).TrackScroll(scroll).Children(func() {
			ui.Box().Key("player-related-canvas").Style(
				style.Width(style.Fill), style.Height(totalContentH),
			).Children(func() {
				if hasEpisodes {
					p.renderRelatedEpisodeShelf(related, anchorTop)
				}
				if numGridRows > 0 {
					p.renderRelatedGrid(related, hasEpisodes, anchorTop, viewH, gridOriginY, numGridRows, cardW, thumbH, scroll)
				}
			})
		})
	})

	// Preload artwork as the vertical scroll moves across rows.
	ui.Watch(func() int {
		return int(scroll.Y() / relatedRowPitch)
	}, func(_, _ int) {
		if p.active && s.relatedOpen {
			v.prepareRelatedArtwork()
		}
	})
}

func (p *PageContext) renderRelatedEpisodeShelf(related []provider.MediaItem, anchorTop float32) {
	v, s, colors := p.host, &p.host.player, p.Theme.Colors
	epScroll := s.ensureRelatedEpisodeScroll()
	total := len(s.items)
	stride := relatedEpisodeCardW + relatedEpisodeCardGap
	trackW := float32(total)*stride - relatedEpisodeCardGap + 2*relatedSideMargin

	ui.Column().Key("player-related-ep-section").Style(
		style.Position(style.Absolute),
		style.Top(anchorTop), style.Left(0), style.Right(0),
		style.Height(relatedEpisodeRowHeight),
		style.Gap(18),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(0, relatedSideMargin, 0, relatedSideMargin),
			style.Gap(14), style.Align(style.Center),
		).Children(func() {
			ui.Text(p.playbackEpisodeShelfHeading()).Style(
				style.FontSize(26), style.FontWeight(650),
				style.TextColor(paint(colors.Playback.Foreground)),
			)
			ui.Textf("%d / %d", min(max(1, s.index+1), total), total).Style(
				style.FontSize(18),
				style.TextColor(paint(colors.Playback.Secondary)),
			)
		})

		ui.ScrollView().Style(
			style.Direction(style.Horizontal), style.Overflow(style.ScrollX),
			style.Width(style.Fill), style.Height(relatedEpisodeCardH+24),
		).Key("player-related-ep-scroll").TrackScroll(epScroll).Children(func() {
			ui.Box().Key("player-related-ep-track").Style(
				style.Width(trackW), style.Height(relatedEpisodeCardH+24),
			).Children(func() {
				virtualFor(func() []int {
					sx := epScroll.X()
					first := min(total, max(0, int((sx-relatedSideMargin)/stride)-2))
					end := min(total, max(first, int((sx+p.Width)/stride)+3))
					pinned := make([]int, 0, 6)
					pinned = append(pinned, 0, total-1, s.index)
					if epIdx, ok := parsePlayerRelatedEpisodeID(v.focusSig.Get()); ok {
						pinned = append(pinned, epIdx-1, epIdx, epIdx+1)
					} else {
						pinned = append(pinned, s.relatedEpisodeIndex)
					}
					return virtualWindowIndicesPinned(first, end, pinned, total)
				}, func(idx int) {
					left := relatedSideMargin + float32(idx)*stride
					ui.Box().Key(fmt.Sprintf("player/related-ep-slot/%d", idx)).Style(
						style.Position(style.Absolute),
						style.Left(left), style.Top(8),
						style.Width(relatedEpisodeCardW), style.Height(relatedEpisodeCardH),
					).Children(func() {
						p.renderRelatedEpisodeButton(s.items[idx], idx, related)
					})
				})
			})
		})
	})

	// Preload artwork as the horizontal episode shelf scrolls across cards.
	ui.Watch(func() int {
		return int(epScroll.X() / stride)
	}, func(_, _ int) {
		if p.active && s.relatedOpen {
			v.prepareRelatedArtwork()
		}
	})
}

func (p *PageContext) renderRelatedEpisodeButton(row playbackItem, idx int, related []provider.MediaItem) {
	v, s, colors := p.host, &p.host.player, p.Theme.Colors
	id := playerRelatedEpisodeID(idx)
	selected := idx == s.index
	title := row.label
	if title == "" {
		title = row.item.Title
	}
	num := fmt.Sprintf("%02d", idx+1)
	status := row.status
	if row.locked && status == "" {
		status = p.Assets.Text.Detail.EpisodeLocked
	}

	btn := ui.Button("").Key(string(id)).Label(num+" "+title).Style(
		style.Width(relatedEpisodeCardW), style.Height(relatedEpisodeCardH),
		style.Padding(0), style.Radius(14),
		style.BorderWidth(0), style.BorderColor(style.Transparent),
		style.Background(style.Transparent),
	).OnClick(func() {
		p.dispatch(func() {
			v.selectRelatedEpisode(idx)
		})
	})

	p.bindDirection(btn, id, playerRelatedEpisodeRegion, func(direction app.Direction) bool {
		switch direction {
		case app.Left:
			if idx > 0 {
				next := idx - 1
				s.relatedEpisodeIndex = next
				s.scrollRelatedEpisode(next, p.Width)
				v.moveFocus(playerRelatedEpisodeID(next), app.Left, false)
				v.prepareRelatedArtwork()
			}
			return true
		case app.Right:
			if idx+1 < len(s.items) {
				next := idx + 1
				s.relatedEpisodeIndex = next
				s.scrollRelatedEpisode(next, p.Width)
				v.moveFocus(playerRelatedEpisodeID(next), app.Right, false)
				v.prepareRelatedArtwork()
			}
			return true
		case app.Up:
			s.closeRelatedTray(v, s.relatedReturnFocus)
			return true
		case app.Down:
			if len(related) > 0 {
				target := min(len(related)-1, max(0, s.relatedIndex%relatedGridCols))
				s.relatedIndex = target
				s.scrollRelatedToRow(true, 0)
				v.moveFocus(playerRelatedCardID(target), app.Down, false)
				v.prepareRelatedArtwork()
			}
			return true
		}
		return false
	})

	btn.Children(func() {
		ui.Box().Style(
			style.Width(relatedEpisodeCardW), style.Height(relatedEpisodeCardH),
			style.Radius(14), style.Overflow(style.Clip),
			style.Background(func() style.Color {
				c := p.currentTheme().Colors
				if selected {
					return withAlpha(c.Surface.Raised, 0xe8)
				}
				if row.locked {
					return withAlpha(c.Surface.Panel, 0xc4)
				}
				return withAlpha(c.Surface.Panel, 0xdc)
			}),
		).Children(func() {
			if row.item.CoverURL != "" {
				p.renderRelatedThumbMedia(row.item.CoverURL, relatedEpisodeCardW, relatedEpisodeCardH, func() bool {
					return p.isFocused(id)
				})
			}
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
				ui.GradientFill(ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: withAlpha(colors.Overlay.PlayerBottom, 0x48), At: 0},
						{Color: withAlpha(colors.Overlay.PlayerBottom, 0xe0), At: 1},
					},
				}),
			)
			ui.Column().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Padding(18, 20), style.Justify(style.SpaceBetween),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
					ui.Text(num).Style(
						style.FontSize(18), style.FontWeight(650),
						style.TextColor(func() style.Color {
							fg := p.currentTheme().Colors.Playback.Foreground
							if p.isFocused(id) || selected {
								return paint(fg)
							}
							return withAlpha(fg, 0xb8)
						}),
					)
					if selected {
						ui.Icon(p.Assets.Icon("play")).Style(style.Width(18), style.Height(18), style.TextColor(paint(colors.Accent.Soft)))
					} else if row.locked {
						ui.Icon(p.Assets.Icon("lock")).Style(style.Width(18), style.Height(18), style.TextColor(paint(colors.Text.Muted)))
					} else if row.item.DurationSeconds != nil && *row.item.DurationSeconds > 0 {
						ui.Text(catalogDuration(*row.item.DurationSeconds)).Style(
							style.Padding(3, 8), style.Radius(5), style.FontSize(14), style.FontWeight(550),
							style.Background(withAlpha(colors.Overlay.PlayerBottom, 0xb4)), style.TextColor(paint(colors.Playback.Foreground)),
						)
					}
				})
				ui.Column().Style(style.Gap(4)).Children(func() {
					ui.Text(title).Style(
						style.Width(style.Fill), style.FontSize(20), style.FontWeight(550), style.MaxLines(2),
						style.TextColor(func() style.Color {
							c := p.currentTheme().Colors
							if p.isFocused(id) {
								return paint(c.Playback.Foreground)
							}
							if row.locked {
								return paint(c.Text.Muted)
							}
							return withAlpha(c.Playback.Foreground, 0xbf)
						}),
					)
					if status != "" {
						ui.Text(status).Style(style.FontSize(14), style.MaxLines(1), style.TextColor(paint(colors.Playback.Secondary)))
					}
				})
			})
		})
		// Outer theme focus ring (pure white in MikuTV Dark, zero layout shift on sibling cards).
		ui.Box().Key(string(id)+"/ring").Style(
			style.Position(style.Absolute),
			style.Left(-6), style.Top(-6),
			style.Width(relatedEpisodeCardW+12), style.Height(relatedEpisodeCardH+12),
			style.Radius(20), style.BorderWidth(6),
			ui.Animate(&focusColorShadowTransition),
			style.Dynamic(func() style.Attr {
				c := p.currentTheme().Colors
				if p.isFocused(id) {
					return style.Of(
						style.BorderColor(paint(c.Focus.Ring)),
						style.Shadow(style.BoxShadow{Y: 10, Blur: 32, Color: withAlpha(c.Overlay.Shadow, 0x96)}),
					)
				}
				return style.BorderColor(style.Transparent)
			}),
		).IgnoreInput(true)
	})
}

func (p *PageContext) renderRelatedGrid(
	related []provider.MediaItem,
	hasEpisodes bool,
	anchorTop, viewH, gridOriginY float32,
	numRows int,
	cardW, thumbH float32,
	scroll *ui.ScrollState,
) {
	v, s := p.host, &p.host.player
	virtualFor(func() []int {
		scrollY := scroll.Y() - gridOriginY
		first := min(numRows, max(0, int(scrollY/relatedRowPitch)-1))
		end := min(numRows, max(first, int((scrollY+viewH)/relatedRowPitch)+2))
		pinned := make([]int, 0, 6)
		pinned = append(pinned, 0, numRows-1)
		if idx, ok := parsePlayerRelatedCardID(v.focusSig.Get()); ok {
			row := idx / relatedGridCols
			pinned = append(pinned, row-1, row, row+1)
		} else {
			row := s.relatedIndex / relatedGridCols
			pinned = append(pinned, row)
		}
		return virtualWindowIndicesPinned(first, end, pinned, numRows)
	}, func(rowIdx int) {
		top := anchorTop + gridOriginY + float32(rowIdx)*relatedRowPitch
		rowStart := rowIdx * relatedGridCols
		rowEnd := min(len(related), rowStart+relatedGridCols)
		ui.Row().Key(fmt.Sprintf("player/related-row/%d", rowIdx)).Style(
			style.Position(style.Absolute),
			style.Top(top), style.Left(relatedSideMargin), style.Right(relatedSideMargin),
			style.Height(relatedRowPitch-36),
			style.Gap(relatedColGap),
			style.Align(style.Start),
		).Children(func() {
			for idx := rowStart; idx < rowEnd; idx++ {
				p.renderRelatedGridCard(related, idx, hasEpisodes, cardW, thumbH)
			}
		})
	})
}

func (p *PageContext) renderRelatedGridCard(
	related []provider.MediaItem,
	idx int,
	hasEpisodes bool,
	cardW, thumbH float32,
) {
	v, s, colors, d := p.host, &p.host.player, p.Theme.Colors, p.uiColors()
	item := related[idx]
	id := playerRelatedCardID(idx)
	row := idx / relatedGridCols
	col := idx % relatedGridCols

	btn := ui.Button("").Key(string(id)).Label(item.Title).Style(
		style.Width(cardW), style.NoShrink(true),
		style.Padding(0), style.BorderWidth(0), style.BorderColor(style.Transparent),
		style.Background(style.Transparent),
	).OnClick(func() {
		p.dispatch(func() {
			v.selectRelatedPlaybackItem(item)
		})
	})

	p.bindDirection(btn, id, playerRelatedRegion, func(direction app.Direction) bool {
		switch direction {
		case app.Left:
			if col > 0 {
				next := idx - 1
				s.relatedIndex = next
				v.moveFocus(playerRelatedCardID(next), app.Left, false)
			}
			return true
		case app.Right:
			if col+1 < relatedGridCols && idx+1 < len(related) {
				next := idx + 1
				s.relatedIndex = next
				v.moveFocus(playerRelatedCardID(next), app.Right, false)
			}
			return true
		case app.Down:
			nextRowStart := (row + 1) * relatedGridCols
			if nextRowStart < len(related) {
				next := min(len(related)-1, idx+relatedGridCols)
				s.relatedIndex = next
				s.scrollRelatedToRow(hasEpisodes, next/relatedGridCols)
				v.moveFocus(playerRelatedCardID(next), app.Down, false)
				v.prepareRelatedArtwork()
			}
			return true
		case app.Up:
			if row > 0 {
				next := idx - relatedGridCols
				s.relatedIndex = next
				s.scrollRelatedToRow(hasEpisodes, next/relatedGridCols)
				v.moveFocus(playerRelatedCardID(next), app.Up, false)
				v.prepareRelatedArtwork()
				return true
			}
			if hasEpisodes && len(s.items) > 0 {
				epIdx := min(max(0, s.relatedEpisodeIndex), len(s.items)-1)
				s.scrollRelatedToTop()
				s.scrollRelatedEpisode(epIdx, p.Width)
				v.moveFocus(playerRelatedEpisodeID(epIdx), app.Up, false)
				v.prepareRelatedArtwork()
				return true
			}
			s.closeRelatedTray(v, s.relatedReturnFocus)
			return true
		}
		return false
	})

	btn.Children(func() {
		ui.Column().Style(style.Width(cardW)).Children(func() {
			// Thumbnail wrapper with zero-shift pure-white outer focus ring.
			ui.Box().Style(style.Width(cardW), style.Height(thumbH)).Children(func() {
				ui.Box().Key(string(id)+"/clip").Style(
					style.Width(cardW), style.Height(thumbH), style.Radius(14), style.Overflow(style.Clip),
					style.Background(paint(colors.Surface.Panel)),
				).Children(func() {
					p.renderRelatedThumbMedia(item.CoverURL, cardW, thumbH, func() bool {
						return p.isFocused(id)
					})
					ui.Box().Style(
						style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill),
						ui.GradientFill(ui.LinearGradient{
							Angle: 180,
							Stops: []ui.GradientStop{
								{Color: style.Transparent, At: 0.55},
								{Color: withAlpha(colors.Overlay.PlayerBottom, 0x80), At: 1},
							},
						}),
					)
					if item.Quality != "" {
						ui.Text(item.Quality).Style(
							style.Position(style.Absolute), style.Left(14), style.Top(14), style.ZIndex(1),
							style.Padding(4, 9), style.Radius(6), style.FontSize(13), style.FontWeight(600),
							style.BorderWidth(1), style.BorderColor(d.badgeBorder),
							style.Background(d.badgeFill), style.TextColor(paint(colors.Playback.Foreground)),
						)
					}
					if item.DurationSeconds != nil && *item.DurationSeconds > 0 {
						ui.Text(catalogDuration(*item.DurationSeconds)).Style(
							style.Position(style.Absolute), style.Right(14), style.Bottom(12), style.ZIndex(1),
							style.Padding(4, 10), style.Radius(6), style.FontSize(15), style.FontWeight(550),
							style.Background(withAlpha(colors.Overlay.PlayerBottom, 0xc6)), style.TextColor(paint(colors.Playback.Foreground)),
						)
					}
				})
				ui.Box().Key(string(id)+"/ring").Style(
					style.Position(style.Absolute),
					style.Left(-7), style.Top(-7),
					style.Width(cardW+14), style.Height(thumbH+14),
					style.Radius(20), style.BorderWidth(6),
					ui.Animate(&focusColorShadowTransition),
					style.Dynamic(func() style.Attr {
						c := p.currentTheme().Colors
						if p.isFocused(id) {
							return style.Of(
								style.BorderColor(paint(c.Focus.Ring)),
								style.Shadow(style.BoxShadow{Y: 12, Blur: 36, Color: withAlpha(c.Overlay.Shadow, 0xa0)}),
							)
						}
						return style.BorderColor(style.Transparent)
					}),
				).IgnoreInput(true)
			})

			ui.Text(item.Title).Style(
				style.Width(style.Fill),
				style.Margin(16, 0, 0, 0),
				style.FontSize(22), style.FontWeight(550), style.LineHeight(1.32), style.MaxLines(2),
				style.TextColor(func() style.Color {
					fg := p.currentTheme().Colors.Playback.Foreground
					if p.isFocused(id) {
						return paint(fg)
					}
					return withAlpha(fg, 0xbf)
				}),
			)
			p.renderRelatedCardMeta(item, cardW)
		})
	})
}

func (p *PageContext) renderRelatedCardMeta(item provider.MediaItem, width float32) {
	colors, text := p.Theme.Colors, p.Assets.Text.Home
	ink := withAlpha(colors.Playback.Secondary, 0xd4)
	hasCreator := item.Creator != nil && !item.Creator.HideName && strings.TrimSpace(item.Creator.Name) != ""
	hasViews := item.Views != nil
	hasCategory := !hasViews && strings.TrimSpace(item.Category) != ""
	if !hasCreator && !hasViews && !hasCategory {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Margin(8, 0, 0, 0), style.Gap(9), style.Align(style.Center)).Children(func() {
		if hasCreator {
			if item.Creator.AvatarURL != "" {
				avatar := p.coverImage(item.Creator.AvatarURL)
				ui.Show(func() bool { return avatar() != nil }, func() {
					ui.Box().Key(fmt.Sprintf("player-related-avatar-%s", item.Ref.ID)).Style(
						style.Width(17), style.Height(17), style.Radius(8.5), style.Overflow(style.Clip),
						style.NoShrink(true),
					).Children(func() {
						ui.Image(avatar).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
					})
				})
			}
			ui.Text(item.Creator.Name).Style(style.Shrink(1), style.MaxWidth(0.6*width), style.FontSize(17), style.SingleLine(true), style.TextColor(ink))
		}
		if hasViews {
			if hasCreator {
				ui.Text("\u00b7").Style(style.FontSize(17), style.TextColor(ink))
			}
			ui.Text(catalogViews(*item.Views, text)+text.Plays).Style(style.FontSize(17), style.SingleLine(true), style.TextColor(ink))
		} else if hasCategory {
			if hasCreator {
				ui.Text("\u00b7").Style(style.FontSize(17), style.TextColor(ink))
			}
			ui.Text(item.Category).Style(style.Shrink(1), style.FontSize(17), style.SingleLine(true), style.TextColor(ink))
		}
	})
}
