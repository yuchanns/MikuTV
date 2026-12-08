package tvui

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type messagesTabKind uint8

const (
	messagesTabNotifications messagesTabKind = iota
	messagesTabPrivate
)

const (
	privateContactsRegion = "private-contacts"
	privateThreadRegion   = "private-thread"
	privateComposeRegion  = "private-compose"

	privateHistoryFocus  app.FocusID = "messages/private/history"
	privateComposeFocus  app.FocusID = "messages/private/compose"
	privateRetryContacts app.FocusID = "messages/private/retry-contacts"
	privateRetryThread   app.FocusID = "messages/private/retry-thread"

	privateComposeEdit    app.FocusID = "private-compose/edit"
	privateComposeSend    app.FocusID = "private-compose/send"
	privateComposeInput   app.FocusID = "private-compose/input"
	privateComposePreview app.FocusID = "private-compose/preview"

	privatePanelHeight      = 600
	privateContactsWidth    = 360
	privateContactRowHeight = 104
	privateContactRowGap    = 6
	privateContactRowStride = privateContactRowHeight + privateContactRowGap
	privateContactPad       = 15
)

func privateContactFocus(id string) app.FocusID {
	return app.FocusID("messages/private/contact/" + id)
}

type privateMessageDraft struct {
	conversationID string
	peer           provider.PrivatePeer
	editing        bool
	body           string
	input          string
	failure        string
	preview        *ui.ScrollState
}

func (d *privateMessageDraft) previewScroll() *ui.ScrollState {
	if d.preview == nil {
		d.preview = ui.NewScrollState()
	}
	return d.preview
}

func (d *privateMessageDraft) canSend() bool {
	return d.conversationID != "" && strings.TrimSpace(d.body) != ""
}

type privateMessagesUI struct {
	contactScroll *ui.ScrollState
	threadScroll  *ui.ScrollState
	lastConvID    string
	lastRevision  uint64
	stickFrames   int
	draft         privateMessageDraft
}

func (u *privateMessagesUI) contactScrollState() *ui.ScrollState {
	if u.contactScroll == nil {
		u.contactScroll = ui.NewScrollState()
	}
	return u.contactScroll
}

func (u *privateMessagesUI) threadScrollState() *ui.ScrollState {
	if u.threadScroll == nil {
		u.threadScroll = ui.NewScrollState()
	}
	return u.threadScroll
}

func (v *View) selectMessagesTab(tab messagesTabKind) {
	if tab == messagesTabPrivate && (v.PrivateMessages == nil || !v.PrivateMessages.Available()) {
		return
	}
	if tab == messagesTabNotifications && (v.Activity == nil || !v.Activity.Available(provider.AccountNotifications)) {
		return
	}
	v.messagesTab = tab
	if tab == messagesTabPrivate && v.PrivateMessages != nil {
		v.PrivateMessages.EnsureConversations()
	} else if tab == messagesTabNotifications && v.Activity != nil {
		v.Activity.Ensure(messagesQuery(v))
	}
	v.Notify()
}

func (v *View) openCreatorPrivateMessages(creator provider.Creator) {
	if v.PrivateMessages == nil || !v.PrivateMessages.Available() || strings.TrimSpace(creator.ID) == "" {
		return
	}
	v.messagesTab = messagesTabPrivate
	convID := v.PrivateMessages.OpenPeer(provider.PrivatePeer{
		ID:        creator.ID,
		Name:      creator.Name,
		AvatarURL: creator.AvatarURL,
	})
	if !v.State.Push(app.Route{Page: app.AccountMessages}) {
		return
	}
	if v.PrivateMessages.CanSend() {
		v.State.Focus = privateComposeFocus
	} else if convID != "" {
		v.State.Focus = privateContactFocus(convID)
	} else {
		v.State.Focus = privateTab
	}
	v.reveal = true
}

func (p *PageContext) privateReadAllDownTarget() focusDestination {
	if p.host.PrivateMessages != nil {
		if _, ok := p.host.PrivateMessages.ActiveConversation(); ok {
			if p.host.PrivateMessages.CanSend() {
				return focusDestination{Focus: privateComposeFocus, Region: privateComposeRegion}
			}
			return focusDestination{Region: privateThreadRegion}
		}
	}
	return focusDestination{Region: privateContactsRegion}
}

func (p *PageContext) markAllPrivateMessagesRead() {
	if p.host.PrivateMessages == nil || !p.host.PrivateMessages.CanMarkRead() {
		return
	}
	p.host.PrivateMessages.MarkAllRead(func(err error) {
		if err != nil {
			p.host.showNoticeFeedback(p.privateOperationError(err, p.Assets.Text.Activity.PrivateLoadFailed))
			return
		}
		p.host.showNoticeFeedback(p.Assets.Text.Activity.MarkedAllRead)
	})
}

func (p *PageContext) preparePrivateAvatars(conversations []provider.PrivateConversation) {
	if p.host.Catalog == nil || len(conversations) == 0 {
		return
	}
	urls := make([]string, 0, len(conversations))
	for _, conv := range conversations {
		if conv.Peer.AvatarURL != "" {
			urls = append(urls, conv.Peer.AvatarURL)
		}
	}
	if len(urls) != 0 {
		p.host.Catalog.PrepareArtwork(urls)
	}
}

func (p *PageContext) privatePeerAvatar(peer provider.PrivatePeer, size, fontSize float32) {
	colors := p.Theme.Colors
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Background(paint(colors.Surface.Raised))).Children(func() {
		avatar := p.coverImage(peer.AvatarURL)
		ui.Show(func() bool { return avatar() != nil }, func() {
			ui.Image(avatar).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		}, func() {
			if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(peer.Name)); r != utf8.RuneError && r != 0 {
				ui.Text(strings.ToUpper(string(r))).Style(s.FontSize(fontSize), s.FontWeight(500), s.TextColor(paint(colors.Text.Primary)))
				return
			}
			ui.Icon(p.Assets.Icon("user")).Style(s.Width(size*0.48), s.Height(size*0.48), s.TextColor(paint(colors.Text.Secondary)))
		})
	})
}

func formatPrivateTime(ts int64) string {
	if ts <= 0 {
		return ""
	}
	when := time.Unix(ts, 0).Local()
	if when.Year() == time.Now().Local().Year() {
		return when.Format("01-02 15:04")
	}
	return when.Format("2006-01-02 15:04")
}

func (p *PageContext) privateOperationError(err error, fallback string) string {
	if err == nil {
		return ""
	}
	if msg := strings.TrimSpace(provider.MessageOf(err)); msg != "" {
		return msg
	}
	text := p.Assets.Text.Activity
	switch provider.CodeOf(err) {
	case provider.RateLimited:
		return text.PrivateRateLimited
	case provider.Denied:
		return text.PrivatePermissionDenied
	case provider.Network:
		return p.Assets.Text.Auth.NetworkFailed
	case provider.NeedsSignIn, provider.Expired:
		return p.Assets.Text.Auth.AccountExpired
	default:
		return fallback
	}
}

func (p *PageContext) renderPrivateMessages() {
	pm := p.host.PrivateMessages
	d, text := p.uiColors(), p.Assets.Text.Activity
	convs := pm.Conversations()
	active, hasActive := pm.ActiveConversation()
	var thread app.PrivateThreadSnapshot
	if hasActive {
		thread = pm.Thread(active.ID)
	}
	canSend := hasActive && pm.CanSend()

	rightTarget := focusDestination{}
	switch {
	case hasActive && canSend:
		rightTarget = focusDestination{Focus: privateComposeFocus, Region: privateComposeRegion}
	case hasActive && len(thread.Messages) > 0:
		rightTarget = focusDestination{Focus: privateHistoryFocus, Region: privateThreadRegion}
	case hasActive && thread.Phase == app.CatalogFailed:
		rightTarget = focusDestination{Focus: privateRetryThread, Region: privateThreadRegion}
	}

	activeContactTarget := focusDestination{Region: privateContactsRegion}
	if hasActive {
		activeContactTarget = focusDestination{Focus: privateContactFocus(active.ID), Region: privateContactsRegion}
	}

	p.region(privateContactsRegion, focusEdges{
		app.Up:    {Focus: privateTab, Region: noticeTabs},
		app.Right: rightTarget,
	})
	threadDown := focusDestination{}
	if canSend {
		threadDown = focusDestination{Focus: privateComposeFocus, Region: privateComposeRegion}
	}
	p.region(privateThreadRegion, focusEdges{
		app.Up:   {Focus: privateTab, Region: noticeTabs},
		app.Left: activeContactTarget,
		app.Down: threadDown,
	})
	composeUp := focusDestination{Focus: privateTab, Region: noticeTabs}
	switch {
	case hasActive && len(thread.Messages) > 0:
		composeUp = focusDestination{Focus: privateHistoryFocus, Region: privateThreadRegion}
	case hasActive && thread.Phase == app.CatalogFailed:
		composeUp = focusDestination{Focus: privateRetryThread, Region: privateThreadRegion}
	}
	p.region(privateComposeRegion, focusEdges{
		app.Up:   composeUp,
		app.Left: activeContactTarget,
	})

	ui.Row().Key("private-layout").Style(s.Width(s.Fill), s.Height(privatePanelHeight), s.Radius(19), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(d.subtleBorder), s.Background(d.subtleFill)).Children(func() {
		p.renderPrivateContactsPane(convs, active.ID, rightTarget)
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(d.subtleBorder))
		p.renderPrivateThreadPane(active, hasActive, thread, canSend, text, d)
	})
}

func (p *PageContext) renderPrivateContactsPane(convs app.PrivateConversationsSnapshot, activeID string, rightTarget focusDestination) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Activity
	count := len(convs.Conversations)
	contactScroll := p.host.privateUI.contactScrollState()

	type contactWindow struct {
		first, end, focusedIdx int
		needMore               bool
	}
	windowMemo := ui.NewMemo(func() contactWindow {
		scrollY := contactScroll.Y()
		first, end := visibleItemRange(scrollY-privateContactPad, privatePanelHeight, privateContactRowStride, count, 2)
		focusedIdx := -1
		curFocus := p.host.focusSig.Get()
		for idx, conv := range convs.Conversations {
			if curFocus == privateContactFocus(conv.ID) {
				focusedIdx = idx
				break
			}
		}
		needMore := false
		if p.active && count > 0 {
			totalHeight := float32(count)*privateContactRowStride - privateContactRowGap
			nearBottom := end >= count ||
				(focusedIdx >= 0 && focusedIdx >= count-2) ||
				scrollY+privatePanelHeight+2*privateContactRowStride >= totalHeight+2*privateContactPad
			needMore = convs.NextCursor != "" && convs.Phase == app.CatalogReady && nearBottom
		}
		return contactWindow{first: first, end: end, focusedIdx: focusedIdx, needMore: needMore}
	})
	if count > 0 {
		ui.Watch(windowMemo.Get, func(w, _ contactWindow) {
			if p.active {
				p.preparePrivateAvatars(convs.Conversations[w.first:w.end])
				if w.needMore {
					p.host.PrivateMessages.LoadMoreConversations()
				}
			}
		})
	}

	ui.Box().Key("private-contacts-pane").Style(s.Width(privateContactsWidth), s.Height(s.Fill), s.NoShrink(true)).Children(func() {
		ui.ScrollView().Key("private-contacts-scroll").Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(contactScroll).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(privateContactPad), s.Gap(privateContactRowGap)).Children(func() {
				if count > 0 {
					totalHeight := float32(count)*privateContactRowStride - privateContactRowGap
					ui.Box().Key("private-contacts-virtual").Style(s.Width(s.Fill), s.Height(totalHeight)).Children(func() {
						ui.DynamicOn(func() [3]int {
							w := windowMemo.Get()
							extra := -1
							if w.focusedIdx >= 0 && (w.focusedIdx < w.first || w.focusedIdx >= w.end) {
								extra = w.focusedIdx
							}
							return [3]int{w.first, w.end, extra}
						}, func(w [3]int) {
							first, end, focusedIdx := w[0], w[1], w[2]
							for index := first; index < end; index++ {
								conv := convs.Conversations[index]
								p.renderPrivateContactRow(conv, float32(index*privateContactRowStride), conv.ID == activeID, index == count-1 && convs.NextCursor != "", rightTarget)
							}
							if focusedIdx >= 0 && (focusedIdx < first || focusedIdx >= end) {
								conv := convs.Conversations[focusedIdx]
								p.renderPrivateContactRow(conv, float32(focusedIdx*privateContactRowStride), conv.ID == activeID, focusedIdx == count-1 && convs.NextCursor != "", rightTarget)
							}
						})
					})
				}
				switch {
				case convs.Phase == app.CatalogIdle || (convs.Phase == app.CatalogLoading && count == 0):
					ui.Row().Style(s.Width(s.Fill), s.Padding(32, 0), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						p.loadingSpinner(22)
						ui.Text(p.Assets.Text.LoadingTitle).Style(s.FontSize(19), s.TextColor(paint(colors.Text.Muted)))
					})
				case convs.Phase == app.CatalogFailed && count == 0:
					ui.Column().Style(s.Width(s.Fill), s.Padding(28, 12), s.Gap(16), s.Align(s.Center)).Children(func() {
						ui.Text(text.PrivateLoadFailed).Style(s.TextAlign(s.Center), s.FontSize(18), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Secondary)))
						p.button(p.Assets.Text.Retry, privateRetryContacts, privateContactsRegion, func() {
							p.host.PrivateMessages.RetryConversations()
						})
					})
				case count == 0:
					ui.Text(text.EmptyConversations).Style(s.Width(s.Fill), s.Padding(48, 16), s.TextAlign(s.Center), s.FontSize(20), s.TextColor(paint(colors.Text.Muted)))
				}
				if convs.Phase == app.CatalogLoading && convs.Appending {
					ui.Row().Style(s.Width(s.Fill), s.Padding(14, 0), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						p.loadingSpinner(18)
						ui.Text(p.Assets.Text.LoadingTitle).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)))
					})
				} else if convs.Phase == app.CatalogFailed && convs.Appending {
					p.styledButton(p.Assets.Text.Retry, "", privateRetryContacts, privateContactsRegion, func() {
						p.host.PrivateMessages.RetryConversations()
					}, buttonAppearance{
						height: 46, padding: 18, radius: 12, fontSize: 17,
						background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
					}).Style(s.AlignSelf(s.Center), s.Margin(8, 0, 0, 0))
				}
			})
		})
	})
}

func (p *PageContext) renderPrivateContactRow(conv provider.PrivateConversation, top float32, selected, isLastWithMore bool, rightTarget focusDestination) {
	colors := p.Theme.Colors
	id := privateContactFocus(conv.ID)

	preview := conv.Preview
	if preview == "" {
		preview = p.Assets.Text.Activity.PrivateConversation
	}
	label := conv.Peer.Name
	if conv.Unread > 0 {
		label += " " + strconv.Itoa(conv.Unread)
	}

	nameColorFn := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return paint(th.Colors.Focus.Foreground)
		}
		if selected {
			return paint(th.Colors.Accent.Soft)
		}
		return paint(th.Colors.Text.Primary)
	}
	previewColorFn := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return deriveColors(th).focusSubtext
		}
		return paint(th.Colors.Text.Muted)
	}

	btn := ui.Button("").Key(string(id)).Label(label).Style(
		s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(privateContactRowHeight), s.Padding(17, 15), s.Radius(13), s.BorderWidth(0), s.BorderColor(s.Transparent),
		ui.Animate(&focusColorTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			fill := s.Transparent
			if selected {
				fill = deriveColors(th).privateSelectedFill
			}
			if p.isFocused(id) {
				fill = paint(th.Colors.Focus.Background)
			}
			return s.Of(s.Background(fill), s.TextColor(nameColorFn()))
		}),
	).AccessSelected(selected).OnClick(func() {
		p.dispatch(func() { p.host.PrivateMessages.SelectConversation(conv.ID) })
	})
	p.bindDirection(btn, id, privateContactsRegion, func(direction app.Direction) bool {
		if direction == app.Right {
			if p.host.PrivateMessages.ActiveConversationID() != conv.ID {
				p.host.PrivateMessages.SelectConversation(conv.ID)
			}
			target := rightTarget.Focus
			if target == "" && p.host.PrivateMessages.CanSend() {
				target = privateComposeFocus
			}
			if target != "" {
				p.host.moveFocus(target, app.Right, true)
				return true
			}
			return false
		}
		if direction == app.Down && isLastWithMore {
			p.host.PrivateMessages.LoadMoreConversations()
		}
		return false
	})
	btn.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			p.privatePeerAvatar(conv.Peer, 51, 21)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(conv.Peer.Name).Style(s.Width(s.Fill), s.FontSize(21), s.FontWeight(450), s.MaxLines(1), s.TextColor(nameColorFn))
				ui.Text(preview).Style(s.Width(s.Fill), s.Margin(10, 0, 0, 0), s.FontSize(16), s.MaxLines(1), s.TextColor(previewColorFn))
			})
			if conv.Unread > 0 {
				badge := strconv.Itoa(conv.Unread)
				if conv.Unread > 99 {
					badge = "99+"
				}
				ui.Box().Style(s.MinWidth(23), s.Height(23), s.Padding(0, 6), s.NoShrink(true), s.Radius(11.5), s.Align(s.Center), s.Justify(s.Center), s.Background(paint(colors.Accent.Primary))).Children(func() {
					ui.Text(badge).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(paint(colors.Accent.Foreground)))
				})
			}
		})
	})
}

func (p *PageContext) renderPrivateThreadPane(
	active provider.PrivateConversation,
	hasActive bool,
	thread app.PrivateThreadSnapshot,
	canSend bool,
	text accountActivityLabels,
	d uiColors,
) {
	c := ui.Current()
	colors := p.Theme.Colors
	ui.Column().Key("private-thread-pane").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		if !hasActive {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(text.EmptyConversations).Style(s.FontSize(22), s.TextColor(paint(colors.Text.Muted)))
			})
			return
		}

		// Conversation header (91px)
		ui.Box().Key("private-thread-header").Style(s.Width(s.Fill), s.Height(91), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 30), s.Gap(19), s.Align(s.Center)).Children(func() {
				p.privatePeerAvatar(active.Peer, 43, 18)
				ui.Text(active.Peer.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(24), s.FontWeight(450), s.MaxLines(1), s.TextColor(paint(colors.Text.Primary)))
				ui.Text(text.PrivateConversation).Style(s.NoShrink(true), s.FontSize(16), s.TextColor(paint(colors.Text.Muted)))
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(d.subtleBorder))
		})

		// Auto-scroll to bottom when opening a conversation or receiving a newly sent message.
		pui := &p.host.privateUI
		threadScroll := pui.threadScrollState()
		if pui.lastConvID != active.ID || pui.lastRevision != thread.Revision {
			pui.lastConvID = active.ID
			pui.lastRevision = thread.Revision
			pui.stickFrames = 2
		}
		if pui.stickFrames > 0 {
			if maxY := threadScroll.MaxY(); maxY > 0 {
				threadScroll.ScrollTo(0, maxY)
			}
			pui.stickFrames--
			if pui.stickFrames > 0 {
				cancel := c.After(16*time.Millisecond, func() { p.host.Notify() })
				ui.OnCleanup(cancel)
			}
		}

		// Messages scroll viewport
		wrapAttrs := []s.Attr{s.Grow(1), s.Width(s.Fill), s.MinHeight(0)}
		if len(thread.Messages) > 0 {
			wrapAttrs = append(wrapAttrs, s.Dynamic(func() s.Attr {
				if p.isFocused(privateHistoryFocus) {
					return s.Of(s.Radius(12), s.BorderWidth(2), s.BorderColor(paint(p.currentTheme().Colors.Focus.Ring)))
				}
				return s.Of(s.BorderWidth(0), s.BorderColor(s.Transparent))
			}))
		}
		scrollWrap := ui.Box().Key("private-messages-wrap").Style(wrapAttrs...)
		if len(thread.Messages) > 0 {
			scrollWrap.Label(text.PrivateScrollMessages)
			p.bindDirection(scrollWrap, privateHistoryFocus, privateThreadRegion, func(direction app.Direction) bool {
				const step = 140
				curY := threadScroll.Y()
				maxY := threadScroll.MaxY()
				switch direction {
				case app.Up:
					if curY > 1 {
						pui.stickFrames = 0
						nextY := max(0, curY-step)
						threadScroll.ScrollTo(0, nextY)
						if nextY <= step && thread.HasMore && thread.Phase == app.CatalogReady {
							p.host.PrivateMessages.LoadOlderMessages(active.ID)
						}
						return true
					}
					if thread.HasMore {
						if thread.Phase == app.CatalogReady {
							pui.stickFrames = 0
							p.host.PrivateMessages.LoadOlderMessages(active.ID)
						}
						return true
					}
					return false
				case app.Down:
					if curY+1 < maxY {
						pui.stickFrames = 0
						threadScroll.ScrollTo(0, min(maxY, curY+step))
						return true
					}
					if canSend {
						p.host.moveFocus(privateComposeFocus, app.Down, true)
						return true
					}
					return true
				}
				return false
			})
		}

		bubbleMaxW := max(320, (p.Width-186-privateContactsWidth-64)*0.78)
		scrollWrap.Children(func() {
			ui.ScrollView().Key("private-thread-"+active.ID).Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(threadScroll).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(24, 32), s.Gap(18)).Children(func() {
					if thread.Phase == app.CatalogLoading && thread.Prepending {
						ui.Row().Style(s.AlignSelf(s.Center), s.Gap(10), s.Align(s.Center)).Children(func() {
							p.loadingSpinner(18)
							ui.Text(p.Assets.Text.LoadingTitle).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)))
						})
					}
					if thread.Phase == app.CatalogFailed && thread.Prepending {
						ui.Row().Style(s.AlignSelf(s.Center), s.Gap(12), s.Align(s.Center)).Children(func() {
							ui.Text(text.PrivateLoadFailed).Style(s.FontSize(17), s.TextColor(paint(colors.Status.Warning.Foreground)))
							p.styledButton(p.Assets.Text.Retry, "", privateRetryThread, privateThreadRegion, func() {
								p.host.PrivateMessages.RetryMessages(active.ID)
							}, buttonAppearance{
								height: 42, padding: 16, radius: 10, fontSize: 16,
								background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
							})
						})
					}
					switch {
					case (thread.Phase == app.CatalogIdle || thread.Phase == app.CatalogLoading) && len(thread.Messages) == 0:
						ui.Text(p.Assets.Text.LoadingTitle).Style(s.Width(s.Fill), s.Padding(48, 0), s.TextAlign(s.Center), s.FontSize(20), s.TextColor(paint(colors.Text.Muted)))
					case thread.Phase == app.CatalogFailed && len(thread.Messages) == 0:
						ui.Column().Style(s.Width(s.Fill), s.Padding(48, 24), s.Gap(18), s.Align(s.Center)).Children(func() {
							ui.Text(text.PrivateLoadFailed).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
							p.button(p.Assets.Text.Retry, privateRetryThread, privateThreadRegion, func() {
								p.host.PrivateMessages.RetryMessages(active.ID)
							})
						})
					case len(thread.Messages) == 0:
						ui.Text(text.NewConversation).Style(s.Width(s.Fill), s.Padding(64, 24), s.TextAlign(s.Center), s.FontSize(20), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Muted)))
					default:
						for _, msg := range thread.Messages {
							p.renderPrivateBubble(msg, bubbleMaxW, d)
						}
					}
				})
			})
		})

		// Bottom compose trigger (only when source supports writing private messages)
		if canSend {
			ui.Box().Key("private-compose-bar").Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 24, 18, 24)).Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(1), s.Background(d.subtleBorder))
				inkFn := func() s.Color {
					th := p.currentTheme()
					if p.isFocused(privateComposeFocus) {
						return paint(th.Colors.Focus.Foreground)
					}
					return paint(th.Colors.Text.Secondary)
				}
				trigger := ui.Button("").Key(string(privateComposeFocus)).Label(text.WritePrivateMessage).
					Style(
						s.Width(s.Fill), s.Height(48), s.Padding(0, 19), s.Radius(12), s.BorderWidth(1), s.BorderColor(d.subtleBorder),
						ui.Animate(&focusColorTransition),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							bg := deriveColors(th).subtleFill
							if p.isFocused(privateComposeFocus) {
								bg = paint(th.Colors.Focus.Background)
							}
							return s.Of(s.Background(bg), s.TextColor(inkFn()))
						}),
					).
					OnClick(func() { p.dispatch(func() { p.openPrivateCompose(active) }) })
				p.bind(trigger, privateComposeFocus, privateComposeRegion)
				trigger.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(13), s.Align(s.Center)).Children(func() {
						ui.Icon(p.Assets.Icon("comment")).Style(s.Width(22), s.Height(22), s.TextColor(inkFn))
						ui.Text(text.WritePrivateMessage).Style(s.FontSize(20), s.TextColor(inkFn))
					})
				})
			})
		}
	})
}

func (p *PageContext) renderPrivateBubble(msg provider.PrivateMessage, maxW float32, d uiColors) {
	colors := p.Theme.Colors
	align := s.Start
	bg := paint(colors.Surface.Raised)
	border := s.Transparent
	if msg.FromSelf {
		align = s.End
		bg = d.privateOwnBubble
		border = d.privateOwnBorder
	}
	ui.Column().Key("pm-"+msg.ID).Style(s.Width(s.Fill), s.Align(align)).Children(func() {
		bubbleAttrs := []s.Attr{s.MaxWidth(maxW), s.Padding(13, 20), s.Radius(15), s.Background(bg)}
		if border.A != 0 {
			bubbleAttrs = append(bubbleAttrs, s.BorderWidth(1), s.BorderColor(border))
		}
		ui.Box().Style(bubbleAttrs...).Children(func() {
			ui.Text(msg.Body).Style(s.FontSize(23), s.LineHeight(1.65), s.TextColor(paint(colors.Text.Primary)))
		})
		if ts := formatPrivateTime(msg.SentAt); ts != "" {
			ui.Text(ts).Style(s.Margin(8, 4, 0, 4), s.FontSize(14), s.TextColor(paint(colors.Text.Muted)))
		}
	})
}

func (p *PageContext) openPrivateCompose(conv provider.PrivateConversation) {
	if p.host.PrivateMessages == nil || !p.host.PrivateMessages.CanSend() || conv.ID == "" {
		return
	}
	draft := &p.host.privateUI.draft
	if draft.conversationID != conv.ID {
		*draft = privateMessageDraft{
			conversationID: conv.ID,
			peer:           conv.Peer,
		}
	} else {
		draft.peer = conv.Peer
		draft.failure = ""
	}
	if !p.State.Push(app.Route{Page: app.PrivateMessageCompose}) {
		return
	}
	p.editPrivateDraft()
}

func (p *PageContext) editPrivateDraft() {
	if p.host.PrivateMessages != nil && p.host.PrivateMessages.Sending() {
		return
	}
	draft := &p.host.privateUI.draft
	draft.editing, draft.input, draft.failure = true, draft.body, ""
	p.host.moveFocus(privateComposeInput, app.Right, false)
	p.host.Notify()
}

func (p *PageContext) finishPrivateDraftEdit(key ui.TextKey) bool {
	draft := &p.host.privateUI.draft
	return p.finishTextComposeEdit(key, &draft.editing, &draft.body, draft.previewScroll(), draft.canSend, privateComposeEdit, privateComposeSend)
}

func (p *PageContext) sendPrivateDraft() {
	pm := p.host.PrivateMessages
	draft := &p.host.privateUI.draft
	if pm == nil || pm.Sending() || !draft.canSend() {
		return
	}
	draft.failure = ""
	convID := draft.conversationID
	body := draft.body
	pm.SendMessage(convID, body, func(_ provider.PrivateMessage, err error) {
		p.dispatch(func() {
			if err != nil {
				if p.host.privateUI.draft.conversationID == convID {
					p.host.privateUI.draft.failure = p.privateOperationError(err, p.Assets.Text.Activity.PrivateSendFailed)
				}
				return
			}
			p.host.privateUI.draft = privateMessageDraft{}
			if p.State.Page == app.PrivateMessageCompose {
				p.State.Back()
			}
			p.host.showNoticeFeedback(p.Assets.Text.Activity.MessageSent)
		})
	})
}

type privateComposePage struct{}

func (privateComposePage) Render(p *PageContext) {
	p.renderTextComposeModal(p.host.privateMsgSig, func() textComposeModalSpec {
		draft := &p.host.privateUI.draft
		text, detailText, colors := p.Assets.Text.Activity, p.Assets.Text.Detail, p.Theme.Colors
		sending := p.host.PrivateMessages != nil && p.host.PrivateMessages.Sending()
		sendLabel := text.SendMessage
		if sending {
			sendLabel = text.SendingMessage
		}
		return textComposeModalSpec{
			region:  "private-compose-modal",
			eyebrow: "PRIVATE MESSAGE",
			title:   text.WritePrivateMessage,
			renderAuthor: func() {
				p.privatePeerAvatar(draft.peer, 40, 17)
				ui.Text(draft.peer.Name).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
			},
			editing:            draft.editing,
			inputKey:           "private-compose-input",
			input:              &draft.input,
			inputFocus:         privateComposeInput,
			inputPlaceholder:   detailText.KeyboardPlaceholder,
			maxLength:          provider.PrivateMessageLimit,
			onTextKey:          p.finishPrivateDraftEdit,
			body:               draft.body,
			hasDraft:           draft.canSend(),
			previewFocus:       privateComposePreview,
			previewScroll:      draft.previewScroll(),
			previewPlaceholder: text.PrivateDraftPlaceholder,
			mutedPlaceholder:   true,
			failureKey:         "private-compose-failure",
			failure:            draft.failure,
			actionsKey:         "private-compose-actions",
			editLabel:          text.EditMessage,
			editFocus:          privateComposeEdit,
			onEdit:             p.editPrivateDraft,
			sendLabel:          sendLabel,
			sendFocus:          privateComposeSend,
			onSend:             p.sendPrivateDraft,
			sending:            sending,
		}
	})
}
