package tvui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	videoCommentEdit    app.FocusID = "video-comment-compose/edit"
	videoCommentSend    app.FocusID = "video-comment-compose/send"
	videoCommentInput   app.FocusID = "video-comment-compose/input"
	videoCommentPreview app.FocusID = "video-comment-compose/preview"
)

type videoCommentDraft struct {
	editing            bool
	title, body, input string
	thread, reply      string
	failure            string
	preview            *ui.ScrollState
}

func (d *videoCommentDraft) previewScroll() *ui.ScrollState {
	if d.preview == nil {
		d.preview = ui.NewScrollState()
	}
	return d.preview
}

type videoCommentComposePage struct{}

func videoCommentReplyFocus(id string) app.FocusID {
	return app.FocusID("video-discussion/reply/" + id)
}

func videoCommentVoteFocus(icon, id string) app.FocusID {
	return app.FocusID("video-discussion/" + icon + "/" + id)
}

func videoCommentImageFocus(commentID string, index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("video-discussion/image/%s/%d", commentID, index))
}

func commentFocusBelongsTo(focus app.FocusID, commentID string) bool {
	if focus == videoCommentFocus(commentID) ||
		focus == videoCommentReplyFocus(commentID) ||
		focus == videoCommentVoteFocus("like", commentID) ||
		focus == videoCommentVoteFocus("dislike", commentID) {
		return true
	}
	return strings.HasPrefix(string(focus), "video-discussion/image/"+commentID+"/")
}

func (p *PageContext) videoCommentActionsFocused(comment string, imageCount int) bool {
	if p.isFocused(videoCommentReplyFocus(comment)) ||
		p.isFocused(videoCommentVoteFocus("like", comment)) ||
		p.isFocused(videoCommentVoteFocus("dislike", comment)) {
		return true
	}
	for i := range imageCount {
		if p.isFocused(videoCommentImageFocus(comment, i)) {
			return true
		}
	}
	return false
}

func (p *PageContext) videoDiscussionComposer(d *videoDiscussionState, fill s.Color) {
	if !p.canWriteVideoDiscussion() {
		return
	}
	colors, derived, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Detail
	label := text.CommentPlaceholder
	if d.root != nil {
		label = fmt.Sprintf(text.ReplyTo, p.videoCommentAuthor(*d.root))
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(paint(colors.Border.Subtle)))
	ui.Row().Style(s.Width(s.Fill), s.Height(88), s.Padding(18, 28, 22, 28), s.Gap(12), s.Align(s.Center), s.Background(fill)).Children(func() {
		p.videoCommentAvatar(p.videoCommentAccount().Name, "", 34, p.host.avatarImage, true)
		button := ui.Button("").Key(string(videoDiscussionCompose)).Label(label).Style(
			s.Grow(1), s.Height(48), s.Padding(0, 14), s.Radius(11), s.BorderWidth(1), s.BorderColor(derived.subtleBorder),
			ui.Animate(&focusColorShadowTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				dd := deriveColors(th)
				focused := p.isFocused(videoDiscussionCompose)
				bg, ink := dd.subtleFill, paint(th.Colors.Text.Secondary)
				if focused {
					bg, ink = paint(th.Colors.Focus.Background), paint(th.Colors.Focus.Foreground)
				}
				attrs := []s.Attr{s.Background(bg), s.TextColor(ink)}
				if th.Dark {
					sc := s.Transparent
					if focused {
						sc = withAlpha(th.Colors.Overlay.Shadow, 0x55)
					}
					attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: sc}))
				}
				return s.Of(attrs...)
			}),
		).OnClick(func() { p.dispatch(func() { p.openVideoComment(d.root, d.root) }) })
		p.bindDirection(button, videoDiscussionCompose, videoDiscussionRegion, func(direction app.Direction) bool {
			if direction != app.Up || d.root != nil {
				return false
			}
			rows := d.list(p.host.discussionDetail().item.VideoDetails)
			if len(rows) == 0 {
				return false
			}
			p.host.moveFocus(videoCommentFocus(rows[len(rows)-1].ID), direction, true)
			return true
		})
		button.Children(func() {
			gap := float32(10)
			if p.Location.Page == app.Player {
				gap = 16
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(gap), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("detail/comment")).Style(s.Width(20), s.Height(20))
				ui.Text(label).Style(s.FontSize(17))
			})
		})
	})
}

func (p *PageContext) firstVideoCommentActionFocus(commentID string) app.FocusID {
	entry, _ := p.State.Current()
	if entry.Capabilities.Has(provider.EditVideo) {
		return videoCommentVoteFocus("like", commentID)
	}
	if p.canWriteVideoDiscussion() {
		return videoCommentVoteFocus("dislike", commentID)
	}
	return ""
}

func (p *PageContext) videoCommentActions(d *videoDiscussionState, comment provider.VideoComment) {
	text, colors := p.Assets.Text.Detail, p.Theme.Colors
	entry, _ := p.State.Current()
	var upToImage app.FocusID
	if n := len(comment.Images); n > 0 {
		upToImage = videoCommentImageFocus(comment.ID, ((n-1)/3)*3)
	}
	var actionDir func(app.Direction) bool
	if upToImage != "" {
		actionDir = func(direction app.Direction) bool {
			if direction == app.Up {
				p.host.moveFocus(upToImage, direction, true)
				return true
			}
			return false
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Gap(12), s.Align(s.Center)).Children(func() {
		if entry.Capabilities.Has(provider.EditVideo) {
			label := text.Like
			if comment.Liked {
				label = text.Liked
			}
			count := ""
			if comment.Likes != nil {
				count = videoDetailNumbers.Sprintf("%d", *comment.Likes)
			}
			p.videoCommentVote(label, count, "like", comment.ID, comment.Liked, actionDir, func() { p.toggleVideoCommentLike(comment) })
		}
		if p.canWriteVideoDiscussion() {
			p.videoCommentVote(text.Dislike, "", "dislike", comment.ID, comment.Disliked, actionDir, func() {
				p.withVideoAccountFor(provider.WriteVideoComments, text.Dislike, func() {
					p.editVideo(provider.VideoEdit{Ref: p.host.discussionDetail().item.Ref, Interaction: provider.VideoReplyDislike,
						Enabled: !comment.Disliked, ReplyID: comment.ID})
				})
			})
			p.styledButton(text.Reply, "", videoCommentReplyFocus(comment.ID), videoDiscussionRegion,
				func() { p.openVideoComment(d.root, &comment) }, buttonAppearance{
					background: s.Transparent, foreground: paint(colors.Text.Muted),
					height: 46, padding: 12, radius: 7, fontSize: 17, focusShadow: true,
					direction: actionDir,
				}).Style(s.Margin(0, 0, 0, 4), s.AlignSelf(s.Center))
		}
	})
}

func (p *PageContext) videoCommentVote(label, count, icon, comment string, selected bool, direction func(app.Direction) bool, action func()) {
	glyph := "detail-vote/" + icon
	if selected {
		glyph = icon + "-filled"
	}
	id := videoCommentVoteFocus(icon, comment)
	e := ui.Button("").Key(string(id)).Label(strings.TrimSpace(label+" "+count)).Style(
		s.Height(46), s.MinWidth(46), s.Padding(0, 12), s.Radius(7), s.BorderWidth(0), s.BorderColor(s.Transparent),
		ui.Animate(&focusColorShadowTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			focused := p.isFocused(id)
			bg, ink := s.Transparent, paint(th.Colors.Text.Muted)
			if focused {
				bg, ink = paint(th.Colors.Focus.Background), paint(th.Colors.Focus.Foreground)
			}
			attrs := []s.Attr{s.Background(bg), s.TextColor(ink)}
			if th.Dark {
				sc := s.Transparent
				if focused {
					sc = withAlpha(th.Colors.Overlay.Shadow, 0x55)
				}
				attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 8, Blur: 36, Color: sc}))
			}
			return s.Of(attrs...)
		}),
	).OnClick(func() { p.dispatch(action) })
	if direction != nil {
		p.bindDirection(e, id, videoDiscussionRegion, direction)
	} else {
		p.bind(e, id, videoDiscussionRegion)
	}
	e.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(p.Assets.Icon(glyph)).Style(s.Width(17), s.Height(17))
			if count != "" {
				ui.Text(count).Style(s.FontSize(17))
			}
		})
	})
}

func (d *videoDiscussionState) updateVote(hot []provider.VideoComment, request provider.VideoEdit) {
	update := func(comment *provider.VideoComment) {
		if comment.ID != request.ReplyID {
			return
		}
		liked := comment.Liked
		if request.Interaction == provider.VideoReplyLike {
			comment.Liked = request.Enabled
			if request.Enabled {
				comment.Disliked = false
			}
		} else {
			comment.Disliked = request.Enabled
			if request.Enabled {
				comment.Liked = false
			}
		}
		if comment.Likes != nil && liked != comment.Liked {
			count := max(0, *comment.Likes-1)
			if comment.Liked {
				count = *comment.Likes + 1
			}
			comment.Likes = &count
		}
	}
	if d.root != nil {
		update(d.root)
	}
	for _, rows := range [][]provider.VideoComment{hot, d.latest, d.replies} {
		for i := range rows {
			update(&rows[i])
			for j := range rows[i].Replies {
				update(&rows[i].Replies[j])
			}
		}
	}
}

func (p *PageContext) videoCommentAccount() provider.Account {
	account, _ := currentAccount(p.host.Auth.Accounts())
	return account
}

func (p *PageContext) openVideoComment(thread, reply *provider.VideoComment) {
	text := p.Assets.Text.Detail
	if !p.canWriteVideoDiscussion() {
		return
	}
	p.withVideoAccountFor(provider.WriteVideoComments, text.WriteComment, func() {
		if thread != nil && p.host.discussionDetail().videoDiscussion().root == nil {
			p.openVideoThread(*thread)
		}
		if !p.State.Push(app.Route{Page: app.VideoCommentCompose}) {
			return
		}
		draft := videoCommentDraft{title: text.WriteComment, preview: ui.NewScrollState()}
		if thread != nil && reply != nil {
			draft.title = fmt.Sprintf(text.ReplyTo, p.videoCommentAuthor(*reply))
			draft.thread, draft.reply = thread.ID, reply.ID
		}
		p.host.discussionDetail().draft = draft
		p.editVideoCommentDraft()
	})
}

func (p *PageContext) editVideoCommentDraft() {
	v := p.host
	if v.discussionDetail().operation != nil {
		return
	}
	draft := &v.discussionDetail().draft
	draft.editing, draft.input, draft.failure = true, draft.body, ""
	v.moveFocus(videoCommentInput, app.Right, false)
	v.Notify()
}

func (p *PageContext) finishVideoCommentEdit(key ui.TextKey) bool {
	draft := &p.host.discussionDetail().draft
	return p.finishTextComposeEdit(key, &draft.editing, &draft.body, draft.previewScroll(), draft.canSend, videoCommentEdit, videoCommentSend)
}

func (p *PageContext) finishTextComposeEdit(
	key ui.TextKey,
	editing *bool,
	body *string,
	preview *ui.ScrollState,
	canSend func() bool,
	editFocus, sendFocus app.FocusID,
) bool {
	switch key.Key {
	case ui.KeyEnter:
		*body = key.Text()
		if preview != nil {
			preview.ScrollTo(0, 0)
		}
	case ui.KeyEscape:
	default:
		return false
	}
	*editing = false
	focus := editFocus
	if key.Key == ui.KeyEnter && canSend() {
		focus = sendFocus
	}
	p.host.moveFocus(focus, app.Right, true)
	p.host.Notify()
	return true
}

func (d *videoCommentDraft) canSend() bool {
	return strings.TrimSpace(d.body) != ""
}

type textComposeModalSpec struct {
	region             string
	eyebrow            string
	title              string
	renderAuthor       func()
	editing            bool
	inputKey           string
	input              *string
	inputFocus         app.FocusID
	inputPlaceholder   string
	maxLength          int
	onTextKey          func(ui.TextKey) bool
	body               string
	hasDraft           bool
	previewFocus       app.FocusID
	previewScroll      *ui.ScrollState
	previewPlaceholder string
	mutedPlaceholder   bool
	failureKey         string
	failure            string
	actionsKey         string
	editLabel          string
	editFocus          app.FocusID
	onEdit             func()
	sendLabel          string
	sendFocus          app.FocusID
	onSend             func()
	sending            bool
}

func (p *PageContext) renderTextComposeModal(domainSig *ui.Signal[uint64], specFn func() textComposeModalSpec) {
	v := p.host
	initial := specFn()
	p.region(initial.region, nil)

	isEditing := ui.NewMemo(func() bool {
		domainSig.Get()
		return specFn().editing
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Font(p.uiFont),
	).Lang(p.langTag).Children(func() {
		ui.Dynamic(func() {
			domainSig.Get()
			v.localeSig.Get()
			p.Theme = p.currentTheme()
			spec := specFn()
			p.framelessHeader(spec.eyebrow, "comment", spec.title, "")
			ui.Row().Style(s.Gap(15), s.Align(s.Center), s.Margin(0, 0, 24, 0)).Children(func() {
				spec.renderAuthor()
			})
		})

		ui.Show(isEditing, func() {
			spec := specFn()
			inputSig := ui.NewSignal(*spec.input)
			field := ui.TextInput(inputSig).
				Placeholder(spec.inputPlaceholder).MaxLength(spec.maxLength).
				ReturnKey(ui.ReturnDone).
				OnChange(func() {
					*spec.input = inputSig.Peek()
				}).
				OnTextKey(spec.onTextKey).
				Label(spec.title)
			el := field.Key(spec.inputKey).Style(s.Width(s.Fill), s.Height(105), s.FontSize(29))
			p.bindTextInput(el, spec.inputFocus, spec.region)
			if p.active {
				el.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		}, func() {
			ui.Dynamic(func() {
				domainSig.Get()
				v.localeSig.Get()
				p.Theme = p.currentTheme()
				colors := p.Theme.Colors
				spec := specFn()
				body := spec.body
				ink := paint(colors.Text.Primary)
				if !spec.hasDraft {
					body = spec.previewPlaceholder
					if spec.mutedPlaceholder {
						ink = paint(colors.Text.Muted)
					}
				}
				preview := ui.ScrollView().Key(string(spec.previewFocus)).Style(s.Width(s.Fill), s.MinHeight(101), s.MaxHeight(174)).
					TrackScroll(spec.previewScroll)
				preview.Children(func() {
					ui.Text(body).Style(s.Width(s.Fill), s.Padding(17, 0, 0, 0), s.FontSize(29), s.LineHeight(1.8), s.TextColor(ink))
				})
				if spec.hasDraft {
					p.bindDraftPreview(preview, spec.previewFocus, spec.region, spec.previewScroll, spec.editFocus, 92)
				}
			})
		})

		ui.Dynamic(func() {
			domainSig.Get()
			v.localeSig.Get()
			p.Theme = p.currentTheme()
			colors := p.Theme.Colors
			spec := specFn()
			ui.Textf("%d / %d", ui.UTF16Len(spec.body), spec.maxLength).
				Style(s.AlignSelf(s.End), s.Margin(10, 0, 0, 0), s.FontSize(16), s.TextColor(paint(colors.Text.Muted)))
			if spec.failure != "" {
				failText := ui.Text(spec.failure).Style(s.Margin(10, 0, 0, 0), s.FontSize(18), s.TextColor(paint(colors.Status.Warning.Foreground)))
				if spec.failureKey != "" {
					failText.Key(spec.failureKey)
				}
			}
			actions := ui.Row().Style(s.Gap(16), s.Margin(36, 0, 0, 0), s.AlignSelf(s.Start))
			if spec.actionsKey != "" {
				actions.Key(spec.actionsKey)
			}
			actions.Children(func() {
				editBtn := p.styledButton(spec.editLabel, "", spec.editFocus, spec.region, spec.onEdit, p.framelessButtonAppearance())
				if spec.sending {
					editBtn.AccessDisabled(true)
				}
				disabled := !spec.hasDraft || spec.sending
				sendBtn := p.styledButton(spec.sendLabel, "send", spec.sendFocus, spec.region, spec.onSend, p.framelessButtonAppearance()).
					Disabled(!spec.hasDraft).AccessDisabled(spec.sending).DimDisabled(false)
				if disabled {
					sendBtn.Style(s.Opacity(0.35))
				}
			})
		})
	})
}

func (videoCommentComposePage) Render(p *PageContext) {
	p.renderTextComposeModal(p.host.videoDetailSig, func() textComposeModalSpec {
		detail := p.host.discussionDetail()
		draft := &detail.draft
		text, colors := p.Assets.Text.Detail, p.Theme.Colors
		account := p.videoCommentAccount()
		return textComposeModalSpec{
			region:  "video-comment-compose",
			eyebrow: "DISCUSSION \u00b7 COMPOSE",
			title:   draft.title,
			renderAuthor: func() {
				p.videoCommentAvatar(account.Name, "", 40, p.host.avatarImage, true)
				ui.Text(account.Name).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
			},
			editing:            draft.editing,
			inputKey:           "video-comment-input",
			input:              &draft.input,
			inputFocus:         videoCommentInput,
			inputPlaceholder:   text.KeyboardPlaceholder,
			maxLength:          provider.VideoCommentLimit,
			onTextKey:          p.finishVideoCommentEdit,
			body:               draft.body,
			hasDraft:           draft.canSend(),
			previewFocus:       videoCommentPreview,
			previewScroll:      draft.previewScroll(),
			previewPlaceholder: text.CommentInput,
			failure:            draft.failure,
			editLabel:          text.EditComment,
			editFocus:          videoCommentEdit,
			onEdit:             p.editVideoCommentDraft,
			sendLabel:          text.PostComment,
			sendFocus:          videoCommentSend,
			onSend:             p.postVideoComment,
			sending:            detail.operation != nil,
		}
	})
}

func (p *PageContext) bindDraftPreview(preview ui.Element, id app.FocusID, region string, scroll *ui.ScrollState, edit app.FocusID, step float32) {
	p.bindDirection(preview, id, region, func(direction app.Direction) bool {
		curY := scroll.Y()
		next := curY
		switch direction {
		case app.Up:
			next = max(0, next-step)
		case app.Down:
			next = min(scroll.MaxY(), next+step)
		case app.Left:
			p.host.moveFocus(edit, direction, true)
			return true
		}
		if next == curY {
			return false
		}
		scroll.ScrollTo(scroll.X(), next, focusScroll)
		return true
	})
	preview.Style(s.Dynamic(func() s.Attr {
		if p.isFocused(id) {
			return s.Of(s.Radius(10), s.BorderWidth(2), s.BorderColor(paint(p.currentTheme().Colors.Focus.Ring)))
		}
		return s.Of(s.BorderWidth(0), s.BorderColor(s.Transparent))
	}))
}

func (p *PageContext) postVideoComment() {
	v := p.host
	detail := v.discussionDetail()
	draft := &detail.draft
	if detail.operation != nil || !draft.canSend() {
		return
	}
	request := provider.VideoEdit{
		Ref: detail.item.Ref, Interaction: provider.VideoPostComment, Body: draft.body,
		ThreadID: draft.thread, ReplyID: draft.reply,
	}
	revision := p.State.Revision
	draft.failure = ""
	detail.operation = v.Catalog.EditVideo(request, func(result provider.VideoEditResult, err error) {
		detail.operation = nil
		if err != nil {
			if p.State.Revision == revision && !p.reopenVideoSignIn(err, nil) {
				draft.failure = p.videoOperationError(err, p.Assets.Text.Detail.UpdateFailed)
			}
			v.Notify()
			return
		}
		if p.State.Page == app.VideoCommentCompose {
			p.State.Back()
		}
		d := detail.videoDiscussion()
		if request.ThreadID == "" && d.root == nil {
			if info := detail.item.VideoDetails; info != nil && info.Comments != nil {
				count := *info.Comments + 1
				info.Comments = &count
			}
			d.showLatest = true
			d.scrollListTo(0, s.Start)
			if result.Comment != nil {
				d.latest = append([]provider.VideoComment{*result.Comment}, d.latest...)
				if detail.tab == videoDetailComments {
					v.moveFocus(videoCommentFocus(result.Comment.ID), app.Up, true)
				}
			}
			p.loadVideoDiscussion(d, 0)
		} else if d.root != nil && d.root.ID == request.ThreadID {
			if d.root.ReplyCount != nil {
				count := *d.root.ReplyCount + 1
				d.root.ReplyCount = &count
			}
			if result.Comment != nil {
				d.replies = append(d.replies, *result.Comment)
				d.scrollThreadTo(len(d.replies), 0)
				v.moveFocus(videoCommentFocus(result.Comment.ID), app.Down, false)
			} else {
				p.loadVideoDiscussion(d, 1)
			}
		}
		detail.feedback = videoDetailFeedback{text: p.Assets.Text.Detail.CommentPosted}
		v.Notify()
	})
}
