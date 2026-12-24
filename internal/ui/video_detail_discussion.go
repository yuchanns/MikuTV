package tvui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	videoDiscussionRegion                  = "video-detail/discussion"
	videoDiscussionHot         app.FocusID = "video-discussion/hot"
	videoDiscussionLatest      app.FocusID = "video-discussion/latest"
	videoDiscussionBack        app.FocusID = "video-discussion/back"
	videoDiscussionCompose     app.FocusID = "video-discussion/compose"
	videoDiscussionRetry       app.FocusID = "video-discussion/retry"
	videoDiscussionMoreReplies app.FocusID = "video-discussion/more-replies"
	videoDiscussionVisibleRows             = 10
)

type discussionScrollRequest struct {
	pending bool
	index   int
	align   style.Alignment
}

type videoDiscussionState struct {
	latest, replies               []provider.VideoComment
	showLatest, hasLatest         bool
	focusCommentOnLoad            bool
	root                          *provider.VideoComment
	activeReply                   string
	listScroll, threadScroll      *ui.ScrollState
	listVisFirst, listVisLast     int
	threadVisFirst, threadVisLast int
	listScrollReq                 discussionScrollRequest
	threadScrollReq               discussionScrollRequest
	origin                        app.FocusID
	cancel                        context.CancelFunc
	failed                        bool
	nextPage                      int
	nextHot, nextLatest           int
	hotLoaded                     bool
	failedPage                    int
}

func (d *videoDiscussionState) ensureListScroll() *ui.ScrollState {
	if d.listScroll == nil {
		d.listScroll = ui.NewScrollState()
	}
	return d.listScroll
}

func (d *videoDiscussionState) ensureThreadScroll() *ui.ScrollState {
	if d.threadScroll == nil {
		d.threadScroll = ui.NewScrollState()
	}
	return d.threadScroll
}

func (d *videoDiscussionState) scrollListTo(index int, align style.Alignment) {
	d.listScrollReq = discussionScrollRequest{pending: true, index: index, align: align}
	if index == 0 && d.listScroll != nil {
		d.listScroll.ScrollTo(0, 0)
	}
}

func (d *videoDiscussionState) scrollThreadTo(index int, align style.Alignment) {
	d.threadScrollReq = discussionScrollRequest{pending: true, index: index, align: align}
	if index == 0 && d.threadScroll != nil {
		d.threadScroll.ScrollTo(0, 0)
	}
}

func (s *videoDetailState) videoDiscussion() *videoDiscussionState {
	if s.discussion == nil {
		s.discussion = &videoDiscussionState{}
	}
	return s.discussion
}

func (d *videoDiscussionState) cancelLoad() {
	if d != nil && d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

func (d *videoDiscussionState) clearThread() {
	if d.root != nil {
		d.cancelLoad()
		d.root, d.replies, d.activeReply = nil, nil, ""
		d.failed, d.nextPage = false, 0
		d.threadScroll = nil
		d.threadVisFirst, d.threadVisLast = 0, 0
		d.threadScrollReq = discussionScrollRequest{}
	}
}

func (d *videoDiscussionState) list(info *provider.VideoDetails) []provider.VideoComment {
	if d.showLatest {
		return d.latest
	}
	if info != nil {
		return info.Discussion
	}
	return nil
}

func (d *videoDiscussionState) morePage() int {
	if d.root != nil {
		return d.nextPage
	}
	if d.showLatest {
		return d.nextLatest
	}
	return d.nextHot
}

func commentImageThumbSource(img provider.CommentImage) (location string, backdrop bool) {
	if img.URL != "" && img.FullURL != "" && img.FullURL != img.URL {
		return img.URL, false
	}
	if loc := commentImageBackdropLocation(img); loc != "" {
		return loc, true
	}
	return "", false
}

func appendCommentArtwork(covers []string, comment provider.VideoComment) []string {
	if comment.AvatarURL != "" {
		covers = append(covers, comment.AvatarURL)
	}
	for _, img := range comment.Images {
		if loc, backdrop := commentImageThumbSource(img); loc != "" && !backdrop {
			covers = append(covers, loc)
		}
	}
	return covers
}

func appendCommentBackdrops(backdrops []string, comment provider.VideoComment) []string {
	for _, img := range comment.Images {
		if loc, backdrop := commentImageThumbSource(img); loc != "" && backdrop {
			backdrops = append(backdrops, loc)
		}
	}
	return backdrops
}

func (d *videoDiscussionState) visibleComments(info *provider.VideoDetails) (root *provider.VideoComment, slice []provider.VideoComment) {
	items := d.list(info)
	first, last, prefix := d.listVisFirst, d.listVisLast, 0
	if d.root != nil {
		root = d.root
		items = d.replies
		first, last, prefix = d.threadVisFirst, d.threadVisLast, 1
	}
	if last == 0 && len(items) > 0 {
		last = min(len(items), videoDiscussionVisibleRows)
	}
	first = min(len(items), max(0, first-prefix-2))
	last = min(len(items), max(first, last-prefix+3))
	return root, items[first:last]
}

func (d *videoDiscussionState) artwork(covers []string, info *provider.VideoDetails) []string {
	root, visible := d.visibleComments(info)
	if root != nil {
		covers = appendCommentArtwork(covers, *root)
	}
	for _, item := range visible {
		covers = appendCommentArtwork(covers, item)
	}
	return covers
}

func (d *videoDiscussionState) backdrops(backdrops []string, info *provider.VideoDetails) []string {
	root, visible := d.visibleComments(info)
	if root != nil {
		backdrops = appendCommentBackdrops(backdrops, *root)
	}
	for _, item := range visible {
		backdrops = appendCommentBackdrops(backdrops, item)
	}
	return backdrops
}

func (v *View) prepareDiscussionArtwork(d *videoDiscussionState, info *provider.VideoDetails) {
	if v == nil || v.Catalog == nil || d == nil {
		return
	}
	var covers []string
	if v.State != nil && v.State.Page == app.VideoDetail {
		item := v.videoDetail.item
		if item.CoverURL != "" {
			covers = append(covers, item.CoverURL)
		}
		for _, creator := range item.DetailCreators() {
			if creator.AvatarURL != "" {
				covers = append(covers, creator.AvatarURL)
			}
		}
	} else if v.State != nil && v.State.Page == app.Player {
		cur := v.player.current()
		if cur.item.CoverURL != "" {
			covers = append(covers, cur.item.CoverURL)
		}
		if cur.item.Creator != nil && cur.item.Creator.AvatarURL != "" {
			covers = append(covers, cur.item.Creator.AvatarURL)
		}
	}
	covers = d.artwork(covers, info)
	commentBackdrops := d.backdrops(nil, info)
	if len(covers) > 0 || len(commentBackdrops) > 0 {
		v.Catalog.PrepareArtworkWithBackdrops(covers, commentBackdrops)
	}
	if backdrops := v.lightboxBackdropURLs(); len(backdrops) > 0 {
		v.Catalog.PrepareBackdrops(backdrops)
	}
}

func (d *videoDiscussionState) firstFocus(canRead bool, info *provider.VideoDetails) app.FocusID {
	if d.root != nil {
		return videoDiscussionBack
	}
	if canRead {
		if d.showLatest {
			return videoDiscussionLatest
		}
		return videoDiscussionHot
	}
	if rows := d.list(info); len(rows) != 0 {
		return videoCommentFocus(rows[0].ID)
	}
	return videoDiscussionCompose
}

func videoCommentFocus(id string) app.FocusID { return app.FocusID("video-discussion/comment/" + id) }

func (p *PageContext) canReadVideoDiscussion() bool {
	entry, _ := p.State.Current()
	return entry.Capabilities.Has(provider.ReadVideoComments)
}

func (p *PageContext) canWriteVideoDiscussion() bool {
	entry, _ := p.State.Current()
	return entry.Capabilities.Has(provider.WriteVideoComments)
}

func (v *View) closeVideoThread() {
	d := v.discussionDetail().discussion
	focus := d.origin
	d.clearThread()
	v.moveFocus(focus, app.Up, true)
	v.Notify()
}

func (p *PageContext) openVideoThread(comment provider.VideoComment) {
	v := p.host
	d := v.discussionDetail().videoDiscussion()
	d.cancelLoad()
	d.root, d.replies, d.origin = &comment, slices.Clone(comment.Replies), p.State.Focus
	d.failed, d.nextPage, d.activeReply = false, 0, ""
	d.threadScroll = nil
	d.threadVisFirst, d.threadVisLast = 0, 0
	d.threadScrollReq = discussionScrollRequest{}
	v.moveFocus(videoDiscussionBack, app.Up, p.State.Page != app.VideoDetail)
	if p.State.Page == app.VideoDetail && v.activeScroll != nil {
		scroll := v.activeScroll
		offset := videoDetailTabsTop - videoDetailPanelTabTop + v.videoDetailSectionOffset(scroll)
		scroll.ScrollTo(scroll.X(), offset, focusScroll)
	}
	if p.canReadVideoDiscussion() {
		p.loadVideoDiscussion(d, 1)
	}
	v.Notify()
}

func (d *videoDiscussionState) hasHot(info *provider.VideoDetails) bool {
	return d.hotLoaded || (info != nil && (len(info.Discussion) > 0 || (info.Comments != nil && *info.Comments == 0)))
}

func (p *PageContext) ensureVideoDiscussionHot(detail *videoDetailState) {
	if detail == nil || detail.loading || detail.failure != "" || !p.canReadVideoDiscussion() {
		return
	}
	d := detail.videoDiscussion()
	if !d.showLatest && d.root == nil && d.cancel == nil && !d.failed && !d.hasHot(detail.item.VideoDetails) {
		p.loadVideoDiscussion(d, 0)
	}
}

func (p *PageContext) setVideoDiscussionOrder(latest bool) {
	detail := p.host.discussionDetail()
	d := detail.videoDiscussion()
	hasHot := d.hasHot(detail.item.VideoDetails)
	if d.showLatest == latest && !d.failed && (d.cancel != nil || (latest && d.hasLatest) || (!latest && hasHot)) {
		return
	}
	d.cancelLoad()
	d.showLatest, d.failed = latest, false
	d.focusCommentOnLoad = false
	d.scrollListTo(0, style.Start)
	if latest {
		if !d.hasLatest {
			p.loadVideoDiscussion(d, 0)
		}
	} else if !hasHot && p.canReadVideoDiscussion() {
		p.loadVideoDiscussion(d, 0)
	}
	p.host.Notify()
}

func (p *PageContext) moveVideoDiscussionOrder(d *videoDiscussionState, direction app.Direction, commentID string) bool {
	if !p.canReadVideoDiscussion() || d.root != nil || direction != app.Left && direction != app.Right {
		return false
	}
	latest := direction == app.Right
	if d.showLatest == latest && !d.failed {
		return true
	}
	p.setVideoDiscussionOrder(latest)
	info := p.host.discussionDetail().item.VideoDetails
	focus := d.firstFocus(true, info)
	if commentID != "" {
		rows := d.list(info)
		if len(rows) != 0 {
			focus = videoCommentFocus(rows[0].ID)
			if slices.ContainsFunc(rows, func(row provider.VideoComment) bool { return row.ID == commentID }) {
				focus = videoCommentFocus(commentID)
			}
		} else if d.cancel != nil {
			d.focusCommentOnLoad = true
		}
	}
	p.host.moveFocus(focus, direction, true)
	return true
}

func (p *PageContext) loadVideoDiscussion(d *videoDiscussionState, page int) {
	d.cancelLoad()
	d.failed = false
	query := provider.VideoCommentQuery{Ref: p.host.discussionDetail().item.Ref, Page: page}
	if d.root != nil {
		query.ThreadID = d.root.ID
	} else if d.showLatest {
		query.Order = provider.VideoCommentsLatest
	} else {
		query.Order = provider.VideoCommentsHot
	}
	d.cancel = p.host.Catalog.ReadVideoComments(query, func(result provider.VideoCommentPage, err error) {
		d.cancel = nil
		d.failed = err != nil
		d.failedPage = page
		focusComment := d.focusCommentOnLoad
		d.focusCommentOnLoad = false
		if err != nil {
			p.host.NotifyVideoDetail()
			return
		}
		if query.ThreadID == "" {
			if page == 0 && (p.State.Focus == videoDiscussionHot || p.State.Focus == videoDiscussionLatest) {
				d.scrollListTo(0, style.Start)
			}
			var appended int
			if query.Order == provider.VideoCommentsLatest {
				d.latest, appended = discussionPage(d.latest, result.Comments, page)
				d.hasLatest, d.nextLatest = true, result.NextPage
				if page != 0 && appended == 0 {
					d.nextLatest = 0
				}
				if focusComment && (p.State.Page == app.VideoDetail || p.State.Page == app.Player) && p.State.Focus == videoDiscussionLatest &&
					d.root == nil && d.showLatest && len(d.latest) != 0 {
					p.host.moveFocus(videoCommentFocus(d.latest[0].ID), app.Down, true)
				}
			} else {
				detail := p.host.discussionDetail()
				if detail.item.VideoDetails == nil {
					detail.item.VideoDetails = &provider.VideoDetails{}
				}
				info := detail.item.VideoDetails
				if page == 0 && len(info.Discussion) > 0 {
					info.Discussion, appended = discussionPage(info.Discussion, result.Comments, 1)
				} else {
					info.Discussion, appended = discussionPage(info.Discussion, result.Comments, page)
				}
				d.hotLoaded, d.nextHot = true, result.NextPage
				if page != 0 && appended == 0 {
					d.nextHot = 0
				}
				if focusComment && (p.State.Page == app.VideoDetail || p.State.Page == app.Player) && p.State.Focus == videoDiscussionHot &&
					d.root == nil && !d.showLatest && len(info.Discussion) != 0 {
					p.host.moveFocus(videoCommentFocus(info.Discussion[0].ID), app.Down, true)
				}
			}
			if page != 0 && appended != 0 && p.State.Focus == videoDiscussionMoreReplies {
				items := d.list(p.host.discussionDetail().item.VideoDetails)
				p.host.moveFocus(videoCommentFocus(items[len(items)-appended].ID), app.Down, true)
			}
			p.host.NotifyVideoDetail()
			return
		}
		d.nextPage = result.NextPage
		if page <= 1 {
			d.replies = result.Comments
		} else {
			appended := 0
			for _, row := range result.Comments {
				if !slices.ContainsFunc(d.replies, func(current provider.VideoComment) bool { return current.ID == row.ID }) {
					d.replies = append(d.replies, row)
					appended++
				}
			}
			if appended == 0 {
				d.nextPage = 0
			}
			if p.State.Focus == videoDiscussionMoreReplies && len(result.Comments) != 0 {
				p.host.moveFocus(videoCommentFocus(result.Comments[0].ID), app.Down, true)
			}
		}
		p.host.NotifyVideoDetail()
	})
}

func discussionPage(previous, current []provider.VideoComment, page int) ([]provider.VideoComment, int) {
	if page == 0 {
		return current, len(current)
	}
	known := make(map[string]bool, len(previous))
	for _, row := range previous {
		known[row.ID] = true
	}
	count := 0
	for _, row := range current {
		if !known[row.ID] {
			known[row.ID] = true
			previous = append(previous, row)
			count++
		}
	}
	return previous, count
}

type videoDiscussionLayout struct {
	listTop, listLeft, listRight   float32
	rowRight, rowRightMargin       float32
	avatarSize, avatarGap          float32
	authorSize, metaSize, bodySize float32
	headingHeight, headerCountGap  float32
	headerTitleX, headerTitleY     float32
	player                         bool
}

var detailDiscussionLayout = videoDiscussionLayout{
	listTop: 8, listLeft: 32, listRight: 32, rowRight: 16, rowRightMargin: -16,
	avatarSize: 44, avatarGap: 18, authorSize: 19, metaSize: 15, bodySize: 22, headingHeight: 26, headerCountGap: 18, headerTitleY: 3,
}

var playerDiscussionLayout = videoDiscussionLayout{
	listTop: 11, listLeft: 16, listRight: 8, rowRight: 12, rowRightMargin: 0,
	avatarSize: 40, avatarGap: 16, authorSize: 19, metaSize: 13, bodySize: 20, headingHeight: 24, headerCountGap: 21, headerTitleX: 3, headerTitleY: 1, player: true,
}

func (p *PageContext) videoDetailDiscussion(detail *videoDetailState) {
	d := detail.videoDiscussion()
	colors := p.Theme.Colors
	p.region(videoDiscussionRegion, focusEdges{app.Up: {Focus: videoDetailComments.focusID()}})
	rows := len(d.list(detail.item.VideoDetails))
	if d.root != nil {
		rows = 1 + len(d.replies)
	}
	// Let the page scroll past the video summary before the discussion list scrolls.
	height := float32(max(650, 255+180*min(rows, videoDiscussionVisibleRows)))
	ui.Column().Key("video-discussion").Style(style.Width(style.Fill), style.MaxWidth(1480), style.Height(height), style.Radius(18), style.BorderWidth(1), style.BorderColor(paint(colors.Border.Subtle)), style.Overflow(style.Clip)).Children(func() {
		fill := paint(colors.Surface.Panel)
		p.videoDiscussionHeader(d, detail.item.VideoDetails, fill, detailDiscussionLayout)
		p.videoDiscussionRows(d, detail.item.VideoDetails, detailDiscussionLayout)
		p.videoDiscussionComposer(d, fill)
	})
}

func (p *PageContext) videoDiscussionHeader(d *videoDiscussionState, info *provider.VideoDetails, fill style.Color, layout videoDiscussionLayout) {
	text, colors := p.Assets.Text.Detail, p.Theme.Colors
	ui.Column().Style(style.Width(style.Fill), style.Padding(36, 32, 0, 32), style.Background(fill)).Children(func() {
		if d.root != nil {
			p.videoDiscussionThreadHeader(d)
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Padding(0, 0, 0, layout.headerTitleX), style.Gap(layout.headerCountGap), style.Align(style.Center)).Children(func() {
				ui.Text(text.Comments).Style(style.FontSize(30), style.FontWeight(550), style.TextColor(paint(colors.Text.Primary)), style.Y(layout.headerTitleY)).
					Role(ui.RoleHeading).Level(2)
				if info != nil && info.Comments != nil {
					countY := float32(7)
					if layout.player {
						countY = 5
					}
					ui.Text(videoDetailNumbers.Sprintf("%d", *info.Comments)).Style(style.FontSize(18), style.FontWeight(400), style.TextColor(paint(colors.Text.Muted)), style.Y(countY))
				}
			})
			if p.canReadVideoDiscussion() {
				ui.Row().Style(style.Width(style.Fill), style.Height(51), style.Margin(22, 0, 0, 0), style.Gap(28)).Children(func() {
					p.videoDiscussionSort(text.Hot, videoDiscussionHot, !d.showLatest, false, layout.player)
					p.videoDiscussionSort(text.Latest, videoDiscussionLatest, d.showLatest, true, layout.player)
				})
			}
		}
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(paint(colors.Border.Subtle)))
}

func (p *PageContext) videoDiscussionThreadHeader(d *videoDiscussionState) {
	const padding, iconSize, gap = 7, 22, 8
	text, colors := p.Assets.Text.Detail, p.Theme.Colors
	var count *int64
	if d != nil && d.root != nil {
		count = d.root.ReplyCount
	}
	labelInk := p.animateFocusColor(func() style.Color {
		th := p.currentTheme()
		if p.isFocused(videoDiscussionBack) {
			return paint(th.Colors.Text.Primary)
		}
		return paint(th.Colors.Text.Secondary)
	})
	ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Align(style.Center)).Children(func() {
		button := ui.Button("").Key(string(videoDiscussionBack)).Label(text.AllComments).
			Style(
				style.Height(42), style.Padding(0, padding), style.Radius(8),
				style.BorderWidth(0), style.BorderColor(style.Transparent),
				style.Background(style.Transparent), style.TextColor(labelInk.Get),
			).OnClick(func() { p.dispatch(p.host.closeVideoThread) })
		p.bindDirection(button, videoDiscussionBack, videoDiscussionRegion, func(direction app.Direction) bool {
			if direction == app.Down && d != nil && d.root != nil && len(d.root.Images) > 0 {
				p.host.moveFocus(videoCommentImageFocus(d.root.ID, 0), direction, true)
				return true
			}
			return false
		})
		button.Children(func() {
			ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("detail/back")).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(func() style.Color {
					th := p.currentTheme()
					if p.isFocused(videoDiscussionBack) {
						return paint(th.Colors.Accent.Soft)
					}
					return paint(th.Colors.Text.Muted)
				}))
				ui.Text(text.AllComments).Style(
					style.FontSize(22), style.FontWeight(400),
					style.Dynamic(func() style.Attr {
						c := labelInk.Get()
						return style.Of(style.TextColor(c), ui.TextStroke(22*videoDetailTextStroke, c))
					}),
				)
			})
		})
	})
	if count != nil {
		ui.Textf(text.ReplyCount, *count).Style(style.FontSize(16), style.FontWeight(400), style.TextColor(paint(colors.Text.Muted)), style.Margin(19, 0, 21, padding+iconSize+gap))
	}
}

func (p *PageContext) videoDiscussionSort(label string, id app.FocusID, selected, latest, inPlayer bool) {
	button := ui.Button("").Key(string(id)).Label(label).Style(style.MinWidth(44), style.Height(42), style.Padding(0, 4), style.BorderWidth(0), style.BorderColor(style.Transparent), style.Background(style.Transparent)).Role(ui.RoleTab).AccessSelected(selected).
		OnClick(func() { p.dispatch(func() { p.setVideoDiscussionOrder(latest) }) })
	p.bindDirection(button, id, videoDiscussionRegion, func(direction app.Direction) bool {
		detail := p.host.discussionDetail()
		d := detail.videoDiscussion()
		if direction == app.Left && latest || direction == app.Right && !latest {
			return p.moveVideoDiscussionOrder(d, direction, "")
		}
		if direction != app.Down {
			return false
		}
		rows := d.list(detail.item.VideoDetails)
		if len(rows) == 0 {
			return false
		}
		p.host.moveFocus(videoCommentFocus(rows[0].ID), direction, true)
		return true
	})
	button.Children(func() {
		x := float32(0)
		if inPlayer && !latest {
			x = 3
		}
		ui.Text(label).Style(
			style.FontSize(19), style.FontWeight(400), style.Translate(x, -9),
			style.Dynamic(func() style.Attr {
				th := p.currentTheme()
				ink := paint(th.Colors.Text.Muted)
				if selected || p.isFocused(id) {
					ink = paint(th.Colors.Text.Primary)
				}
				return style.Of(style.TextColor(ink), ui.TextStroke(19*videoDetailTextStroke, ink))
			}),
		)
		p.tabUnderline(selected, id, 0)
	})
}

type discussionRowKey struct {
	kind  uint8 // 0=root, 1=comment, 2=footer
	id    string
	index int
}

func (p *PageContext) videoDiscussionRows(d *videoDiscussionState, info *provider.VideoDetails, layout videoDiscussionLayout) {
	text, colors := p.Assets.Text, p.Theme.Colors
	rows := d.list(info)
	scroll, prefix := d.ensureListScroll(), 0
	req := &d.listScrollReq
	visFirst, visLast := &d.listVisFirst, &d.listVisLast
	if d.root != nil {
		rows = d.replies
		scroll, prefix = d.ensureThreadScroll(), 1
		req = &d.threadScrollReq
		visFirst, visLast = &d.threadVisFirst, &d.threadVisLast
	}
	end := prefix + len(rows)
	empty := len(rows) == 0 && (d.root == nil || d.cancel != nil)
	nextPage := d.morePage()
	needsHotBootstrap := nextPage == 0 && !d.showLatest && d.root == nil && !d.hotLoaded && len(rows) > 0 && p.canReadVideoDiscussion() &&
		(info == nil || info.Comments == nil || int64(len(rows)) < *info.Comments)
	loadingMore := !empty && d.cancel != nil && (nextPage != 0 || d.hotLoaded || d.hasLatest || d.root != nil)
	count := end
	if d.failed || empty || loadingMore {
		count++
	}

	items := make([]discussionRowKey, count)
	for index := range count {
		switch {
		case index < prefix:
			items[index] = discussionRowKey{kind: 0, index: index}
		case index < end:
			items[index] = discussionRowKey{kind: 1, id: rows[index-prefix].ID, index: index}
		default:
			items[index] = discussionRowKey{kind: 2, index: index}
		}
	}

	list := ui.List(items, func(it discussionRowKey) discussionRowKey { return it }, func(it discussionRowKey, _ ui.ListRow) {
		switch index := it.index; {
		case index < prefix:
			p.videoDiscussionThreadRoot(d, layout)
		case index < end:
			p.videoCommentRow(d, rows[index-prefix], layout)
			ui.Box().Style(style.AlignSelf(style.Stretch), style.Height(1), style.Margin(0, layout.rowRightMargin, 0, -16), style.Background(paint(colors.Border.Subtle)))
		case d.failed:
			p.videoDetailText(text.Detail.CommentLoadFailed)
			p.button(text.Retry, videoDiscussionRetry, videoDiscussionRegion, func() {
				p.host.moveFocus(d.firstFocus(p.canReadVideoDiscussion(), info), app.Up, true)
				p.loadVideoDiscussion(d, d.failedPage)
			})
		case empty && d.cancel != nil:
			p.videoDetailText(p.sourceDetailLoading())
		case empty:
			p.videoDetailText(text.Detail.NoComments)
		case loadingMore:
			ui.Row().Style(style.Width(style.Fill), style.Padding(16, 0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				p.loadingSpinner(32)
			})
		}
	}).Keep(func() []int {
		focus := p.host.focusSig.Get()
		if d.root != nil && commentFocusBelongsTo(focus, d.root.ID) {
			return []int{0}
		}
		for i, comment := range rows {
			if commentFocusBelongsTo(focus, comment.ID) {
				return []int{i + prefix}
			}
		}
		return nil
	}).Style(style.Width(style.Fill), style.Grow(1), style.Padding(layout.listTop, layout.listRight, focusBottomMargin, layout.listLeft))
	list.Key(d.root != nil).TrackScroll(scroll)

	if req.pending {
		r := *req
		*req = discussionScrollRequest{}
		if r.index < count {
			list.ScrollTo(r.index, r.align)
		}
	}

	type discWatchKey struct {
		focus  app.FocusID
		bucket int
	}
	ui.Watch(func() discWatchKey {
		return discWatchKey{focus: p.host.focusSig.Get(), bucket: int(scroll.Y() / 120)}
	}, func(k discWatchKey, _ discWatchKey) {
		f, l := list.Visible()
		changed := f != *visFirst || l != *visLast
		*visFirst, *visLast = f, l
		if changed && p.active {
			p.host.prepareDiscussionArtwork(d, info)
		}
		focusedIdx := -1
		for i, comment := range rows {
			if commentFocusBelongsTo(k.focus, comment.ID) {
				focusedIdx = i
				if p.active && p.host.reveal {
					list.ScrollTo(i+prefix, 0, focusScroll)
				}
				break
			}
		}
		if p.active && (nextPage != 0 || needsHotBootstrap) && d.cancel == nil && !d.failed && len(rows) > 0 {
			if l >= end-4 || (focusedIdx >= 0 && focusedIdx >= len(rows)-4) {
				p.loadVideoDiscussion(d, nextPage)
			}
		}
	})
}

func (p *PageContext) videoDiscussionThreadRoot(d *videoDiscussionState, layout videoDiscussionLayout) {
	text, colors, derived := p.Assets.Text.Detail, p.Theme.Colors, p.uiColors()
	top := float32(28)
	if layout.player {
		top = 18
	}
	rootID := d.root.ID
	rootImages := len(d.root.Images)
	ui.Column().Style(style.AlignSelf(style.Stretch), style.Margin(0, -28), style.Background(derived.subtleFill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(top, 28, 2, 28)).Children(func() {
			ui.Text(text.RootComment).Style(style.FontSize(12), style.TextColor(paint(colors.Text.Muted)))
			root := ui.Box().Style(
				style.Width(style.Fill), style.Padding(14, 4, 23, 4), style.Radius(8),
				style.Background(func() style.Color {
					if p.videoCommentActionsFocused(rootID, rootImages) {
						return deriveColors(p.currentTheme()).subtleFill
					}
					return style.Transparent
				}),
			)
			root.Children(func() {
				p.videoCommentContent(*d.root, false, true, layout, func() { p.videoCommentActions(d, *d.root) })
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(7), style.Background(paint(colors.Surface.Canvas)))
	})
}

func (p *PageContext) videoCommentRow(d *videoDiscussionState, comment provider.VideoComment, layout videoDiscussionLayout) {
	id := videoCommentFocus(comment.ID)
	top := float32(20)
	if d.root != nil {
		top = 26
	}
	if d.root != nil && d.activeReply == comment.ID {
		replyImages := len(comment.Images)
		row := ui.Column().Key(comment.ID).Style(
			style.AlignSelf(style.Stretch), style.Padding(top, layout.rowRight, 20, 16),
			style.Margin(0, layout.rowRightMargin, 0, -16), style.Radius(12),
			style.Background(func() style.Color {
				if p.videoCommentActionsFocused(comment.ID, replyImages) {
					return deriveColors(p.currentTheme()).subtleFill
				}
				return style.Transparent
			}),
		)
		row.Children(func() {
			p.videoCommentContent(comment, false, false, layout, func() { p.videoCommentActions(d, comment) })
		})
		return
	}
	button := ui.Button("").Key(string(id)).Label(p.videoCommentAuthor(comment)).Style(
		style.AlignSelf(style.Stretch), style.Padding(top, layout.rowRight, 20, 16),
		style.Margin(0, layout.rowRightMargin, 0, -16), style.Radius(12),
		style.BorderWidth(0), style.BorderColor(style.Transparent),
		ui.Animate(&focusColorTransition),
		style.Dynamic(func() style.Attr {
			th := p.currentTheme()
			bg := style.Transparent
			if p.isFocused(id) {
				bg = paint(th.Colors.Surface.Raised)
			}
			return style.Of(style.Background(bg), style.TextColor(paint(th.Colors.Text.Primary)))
		}),
	).OnClick(func() {
		p.dispatch(func() {
			if d.root == nil {
				p.openVideoThread(comment)
			} else {
				d.activeReply = comment.ID
				if len(comment.Images) > 0 {
					p.host.moveFocus(videoCommentImageFocus(comment.ID, 0), app.Down, true)
				} else {
					p.host.moveFocus(videoCommentReplyFocus(comment.ID), app.Down, true)
				}
			}
		})
	})
	p.bindDirection(button, id, videoDiscussionRegion, func(direction app.Direction) bool {
		if d.root != nil {
			return false
		}
		if p.moveVideoDiscussionOrder(d, direction, comment.ID) {
			return true
		}
		info := p.host.discussionDetail().item.VideoDetails
		rows := d.list(info)
		index := slices.IndexFunc(rows, func(row provider.VideoComment) bool { return row.ID == comment.ID })
		if index < 0 {
			return false
		}
		focus := app.FocusID("")
		switch {
		case direction == app.Up && index > 0:
			focus = videoCommentFocus(rows[index-1].ID)
		case direction == app.Up && p.canReadVideoDiscussion():
			focus = d.firstFocus(true, info)
		case direction == app.Down && index+1 < len(rows):
			focus = videoCommentFocus(rows[index+1].ID)
		case direction == app.Down && p.canWriteVideoDiscussion():
			focus = videoDiscussionCompose
		}
		if focus == "" {
			return false
		}
		p.host.moveFocus(focus, direction, true)
		return true
	})
	button.Children(func() {
		p.videoCommentContent(comment, d.root == nil, false, layout, func() { p.videoCommentSummary(comment) })
	})
}

func (p *PageContext) videoCommentContent(comment provider.VideoComment, preview, isRoot bool, layout videoDiscussionLayout, actions func()) {
	colors := p.Theme.Colors
	name := p.videoCommentAuthor(comment)
	ui.Row().Style(style.Width(style.Fill), style.Gap(layout.avatarGap), style.Align(style.Start)).Children(func() {
		p.videoCommentAvatar(name, comment.AvatarURL, layout.avatarSize, nil, false)
		ui.Column().Style(style.Grow(1), style.Shrink(1)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(layout.headingHeight), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(name).Style(style.FontSize(layout.authorSize), style.FontWeight(400), style.TextColor(paint(colors.Text.Secondary)), style.SingleLine(true))
				if comment.IsCreator {
					ui.Text(p.sourceCreatorMark()).Style(style.Padding(0, 4), style.Radius(3), style.BorderWidth(1), style.BorderColor(withAlpha(colors.Accent.Primary, 0x88)), style.FontSize(11), style.TextColor(paint(colors.Accent.Soft)))
				}
				if comment.Pinned && preview {
					ui.Spacer().Style(style.Grow(1))
					ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
						ui.Icon(p.Assets.Icon("detail/pin")).Style(style.Width(12), style.Height(12), style.TextColor(paint(colors.Text.Muted)))
						ui.Text(p.sourcePinnedLabel()).Style(style.FontSize(11), style.TextColor(paint(colors.Text.Muted)))
					})
				}
			})
			if meta := p.videoCommentMeta(comment); meta != "" {
				ui.Text(meta).Style(style.Margin(3, 0, 0, 0), style.FontSize(layout.metaSize), style.LineHeight(1.5), style.TextColor(paint(colors.Text.Muted)))
			}
			hasBody := strings.TrimSpace(comment.Body) != "" || comment.ReplyToAuthor != ""
			inlineTimestamp := hasBody && !preview && p.videoCommentTimestamp(comment, layout.player)
			if hasBody && !inlineTimestamp {
				bodyAttrs := []style.Attr{
					style.Width(style.Fill), style.FontSize(layout.bodySize), style.FontWeight(400),
					style.LineHeight(1.65), style.Margin(11, 0, 9, 0), style.TextColor(paint(colors.Text.Primary)),
				}
				if layout.player {
					bodyAttrs = append(bodyAttrs, style.Y(3))
				}
				p.videoCommentText(comment).Style(bodyAttrs...)
			}
			if layout.player && hasBody && !preview && !inlineTimestamp {
				p.playbackCommentLinks(comment)
			}
			if len(comment.Images) > 0 {
				p.videoCommentImages(comment, preview, isRoot, layout, hasBody)
			}
			actions()
			if preview {
				p.videoReplyPreview(comment, layout.player)
			}
		})
	})
}

func (p *PageContext) videoCommentText(comment provider.VideoComment) ui.Element {
	if comment.ReplyToAuthor != "" {
		mention := fmt.Sprintf(p.Assets.Text.Detail.ReplyTo, "@"+comment.ReplyToAuthor) + ": "
		return ui.RichText(func() {
			ui.Text(mention).Style(style.TextColor(paint(p.Theme.Colors.Accent.Soft)))
			ui.Text(comment.Body)
		})
	}
	return ui.Text(comment.Body)
}

func (p *PageContext) videoCommentAuthor(comment provider.VideoComment) string {
	if comment.Author != "" {
		return comment.Author
	}
	return p.Assets.Text.Detail.UnknownAuthor
}

func (p *PageContext) videoCommentMeta(comment provider.VideoComment) string {
	var stamp string
	if comment.PublishedAt != 0 {
		text := p.Assets.Text.Detail
		date := time.Unix(comment.PublishedAt, 0).Local()
		age := time.Since(date)
		switch {
		case age < 0 || age >= 7*24*time.Hour:
			stamp = date.Format("2006.01.02")
		case age >= 24*time.Hour:
			stamp = fmt.Sprintf(text.DaysAgo, int(age/(24*time.Hour)))
		case age >= time.Hour:
			stamp = fmt.Sprintf(text.HoursAgo, int(age/time.Hour))
		case age >= time.Minute:
			stamp = fmt.Sprintf(text.MinutesAgo, int(age/time.Minute))
		default:
			stamp = text.JustNow
		}
	}
	if stamp != "" && comment.Location != "" {
		return stamp + " · " + comment.Location
	}
	return stamp + comment.Location
}

func (p *PageContext) videoCommentAvatar(name, url string, size float32, image ui.ImageSource, own bool) {
	colors := p.Theme.Colors
	fill := colors.Surface.Raised
	if own {
		fill = colors.Selected.Background
	}
	imgMemo := ui.NewMemo(func() ui.ImageSource {
		if image != nil {
			return image
		}
		if own && url == "" && p.host != nil && p.host.avatarSig != nil {
			return p.host.avatarSig.Get()
		}
		if url != "" {
			if p.host != nil && p.host.artworkSig != nil {
				p.host.artworkSig.Get()
			}
			if bitmap := p.catalogCover(url); bitmap != nil {
				return bitmap
			}
		}
		return nil
	})
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.Background(paint(fill))).Children(func() {
		ui.Show(func() bool { return imgMemo.Get() != nil }, func() {
			ui.Image(imgMemo).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		}, func() {
			for _, letter := range strings.TrimSpace(name) {
				ui.Text(strings.ToUpper(string(letter))).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Primary)))
				return
			}
			ui.Icon(p.Assets.Icon("detail/user")).Style(style.Width(19), style.Height(19), style.TextColor(paint(colors.Text.Primary)))
		})
	})
}

func (p *PageContext) videoCommentSummary(comment provider.VideoComment) {
	colors := p.Theme.Colors
	likeIcon := "like"
	if comment.Liked {
		likeIcon = "like-filled"
	}
	ui.Row().Style(style.Gap(26), style.Margin(14, 0, 5, 0), style.Align(style.Center)).Children(func() {
		for _, count := range []struct {
			icon  string
			value *int64
		}{{likeIcon, comment.Likes}, {"detail/reply", comment.ReplyCount}} {
			if count.value != nil {
				ui.Row().Style(style.Gap(9), style.Align(style.Center)).Children(func() {
					ui.Icon(p.Assets.Icon(count.icon)).Style(style.Width(18), style.Height(18), style.TextColor(paint(colors.Text.Muted)))
					ui.Text(videoDetailNumbers.Sprintf("%d", *count.value)).Style(style.FontSize(16), style.TextColor(paint(colors.Text.Muted)))
				})
			}
		}
	})
}

func (p *PageContext) videoReplyPreview(comment provider.VideoComment, player bool) {
	text, colors, derived := p.Assets.Text.Detail, p.Theme.Colors, p.uiColors()
	if len(comment.Replies) != 0 {
		reply := comment.Replies[0]
		previewAttrs := []style.Attr{
			style.Width(style.Fill), style.MaxWidth(850), style.Gap(3),
			style.Radius(7), style.Overflow(style.Clip), style.Background(derived.subtleFill),
		}
		if player {
			previewAttrs = append(previewAttrs, style.Margin(10, 0, 0, 0), style.Padding(10, 12))
		} else {
			previewAttrs = append(previewAttrs, style.Margin(15, 0, 0, 0), style.Padding(11, 14, 11, 16))
		}
		ui.Column().Style(previewAttrs...).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(p.videoCommentAuthor(reply)).Style(style.FontSize(14), style.TextColor(paint(colors.Text.Secondary)))
				if reply.IsCreator {
					accent := colors.Accent.Soft
					ui.Text(p.sourceCreatorMark()).Style(style.FontSize(10), style.Padding(0, 3), style.Radius(2), style.BorderWidth(1), style.BorderColor(withAlpha(colors.Accent.Primary, 0x88)), style.TextColor(paint(accent)))
				}
			})
			previewBody := reply.Body
			if strings.TrimSpace(previewBody) == "" && len(reply.Images) > 0 {
				previewBody = commentImagePlaceholder(p.langTagPeek())
			}
			ui.Text(previewBody).Style(style.Width(style.Fill), style.FontSize(15), style.LineHeight(1.6), style.TextColor(paint(colors.Text.Muted)))
		})
	}
	if comment.ReplyCount != nil && *comment.ReplyCount > 0 {
		labelAttrs := []style.Attr{style.FontSize(17), style.TextColor(paint(colors.Accent.Soft))}
		if player {
			labelAttrs = append(labelAttrs, style.Height(36), style.Margin(8, 0, 0, 6))
		} else {
			labelAttrs = append(labelAttrs, style.Margin(14, 0, 3, 6))
		}
		ui.Textf(text.AllReplies, *comment.ReplyCount).Style(labelAttrs...)
	}
}

func commentImagePlaceholder(lang string) string {
	lower := strings.ToLower(lang)
	switch {
	case strings.HasPrefix(lower, "zh"):
		return "[\u56fe\u7247]"
	case strings.HasPrefix(lower, "ja"):
		return "[\u753b\u50cf]"
	default:
		return "[Image]"
	}
}

func commentImageTileSize(img provider.CommentImage, count int, player bool) (float32, float32) {
	if count <= 1 {
		maxW, maxH, minW, minH, defW, defH := float32(360), float32(220), float32(120), float32(90), float32(240), float32(150)
		if player {
			maxW, maxH, minW, minH, defW, defH = 290, 176, 100, 76, 208, 130
		}
		if img.Width <= 0 || img.Height <= 0 {
			return defW, defH
		}
		ar := float32(img.Width) / float32(img.Height)
		ar = min(max(ar, 0.55), 2.2)
		w := maxW
		h := w / ar
		if h > maxH {
			h = maxH
			w = h * ar
		}
		if w < minW {
			w = minW
			h = min(maxH, w/ar)
		}
		if h < minH {
			h = minH
			w = min(maxW, h*ar)
		}
		return w, h
	}
	if count == 2 {
		h, minW, maxW, defW := float32(136), float32(108), float32(236), float32(188)
		if player {
			h, minW, maxW, defW = 104, 96, 196, 148
		}
		if img.Width <= 0 || img.Height <= 0 {
			return defW, h
		}
		ar := float32(img.Width) / float32(img.Height)
		w := min(max(h*ar, minW), maxW)
		return w, h
	}
	if player {
		return 132, 94
	}
	return 176, 124
}

func (p *PageContext) videoCommentImages(comment provider.VideoComment, preview, isRoot bool, layout videoDiscussionLayout, hasBody bool) {
	const maxCols = 3
	gap := float32(10)
	if layout.player {
		gap = 8
	}
	topMargin := float32(4)
	if !hasBody {
		topMargin = 10
	}
	bottomMargin := float32(10)
	if layout.player {
		bottomMargin = 8
	}
	colors := p.Theme.Colors
	placeholderBg := paint(colors.Surface.Raised)
	images := comment.Images
	ui.Column().Key("comment-images-"+comment.ID).Style(
		style.Width(style.Fill),
		style.Margin(topMargin, 0, bottomMargin, 0),
		style.Gap(gap),
	).Children(func() {
		for rowStart := 0; rowStart < len(images); rowStart += maxCols {
			rowEnd := min(len(images), rowStart+maxCols)
			ui.Row().Style(style.Gap(gap), style.Align(style.Start)).Children(func() {
				for idx := rowStart; idx < rowEnd; idx++ {
					img := images[idx]
					tileW, tileH := commentImageTileSize(img, len(images), layout.player)
					url, useBackdrop := commentImageThumbSource(img)
					imgMemo := ui.NewMemo(func() ui.ImageSource {
						if p.host != nil && p.host.artworkSig != nil {
							p.host.artworkSig.Get()
						}
						if bmp := p.catalogCover(url); bmp != nil {
							return bmp
						}
						if useBackdrop {
							if bmp := p.catalogBitmap(catalogImageKey{location: url, backdrop: true}); bmp != nil {
								return bmp
							}
						}
						return nil
					})
					renderInner := func() {
						ui.Show(func() bool { return imgMemo.Get() != nil }, func() {
							ui.Image(imgMemo).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
						})
					}
					if preview {
						ui.Box().Key(fmt.Sprintf("comment-img-preview/%s/%d", comment.ID, idx)).Style(
							style.Width(tileW), style.Height(tileH),
							style.Radius(8), style.Overflow(style.Clip),
							style.Background(placeholderBg),
							style.NoShrink(true),
						).Children(renderInner)
						continue
					}
					id := videoCommentImageFocus(comment.ID, idx)
					imageIdx := idx
					row := imageIdx / maxCols
					col := imageIdx % maxCols
					btn := ui.Button("").Key(string(id)).Label(fmt.Sprintf("Image %d", idx+1)).Style(
						style.Width(tileW), style.Height(tileH),
						style.Padding(0), style.Radius(8), style.Overflow(style.Clip),
						style.Background(placeholderBg),
						style.NoShrink(true),
						ui.Animate(&focusColorShadowTransition),
						style.Dynamic(func() style.Attr {
							th := p.currentTheme()
							if p.isFocused(id) {
								return style.Of(
									style.BorderWidth(3),
									style.BorderColor(paint(th.Colors.Focus.Ring)),
									style.Shadow(style.BoxShadow{Y: 6, Blur: 24, Color: withAlpha(th.Colors.Overlay.Shadow, 0x66)}),
								)
							}
							return style.Of(
								style.BorderWidth(1),
								style.BorderColor(paint(th.Colors.Border.Subtle)),
							)
						}),
					).OnClick(func() {
						p.dispatch(func() {
							p.host.openCommentLightbox(comment.Images, imageIdx, id)
						})
					})
					p.bindDirection(btn, id, videoDiscussionRegion, func(direction app.Direction) bool {
						switch direction {
						case app.Left:
							if col > 0 {
								p.host.moveFocus(videoCommentImageFocus(comment.ID, imageIdx-1), direction, true)
								return true
							}
						case app.Right:
							if col+1 < maxCols && imageIdx+1 < len(images) {
								p.host.moveFocus(videoCommentImageFocus(comment.ID, imageIdx+1), direction, true)
								return true
							}
						case app.Up:
							if row > 0 {
								p.host.moveFocus(videoCommentImageFocus(comment.ID, imageIdx-maxCols), direction, true)
								return true
							}
							if isRoot {
								p.host.moveFocus(videoDiscussionBack, direction, true)
								return true
							}
						case app.Down:
							if (row+1)*maxCols < len(images) {
								target := min(len(images)-1, imageIdx+maxCols)
								p.host.moveFocus(videoCommentImageFocus(comment.ID, target), direction, true)
								return true
							}
							if target := p.firstVideoCommentActionFocus(comment.ID); target != "" {
								p.host.moveFocus(target, direction, true)
								return true
							}
						}
						return false
					})
					btn.Children(renderInner)
				}
			})
		}
	})
}
