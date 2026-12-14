package tvui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	networkSpeedRefresh      = 400 * time.Millisecond
	networkSpeedStallGrace   = 1500 * time.Millisecond
	networkSpeedLowThreshold = 128 * 1024
)

func playbackShowNetworkSpeed(state app.PlaybackState, s *playbackView) bool {
	if s.content.overlay() || playbackHasAccessDialog(state) || state.Failure != "" || state.Clock.Ended || state.LiveEnded || s.trick.active() {
		return false
	}
	return state.Loading || state.Switching || (state.Clock.Buffering && state.Playing && !s.scrubbing && !s.selectingChapter)
}

func (s *playbackView) resetNetworkSpeed() {
	s.speedSince = time.Time{}
	s.speedSampleAt = time.Time{}
	s.speedDisplayed = 0
}

func (s *playbackView) displayNetworkSpeed(now time.Time, state app.PlaybackState) (float64, bool) {
	if s.speedSince.IsZero() {
		s.speedSince = now
	}
	if s.speedSampleAt.IsZero() || (s.speedDisplayed == 0 && state.BytesPerSecond > 0) || now.Sub(s.speedSampleAt) >= networkSpeedRefresh {
		s.speedDisplayed = state.BytesPerSecond
		s.speedSampleAt = now
	}
	low := now.Sub(s.speedSince) >= networkSpeedStallGrace && s.speedDisplayed < networkSpeedLowThreshold
	return s.speedDisplayed, low
}

func formatNetworkSpeed(bytesPerSecond float64) string {
	bps := max(0, bytesPerSecond)
	if bps >= 100*1024*1024 {
		return fmt.Sprintf("%.0f MB/s", bps/(1024*1024))
	}
	if bps >= 1023.5*1024 {
		return fmt.Sprintf("%.1f MB/s", bps/(1024*1024))
	}
	return fmt.Sprintf("%d KB/s", int(math.Round(bps/1024)))
}

func (p *PageContext) playbackNetworkSpeed(state app.PlaybackState, onVideo bool) {
	c := ui.Current()
	v, s := p.host, &p.host.player
	sample := func() (float64, bool) {
		v.pbClockSig.Get()
		v.pbOverlaySig.Get()
		cur := state
		if v.Playback != nil && v.Playback.Active() {
			cur = v.Playback.State()
		}
		return s.displayNetworkSpeed(c.Now(), cur)
	}
	ui.Row().Key("network-speed").Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).IgnoreInput(true).Children(func() {
		ui.Icon(p.Assets.Icon("wifi")).Style(
			style.Width(20), style.Height(20), style.Y(1),
			style.TextColor(func() style.Color {
				_, low := sample()
				colors := p.currentTheme().Colors
				if low {
					return withAlpha(colors.Status.Warning.Foreground, 0xe6)
				}
				if onVideo {
					return withAlpha(colors.Accent.Soft, 0xf0)
				}
				return withAlpha(colors.Accent.Soft, 0xe6)
			}),
		)
		ui.Text(func() string {
			bps, _ := sample()
			return formatNetworkSpeed(bps)
		}).Style(
			style.FontSize(19), style.FontWeight(400), style.FontFeatures("tnum"),
			style.TextColor(func() style.Color {
				_, low := sample()
				colors := p.currentTheme().Colors
				if low {
					return withAlpha(colors.Status.Warning.Foreground, 0xf0)
				}
				if onVideo {
					return withAlpha(colors.Playback.Foreground, 0xe8)
				}
				return withAlpha(colors.Playback.Secondary, 0xf0)
			}),
			style.Dynamic(func() style.Attr {
				return ui.TextShadow(0, 1, 5, withAlpha(p.currentTheme().Colors.Overlay.Shadow, 0x90))
			}),
		)
	})
}

type playbackFeedback uint8

const (
	playbackFeedbackNone playbackFeedback = iota
	playbackFeedbackBuffering
	playbackFeedbackFailed
	playbackFeedbackEnded
)

func (s *playbackView) feedbackFor(now time.Time, state app.PlaybackState) (playbackFeedback, time.Duration) {
	buffering := state.Loading || state.Clock.Buffering && state.Playing && !s.scrubbing && !s.selectingChapter && !s.trick.hudVisible(now)
	if !buffering {
		s.bufferSince = time.Time{}
	}
	if s.content.overlay() || playbackHasAccessDialog(state) || playbackHasBranchOverlay(state) {
		return playbackFeedbackNone, 0
	}
	if state.LiveEnded {
		return playbackFeedbackEnded, 0
	}
	if state.Failure != "" {
		return playbackFeedbackFailed, 0
	}
	if state.Clock.Ended {
		if playbackAutoAdvancingBranch(state) || playbackHasBranchChoices(state) {
			return playbackFeedbackNone, 0
		}
		return playbackFeedbackEnded, 0
	}
	if !buffering {
		return playbackFeedbackNone, 0
	}
	if !state.Clock.HasFrame {
		return playbackFeedbackBuffering, 0
	}
	// Keep a short seek or stream transition from flashing a full-screen layer.
	if s.bufferSince.IsZero() {
		s.bufferSince = now
	}
	if remaining := 500*time.Millisecond - now.Sub(s.bufferSince); remaining > 0 {
		return playbackFeedbackNone, remaining
	}
	return playbackFeedbackBuffering, 0
}

func (p *PageContext) playbackFeedbackScreen(kind playbackFeedback, state app.PlaybackState, cover string) {
	v, s := p.host, &p.host.player
	liveMode := isLivePlayback(state, s.current())
	linePickerOpen := liveMode && kind == playbackFeedbackFailed && s.panel == playerLine
	if kind == playbackFeedbackBuffering && p.active && v.State.Focus != playerBuffer {
		s.feedbackFocus = v.State.Focus
		v.State.Focus, v.reveal = playerBuffer, true
	} else if kind != playbackFeedbackBuffering && p.active && !linePickerOpen {
		s.panel, s.controlFocus = "", ""
		s.scrubbing, s.selectingChapter = false, false
		if v.State.Focus != playerStatus && v.State.Focus != playerStatusLine {
			v.State.Focus, v.reveal = playerStatus, true
		}
	}
	v.Playback.SetViewport(1)
	hasFrame := false
	if state.Clock.HasFrame {
		hasFrame = v.Playback.SetBackdropBlur(16)
	} else {
		v.Playback.SetBackdropBlur(0)
	}
	colors, d := p.Theme.Colors, p.uiColors()
	root := ui.Box().Key("player-feedback").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Font(p.uiFont())).Lang(p.langTag())
	if kind == playbackFeedbackBuffering {
		p.region(playerPanelGroup, focusEdges{})
		p.bind(root.Focusable().Label(p.Assets.Text.Playback.Buffering), playerBuffer, playerPanelGroup)
	}
	root.Children(func() {
		if !hasFrame {
			ui.Box().Key("cover").Style(style.Position(style.Absolute), style.Top(-45), style.Left(-45), style.Width(p.Width+90), style.Height(p.Height+90)).
				Blur(16).Children(func() { p.playbackPoster(cover) })
		}
		ui.Box().Key("dim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(withAlpha(colors.Overlay.PlayerBottom, 0xc9)))
		text := p.Assets.Text.Playback
		if kind == playbackFeedbackBuffering {
			ui.Box().Key("buffering-network-speed").Style(style.Position(style.Absolute), style.Right(playerInset), style.Top(67)).IgnoreInput(true).Children(func() {
				p.playbackNetworkSpeed(state, false)
			})
			p.playbackSpinner()
			p.playbackStatusLine(text.Buffering, 5, 41, 450, paint(colors.Playback.Foreground)).Role(ui.RoleStatus)
			return
		}
		failedNote := text.FailedNote
		if state.AudioOnly && text.AudioFailedNote != "" {
			failedNote = text.AudioFailedNote
		}
		title, note, icon, action, glyph := text.Failed, failedNote, "playback-offline", text.Reconnect, "refresh"
		primaryRun := func() {
			v.Playback.Retry()
			s.show(v)
			v.State.Focus, v.reveal = playerToggle, true
		}
		primaryWidth := float32(184)
		showLineButton := false
		if liveMode && kind == playbackFeedbackFailed {
			title, note = text.LiveDisconnected, text.LiveDisconnectedBody
			showLineButton = len(state.Resolution.Plan.Lines) > 0
		} else if liveMode && kind == playbackFeedbackEnded {
			title, note, icon, action, glyph = text.LiveEnded, text.LiveEndedBody, "live", text.MoreLive, ""
			primaryWidth = 220
			primaryRun = func() {
				p.leaveLiveToBrowse()
			}
		} else if kind == playbackFeedbackEnded {
			endedNote := text.EndedNote
			if state.AudioOnly && text.AudioEndedNote != "" {
				endedNote = text.AudioEndedNote
			}
			title, note, icon, action, glyph = text.Ended, endedNote, "playback-complete", text.Replay, "play-filled"
		}
		ui.Icon(p.Assets.Icon(icon)).Key("status-icon").Style(style.Position(style.Absolute), style.Left(p.Width/2-32.5), style.Top(p.Height/2-155), style.TextColor(paint(colors.Accent.Soft)), style.Width(65), style.Height(65))
		p.playbackStatusLine(title, -57, 41, 450, paint(colors.Playback.Foreground)).Role(ui.RoleStatus)
		p.playbackStatusLine(note, 22, 24, 400, paint(colors.Playback.Secondary)).Style(style.X(-5))
		actions := *p
		actions.active = p.active && !linePickerOpen
		actions.region(playerPanelGroup, focusEdges{})
		ui.Column().Key("status-action").Style(style.Position(style.Absolute), style.Left(0), style.Top(p.Height/2+95), style.Width(style.Fill), style.Gap(18), style.Align(style.Center)).Children(func() {
			primaryStyle := buttonAppearance{
				height: 61, radius: 12, fontSize: 23, fontWeight: 550, iconSize: 24, iconGap: 12,
				background: paint(colors.Focus.Background), foreground: paint(colors.Focus.Foreground),
			}
			if showLineButton {
				primaryStyle.background = d.secondaryFill
				primaryStyle.foreground = d.secondaryText
				primaryStyle.border = d.secondaryBorder
			}
			actions.styledButton(action, glyph, playerStatus, playerPanelGroup, primaryRun, primaryStyle).Style(style.Width(primaryWidth), style.AlignSelf(style.Center))
			if showLineButton {
				actions.styledButton(text.Line, "refresh", playerStatusLine, playerPanelGroup, func() {
					s.openPanel(v, playerLine)
				}, buttonAppearance{
					height: 56, padding: 28, radius: 12, fontSize: 21, fontWeight: 500, iconSize: 21, iconGap: 11,
					background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
				}).Style(style.AlignSelf(style.Center))
			}
		})
		if linePickerOpen {
			p.playbackPanel(state, s.current())
		}
	})
}

func (p *PageContext) leaveLiveToBrowse() {
	v := p.host
	entry, _ := p.State.Current()
	if entry.Capabilities.Has(provider.BrowseLive) {
		p.State.Navigate(app.Route{Page: app.Live})
		return
	}
	v.goBack()
}

func (p *PageContext) playbackStatusLine(label string, offset, size float32, weight int, color style.Color) ui.Element {
	line := ui.Column().Style(style.Position(style.Absolute), style.Top(p.Height/2+offset), style.Left(0), style.Width(style.Fill), style.Align(style.Center))
	line.Children(func() {
		ui.Text(label).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(color), ui.TextStroke(size*0.008, color))
	})
	return line
}

func (p *PageContext) playbackSpinner() {
	colors, d := p.Theme.Colors, p.uiColors()
	var turn *ui.Animated
	if !p.host.reduceMotionEnabled() {
		turn = ui.Loop(time.Second, ui.Linear)
	}
	ui.Box().Key("spinner").Style(style.Position(style.Absolute), style.Left(p.Width/2-27), style.Top(p.Height/2-84), style.Width(54), style.Height(54)).Children(func() {
		ui.Box().Key("track").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.Radius(27), style.BorderWidth(3), style.BorderColor(d.spinnerTrack))
		arcStyle := []style.Attr{
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.TextColor(paint(colors.Accent.Soft)), style.Width(54), style.Height(54),
		}
		if turn != nil {
			arcStyle = append(arcStyle, style.Rotate(func() float32 { return turn.Get() * 360 }))
		}
		ui.Icon(p.Assets.Icon("playback-spinner")).Key("arc").Style(arcStyle...)
	})
}
