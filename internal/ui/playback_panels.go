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

var playbackRates = [...]float64{0.5, 0.75, 1, 1.25, 1.5, 2}

func (s *playbackView) openPanel(v *View, panel app.FocusID) {
	returnFocus := panel
	if panel == playerLine && v.Playback != nil && v.Playback.State().Failure != "" {
		returnFocus = playerStatusLine
	}
	s.relatedOpen = false
	s.panel, s.returnFocus, s.panelScroll = panel, returnFocus, ui.NewScrollState()
	s.controlFocus = ""
	state := app.PlaybackState{}
	if v.Playback != nil {
		state = v.Playback.State()
	}
	liveMode := isLivePlayback(state, s.current())
	switch panel {
	case playerInfo:
		if liveMode {
			entry, _ := v.State.Current()
			if entry.Capabilities.Has(provider.FollowCreator) && s.current().item.Creator != nil {
				v.State.Focus = playerRoomFollow
			} else {
				v.State.Focus = playerPanelExit
			}
		} else {
			v.State.Focus = playerPanelExit
		}
	case playerComments:
		if liveMode {
			s.liveChatAutoFollow = true
			s.liveChatLastRev = 0
			v.State.Focus = playerLiveChatScroll
			break
		}
		detail := v.discussionDetail()
		d := detail.videoDiscussion()
		v.State.Focus = d.firstFocus(true, detail.item.VideoDetails)
		if !d.hotLoaded && !d.showLatest && d.cancel == nil && d.root == nil {
			d.scrollListTo(0, style.Start)
			p := v.context(v.State.Location, v.focus.currentScope(), true, playerDrawerWidth, 1080)
			p.loadVideoDiscussion(d, 0)
		}
	case playerSpeed:
		v.State.Focus = playbackOptionID(panel, playbackRateLabel(v.Playback.Rate()))
	case playerSubtitles:
		v.State.Focus = playbackOptionID(panel, s.content.subtitle)
	case playerAudio:
		key := state.ActiveAudio
		if key == "" {
			key = state.DefaultAudio
		}
		if key == "" && len(state.AudioTracks) > 0 {
			key = state.AudioTracks[0].ID
		}
		v.State.Focus = playbackOptionID(panel, key)
	case playerQuality:
		key := state.Resolution.Plan.Quality
		if !liveMode && state.Selected == "" {
			key = ""
		}
		v.State.Focus = playbackOptionID(panel, key)
	case playerLine:
		v.State.Focus = playbackOptionID(panel, state.SelectedLine)
	case playerDanmaku:
		key := "disabled"
		if v.danmakuDisplay().Show {
			key = "enabled"
		}
		v.State.Focus = playbackOptionID(panel, key)
	}
	if v.State.Focus == "" {
		v.State.Focus = playerPanelExit
	}
	v.reveal = true
	if v.dispatching == 0 && !s.stepping {
		v.NotifyPlayback()
	}
}

func (s *playbackView) closePanel(v *View) {
	v.stopCatalogHold()
	returnFocus := s.returnFocus
	s.panel = ""
	if v.Playback != nil && v.Playback.State().Failure != "" && returnFocus == playerStatusLine {
		v.State.Focus, v.reveal = playerStatusLine, true
	} else {
		s.restoreControl(v, returnFocus)
	}
	if v.dispatching == 0 && !s.stepping {
		v.NotifyPlayback()
	}
}

const (
	playerPanelExit   app.FocusID = "player/panel-exit"
	playerPanelOrder  app.FocusID = "player/panel-order"
	playerPanelLatest app.FocusID = "player/panel-latest"
)

func playbackOptionID(panel app.FocusID, key string) app.FocusID {
	return panel + "/" + app.FocusID(key)
}

func playerEpisodeID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("player/episode/%d", index))
}

func playerChapterID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("player/chapter/%d", index))
}

func currentPlaybackChapter(chapters []provider.PlaybackChapter, position float64) int {
	for i := len(chapters) - 1; i > 0; i-- {
		if position >= chapters[i].Start {
			return i
		}
	}
	return 0
}

func (p *PageContext) playbackChapters(state app.PlaybackState) {
	v, s := p.host, &p.host.player
	chapters := state.Resolution.Plan.Chapters
	position := state.Position
	if s.scrubbing {
		position = s.scrubPosition
	}
	current := currentPlaybackChapter(chapters, position)
	focused := current
	if s.selectingChapter {
		focused = s.chapterIndex
	}
	first := max(0, min(focused-1, len(chapters)-4))
	last := min(first+4, len(chapters))
	cardWidth := (p.Width - 2*playerInset - 72) / 4
	cardHeight := cardWidth * 9 / 16
	colors, text := p.Theme.Colors, p.Assets.Text.Playback
	p.region(playerChapterGroup, focusEdges{})
	ui.Column().Style(style.Position(style.Absolute), style.Bottom(237), style.Left(playerInset), style.Right(playerInset), style.Gap(22)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Text(text.Chapters).Style(style.FontSize(25), style.FontWeight(500), style.LetterSpacing(1), style.TextColor(paint(colors.Playback.Foreground)), style.Y(-2))

				if !s.selectingChapter {
					ui.Icon(p.Assets.Icon("detail/back")).Style(style.Width(24), style.Height(24), style.Rotate(90), style.TextColor(paint(colors.Accent.Soft)))
				}
			})
			ui.RichText(func() {
				ui.Text(fmt.Sprintf("%02d", focused+1)).Style(style.TextColor(paint(colors.Playback.Foreground)))
				ui.Text(fmt.Sprintf(" / %02d", len(chapters))).Style(style.TextColor(paint(colors.Playback.Secondary)))
			}).Style(style.FontSize(17), style.FontFeatures("tnum"))
		})
		ui.Row().Style(style.Width(style.Fill), style.Padding(6, 0, 8, 0), style.Gap(24)).Children(func() {
			for i := first; i < last; i++ {
				chapter := chapters[i]
				id := playerChapterID(i)
				button := ui.Button("").Key(string(id)).Label(chapter.Title).Style(style.Padding(0, 0), style.Width(cardWidth), style.NoShrink(true), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent)).
					IgnoreInput(!s.selectingChapter).
					OnClick(func() {
						p.dispatch(func() {
							if s.scrubbing {
								s.scrubPosition = chapter.Start
								s.finishScrub(v, true)
							} else {
								v.Playback.Seek(chapter.Start)
							}
							s.selectingChapter = false
							p.State.Focus, v.reveal = playerTimeline, true
						})
					})
				if s.selectingChapter {
					p.bindDirection(button, id, playerChapterGroup, func(direction app.Direction) bool {
						switch direction {
						case app.Left:
							s.chapterIndex = max(0, s.chapterIndex-1)
						case app.Right:
							s.chapterIndex = min(len(chapters)-1, s.chapterIndex+1)
						case app.Down:
							s.selectingChapter = false
							p.State.Focus, v.reveal = playerTimeline, true
							return true
						default:
							return true
						}
						p.State.Focus, v.reveal = playerChapterID(s.chapterIndex), true
						return true
					})
				}
				selecting := s.selectingChapter
				isCurrent := i == current
				button.Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(15)).Children(func() {
						card := ui.Box().Style(
							style.Width(style.Fill), style.Height(cardHeight), style.Radius(12),
							style.Background(withAlpha(colors.Overlay.PlayerBottom, 0xe8)),
							style.Dynamic(func() style.Attr {
								th := p.currentTheme()
								if selecting && p.isFocused(id) {
									return style.Shadow(style.BoxShadow{Spread: 4, Color: paint(th.Colors.Focus.Ring)})
								}
								return style.Attr{}
							}),
						)
						card.Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(12), style.Overflow(style.Clip)).Children(func() {
								chapterURL := chapter.ImageURL
								fallbackURL := s.current().item.CoverURL
								chapterArt := ui.NewMemo(func() ui.ImageSource {
									v.artworkSig.Get()
									if art := p.catalogCover(chapterURL); art != nil {
										return art
									}
									if art := p.catalogCover(fallbackURL); art != nil {
										return art
									}
									return nil
								})
								ui.Show(func() bool { return chapterArt.Get() != nil }, func() {
									ui.Image(chapterArt).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
								})
								ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(style.Fill), style.Height(cardHeight/2), ui.GradientFill(ui.LinearGradient{From: style.Transparent, To: withAlpha(colors.Overlay.PlayerBottom, 0xcc), Angle: 180}))
								ui.Text(playbackTime(chapter.Start)).Style(style.Position(style.Absolute), style.Left(18), style.Bottom(16), style.FontSize(19), style.FontFeatures("tnum"), style.TextColor(paint(colors.Playback.Foreground)))
							})
						})
						ui.Text(chapter.Title).Style(style.Margin(0, 2), style.Height(32), style.FontSize(22), style.LineHeight(32.0/22), style.MaxLines(1), style.TextColor(func() style.Color {
							if selecting && p.isFocused(id) {
								return paint(colors.Playback.Foreground)
							}
							if isCurrent {
								return paint(colors.Accent.Soft)
							}
							return paint(colors.Playback.Secondary)
						}))
					})
				})
			}
		})
	})
}

func (p *PageContext) playbackSeekPreview(state app.PlaybackState, poster string) {
	v, s := p.host, &p.host.player
	thumbMemo := ui.NewMemo(func() ui.ImageSource {
		hud := v.pbHudSig.Get()
		v.artworkSig.Get()
		if img := s.content.thumbnail(v, hud.ScrubPosition); img != nil {
			return img
		}
		if img := p.catalogCover(poster); img != nil {
			return img
		}
		return nil
	})
	ui.Column().Style(
		style.Position(style.Absolute), style.Bottom(249),
		style.Left(func() style.Length {
			hud := v.pbHudSig.Get()
			v.pbMediaSig.Get()
			cur := state
			if v.Playback != nil {
				cur = v.Playback.State()
			}
			progress := playbackFraction(hud.ScrubPosition, playbackTimelineDuration(cur, s.current().item))
			return style.Px(min(max(playerInset, playerInset+(p.Width-2*playerInset)*progress-122), p.Width-playerInset-245))
		}),
		style.Width(245), style.Padding(8), style.Gap(8), style.Radius(13),
		style.Background(func() style.Color { return paint(p.currentTheme().Colors.Surface.Raised) }),
	).Children(func() {
		ui.Show(func() bool { return thumbMemo.Get() != nil }, func() {
			ui.Image(thumbMemo).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(119), style.Radius(8))
		})
		fg := func() style.Color { return paint(p.currentTheme().Colors.Playback.Foreground) }
		ui.Row().Style(style.Width(style.Fill), style.Padding(4, 8), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return playbackTime(v.pbHudSig.Get().ScrubPosition) }).Style(style.NoShrink(true), style.FontSize(16), style.TextColor(fg))
			ui.Text(func() string {
				v.pbMediaSig.Get()
				return s.current().item.Title
			}).Style(style.Shrink(1), style.MaxLines(1), style.FontSize(16), style.TextColor(fg))
		})
	})
}

func (p *PageContext) playbackPanel(state app.PlaybackState, item playbackItem) {
	s, text := &p.host.player, p.Assets.Text.Playback
	liveMode := isLivePlayback(state, item)
	pane := *p
	allowDisconnectedLine := liveMode && s.panel == playerLine && state.Failure != "" && !state.LiveEnded
	pane.active = p.active && (!playbackBlocking(state) || allowDisconnectedLine) && !s.content.overlay()
	if s.panel == playerInfo && liveMode {
		pane.liveRoomInfoOverlay(state, item)
		return
	}
	if s.panel == playerInfo || s.panel == playerComments {
		pane.playbackDrawer(state, item)
		return
	}
	var title, current string
	popoverWidth := float32(392)
	popoverRight := float32(88)
	switch s.panel {
	case playerDanmaku:
		title = text.Danmaku
	case playerSubtitles:
		title = text.Subtitles
		if state.AudioOnly && text.AudioLyrics != "" {
			title = text.AudioLyrics
		}
	case playerAudio:
		title, current = text.AudioTrack, playbackAudioLabel(state)
	case playerSpeed:
		title, current = text.Speed, playbackRateLabel(p.host.Playback.Rate())
	case playerQuality:
		if liveMode {
			title = text.LiveQuality
			popoverWidth, popoverRight = 370, 80
		} else {
			qualTitle := text.Quality
			if state.AudioOnly && text.AudioQuality != "" {
				qualTitle = text.AudioQuality
			}
			title, current = qualTitle, playbackQualityLabel(state)
			if state.Selected == "" && current != "" {
				current = text.Auto + " · " + current
			}
		}
	case playerLine:
		title = text.Line
		popoverWidth, popoverRight = 370, 80
	}
	colors, d := p.Theme.Colors, p.uiColors()
	pane.region(playerPanelGroup, focusEdges{})
	ui.Column().Key("player-popover").Style(style.Position(style.Absolute), style.Right(popoverRight), style.Bottom(164), style.Width(popoverWidth), style.MaxHeight(680), style.Radius(20), style.Background(d.playbackMenu), style.BorderWidth(1), style.BorderColor(withAlpha(colors.Playback.Foreground, 0x14)), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 60, Spread: 0, Color: paint(colors.Overlay.Shadow)}), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(66), style.Padding(0, 16), style.Gap(12), style.Align(style.Center), style.BorderWidth(0), style.BorderColor(style.Transparent)).Children(func() {
			headingStyle := []style.Attr{style.FontSize(24), style.FontWeight(550), style.TextColor(paint(colors.Playback.Foreground))}
			if s.panel == playerSubtitles {
				headingStyle = append(headingStyle, style.Y(4))
			}
			ui.Text(title).Style(headingStyle...)
			if current != "" {
				ui.Spacer().Style(style.Grow(1))
				ui.Text(current).Style(style.FontSize(15), style.TextColor(paint(colors.Playback.Secondary)))
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(withAlpha(colors.Playback.Foreground, 0x14)))
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(607)).TrackScroll(s.panelScrollState()).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(4)).Children(func() {
				if s.panel == playerQuality && !liveMode {
					hint := text.QualityGuest
					if account, signedIn := currentAccount(p.host.Auth.Accounts()); signedIn {
						hint = text.QualitySignedIn
						if account.Card.Highlight {
							if account.Card.Title != "" {
								hint = account.Card.Title
							} else {
								hint = p.sourceMembership()
							}
						}
					}
					ui.Text(hint).Style(style.FontSize(14), style.Margin(2, 12, 8, 12), style.TextColor(paint(colors.Playback.Secondary)))
				}
				pane.playbackOptions(state)
			})
		})
	})
}

func (p *PageContext) liveRoomInfoOverlay(state app.PlaybackState, current playbackItem) {
	v, s, colors, text := p.host, &p.host.player, p.Theme.Colors, p.Assets.Text
	entry, _ := p.State.Current()
	canFollow := entry.Capabilities.Has(provider.FollowCreator) && current.item.Creator != nil
	p.region(playerPanelGroup, focusEdges{})
	roomID := current.item.Ref.ID
	if state.Resolution.Plan.ItemID != "" {
		roomID = state.Resolution.Plan.ItemID
	}
	desc := current.item.Subtitle
	if desc == "" {
		desc = text.Playback.RoomEmptyDesc
	}
	p.renderPlayerFrameless("live-room-info", 860, func() {
		p.framelessHeader("LIVE \u00b7 ROOM INFO", "live", current.item.Title, "")
		ui.Row().Style(style.Width(style.Fill), style.Gap(30), style.Align(style.Start)).Children(func() {
			coverBox := ui.Box().Key("live-room-cover").Style(style.Width(256), style.Height(144), style.NoShrink(true), style.Radius(14), style.Overflow(style.Clip), style.Background(p.uiColors().coverFill))
			coverBox.Children(func() {
				coverImg := p.coverImage(current.item.CoverURL)
				ui.Show(func() bool { return coverImg() != nil }, func() {
					ui.Image(coverImg).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(10)).Children(func() {
				if current.item.Creator != nil {
					ui.Text(current.item.Creator.Name).Style(style.FontSize(28), style.FontWeight(550), style.MaxLines(1), style.TextColor(paint(colors.Text.Primary)))
				}
				var meta []string
				if current.item.Category != "" {
					meta = append(meta, current.item.Category)
				}
				if current.item.Views != nil && *current.item.Views > 0 {
					meta = append(meta, catalogViews(*current.item.Views, text.Home)+" "+text.Live.Viewers)
				}
				if len(meta) != 0 {
					ui.Text(strings.Join(meta, " \u00b7 ")).Style(style.FontSize(18), style.TextColor(paint(colors.Accent.Soft)))
				}
				ui.Text(desc).Style(style.Width(style.Fill), style.FontSize(21), style.LineHeight(1.7), style.MaxLines(4), style.TextColor(paint(colors.Text.Secondary)))
				if roomID != "" {
					ui.Textf(text.Playback.RoomNumber, roomID).Style(style.Margin(4, 0, 0, 0), style.FontSize(16), style.TextColor(paint(colors.Text.Muted)))
				}
			})
		})
		ui.Row().Style(style.Gap(16), style.Margin(36, 0, 0, 0), style.AlignSelf(style.Start)).Children(func() {
			if canFollow {
				label, icon := text.Detail.Follow, "plus"
				if current.item.Creator.Following {
					label, icon = text.Detail.Followed, "check"
				}
				p.styledButton(label, icon, playerRoomFollow, playerPanelGroup, p.toggleLiveFollow, p.framelessButtonAppearance())
			}
			p.styledButton(text.Close, "", playerPanelExit, playerPanelGroup, func() {
				s.closePanel(v)
			}, p.framelessButtonAppearance())
		})
	})
}

func (p *PageContext) playbackOptions(state app.PlaybackState) {
	v, s, text := p.host, &p.host.player, p.Assets.Text.Playback
	plan := state.Resolution.Plan
	liveMode := isLivePlayback(state, s.current())
	option := func(key, label, note string, selected bool, action func()) {
		p.playbackOption(playbackOptionID(s.panel, key), label, note, selected, action)
	}
	switch s.panel {
	case playerSpeed:
		for _, rate := range playbackRates {
			value := playbackRateLabel(rate)
			option(value, value, "", v.Playback.Rate() == rate, func() {
				v.Playback.SetRate(rate)
				s.closePanel(v)
				s.content.notice(text.Speed + " " + value)
			})
		}
	case playerSubtitles:
		option("", text.Off, "", s.content.subtitle == "", func() {
			s.content.subtitleChosen = true
			s.content.setSubtitle(v, provider.PlaybackTrack{})
			if !state.AudioOnly {
				v.Playback.SaveSubtitleSelection("")
			}
			s.closePanel(v)
		})
		for _, track := range plan.Subtitles {
			option(track.ID, track.Label, "", s.content.subtitle == track.ID, func() {
				s.content.subtitleChosen = true
				s.content.setSubtitle(v, track)
				if !state.AudioOnly {
					v.Playback.SaveSubtitleSelection(track.ID)
				}
				s.closePanel(v)
			})
		}
	case playerAudio:
		active := state.ActiveAudio
		if active == "" {
			active = state.DefaultAudio
		}
		for _, track := range state.AudioTracks {
			trackID := track.ID
			trackLabel := track.Label
			note := ""
			if trackID == state.DefaultAudio {
				note = text.AudioDefault
			}
			selected := trackID == active
			option(trackID, trackLabel, note, selected, func() {
				if v.Playback.ChooseAudioTrack(trackID) {
					s.content.notice(text.AudioTrack + " \u00b7 " + trackLabel)
				}
				s.closePanel(v)
			})
		}
	case playerQuality:
		isAuto := !liveMode && state.Selected == ""
		for _, quality := range plan.Qualities {
			selected := (!isAuto && plan.Quality == quality.ID) || (liveMode && plan.Quality == quality.ID)
			option(quality.ID, quality.Label, p.playbackLimitLabel(quality.Limit, state.AudioOnly), selected, func() {
				s.content.requestQuality = quality.ID
				if quality.Limit == provider.PlaybackLogin && v.openPlaybackSignIn() {
					return
				}
				v.Playback.ChooseQuality(quality.ID)
				s.closePanel(v)
			})
		}
		if !liveMode {
			autoNote := ""
			if isAuto {
				autoNote = playbackQualityLabel(state)
			}
			option("", text.Auto, autoNote, isAuto, func() { v.Playback.ChooseQuality(""); s.closePanel(v) })
		}
	case playerLine:
		option("", text.LineAuto, "", state.SelectedLine == "", func() {
			s.panel = ""
			v.Playback.ChooseLine("")
			s.content.notice(text.LineChanged)
			s.show(v)
			v.State.Focus, v.reveal = playerToggle, true
		})
		for _, line := range plan.Lines {
			lineID := line.ID
			option(lineID, line.Label, "", state.SelectedLine == lineID, func() {
				s.panel = ""
				v.Playback.ChooseLine(lineID)
				s.content.notice(text.LineChanged)
				s.show(v)
				v.State.Focus, v.reveal = playerToggle, true
			})
		}
	case playerDanmaku:
		p.playbackDanmakuOptions()
	}
}

func (p *PageContext) playbackOption(id app.FocusID, label, note string, selected bool, action func()) ui.Element {
	button := ui.Button("").Key(string(id)).Label(label).Style(
		style.Width(style.Fill), style.MinHeight(52), style.Padding(9, 16), style.Radius(11),
		style.BorderWidth(0), style.BorderColor(style.Transparent),
		style.Background(func() style.Color {
			colors := p.currentTheme().Colors
			if p.isFocused(id) {
				return paint(colors.Focus.Background)
			}
			if selected {
				return withAlpha(colors.Playback.Foreground, 0x04)
			}
			return style.Transparent
		}),
	).AccessSelected(selected).
		OnClick(func() { p.dispatch(action) })
	p.bind(button, id, playerPanelGroup)
	inkFn := func() style.Color {
		colors := p.currentTheme().Colors
		if p.isFocused(id) {
			return paint(colors.Focus.Foreground)
		}
		if selected {
			return paint(colors.Accent.Soft)
		}
		return paint(colors.Playback.Foreground)
	}
	subFn := func() style.Color {
		colors := p.currentTheme().Colors
		if p.isFocused(id) {
			return paint(colors.Focus.Foreground)
		}
		return paint(colors.Playback.Secondary)
	}
	button.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
				ui.Text(label).Style(style.FontSize(21), style.TextColor(inkFn), style.MaxLines(2))
				if note != "" {
					ui.Text(note).Style(style.FontSize(13), style.TextColor(subFn), style.MaxLines(2))
				}
			})
			if selected {
				ui.Icon(p.Assets.Icon("check")).Style(style.Width(22), style.Height(22), style.TextColor(inkFn))
			} else if p.host.player.panel == playerQuality && note != "" {
				icon := "info"
				locked := false
				audioOnly := p.host.Playback != nil && p.host.Playback.State().AudioOnly
				if note == p.playbackLimitLabel(provider.PlaybackLogin, audioOnly) || note == p.playbackLimitLabel(provider.PlaybackMembership, audioOnly) {
					icon, locked = "lock", true
				}
				ui.Icon(p.Assets.Icon(icon)).Style(style.Width(22), style.Height(22), style.TextColor(func() style.Color {
					if locked {
						return paint(p.currentTheme().Colors.Accent.Primary)
					}
					return subFn()
				}))
			}
		})
	})
	return button
}

func playbackUpcomingEpisodes(state app.PlaybackState, item provider.MediaItem) []provider.VideoSegment {
	source := state.Resolution.Plan.Episodes
	if len(source) == 0 && item.VideoDetails != nil {
		source = item.VideoDetails.Segments
	}
	var upcoming []provider.VideoSegment
	for _, seg := range source {
		if seg.Unavailable {
			upcoming = append(upcoming, seg)
		}
	}
	return upcoming
}

func (p *PageContext) playbackDrawer(state app.PlaybackState, current playbackItem) {
	v, s, colors, d := p.host, &p.host.player, p.Theme.Colors, p.uiColors()
	text := p.Assets.Text.Playback
	drawer := ui.Column().Key("player-drawer").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(playerDrawerWidth), style.ZIndex(3), style.Background(paint(colors.Surface.Panel)), style.Overflow(style.Clip), menuTransition.attr(p.host.reduceMotionEnabled()))
	ui.Box().Key("player-drawer-edge").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(playerDrawerWidth-1), style.Width(1), style.ZIndex(3), style.Background(paint(colors.Border.Subtle)))
	if s.panel == playerComments {
		if isLivePlayback(state, current) {
			p.liveChatPanel(drawer, current)
			return
		}
		p.playbackDiscussion(drawer)
		return
	}
	p.region(playerPanelGroup, focusEdges{})
	upcoming := playbackUpcomingEpisodes(state, current.item)
	hasEpisodes := len(s.items) > 1 || (!s.keepQueue && len(upcoming) > 0)
	infoTitle := text.Info
	if state.AudioOnly && text.AudioInfo != "" {
		infoTitle = text.AudioInfo
	}
	if !hasEpisodes {
		p.bind(drawer.Focusable().Label(infoTitle), playerPanelExit, playerPanelGroup)
	}
	drawer.Children(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(s.panelScrollState()).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(65, 42), style.Gap(22)).Children(func() {
				ui.Text(infoTitle).Style(style.FontSize(32), style.FontWeight(550))
				if creator := current.item.Creator; creator != nil {
					ui.Text(creator.Name).Style(style.FontSize(16), style.Margin(5, 0, 0, 0), style.TextColor(paint(colors.Text.Secondary)))
				}
				if current.item.Subtitle != "" {
					synopsisStyle := []style.Attr{style.FontSize(22), style.Margin(12, 0, 0, 0), style.LineHeight(1.7), style.TextColor(paint(colors.Text.Secondary))}
					if hasEpisodes {
						synopsisStyle = append(synopsisStyle, style.MaxLines(4))
					}
					ui.Text(current.item.Subtitle).Style(synopsisStyle...)
				}
				if hasEpisodes {
					episodesHeading := text.Episodes
					if s.keepQueue {
						episodesHeading = text.Playlist
					} else if current.item.Ref.Kind == provider.Course {
						episodesHeading = p.Assets.Text.Detail.CourseUnit
					}
					if len(s.items) > episodeChunkThreshold {
						jumpToEpisode := func(targetIdx int) {
							v.stopCatalogHold()
							slot := playbackEpisodeDisplaySlot(targetIdx, len(s.items), s.episodeReverse)
							scrollY := max(float32(0), playbackEpisodeHeaderEstimate+float32(slot)*playbackEpisodeStride-220)
							s.panelScrollState().ScrollTo(0, scrollY, focusScroll)
							v.moveFocus(playerEpisodeID(targetIdx), app.Down, true)
						}
						orderLabel := p.Assets.Text.Detail.EpisodeOrderAsc
						if s.episodeReverse {
							orderLabel = p.Assets.Text.Detail.EpisodeOrderDesc
						}
						btnAppearance := buttonAppearance{
							height: 50, padding: 14, radius: 11, fontSize: 17, iconSize: 19, iconGap: 8,
							background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
						}
						ui.Row().Key("player-episode-controls").Style(style.Width(style.Fill), style.Margin(8, 0, 0, 0), style.Gap(10)).Children(func() {
							p.styledButton(p.Assets.Text.Detail.CurrentEpisode, "following", playerPanelExit, playerPanelGroup,
								func() { jumpToEpisode(s.index) }, btnAppearance)
							p.styledButton(orderLabel, "switch", playerPanelOrder, playerPanelGroup, func() {
								v.stopCatalogHold()
								s.episodeReverse = !s.episodeReverse
								s.panelScrollState().ScrollTo(0, 0)
								v.NotifyPlayback()
							}, btnAppearance)
							if !s.keepQueue {
								p.styledButton(p.Assets.Text.Detail.LatestEpisode, "skip-forward", playerPanelLatest, playerPanelGroup,
									func() { jumpToEpisode(len(s.items) - 1) }, btnAppearance)
							}
						})
					} else {
						p.styledButton(episodesHeading, "following", playerPanelExit, playerPanelGroup,
							func() { v.moveFocus(playerEpisodeID(s.index), app.Down, true) }, buttonAppearance{
								height: 62, padding: 27, radius: 12, fontSize: 22, iconSize: 28, iconGap: 13,
								background: d.secondaryFill, foreground: d.secondaryText,
							}).Style(style.Margin(8, 0, 0, 0))
					}
					ui.Row().Style(style.Width(style.Fill), style.Margin(30, 0, 4, 0), style.Align(style.Baseline), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(episodesHeading).Style(style.FontSize(24), style.TextColor(paint(colors.Text.Secondary)))
						total := len(s.items) + len(upcoming)
						unlocked := 0
						for _, row := range s.items {
							if !row.locked {
								unlocked++
							}
						}
						if len(upcoming) > 0 || unlocked < len(s.items) {
							ui.Textf("%d / %d", unlocked, total).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Muted)))
						} else {
							ui.Textf("%d / %d", min(max(1, s.index+1), len(s.items)), len(s.items)).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Muted)))
						}
					})
					p.playbackVirtualEpisodes(upcoming)
				}
			})
		})
	})
}

const (
	playbackEpisodeRowHeight      float32 = 86
	playbackEpisodeRowGap         float32 = 16
	playbackEpisodeStride         float32 = playbackEpisodeRowHeight + playbackEpisodeRowGap
	playbackEpisodeHeaderEstimate float32 = 420
)

func playbackEpisodeDisplaySlot(itemIdx, playableCount int, reverse bool) int {
	if playableCount <= 0 {
		return 0
	}
	clamped := min(max(0, itemIdx), playableCount-1)
	if reverse {
		return playableCount - 1 - clamped
	}
	return clamped
}

func playbackEpisodeSlotToItem(slot, playableCount int, reverse bool) int {
	if reverse && slot < playableCount {
		return playableCount - 1 - slot
	}
	return slot
}

func (p *PageContext) playbackVirtualEpisodes(upcoming []provider.VideoSegment) {
	s := &p.host.player
	playableCount := len(s.items)
	total := playableCount + len(upcoming)
	if total == 0 {
		return
	}
	listHeight := float32(total)*playbackEpisodeStride - playbackEpisodeRowGap
	const overscan = 5
	scroll := s.panelScrollState()
	reverse := s.episodeReverse

	ui.Box().Key("player-episodes-virtual").Style(style.Width(style.Fill), style.Height(listHeight)).Children(func() {
		virtualFor(func() []int {
			scrollY := scroll.Y()
			y := scrollY - playbackEpisodeHeaderEstimate
			first := min(total, max(0, int(y/playbackEpisodeStride)-overscan))
			end := min(total, max(first, int((scrollY+p.Height)/playbackEpisodeStride)+overscan+1))
			pinned := make([]int, 0, 9)
			pinned = append(pinned, 0, total-1, playbackEpisodeDisplaySlot(s.index, playableCount, reverse), playbackEpisodeDisplaySlot(playableCount-1, playableCount, reverse))
			if raw, ok := strings.CutPrefix(string(p.host.focusSig.Get()), "player/episode/"); ok {
				if idx, err := strconv.Atoi(raw); err == nil && idx >= 0 && idx < playableCount {
					slot := playbackEpisodeDisplaySlot(idx, playableCount, reverse)
					pinned = append(pinned, slot-1, slot, slot+1)
				}
			}
			return virtualWindowIndicesPinned(first, end, pinned, total)
		}, func(slot int) {
			top := float32(slot) * playbackEpisodeStride
			itemIdx := playbackEpisodeSlotToItem(slot, playableCount, reverse)
			ui.Box().Key(fmt.Sprintf("player/row-slot/%t/%d", reverse, slot)).Style(style.Position(style.Absolute), style.Top(top), style.Left(0), style.Right(0), style.Height(playbackEpisodeRowHeight)).Children(func() {
				if slot < playableCount {
					p.playbackEpisodeRow(s.items[itemIdx], itemIdx)
				} else {
					p.playbackUpcomingRow(upcoming[slot-playableCount], slot)
				}
			})
		})
	})

	ui.Watch(func() app.FocusID {
		return p.host.focusSig.Get()
	}, func(focus, _ app.FocusID) {
		if !p.active || !p.host.reveal || s.panel != playerInfo {
			return
		}
		if raw, ok := strings.CutPrefix(string(focus), "player/episode/"); ok {
			if idx, err := strconv.Atoi(raw); err == nil && idx >= 0 && idx < playableCount {
				slot := playbackEpisodeDisplaySlot(idx, playableCount, reverse)
				rowTop := playbackEpisodeHeaderEstimate + float32(slot)*playbackEpisodeStride
				curY := scroll.Y()
				if rowTop < curY+80 || rowTop+playbackEpisodeRowHeight > curY+p.Height-100 {
					targetY := max(float32(0), rowTop-p.Height*0.32)
					scroll.ScrollTo(0, targetY, focusScroll)
				}
			}
		}
	})
}

func (p *PageContext) playbackEpisodeRow(row playbackItem, index int) {
	v, s, colors, d := p.host, &p.host.player, p.Theme.Colors, p.uiColors()
	id := playerEpisodeID(index)
	title := row.label
	if title == "" {
		title = row.item.Title
	}
	number := fmt.Sprintf("%02d", index+1)
	selected := index == s.index
	baseFill, baseInk := d.subtleFill, paint(colors.Text.Primary)
	baseMeta, icon := paint(colors.Text.Muted), "play"
	status := row.status
	if selected {
		baseFill, icon = d.subtleHoverFill, "check"
	} else if row.locked {
		baseFill = withAlpha(colors.Surface.Raised, 0x55)
		baseInk = paint(colors.Text.Muted)
		baseMeta = withAlpha(colors.Text.Muted, 0x99)
		icon = "lock"
		if status == "" {
			status = p.Assets.Text.Detail.EpisodeLocked
		}
	}
	button := ui.Button("").Key(string(id)).Label(number+" "+title).Style(
		style.Width(style.Fill), style.Height(playbackEpisodeRowHeight), style.Radius(13), style.Padding(14, 20),
		style.BorderWidth(1), style.BorderColor(d.subtleBorder),
		style.Background(func() style.Color {
			if p.isFocused(id) {
				return paint(colors.Focus.Background)
			}
			return baseFill
		}),
	).
		AccessSelected(selected).OnClick(func() {
		p.dispatch(func() {
			if !selected {
				v.startPlaybackItem(index, nil)
			}
			s.closePanel(v)
		})
	})
	p.bind(button, id, playerPanelGroup)
	inkFn := func() style.Color {
		if p.isFocused(id) {
			return paint(colors.Focus.Foreground)
		}
		return baseInk
	}
	metaFn := func() style.Color {
		if p.isFocused(id) {
			return d.focusSubtext
		}
		return baseMeta
	}
	button.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(17), style.Align(style.Center)).Children(func() {
			ui.Text(number).Style(style.FontSize(25), style.FontWeight(450), style.TextColor(metaFn))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(4)).Children(func() {
				ui.Text(title).Style(style.Width(style.Fill), style.FontSize(20), style.MaxLines(1), style.TextColor(inkFn))
				if status != "" {
					ui.Text(status).Style(style.Width(style.Fill), style.FontSize(14), style.MaxLines(1), style.TextColor(metaFn))
				}
			})
			ui.Icon(p.Assets.Icon(icon)).Style(style.Width(21), style.Height(21), style.TextColor(metaFn))
		})
	})
}

func (p *PageContext) playbackUpcomingRow(segment provider.VideoSegment, index int) {
	colors, d := p.Theme.Colors, p.uiColors()
	number := fmt.Sprintf("%02d", index+1)
	status := segment.Status
	if status == "" {
		status = p.Assets.Text.Detail.EpisodeUpcoming
	}
	muted := withAlpha(colors.Text.Muted, 0xaa)
	ui.Row().Key(fmt.Sprintf("player/upcoming/%d", index)).Style(style.Width(style.Fill), style.Height(playbackEpisodeRowHeight), style.Radius(13), style.Padding(14, 20), style.Gap(17), style.Align(style.Center), style.Background(withAlpha(colors.Surface.Raised, 0x55)), style.BorderWidth(1), style.BorderColor(d.subtleBorder)).IgnoreInput(true).Children(func() {
		ui.Text(number).Style(style.FontSize(25), style.FontWeight(450), style.TextColor(muted))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(4)).Children(func() {
			ui.Text(segment.Title).Style(style.Width(style.Fill), style.FontSize(20), style.MaxLines(1), style.TextColor(muted))
			ui.Text(status).Style(style.Width(style.Fill), style.FontSize(14), style.MaxLines(1), style.TextColor(muted))
		})
		ui.Icon(p.Assets.Icon("lock")).Style(style.Width(21), style.Height(21), style.TextColor(muted))
	})
}

func (p *PageContext) playbackDiscussion(drawer ui.Element) {
	detail := p.host.discussionDetail()
	d := detail.videoDiscussion()
	fill := paint(p.Theme.Colors.Surface.Panel)
	p.region(videoDiscussionRegion, focusEdges{})
	drawer.Children(func() {
		p.videoDiscussionHeader(d, detail.item.VideoDetails, fill, playerDiscussionLayout)
		p.videoDiscussionRows(d, detail.item.VideoDetails, playerDiscussionLayout)
		p.videoDiscussionComposer(d, fill)
	})
}

func playbackBlocking(state app.PlaybackState) bool {
	return playbackHasAccessDialog(state) || playbackHasBranchOverlay(state) || state.Failure != "" || state.Clock.Ended || state.LiveEnded
}

func (p *PageContext) playbackLimitLabel(limit provider.PlaybackLimit, audioOnly bool) string {
	text := p.Assets.Text.Playback
	switch limit {
	case provider.PlaybackLogin:
		return text.LoginLimit
	case provider.PlaybackMembership:
		return p.sourceText(text.MembershipLimit)
	case provider.PlaybackPurchase:
		return text.PurchaseLimit
	case provider.PlaybackRegion:
		return text.RegionLimit
	case provider.PlaybackDevice:
		return text.DeviceLimit
	case provider.PlaybackSource:
		if audioOnly && text.AudioSourceLimit != "" {
			return text.AudioSourceLimit
		}
		return text.SourceLimit
	}
	return ""
}

func (p *PageContext) playbackToast(message string, expires time.Time) {
	c := ui.Current()
	if message == "" || !c.Now().Before(expires) {
		return
	}
	colors := p.Theme.Colors
	ui.Column().Style(style.Position(style.Absolute), style.Top(154), style.Left(p.Width/2-180), style.Width(360), style.Align(style.Center)).Children(func() {
		ui.Text(message).Style(style.FontSize(20), style.Padding(12, 22), style.Radius(11), style.Background(paint(colors.Surface.Panel)), style.TextColor(paint(colors.Playback.Foreground)))
	})
}
