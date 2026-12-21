package tvui

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	playerLiveChatScroll    app.FocusID = "player/live-chat-scroll"
	playerLiveChatReconnect app.FocusID = "player/live-chat-reconnect"
	playerLiveCompose       app.FocusID = "player/live-compose"
	playerLiveChatGroup                 = "player-live-chat"
)

func (p *PageContext) liveChatPanel(drawer ui.Element, current playbackItem) {
	v, s := p.host, &p.host.player
	colors, text := p.Theme.Colors, p.Assets.Text
	entry, _ := p.State.Current()
	canWrite := entry.Capabilities.Has(provider.WriteLiveChat)

	var snap app.LiveChatSnapshot
	if v.LiveChat != nil {
		snap = v.LiveChat.Snapshot()
	}
	scroll := s.liveChatScrollState()
	if s.liveChatAutoFollow && snap.Revision != s.liveChatLastRev {
		s.liveChatLastRev = snap.Revision
		scroll.ScrollTo(0, math.MaxFloat32)
	}

	viewers := snap.Viewers
	if viewers == nil {
		viewers = current.item.Views
	}
	showReconnect := snap.Status == provider.LiveChatDisconnected && !snap.Ended
	composeActive := canWrite && !snap.Muted

	p.region(playerLiveChatGroup, focusEdges{})

	drawer.Children(func() {
		// Header: [LIVE] Live Chat + viewer count
		ui.Row().Key("live-chat-header").Style(style.Width(style.Fill), style.Height(110), style.Padding(25, 31), style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Padding(5, 10), style.Gap(6), style.Align(style.Center), style.Radius(5), style.Background(paint(colors.Accent.Primary))).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(paint(colors.Accent.Foreground)))
				ui.Text(text.Following.LiveBadge).Style(style.FontSize(13), style.FontWeight(650), style.LetterSpacing(0.8), style.TextColor(paint(colors.Accent.Foreground)))
			})
			ui.Text(text.Playback.LiveChatTitle).Style(style.FontSize(27), style.FontWeight(550), style.TextColor(paint(colors.Text.Primary)), style.SingleLine(true))
			ui.Spacer().Style(style.Grow(1))
			if viewers != nil && *viewers > 0 {
				ui.Text(catalogViews(*viewers, text.Home)+" "+text.Playback.LiveChatViewers).
					Style(style.FontSize(16), style.TextColor(paint(colors.Text.Secondary)), style.SingleLine(true))
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(withAlpha(colors.Playback.Foreground, 0x0f)))

		if snap.Status == provider.LiveChatConnecting || snap.Status == provider.LiveChatReconnecting || showReconnect {
			statusText := text.Playback.LiveChatConnecting
			statusColor := paint(colors.Text.Secondary)
			switch snap.Status {
			case provider.LiveChatReconnecting:
				statusText = text.Playback.LiveChatReconnecting
				statusColor = paint(colors.Status.Warning.Foreground)
			case provider.LiveChatDisconnected:
				statusText = text.Playback.LiveChatDisconnected
				statusColor = paint(colors.Status.Error.Foreground)
			}
			ui.Row().Key("live-chat-status").Style(style.Width(style.Fill), style.Padding(12, 31), style.Gap(12), style.Align(style.Center), style.Background(withAlpha(colors.Surface.Raised, 0x70))).Children(func() {
				ui.Text(statusText).Style(style.Grow(1), style.Shrink(1), style.FontSize(16), style.TextColor(statusColor), style.MaxLines(1))
				if showReconnect {
					p.styledButton(text.Playback.Reconnect, "refresh", playerLiveChatReconnect, playerLiveChatGroup, func() {
						if v.LiveChat != nil {
							v.LiveChat.Reconnect()
						}
						v.State.Focus, v.reveal = playerLiveChatScroll, true
					}, buttonAppearance{
						height: 40, padding: 14, radius: 9, fontSize: 16, fontWeight: 500, iconSize: 16, iconGap: 8,
						background: withAlpha(colors.Playback.Foreground, 0x10), foreground: paint(colors.Text.Primary),
					})
				}
			})
		}

		// Scrollable chat message feed (focus indicated by subtle background tint, no vertical bar per §7).
		feed := ui.ScrollView().Key("live-chat-scroll").Style(
			style.Width(style.Fill), style.Grow(1),
			style.Background(func() style.Color {
				if p.isFocused(playerLiveChatScroll) {
					return withAlpha(colors.Focus.Background, 0x06)
				}
				return style.Transparent
			}),
		).TrackScroll(scroll).
			Focusable().Label(text.Playback.LiveChatTitle)
		p.bindDirection(feed, playerLiveChatScroll, playerLiveChatGroup, func(dir app.Direction) bool {
			switch dir {
			case app.Up:
				if scroll.Y() > 0 {
					s.liveChatAutoFollow = false
					scroll.ScrollTo(0, max(0, scroll.Y()-140), focusScroll)
					return true
				}
				if showReconnect {
					v.State.Focus, v.reveal = playerLiveChatReconnect, true
					return true
				}
				return true
			case app.Down:
				if scroll.Y() < scroll.MaxY()-2 {
					nextY := min(scroll.MaxY(), scroll.Y()+140)
					scroll.ScrollTo(0, nextY, focusScroll)
					if nextY >= scroll.MaxY()-4 {
						s.liveChatAutoFollow = true
					}
					return true
				}
				s.liveChatAutoFollow = true
				if composeActive {
					v.State.Focus, v.reveal = playerLiveCompose, true
				}
				return true
			case app.Left, app.Right:
				return true
			}
			return false
		})
		feed.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(18, 30, 24, 30), style.Gap(22)).Children(func() {
				if len(snap.Messages) == 0 {
					empty := text.Playback.LiveChatEmpty
					if snap.Status == provider.LiveChatConnecting {
						empty = text.Playback.LiveChatConnecting
					}
					ui.Text(empty).Style(style.Margin(24, 0, 0, 0), style.FontSize(19), style.TextColor(paint(colors.Text.Muted)))
					return
				}
				for idx, msg := range snap.Messages {
					author := msg.Author
					if author == "" {
						author = text.Playback.LiveChatGuest
					}
					authorColor := paint(colors.Text.Secondary)
					if msg.Self {
						authorColor = paint(colors.Accent.Soft)
					}
					key := msg.ID
					if key == "" {
						key = fmt.Sprintf("m-%d", idx)
					}
					ui.Column().Key("chat-msg/"+key).Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
						ui.Text(author).Style(style.Width(style.Fill), style.FontSize(17), style.LineHeight(1.45), style.TextColor(authorColor), style.MaxLines(1))
						ui.Text(msg.Body).Style(style.Width(style.Fill), style.FontSize(23), style.LineHeight(1.6), style.TextColor(paint(colors.Text.Primary)))
					})
				}
			})
		})

		// Bottom compose bar (hidden if source does not declare live.chatWrite; disabled when muted).
		if canWrite {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(withAlpha(colors.Playback.Foreground, 0x0f)))
			ui.Box().Key("live-chat-compose-bar").Style(style.Width(style.Fill), style.Height(85), style.Padding(15, 25)).Children(func() {
				if snap.Muted {
					mutedLabel := text.Playback.LiveChatMuted
					ui.Row().Key("live-chat-muted").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 17), style.Gap(13), style.Align(style.Center), style.Radius(12), style.Background(paint(colors.Disabled.Background)), style.BorderWidth(1), style.BorderColor(withAlpha(colors.Playback.Foreground, 0x10))).IgnoreInput(true).Children(func() {
						ui.Icon(p.Assets.Icon("comment")).Style(style.Width(23), style.Height(23), style.TextColor(paint(colors.Disabled.Foreground)))
						ui.Text(mutedLabel).Style(style.FontSize(21), style.TextColor(paint(colors.Disabled.Foreground)), style.SingleLine(true))
					})
					return
				}
				inkFn := func() style.Color {
					c := p.currentTheme().Colors
					if p.isFocused(playerLiveCompose) {
						return paint(c.Focus.Foreground)
					}
					return paint(c.Text.Secondary)
				}
				btn := ui.Button("").Key(string(playerLiveCompose)).Label(text.Playback.LiveChatSend).
					Style(
						style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 17), style.Radius(12), style.BorderWidth(1),
						style.Dynamic(func() style.Attr {
							c := p.currentTheme().Colors
							if p.isFocused(playerLiveCompose) {
								return style.Of(style.Background(paint(c.Focus.Background)), style.BorderColor(paint(c.Focus.Ring)))
							}
							return style.Of(style.Background(style.Transparent), style.BorderColor(withAlpha(c.Playback.Foreground, 0x18)))
						}),
					).
					OnClick(func() { p.dispatch(func() { p.beginLiveChatCompose(playerLiveCompose) }) })
				p.bindDirection(btn, playerLiveCompose, playerLiveChatGroup, func(dir app.Direction) bool {
					if dir == app.Up {
						v.State.Focus, v.reveal = playerLiveChatScroll, true
						return true
					}
					if dir == app.Left || dir == app.Right || dir == app.Down {
						return true
					}
					return false
				})
				btn.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(13), style.Align(style.Center)).Children(func() {
						ui.Icon(p.Assets.Icon("comment")).Style(style.Width(23), style.Height(23), style.TextColor(inkFn))
						ui.Text(text.Playback.LiveChatSend).Style(style.FontSize(21), style.TextColor(inkFn), style.SingleLine(true))
					})
				})
			})
		}
	})
}

func (p *PageContext) beginLiveChatCompose(returnFocus app.FocusID) {
	p.withPlayerAccount(func() {
		v := p.host
		if v.LiveChat != nil && v.LiveChat.Snapshot().Muted {
			v.player.content.notice(p.Assets.Text.Playback.LiveChatMuted)
			return
		}
		v.player.content.draft = &danmakuDraft{
			mode:        provider.DanmakuScroll,
			live:        true,
			returnFocus: returnFocus,
			edit:        true,
		}
		p.State.Focus, v.reveal = danmakuInput, true
	})
}

func (p *PageContext) sendLiveChat(draft *danmakuDraft) {
	if draft.cancel != nil || draft.edit || strings.TrimSpace(draft.body) == "" {
		return
	}
	v, s := p.host, &p.host.player
	if v.LiveChat != nil && v.LiveChat.Snapshot().Muted {
		draft.muted = true
		return
	}
	state := v.Playback.State()
	body := strings.TrimSpace(draft.body)
	post := provider.LiveChatPost{
		Ref:    state.Target.Ref,
		ItemID: state.Resolution.Plan.ItemID,
		Owner:  v.Playback.Owner(),
		Text:   body,
	}
	author := ""
	if account, ok := currentAccount(v.Auth.Accounts()); ok {
		author = account.Name
	}
	draft.failure = ""
	draft.failureDetail = ""
	draft.muted = false
	draft.cancel = v.Catalog.SendLiveChat(post, func(res provider.LiveChatSendResult, err error) {
		draft.cancel = nil
		if err != nil {
			if provider.CodeOf(err) == provider.NeedsSignIn {
				v.openSignIn()
				return
			}
			draft.failure = provider.CodeOf(err)
			var pe *provider.Error
			if errors.As(err, &pe) {
				draft.failureDetail = pe.Message
			}
			p.State.Focus, v.reveal = danmakuSend, true
			v.NotifyPlayback()
			return
		}
		if res.Muted {
			draft.muted = true
			if v.LiveChat != nil {
				v.LiveChat.MarkMuted(res.MuteReason)
			}
			p.State.Focus, v.reveal = danmakuEdit, true
			v.NotifyPlayback()
			return
		}
		returnFocus := draft.returnFocus
		s.content.draft = nil
		if v.LiveChat != nil {
			v.LiveChat.RecordLocalMessage(author, body, time.Now())
		}
		s.content.notice(p.Assets.Text.Playback.DanmakuSent)
		if returnFocus == "" {
			returnFocus = playerLiveCompose
		}
		if returnFocus == playerLiveCompose && s.panel != playerComments {
			returnFocus = playerComments
		}
		p.State.Focus, v.reveal = returnFocus, true
		v.NotifyPlayback()
		v.NotifyLiveChat()
	})
}

type liveDanmakuNodeKey struct {
	seq uint64
}

func (s *playbackContent) needsLiveDanmakuFrame(v *View, state app.PlaybackState, now time.Time) bool {
	snap := v.DanmakuRules.Snapshot()
	display := snap.Display
	entry, _ := v.State.Current()
	if v.LiveChat == nil || !display.Show || display.Density <= 0 ||
		!entry.Capabilities.Has(provider.LiveChat) ||
		!state.Clock.HasFrame || state.Clock.Ended || state.LiveEnded || state.Failure != "" ||
		!state.Playing || state.Clock.Buffering {
		return false
	}
	v.DanmakuRules.EnsureSynced()
	dms := v.LiveChat.Snapshot().Danmaku
	for i := len(dms) - 1; i >= 0; i-- {
		elapsed := now.Sub(dms[i].ReceivedAt).Seconds()
		if elapsed >= 0 && elapsed < danmakuMovingTime {
			if !app.DanmakuBlockedByRules(snap.Rules, dms[i].Body, dms[i].AuthorID, "") {
				return true
			}
		}
		if elapsed >= danmakuMovingTime {
			break
		}
	}
	return false
}

func (p *PageContext) drawLiveDanmaku(state app.PlaybackState) {
	c := ui.Current()
	v := p.host
	snap := v.DanmakuRules.Snapshot()
	display := snap.Display
	if v.LiveChat == nil || display.Density <= 0 || p.Width <= 0 {
		return
	}
	dms := v.LiveChat.Snapshot().Danmaku
	if len(dms) == 0 {
		return
	}
	now := c.Now()
	clamped := min(max(display.Density, 10), 100)
	scrollMax, _, _ := danmakuLaneBounds(display.Area, display.FontSize)
	lanes := max(2, min(scrollMax, (clamped*scrollMax+99)/100))
	fontSize, stride := danmakuFontMetrics(display.FontSize)
	ink := paint(p.Theme.Colors.Playback.Foreground)
	selfInk := paint(p.Theme.Colors.Accent.Soft)
	shadow := paint(p.Theme.Colors.Playback.SubtitleOutline)
	opacity := float32(display.Opacity) / 100

	for _, dm := range dms {
		elapsed := now.Sub(dm.ReceivedAt).Seconds()
		if elapsed < 0 || elapsed >= danmakuMovingTime {
			continue
		}
		if app.DanmakuBlockedByRules(snap.Rules, dm.Body, dm.AuthorID, "") {
			continue
		}
		w := estimateDanmakuWidthScaled(dm.Body, display.FontSize)
		lane := int(dm.Seq % uint64(lanes))
		x := p.Width - (p.Width+w)*float32(elapsed/danmakuMovingTime)
		color := ink
		if dm.Self {
			color = selfInk
		}
		ui.Text(dm.Body).Key(liveDanmakuNodeKey{dm.Seq}).Style(
			style.Position(style.Absolute), style.Left(0), style.Top(153+float32(lane)*stride),
			style.Width(w), style.MaxLines(1), style.FontSize(fontSize), style.FontWeight(640),
			style.Opacity(opacity), style.TextColor(color), ui.TextShadow(0, 1, 4, shadow), style.X(x),
		).Cache()
	}
}
