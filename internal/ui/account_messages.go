package tvui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	noticeTab         app.FocusID = "messages/tab/notifications"
	privateTab        app.FocusID = "messages/tab/private"
	noticeReadAll     app.FocusID = "messages/read-all"
	noticeStatus      app.FocusID = "messages/status"
	noticeOpenTarget  app.FocusID = "messages/open-target"
	noticeOpenCreator app.FocusID = "messages/open-creator"
	noticePage        app.Page    = "account-notice"
	noticeTabs                    = "notice-tabs"
	noticeActions                 = "notice-actions"
	noticeFiltersArea             = "notice-filters"
	noticeRows                    = "notice-rows"
	noticeFooter                  = "notice-footer"
	noticeListTop                 = 376
	noticeRowHeight               = 159
)

func (v *View) showNoticeFeedback(text string) {
	if text == "" {
		return
	}
	v.noticeFeedback = videoDetailFeedback{text: text}
	v.Notify()
}

type accountMessagesPage struct{}

func (accountMessagesPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.activitySig.Get()
		v.privateMsgSig.Get()
		v.authSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderAccountMessages()
	})
}

func (p *PageContext) renderAccountMessages() {
	text, colors, d := p.Assets.Text.Activity, p.Theme.Colors, p.uiColors()
	hasNotifications := p.host.Activity != nil && p.host.Activity.Available(provider.AccountNotifications)
	hasPrivate := p.host.PrivateMessages != nil && p.host.PrivateMessages.Available()
	if !hasNotifications && !hasPrivate {
		p.region(noticeFooter, nil)
		p.libraryEmpty("comment", text.SignInNeeded, "", p.signInActionLabel(), "user", noticeStatus,
			func() { p.State.Back() })
		return
	}
	if p.host.messagesTab == messagesTabPrivate && !hasPrivate {
		p.host.messagesTab = messagesTabNotifications
	}
	if p.host.messagesTab == messagesTabNotifications && !hasNotifications {
		p.host.messagesTab = messagesTabPrivate
	}
	showingPrivate := p.host.messagesTab == messagesTabPrivate
	activeTabFocus := noticeTab
	if showingPrivate {
		activeTabFocus = privateTab
	}
	if p.active {
		if p.State.Focus == noticeTab && !hasNotifications {
			p.State.Focus = privateTab
			p.host.reveal = true
		} else if p.State.Focus == privateTab && !hasPrivate {
			p.State.Focus = noticeTab
			p.host.reveal = true
		}
	}

	p.left = focusDestination{Focus: app.RailFocus(app.Account)}
	query := messagesQuery(p.host)
	var snapshot app.AccountSnapshot
	if !showingPrivate {
		snapshot = p.host.Activity.Snapshot(query)
	}
	canMarkRead := false
	markingRead := false
	if showingPrivate {
		canMarkRead = p.host.PrivateMessages.CanMarkRead()
		markingRead = p.host.PrivateMessages.MarkingRead()
	} else {
		canMarkRead = p.host.Activity.CanMarkNotificationsRead()
		markingRead = p.host.Activity.MarkingNotificationsRead()
	}
	activeFilter := app.FocusID("account/messages/" + query.Filter)
	var tabEdges focusEdges
	if showingPrivate {
		tabEdges = focusEdges{app.Down: {Region: privateContactsRegion}}
		if convs := p.host.PrivateMessages.Conversations(); len(convs.Conversations) == 0 && convs.Phase == app.CatalogFailed {
			tabEdges[app.Down] = focusDestination{Focus: privateRetryContacts}
		}
	} else {
		tabEdges = focusEdges{app.Down: {Focus: activeFilter}}
	}
	filterEdges := focusEdges{app.Up: {Focus: activeTabFocus}, app.Down: {Region: noticeRows}}
	if canMarkRead {
		tabEdges[app.Right] = focusDestination{Focus: noticeReadAll, Region: noticeActions}
		filterEdges[app.Right] = focusDestination{Focus: noticeReadAll, Region: noticeActions}
		actionDown := focusDestination{Focus: activeFilter, Region: noticeFiltersArea}
		if showingPrivate {
			actionDown = p.privateReadAllDownTarget()
		}
		p.region(noticeActions, focusEdges{
			app.Left: {Focus: activeTabFocus, Region: noticeTabs},
			app.Down: actionDown,
		})
	} else if p.active && p.State.Focus == noticeReadAll {
		p.State.Focus = activeTabFocus
		p.host.reveal = true
	}
	p.region(noticeTabs, tabEdges)
	p.region(noticeFiltersArea, filterEdges)
	p.region(noticeRows, focusEdges{app.Up: {Focus: activeFilter}, app.Down: {Region: noticeFooter}})
	p.region(noticeFooter, focusEdges{app.Up: {Focus: activeFilter}})
	ui.Column().Key("messages").Style(s.Width(s.Fill), s.Padding(0, 83, 60, 103), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(303)).Children(func() {
			p.messagesHeaderTabs(hasNotifications, hasPrivate, showingPrivate)
			ui.Text(text.Messages).Style(s.Position(s.Absolute), s.Top(144), s.Left(0), s.FontSize(51), s.FontWeight(550), s.LetterSpacing(1))
			ui.Text(text.MessagesNote).Style(s.Position(s.Absolute), s.Top(230), s.Left(0), s.FontSize(22), s.LineHeight(1.7), s.TextColor(paint(colors.Text.Muted)))
			if canMarkRead {
				label := text.ReadAllNotices
				if markingRead {
					label = text.MarkingRead
				}
				p.styledButton(label, "check", noticeReadAll, noticeActions, func() {
					if showingPrivate {
						p.markAllPrivateMessagesRead()
					} else {
						p.markAllNotificationsRead(query)
					}
				}, buttonAppearance{
					height: 56, padding: 20, radius: 12, fontSize: 20, fontWeight: 550, iconSize: 28, iconGap: 13,
					background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
				}).Style(s.Position(s.Absolute), s.Top(212), s.Right(0))
			}
		})
		if showingPrivate {
			p.renderPrivateMessages()
			return
		}
		p.notificationFilters(query)
		ui.Box().Style(s.Height(25))
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.subtleBorder))
		p.notificationList(query, snapshot)
	})
}

func (p *PageContext) markAllNotificationsRead(query provider.AccountQuery) {
	if !p.host.Activity.CanMarkNotificationsRead() {
		return
	}
	p.host.Activity.MarkNotificationsRead(provider.NotificationReadRequest{
		All:    true,
		Filter: query.Filter,
	}, func(err error) {
		if err != nil {
			p.host.showNoticeFeedback(p.requestError(provider.CodeOf(err)))
			return
		}
		p.host.showNoticeFeedback(p.Assets.Text.Activity.MarkedAllRead)
	})
}

func (p *PageContext) noticeJumpItem(row provider.AccountRow) (provider.MediaItem, bool) {
	var item provider.MediaItem
	switch {
	case row.Item != nil && row.Item.Ref.Kind.Valid() && row.Item.Ref.ID != "":
		item = *row.Item
	case row.Ref != nil && row.Ref.Kind.Valid() && row.Ref.ID != "":
		item = provider.MediaItem{Ref: *row.Ref, Title: row.Title, CoverURL: row.CoverURL}
	default:
		return provider.MediaItem{}, false
	}
	if !p.canOpenNoticeTarget(item.Ref) {
		return provider.MediaItem{}, false
	}
	return item, true
}

func (p *PageContext) canOpenNoticeTarget(ref provider.MediaRef) bool {
	switch ref.Kind {
	case provider.Video, provider.Movie, provider.Series, provider.Episode, provider.Course:
		return p.canOpenVideoDetail(ref)
	case provider.Live:
		return p.canPlay(ref) || p.canOpenVideoDetail(ref)
	default:
		return false
	}
}

func (p *PageContext) jumpToNoticeItem(item provider.MediaItem, notice *provider.AccountNotice) {
	if item.Ref.Kind == provider.Live {
		if p.canPlay(item.Ref) {
			p.startDetailPlayback(item, nil)
		} else {
			p.openVideoDetail(item)
		}
		return
	}
	p.openVideoDetail(item)
	if notice != nil && notice.Target == provider.NoticeTargetComments {
		p.host.videoDetail.tab = videoDetailComments
		p.host.videoDetail.revealSection = true
		if p.canReadVideoDiscussion() {
			p.State.Focus = videoDetailComments.focusID()
		}
	}
}

func (p *PageContext) openNotification(row provider.AccountRow) {
	if row.Notice != nil && row.Notice.Unread && p.host.Activity.CanMarkNotificationsRead() {
		p.host.Activity.MarkNotificationsRead(provider.NotificationReadRequest{
			IDs:    []string{row.ID},
			Filter: row.Notice.Filter,
			Cursor: row.Notice.Cursor,
		}, func(err error) {
			if err != nil {
				p.host.showNoticeFeedback(p.requestError(provider.CodeOf(err)))
			}
		})
	}
	isSystem := row.Notice != nil && row.Notice.Filter == provider.NoticeSystem
	if !isSystem {
		if item, ok := p.noticeJumpItem(row); ok {
			p.jumpToNoticeItem(item, row.Notice)
			return
		}
	}
	p.host.openNotice = row
	p.State.Push(app.Route{Page: noticePage})
}

func (p *PageContext) messagesHeaderTabs(hasNotifications, hasPrivate, showingPrivate bool) {
	text, colors := p.Assets.Text.Activity, p.Theme.Colors
	renderTab := func(id app.FocusID, label string, selected bool, kind messagesTabKind) {
		tab := ui.Button("").Key(string(id)).Label(label).Role(ui.RoleTab).AccessSelected(selected).
			Style(
				s.Width(98), s.Height(61), s.Align(s.Center), s.Justify(s.Center), s.Radius(30),
				ui.Animate(&focusColorTransition),
				s.Dynamic(func() s.Attr {
					th := p.currentTheme()
					col, dd := th.Colors, deriveColors(th)
					background, ink := s.Transparent, paint(col.Text.Muted)
					borderW, borderColor := float32(0), s.Transparent
					if selected {
						background, ink = withAlpha(col.Text.Primary, 0x13), paint(col.Text.Primary)
					}
					if p.isFocused(id) {
						background, ink = dd.tabFocusFill, paint(col.Text.Primary)
						if !th.Dark {
							borderW, borderColor = 1, dd.focusBorder
						}
					}
					return s.Of(s.BorderWidth(borderW), s.BorderColor(borderColor), s.Background(background), s.TextColor(ink))
				}),
			).
			OnClick(func() { p.dispatch(func() { p.host.selectMessagesTab(kind) }) })
		p.bind(tab, id, noticeTabs)
		tab.Children(func() {
			ui.Text(label).Style(s.FontSize(24), s.LetterSpacing(1))
			if selected {
				ui.Box().Style(s.Position(s.Absolute), s.Left(41.5), s.Bottom(2), s.Radius(2), s.Background(paint(colors.Accent.Primary)), s.Width(15), s.Height(3))
			}
		})
	}
	ui.Row().Style(s.Position(s.Absolute), s.Left(-25), s.Top(45), s.Height(61), s.Gap(18)).Children(func() {
		if hasNotifications {
			renderTab(noticeTab, text.NotificationTab, !showingPrivate, messagesTabNotifications)
		}
		if hasPrivate {
			renderTab(privateTab, text.PrivateTab, showingPrivate, messagesTabPrivate)
		}
	})
}

func (p *PageContext) notificationFilters(query provider.AccountQuery) {
	colors, d, labels := p.Theme.Colors, p.uiColors(), p.Assets.Text.Activity
	ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Gap(14)).Children(func() {
		for _, filter := range noticeFilters {
			style := buttonAppearance{height: 48, padding: 25, radius: 25, fontSize: 19,
				background: d.subtleFill, foreground: paint(colors.Text.Secondary), border: d.subtleBorder}
			if query.Filter == filter {
				style.background, style.foreground = withAlpha(colors.Focus.Background, 0xee), paint(colors.Focus.Foreground)
				style.border = s.Transparent
			}
			p.styledButton(labels.filter(filter), "", app.FocusID("account/messages/"+filter), noticeFiltersArea, func() {
				p.host.Activity.SetFilter(filter)
			}, style).AccessSelected(query.Filter == filter)
		}
	})
}

func noticeRowFocus(id string) app.FocusID { return app.FocusID("messages/notice/" + id) }

func (p *PageContext) notificationList(query provider.AccountQuery, snapshot app.AccountSnapshot) {
	rows := snapshot.Page.Rows
	if len(rows) != 0 {
		scroll := p.scroll()
		type noticeWindow struct {
			first, end, focusIdx int
			needMore             bool
		}
		windowMemo := ui.NewMemo(func() noticeWindow {
			y := scroll.Y() - noticeListTop
			visibleEnd := max(0, y+p.Height)
			first := min(len(rows), max(0, int(y/noticeRowHeight)-1))
			end := min(len(rows), int(visibleEnd/noticeRowHeight)+2)
			focusIdx := -1
			curFocus := p.host.focusSig.Get()
			for idx, row := range rows {
				if curFocus == noticeRowFocus(row.ID) {
					focusIdx = idx
					break
				}
			}
			needMore := p.active && snapshot.Phase == app.CatalogReady && snapshot.Page.NextCursor != "" &&
				visibleEnd+noticeRowHeight >= float32(len(rows)*noticeRowHeight)
			return noticeWindow{first: first, end: end, focusIdx: focusIdx, needMore: needMore}
		})
		ui.Watch(windowMemo.Get, func(w, _ noticeWindow) {
			if w.needMore {
				p.host.Activity.More(query)
			}
			if p.active {
				p.prepareAccountArtwork(rows[w.first:w.end])
			}
		})
		ui.Box().Key("notice-list").Style(s.Width(s.Fill), s.Height(float32(len(rows)*noticeRowHeight))).Children(func() {
			ui.DynamicOn(func() [3]int {
				w := windowMemo.Get()
				extra := -1
				if w.focusIdx >= 0 && (w.focusIdx < w.first || w.focusIdx >= w.end) {
					extra = w.focusIdx
				}
				return [3]int{w.first, w.end, extra}
			}, func(w [3]int) {
				first, end, focusIdx := w[0], w[1], w[2]
				for index := first; index < end; index++ {
					p.notificationRow(rows[index], float32(index*noticeRowHeight))
				}
				if focusIdx >= 0 && (focusIdx < first || focusIdx >= end) {
					p.notificationRow(rows[focusIdx], float32(focusIdx*noticeRowHeight))
				}
			})
		})
	}
	activity, labels := p.host.Activity, p.Assets.Text
	switch snapshot.Phase {
	case app.CatalogIdle, app.CatalogLoading:
		ui.Text(labels.LoadingTitle).Style(s.Width(s.Fill), s.Padding(22, 0), s.TextAlign(s.Center), s.FontSize(19), s.TextColor(paint(p.Theme.Colors.Text.Muted)))
	case app.CatalogFailed, app.CatalogCanceled:
		p.button(labels.Retry, noticeStatus, noticeFooter, func() { activity.Retry(query) }).Style(s.Margin(20, 0, 0, 0))
	default:
		if len(rows) == 0 {
			ui.Text(labels.EmptyTitle).Style(s.Width(s.Fill), s.Margin(85, 0, 0, 0), s.TextAlign(s.Center), s.FontSize(32), s.TextColor(paint(p.Theme.Colors.Text.Muted)))
		}
	}
}

func (p *PageContext) notificationRow(row provider.AccountRow, top float32) {
	colors, d := p.Theme.Colors, p.uiColors()
	var action string
	var unread bool
	if notice := row.Notice; notice != nil {
		if notice.Actor != "" {
			action = notice.Action
		}
		unread = notice.Unread
	}
	id := noticeRowFocus(row.ID)
	button := ui.Button("").Key(row.ID).Label(row.Title+" "+action).Style(
		s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(noticeRowHeight), s.Padding(0), s.Radius(12), s.BorderWidth(0), s.BorderColor(s.Transparent),
		ui.Animate(&focusColorTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			fill := s.Transparent
			if p.isFocused(id) {
				fill = paint(th.Colors.Surface.Raised)
			}
			return s.Of(s.Background(fill), s.TextColor(paint(th.Colors.Text.Primary)))
		}),
	).OnClick(func() {
		p.dispatch(func() { p.openNotification(row) })
	})
	p.bind(button, id, noticeRows)
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 27), s.Gap(27), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(59), s.Height(59), s.NoShrink(true), s.Radius(29.5), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Background(paint(colors.Surface.Raised))).
				Children(func() {
					avatar := p.coverImage(row.CreatorAvatarURL)
					ui.Show(func() bool { return avatar() != nil }, func() {
						ui.Image(avatar).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					}, func() {
						ui.Icon(p.Assets.Icon("user")).Style(s.Width(27), s.Height(27), s.TextColor(paint(colors.Text.Secondary)))
					})
				})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(16), s.Align(s.Center)).Children(func() {
					ui.Text(row.Title).Style(s.MaxWidth(610), s.MinWidth(0), s.FontSize(23), s.FontWeight(450), s.MaxLines(1))
					if action != "" {
						ui.Text(action).Style(s.NoShrink(true), s.FontSize(19), s.TextColor(paint(colors.Text.Muted)))
					}
				})
				if row.Subtitle != "" {
					ui.Text(row.Subtitle).Style(s.Width(s.Fill), s.Height(30), s.MaxLines(1), s.FontSize(22), s.TextColor(paint(colors.Text.Secondary)))
				}
				if row.Time > 0 {
					ui.Text(time.Unix(row.Time, 0).Local().Format("2006-01-02 15:04")).Style(s.Height(22), s.FontSize(16), s.TextColor(func() s.Color {
						th := p.currentTheme()
						if p.isFocused(id) {
							return paint(th.Colors.Text.Secondary)
						}
						return paint(th.Colors.Text.Muted)
					}))
				}
			})
			cover := p.coverImage(row.CoverURL)
			ui.Show(func() bool { return cover() != nil }, func() {
				ui.Box().Style(s.Width(164), s.Height(93), s.NoShrink(true), s.Radius(10), s.Overflow(s.Clip)).Children(func() {
					ui.Image(cover).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}, func() {
				ui.Icon(p.Assets.Icon("info")).Style(s.Width(29), s.Height(29), s.NoShrink(true), s.TextColor(paint(colors.Accent.Soft)))
			})
		})
		if unread {
			ui.Box().Style(s.Position(s.Absolute), s.Left(6), s.Top(79), s.Radius(3), s.Background(paint(colors.Accent.Primary)), s.Width(6), s.Height(6))
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1), s.Background(d.subtleBorder))
	})
}

type accountNoticeDialog struct{}

func (accountNoticeDialog) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.activitySig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderAccountNoticeDialog()
	})
}

func (p *PageContext) renderAccountNoticeDialog() {
	row, colors := p.host.openNotice, p.Theme.Colors
	p.region(noticeFooter, nil)
	var meta string
	if row.Notice != nil && row.Notice.Actor != "" && row.Notice.Action != "" {
		meta = row.Notice.Action
	}
	if row.Time > 0 {
		ts := time.Unix(row.Time, 0).Local().Format("2006-01-02 15:04")
		if meta != "" {
			meta += " \u00b7 " + ts
		} else {
			meta = ts
		}
	}
	jumpItem, canJumpItem := p.noticeJumpItem(row)
	entry, _ := p.State.Current()
	canJumpCreator := !canJumpItem && row.Notice != nil && row.Notice.ActorID != "" && row.Notice.Actor != "" &&
		entry.Capabilities.Has(provider.ReadCreator)
	ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.framelessHeader("NOTIFICATION", "info", row.Title, meta)
		ui.ScrollView().Key("notice-content").Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
			ui.Text(row.Subtitle).Style(s.FontSize(22), s.LineHeight(1.85), s.TextColor(paint(colors.Text.Secondary)))
		})
		ui.Row().Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
			if canJumpItem {
				p.styledButton(p.Assets.Text.Activity.OpenNoticeTarget, "play", noticeOpenTarget, noticeFooter, func() {
					notice := row.Notice
					p.State.Back()
					p.jumpToNoticeItem(jumpItem, notice)
				}, p.framelessButtonAppearance())
			} else if canJumpCreator {
				p.styledButton(p.Assets.Text.Activity.OpenNoticeCreator, "user", noticeOpenCreator, noticeFooter, func() {
					creator := provider.Creator{
						ID:        row.Notice.ActorID,
						Name:      row.Notice.Actor,
						AvatarURL: row.CreatorAvatarURL,
					}
					p.State.Back()
					p.openCreator(creator)
				}, p.framelessButtonAppearance())
			}
			p.styledButton(p.Assets.Text.Close, "", app.CloseModal, noticeFooter,
				func() { p.State.Back() }, p.framelessButtonAppearance())
		})
	})
}
