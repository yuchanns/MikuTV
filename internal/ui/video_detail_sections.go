package tvui

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type videoDetailTab uint8

const (
	videoDetailOverview videoDetailTab = iota
	videoDetailEpisodes
	videoDetailComments
	videoDetailRelated
)

var videoDetailTabFocus = [...]app.FocusID{
	"video-detail/overview", "video-detail/episodes", "video-detail/comments", "video-detail/related",
}

const (
	videoDetailSegmentsRegion   = "video-detail/segments"
	videoDetailSegmentBarRegion = "video-detail/segment-bar"
	videoDetailRelatedRegion    = "video-detail/related-cards"
	videoDetailRelatedShelf     = "video-detail/related"
	videoDetailPanelTabTop      = videoDetailTabsTop - 272
	videoDetailCommentTabTop    = 125

	episodeChunkThreshold = 30
	episodeChunkSize      = 50

	videoDetailEpisodeOrderFocus app.FocusID = "video-detail/segments-order"
)

func videoDetailEpisodeChunkFocus(chunk int) app.FocusID {
	return app.FocusID(fmt.Sprintf("video-detail/segments-chunk/%d", chunk))
}

func episodeChunkCount(total int) int {
	if total <= episodeChunkThreshold {
		return 1
	}
	return (total + episodeChunkSize - 1) / episodeChunkSize
}

func episodeChunkLabel(total int, reverse bool, chunk int) string {
	start := chunk * episodeChunkSize
	if start >= total {
		start = max(0, total-1)
	}
	end := min(total, start+episodeChunkSize)
	if reverse {
		hi := total - start
		lo := total - end + 1
		if hi == lo {
			return fmt.Sprintf("%d", hi)
		}
		return fmt.Sprintf("%d\u2013%d", hi, lo)
	}
	if start+1 == end {
		return fmt.Sprintf("%d", end)
	}
	return fmt.Sprintf("%d\u2013%d", start+1, end)
}

func (d *videoDetailState) syncEpisodeChunk(total int) {
	if total <= episodeChunkThreshold {
		d.episodeChunk = 0
		return
	}
	current := d.episodeIndex()
	if current < 0 || current >= total {
		d.episodeChunk = 0
		return
	}
	pos := current
	if d.episodeReverse {
		pos = total - 1 - current
	}
	chunks := episodeChunkCount(total)
	d.episodeChunk = min(max(0, pos/episodeChunkSize), chunks-1)
}

func (d *videoDetailState) visibleEpisodeIndices(total int) []int {
	if total <= 0 {
		return nil
	}
	if total <= episodeChunkThreshold {
		indices := make([]int, total)
		for i := range total {
			indices[i] = i
		}
		return indices
	}
	chunks := episodeChunkCount(total)
	chunk := min(max(0, d.episodeChunk), chunks-1)
	start := chunk * episodeChunkSize
	end := min(total, start+episodeChunkSize)
	indices := make([]int, 0, end-start)
	for pos := start; pos < end; pos++ {
		if d.episodeReverse {
			indices = append(indices, total-1-pos)
		} else {
			indices = append(indices, pos)
		}
	}
	return indices
}

func videoDetailEpisodeEntryFocus(detail *videoDetailState) app.FocusID {
	episodes := videoEpisodes(detail.item.VideoDetails)
	if len(episodes) == 0 {
		return ""
	}
	visible := detail.visibleEpisodeIndices(len(episodes))
	if len(visible) == 0 {
		return ""
	}
	current := detail.episodeIndex()
	if current >= 0 && slices.Contains(visible, current) {
		return videoSegmentFocus(current)
	}
	return videoSegmentFocus(visible[0])
}

func (tab videoDetailTab) focusID() app.FocusID { return videoDetailTabFocus[tab] }

func (p *PageContext) visibleVideoDetailTabs(detail *videoDetailState) []videoDetailTab {
	info := detail.item.VideoDetails
	tabs := []videoDetailTab{videoDetailOverview}
	if info != nil && len(videoEpisodes(info)) > 0 {
		tabs = append(tabs, videoDetailEpisodes)
	}
	if p.canReadVideoDiscussion() || (info != nil && len(info.Discussion) > 0) {
		tabs = append(tabs, videoDetailComments)
	}
	if info != nil && len(info.Related) > 0 {
		tabs = append(tabs, videoDetailRelated)
	}
	return tabs
}

func (p *PageContext) videoDetailTabs(detail *videoDetailState, hasMore bool) {
	text := p.Assets.Text.Detail
	allLabels := [...]string{text.Overview, p.sourceDetailCollectionLabel(), text.Comments, text.Related}
	allWidths := [...]float32{98, 98, 98, 148}
	tabs := p.visibleVideoDetailTabs(detail)
	if !slices.Contains(tabs, detail.tab) {
		detail.tab = videoDetailOverview
	}
	ui.Row().Key("video-detail-tabs").Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
		switching := p.active && detail.revealSection
		if switching {
			detail.revealSection = false
			// The selected panel determines the scroll range after layout.
			top := float32(videoDetailPanelTabTop)
			if detail.tab == videoDetailComments {
				top = videoDetailCommentTabTop
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(-top), s.Width(1), s.Height(1)).
				ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, Animation: &focusScroll})
		}
		for i, t := range tabs {
			pos, tab := i, t
			label := allLabels[tab]
			id := tab.focusID()
			selected := detail.tab == tab
			ink := p.animateFocusColor(func() s.Color {
				th := p.currentTheme()
				if selected || p.isFocused(id) {
					return paint(th.Colors.Text.Primary)
				}
				return paint(th.Colors.Text.Muted)
			})
			e := ui.Button("").Key(string(id)).Label(label).Style(
				s.Width(allWidths[tab]), s.Height(62), s.Padding(0, 0), s.Radius(30),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				ui.Animate(&focusColorTransition),
				s.Background(func() s.Color {
					th := p.currentTheme()
					if p.isFocused(id) {
						return withAlpha(th.Colors.Text.Primary, 0x13)
					}
					if selected {
						return withAlpha(th.Colors.Text.Primary, 0x12)
					}
					return s.Transparent
				}),
				s.TextColor(ink.Get),
			).Role(ui.RoleTab).AccessSelected(selected).OnClick(func() {
				p.dispatch(func() { p.selectVideoDetailTab(tab, app.Down) })
			})
			p.bindDirection(e, id, videoDetailControls, func(direction app.Direction) bool {
				switch direction {
				case app.Left, app.Right:
					next := pos + 1
					if direction == app.Left {
						next = pos - 1
					}
					if next >= 0 && next < len(tabs) {
						p.selectVideoDetailTab(tabs[next], direction)
					}
					return true
				case app.Down:
				default:
					return false
				}
				if detail.tab != videoDetailOverview {
					target := videoDetailSectionFocus(detail, detail.tab)
					if detail.tab == videoDetailComments {
						target = detail.videoDiscussion().firstFocus(p.canReadVideoDiscussion(), detail.item.VideoDetails)
					}
					if target != "" && p.host.focus.item(target) != nil {
						p.host.moveFocus(target, direction, true)
						return true
					}
					return false
				}
				if hasMore {
					p.host.moveFocus(videoDetailMore, app.Down, true)
					return true
				}
				scroll := p.scroll()
				if scroll.MaxY()-scroll.Y() <= p.Height/2 {
					return false
				}
				scroll.ScrollTo(scroll.X(), scroll.Y()+p.Height/2, focusScroll)
				return true
			})
			if switching && p.State.Focus == id {
				e.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
			e.Children(func() {
				ui.Text(label).Style(
					s.FontSize(24), s.FontWeight(400), s.LetterSpacing(1), s.Y(-1),
					s.Dynamic(func() s.Attr {
						stroke := float32(24 * videoDetailTextStroke)
						if selected || p.isFocused(id) {
							stroke = 24 * 0.023
						}
						c := ink.Get()
						return s.Of(s.TextColor(c), ui.TextStroke(stroke, c))
					}),
				)
				p.tabUnderline(selected, id, 3)
			})
		}
	})
}

func (p *PageContext) selectVideoDetailTab(tab videoDetailTab, direction app.Direction) {
	p.host.stopCatalogHold()
	detail := &p.host.videoDetail
	if detail.tab == videoDetailComments && detail.discussion != nil {
		detail.discussion.clearThread()
	}
	detail.tab, detail.expanded, detail.revealSection = tab, false, true
	if tab == videoDetailEpisodes {
		detail.syncEpisodeChunk(len(videoEpisodes(detail.item.VideoDetails)))
	}
	p.host.moveFocus(tab.focusID(), direction, false)
	if tab == videoDetailComments {
		p.ensureVideoDiscussionHot(detail)
	}
	p.host.Notify()
}

func videoDetailSectionFocus(detail *videoDetailState, tab videoDetailTab) app.FocusID {
	info := detail.item.VideoDetails
	if info == nil {
		return ""
	}
	switch tab {
	case videoDetailEpisodes:
		return videoDetailEpisodeEntryFocus(detail)
	case videoDetailRelated:
		if len(info.Related) != 0 {
			return catalogCardFocus(videoDetailRelatedShelf, info.Related[0].Ref)
		}
	}
	return ""
}

func (p *PageContext) videoDetailSection(detail *videoDetailState, synopsis videoDetailSynopsis) {
	text := p.Assets.Text
	if detail.loading {
		p.videoDetailText(p.sourceDetailLoading())
		return
	}
	if detail.failure != "" {
		p.videoDetailText(p.videoDetailFailure(detail.failure))
		switch detail.failure {
		case provider.Denied, provider.NeedsSignIn, provider.Expired, provider.Unsupported:
		default:
			p.button(text.Retry, videoDetailRetry, videoDetailControls, p.host.loadVideoDetail).Style(s.Margin(20, 0, 0, 0))
		}
		return
	}
	switch detail.tab {
	case videoDetailOverview:
		p.videoDetailAbout(detail, synopsis)
	case videoDetailEpisodes:
		p.videoDetailSegments(detail)
	case videoDetailComments:
		p.videoDetailDiscussion(detail)
	case videoDetailRelated:
		p.videoDetailRecommendations(detail.item.VideoDetails)
	}
}

func (p *PageContext) videoDetailText(value string) ui.Element {
	return ui.Text(value).Style(s.Width(s.Fill), s.FontSize(24), s.LineHeight(1.8), s.TextColor(paint(p.Theme.Colors.Text.Secondary)))
}

func (p *PageContext) videoDetailAbout(detail *videoDetailState, synopsis videoDetailSynopsis) {
	item, text := detail.item, p.Assets.Text.Detail
	colors := p.Theme.Colors
	entry, _ := p.State.Current()
	width := videoSynopsisWidth(p.Width)
	ui.Row().Style(s.Width(s.Fill), s.Gap(80), s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Width(width), s.NoShrink(true), s.Gap(30)).Children(func() {
			p.videoSynopsis(synopsis, width, detail.expanded)
			if entry.Capabilities.Has(provider.EditVideo) {
				ui.Row().Style(s.Gap(16)).Children(func() {
					p.videoDetailButton(text.Like, "like", videoDetailLike, 141)
					if detail.item.VideoDetails != nil {
						for _, action := range detail.item.VideoDetails.Actions {
							if action.Slot == provider.ActionSlotOverview {
								p.videoDetailActionButton(action, 141)
							}
						}
					}
					if p.canEditFavorites(entry) {
						p.videoDetailButton(text.Favorite, "detail/star", videoDetailFavorite, 141)
					}
				})
			}
		})
		ui.Column().Style(s.Width(width / 2)).Children(func() {
			label := p.sourceDetailItemLabel()
			segment := provider.VideoSegment{Title: item.Title, DurationSeconds: item.DurationSeconds}
			if index := detail.episodeIndex(); index >= 0 {
				label, segment = p.sourceDetailCollectionLabel(), videoEpisodes(item.VideoDetails)[index]
				switch item.Ref.Kind {
				case provider.Series:
					label = p.sourceDetailCollectionUnit()
				case provider.Course:
					label = text.CourseUnit
				}
			}
			ui.Text(label).Style(s.FontSize(13), s.LetterSpacing(3), s.LineHeight(1.8), s.TextColor(paint(colors.Text.Muted)))
			p.videoDetailText(segment.Title).Style(s.MaxLines(1))
			if segment.DurationSeconds != nil {
				ui.Text(catalogDuration(*segment.DurationSeconds)).Style(s.FontSize(17), s.LineHeight(2.4), s.TextColor(paint(colors.Text.Muted)))
			}
		})
	})
}

func videoEpisodes(info *provider.VideoDetails) []provider.VideoSegment {
	if info != nil && (info.SegmentKind == provider.VideoParts || info.SegmentKind == provider.VideoCollection) {
		return info.Segments
	}
	return nil
}

func firstPlayableEpisode(episodes []provider.VideoSegment) int {
	for i, ep := range episodes {
		if !ep.Unavailable && !ep.Locked {
			return i
		}
	}
	for i, ep := range episodes {
		if !ep.Unavailable {
			return i
		}
	}
	return 0
}

func playableEpisodeCount(episodes []provider.VideoSegment) int {
	n := 0
	for _, ep := range episodes {
		if !ep.Unavailable && !ep.Locked {
			n++
		}
	}
	return n
}

func (d *videoDetailState) episodeIndex() int {
	info := d.item.VideoDetails
	episodes := videoEpisodes(info)
	if len(episodes) == 0 {
		return -1
	}
	if info.SegmentKind == provider.VideoParts {
		if d.part < 0 {
			return -1
		}
		idx := min(d.part, len(episodes)-1)
		if episodes[idx].Unavailable {
			return firstPlayableEpisode(episodes)
		}
		return idx
	}
	return slices.IndexFunc(episodes, func(episode provider.VideoSegment) bool {
		return episode.Ref != nil && *episode.Ref == d.item.Ref
	})
}

func (v *View) videoDetailSectionOffset(scroll *ui.ScrollState) float32 {
	if tab := v.focus.item(videoDetailOverview.focusID()); tab != nil && tab.target.H != 0 {
		return max(0, tab.target.Y+scroll.Y()-videoDetailTabsTop)
	}
	return 0
}

type videoSegmentRowKey struct {
	reverse bool
	chunk   int
	row     int
}

func (p *PageContext) videoDetailEpisodeBar(detail *videoDetailState, total int) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Detail
	chunks := episodeChunkCount(total)
	if detail.episodeChunk < 0 || detail.episodeChunk >= chunks {
		detail.episodeChunk = 0
	}
	if detail.episodeBarScroll == nil {
		detail.episodeBarScroll = ui.NewScrollState()
	}
	p.region(videoDetailSegmentBarRegion, focusEdges{
		app.Up:   {Focus: videoDetailEpisodes.focusID()},
		app.Down: {Resolve: func() app.FocusID { return videoDetailEpisodeEntryFocus(detail) }},
	})
	barIDs := make([]app.FocusID, 0, 1+chunks)
	barIDs = append(barIDs, videoDetailEpisodeOrderFocus)
	for c := range chunks {
		barIDs = append(barIDs, videoDetailEpisodeChunkFocus(c))
	}
	barDir := func(id app.FocusID) func(app.Direction) bool {
		pos := slices.Index(barIDs, id)
		return func(direction app.Direction) bool {
			switch direction {
			case app.Left, app.Right:
				next := pos + 1
				if direction == app.Left {
					next = pos - 1
				}
				if next >= 0 && next < len(barIDs) {
					p.host.moveFocus(barIDs[next], direction, true)
				}
				return true
			case app.Up:
				p.host.moveFocus(videoDetailEpisodes.focusID(), app.Up, true)
				return true
			case app.Down:
				if target := videoDetailEpisodeEntryFocus(detail); target != "" && p.host.focus.item(target) != nil {
					p.host.moveFocus(target, app.Down, true)
					return true
				}
				return false
			default:
				return false
			}
		}
	}
	orderLabel := text.EpisodeOrderAsc
	if detail.episodeReverse {
		orderLabel = text.EpisodeOrderDesc
	}
	ui.Row().Key("video-detail-episode-bar").Style(s.Width(s.Fill), s.Margin(0, 0, 18, 0), s.Gap(14), s.Align(s.Center)).Children(func() {
		p.styledButton(orderLabel, "switch", videoDetailEpisodeOrderFocus, videoDetailSegmentBarRegion, func() {
			p.host.stopCatalogHold()
			detail.episodeReverse = !detail.episodeReverse
			if detail.episodeReverse {
				detail.episodeChunk = 0
			} else {
				detail.syncEpisodeChunk(total)
			}
			if detail.segmentScroll != nil {
				detail.segmentScroll.ScrollTo(0, 0)
			}
			p.host.NotifyVideoDetail()
		}, buttonAppearance{
			height: 46, padding: 18, radius: 11, fontSize: 18, fontWeight: 500, iconSize: 18, iconGap: 8, focusShadow: true,
			background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
			direction: barDir(videoDetailEpisodeOrderFocus),
		}).Style(s.NoShrink(true))

		ui.ScrollView().Key("video-detail-episode-chunks").Style(
			s.Direction(s.Horizontal), s.Overflow(s.ScrollX),
			s.Grow(1), s.MinWidth(0), s.Height(54),
		).TrackScroll(detail.episodeBarScroll).Children(func() {
			ui.Row().Style(s.Height(54), s.Padding(4, 4, 4, 4), s.Gap(10), s.Align(s.Center)).Children(func() {
				for c := range chunks {
					chunkIdx := c
					cid := videoDetailEpisodeChunkFocus(chunkIdx)
					label := episodeChunkLabel(total, detail.episodeReverse, chunkIdx)
					selected := detail.episodeChunk == chunkIdx
					bg := d.subtleFill
					fg := paint(colors.Text.Secondary)
					border := d.subtleBorder
					if selected {
						bg = withAlpha(colors.Accent.Primary, 0x24)
						fg = paint(colors.Accent.Soft)
						border = withAlpha(colors.Accent.Primary, 0x66)
					}
					p.styledButton(label, "", cid, videoDetailSegmentBarRegion, func() {
						p.host.stopCatalogHold()
						detail.episodeChunk = chunkIdx
						if detail.segmentScroll != nil {
							detail.segmentScroll.ScrollTo(0, 0)
						}
						p.host.NotifyVideoDetail()
					}, buttonAppearance{
						height: 46, padding: 18, radius: 11, fontSize: 18, fontWeight: 500, focusShadow: true,
						background: bg, foreground: fg, border: border,
						direction: barDir(cid),
					}).AccessSelected(selected).Style(s.NoShrink(true))
				}
			})
		})
	})
}

func (p *PageContext) videoDetailSegments(detail *videoDetailState) {
	text := p.Assets.Text.Detail
	episodes := videoEpisodes(detail.item.VideoDetails)
	if len(episodes) == 0 {
		p.videoDetailText(text.NoSegments)
		return
	}
	colors := p.Theme.Colors
	current := detail.episodeIndex()
	hasBar := len(episodes) > episodeChunkThreshold
	if hasBar {
		if id, ok := strings.CutPrefix(string(p.State.Focus), "video-detail/segment/"); ok {
			if idx, err := strconv.Atoi(id); err == nil && idx >= 0 && idx < len(episodes) {
				pos := idx
				if detail.episodeReverse {
					pos = len(episodes) - 1 - idx
				}
				wantChunk := min(max(0, pos/episodeChunkSize), episodeChunkCount(len(episodes))-1)
				if wantChunk != detail.episodeChunk {
					detail.episodeChunk = wantChunk
				}
			}
		}
		p.region(videoDetailSegmentsRegion, focusEdges{
			app.Up: {Resolve: func() app.FocusID { return videoDetailEpisodeChunkFocus(detail.episodeChunk) }},
		})
	} else {
		p.region(videoDetailSegmentsRegion, focusEdges{app.Up: {Focus: videoDetailEpisodes.focusID()}})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Margin(25, 0, 18, 0)).Children(func() {
		heading := text.Collection
		if detail.item.Ref.Kind == provider.Course {
			heading = text.CourseUnit
		}
		ui.Text(heading).Style(s.FontSize(24), s.TextColor(paint(colors.Text.Secondary)))
		ui.Spacer().Style(s.Grow(1))
		total := len(episodes)
		playable := playableEpisodeCount(episodes)
		if playable < total {
			ui.Textf("%d / %d", playable, total).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)))
		} else if current >= 0 {
			ui.Textf("%d / %d", current+1, total).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)))
		}
	})
	if hasBar {
		p.videoDetailEpisodeBar(detail, len(episodes))
	}
	visible := detail.visibleEpisodeIndices(len(episodes))
	const columns = 4
	width := (p.Width - 2*videoDetailInset - 48) / columns
	if detail.segmentScroll == nil {
		detail.segmentScroll = ui.NewScrollState()
	}
	rowCount := (len(visible) + columns - 1) / columns
	rowKeys := make([]videoSegmentRowKey, rowCount)
	for i := range rowKeys {
		rowKeys[i] = videoSegmentRowKey{reverse: detail.episodeReverse, chunk: detail.episodeChunk, row: i}
	}
	posOf := func(origIdx int) int {
		return slices.Index(visible, origIdx)
	}
	list := ui.List(rowKeys, func(k videoSegmentRowKey) videoSegmentRowKey { return k }, func(k videoSegmentRowKey, _ ui.ListRow) {
		first := k.row * columns
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Margin(0, 0, 16, 0), s.Align(s.Stretch)).Children(func() {
			for pos := first; pos < min(first+columns, len(visible)); pos++ {
				index := visible[pos]
				p.videoEpisode(detail, episodes[index], index, current == index, width)
			}
		})
	}).Keep(func() []int {
		pinned := make([]int, 0, 5)
		if rowCount > 0 {
			pinned = append(pinned, 0)
		}
		if curPos := posOf(current); curPos >= 0 {
			pinned = append(pinned, curPos/columns)
		}
		if id, ok := strings.CutPrefix(string(p.host.focusSig.Get()), "video-detail/segment/"); ok {
			if index, err := strconv.Atoi(id); err == nil {
				if pos := posOf(index); pos >= 0 {
					r := pos / columns
					if r > 0 {
						pinned = append(pinned, r-1)
					}
					pinned = append(pinned, r)
					if r+1 < rowCount {
						pinned = append(pinned, r+1)
					}
				}
			}
		}
		return pinned
	}).Style(s.Width(s.Fill), s.MaxHeight(p.Height*0.55), s.Padding(0, 0, focusBottomMargin, 0))
	list.Key(fmt.Sprintf("video-detail-segments/%t/%d", detail.episodeReverse, detail.episodeChunk)).TrackScroll(detail.segmentScroll)
	if p.active {
		detail.segmentViewport = list.Element
	}

	ui.Watch(func() app.FocusID {
		return p.host.focusSig.Get()
	}, func(focus, _ app.FocusID) {
		if !p.active || !p.host.reveal {
			return
		}
		if id, ok := strings.CutPrefix(string(focus), "video-detail/segment/"); ok {
			if index, err := strconv.Atoi(id); err == nil {
				if pos := posOf(index); pos >= 0 {
					list.ScrollTo(pos/columns, 0, focusScroll)
				}
			}
		}
	})
}

func videoSegmentFocus(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("video-detail/segment/%d", index))
}

func (p *PageContext) videoEpisode(detail *videoDetailState, segment provider.VideoSegment, index int, selected bool, width float32) {
	d, text := p.uiColors(), p.Assets.Text.Detail
	id := videoSegmentFocus(index)
	unavailable := segment.Unavailable
	locked := !unavailable && segment.Locked
	glyph := "detail/play"
	status := segment.Status
	if unavailable {
		selected = false
		glyph = "lock"
		if status == "" {
			status = text.EpisodeUpcoming
		}
	} else if locked {
		selected = false
		glyph = "lock"
		if status == "" {
			status = text.EpisodeLocked
		}
	} else if selected {
		glyph = "check"
	}

	resolveColors := func(focused bool) (bg, fg, num, ic, sub s.Color) {
		th := p.currentTheme()
		colors, dd := th.Colors, deriveColors(th)
		bg, fg = dd.subtleFill, paint(colors.Text.Secondary)
		num, ic, sub = paint(colors.Text.Muted), paint(colors.Text.Muted), paint(colors.Text.Muted)
		if unavailable {
			bg = withAlpha(colors.Surface.Raised, 0x55)
			fg = paint(colors.Text.Muted)
			num = withAlpha(colors.Text.Muted, 0x99)
			ic = withAlpha(colors.Text.Muted, 0x99)
			sub = withAlpha(colors.Text.Muted, 0x99)
		} else if locked {
			bg = withAlpha(colors.Surface.Raised, 0x66)
			fg = paint(colors.Text.Muted)
			num = withAlpha(colors.Text.Muted, 0xaa)
			ic = withAlpha(colors.Text.Muted, 0xaa)
			sub = withAlpha(colors.Text.Muted, 0xaa)
		} else if selected {
			ic = paint(colors.Accent.Soft)
		}
		if focused {
			bg, fg = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
			num, ic, sub = dd.focusSubtext, dd.focusSubtext, dd.focusSubtext
		}
		return bg, fg, num, ic, sub
	}

	fgAnim := p.animateFocusColor(func() s.Color {
		_, fg, _, _, _ := resolveColors(p.isFocused(id))
		return fg
	})
	ordinal := fmt.Sprintf("%02d", index+1)
	e := ui.Button("").Key(string(id)).Label(ordinal+" "+segment.Title).
		Style(
			s.Width(width), s.MinHeight(82), s.Padding(18, 22), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(13), s.BorderWidth(1), s.BorderColor(d.subtleBorder),
			ui.Animate(&focusColorShadowTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				focused := p.isFocused(id)
				bg, fg, _, _, _ := resolveColors(focused)
				attrs := []s.Attr{s.Background(bg), s.TextColor(fg)}
				if th.Dark {
					sc := s.Transparent
					if focused {
						sc = withAlpha(th.Colors.Overlay.Shadow, 0x55)
					}
					attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: sc}))
				}
				return s.Of(attrs...)
			}),
		).AccessSelected(selected).
		OnClick(func() {
			if unavailable {
				p.dispatch(func() {
					detail.feedback = videoDetailFeedback{text: text.EpisodeUpcomingNotice}
				})
				return
			}
			p.dispatch(func() {
				info := detail.item.VideoDetails
				episodes := videoEpisodes(info)
				if info == nil || index < 0 || index >= len(episodes) {
					return
				}
				seg := episodes[index]
				if seg.Unavailable {
					detail.feedback = videoDetailFeedback{text: text.EpisodeUpcomingNotice}
					return
				}
				if info.SegmentKind == provider.VideoParts {
					detail.part = index
					detail.partSet = true
					detail.resumed = true
					if p.host.Trace {
						log.Printf("video detail part: selected=%d", index+1)
					}
					if seg.Ref != nil || seg.PartID != "" {
						targetRef := detail.item.Ref
						if seg.Ref != nil {
							targetRef = *seg.Ref
						}
						if p.canPlay(targetRef) {
							p.startDetailSegmentPlayback(detail.item, seg, index)
						}
					}
				} else if seg.Ref != nil {
					if p.canPlay(*seg.Ref) {
						p.startDetailSegmentPlayback(detail.item, seg, index)
						return
					}
					if *seg.Ref != detail.item.Ref {
						p.openRelatedVideoDetail(provider.MediaItem{Ref: *seg.Ref, Title: seg.Title}, nil, 0)
					}
				}
			})
		})
	p.bind(e, id, videoDetailSegmentsRegion)
	e.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(17)).Children(func() {
			ui.Text(ordinal).Style(s.FontSize(25), s.FontWeight(450), s.NoShrink(true), s.TextColor(func() s.Color {
				_, _, num, _, _ := resolveColors(p.isFocused(id))
				return num
			}))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(4)).Children(func() {
				ui.Text(segment.Title).Style(s.Width(s.Fill), s.FontSize(21), s.FontWeight(400), s.MaxLines(1), s.TextColor(fgAnim.Get))
				if status != "" {
					ui.Text(status).Style(s.Width(s.Fill), s.FontSize(14), s.MaxLines(1), s.TextColor(func() s.Color {
						_, _, _, _, sub := resolveColors(p.isFocused(id))
						return sub
					}))
				}
			})
			ui.Icon(p.Assets.Icon(glyph)).Style(s.Width(21), s.Height(21), s.NoShrink(true), s.TextColor(func() s.Color {
				_, _, _, ic, _ := resolveColors(p.isFocused(id))
				return ic
			}))
		})
	})
}

func (p *PageContext) videoDetailRelatedArtwork(covers []string, items []provider.MediaItem) []string {
	first := 0
	for index, item := range items {
		if catalogCardFocus(videoDetailRelatedShelf, item.Ref) == p.State.Focus {
			first = max(0, index-homeColumns+2)
			break
		}
	}
	for _, item := range items[first:min(first+homeColumns+1, len(items))] {
		covers = append(covers, item.CoverURL)
		if item.Creator != nil && item.Creator.AvatarURL != "" {
			covers = append(covers, item.Creator.AvatarURL)
		}
	}
	return covers
}

func (p *PageContext) videoDetailRecommendations(info *provider.VideoDetails) {
	text := p.Assets.Text.Detail
	if info == nil || len(info.Related) == 0 {
		p.videoDetailText(text.NoRelated)
		return
	}
	p.region(videoDetailRelatedRegion, focusEdges{app.Up: {Focus: videoDetailRelated.focusID()}})
	detail := &p.host.videoDetail
	if detail.relatedScroll == nil {
		detail.relatedScroll = ui.NewScrollState()
	}
	p.catalogStrip(videoDetailRelatedShelf, info.Related, detail.relatedScroll)
}
