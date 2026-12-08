package tvui

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

const (
	collapsedRailWidth float32 = 116
	expandedRailWidth  float32 = 288
	railNowPlaying             = app.FocusID("rail/now-playing")
)

type navigationRail struct{}

func railWidth(state *app.State) float32 {
	if state.Area == app.NavigationArea {
		return expandedRailWidth
	}
	return collapsedRailWidth
}

func railWidthForArea(area app.FocusArea) float32 {
	if area == app.NavigationArea {
		return expandedRailWidth
	}
	return collapsedRailWidth
}

func (navigationRail) Render(p *PageContext) {
	c := ui.Current()
	v := p.host
	expanded := ui.NewMemo(func() bool {
		return v.areaSig.Get() == app.NavigationArea
	})

	width := ui.NewAnimated(railWidthForArea(v.areaSig.Peek()), ui.Animation{Duration: railDuration})
	ui.Watch(func() float32 {
		return railWidthForArea(v.areaSig.Get())
	}, func(target, _ float32) {
		if v.reduceMotionEnabled() {
			width.Jump(target)
		} else {
			width.Animate(target, ui.Animation{Duration: railDuration})
		}
	})
	ui.Watch(width.Get, func(w, _ float32) {
		v.railSpan = w
		v.railSpanSig.Set(w)
	})

	brandOpacity := ui.AnimateTo(func() float32 {
		if expanded.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: railDuration, NonMotion: true})

	labelOpacity := ui.AnimateTo(func() float32 {
		if expanded.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: focusDuration, NonMotion: true})

	// Keep the rail's right-edge destination synchronized with route, entry, and focus.
	type railEdgeKey struct {
		route app.Route
		focus app.FocusID
		entry string
	}
	ui.Watch(func() railEdgeKey {
		return railEdgeKey{
			route: v.rootRouteSig.Get(),
			focus: v.focusSig.Get(),
			entry: v.entrySig.Get(),
		}
	}, func(k railEdgeKey, _ railEdgeKey) {
		rightRegion := "content"
		if k.route.Page == app.Library {
			rightRegion = favoriteTabs
		}
		p.focusScope().setRegion("rail", focusRegion{
			navigation: true,
			edges:      focusEdges{app.Right: {Focus: v.State.ContentFocus(), Region: rightRegion}},
		})
	})

	// Rescue focus if background audio ends while railNowPlaying holds focus.
	ui.Watch(v.hasBgAudioSig.Get, func(hasAudio, _ bool) {
		if !hasAudio && v.focus.active == p.focusScope() && v.State.Focus == railNowPlaying {
			owner := v.Pages.navigationOwner(v.State.Route)
			if owner == "" {
				owner = app.Home
			}
			v.State.Focus, v.reveal = app.RailFocus(owner), true
			v.syncFocusSignals(true)
		}
	})

	rail := ui.Column().Key("rail").
		MaterialFunc(func() ui.Material {
			if !p.currentTheme().Dark {
				return glass.Blur{Radius: 28}
			}
			return nil
		}).
		Style(
			s.NoShrink(true),
			s.Padding(40, 24, 36, 24),
			s.Overflow(s.Clip),
			s.Width(width.Get),
			s.Height(func() s.Length { return s.Px(c.Size().Get().Height) }),
			s.Background(func() s.Color {
				th := p.currentTheme()
				if !th.Dark {
					return withAlpha(th.Colors.Surface.Sidebar, 0xcc)
				}
				return paint(th.Colors.Surface.Sidebar)
			}),
		)

	rail.Children(func() {
		ui.Show(func() bool { return !p.currentTheme().Dark }, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(1),
				s.Background(s.Palette.Border),
			)
		})
		ui.Box().Style(s.Width(240), s.Height(103)).Children(func() {
			ui.Row().Style(s.Width(240), s.Height(48), s.Gap(18), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(68), s.Height(48), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Image(func() ui.ImageSource {
						return p.Assets.BrandMark(p.currentTheme().Dark)
					}).Style(s.Width(48), s.Height(48))
				})
				ui.Text("MikuTV").Style(
					s.FontSize(26),
					s.FontWeight(s.Bold),
					s.TextColor(s.Palette.Text),
					s.Opacity(brandOpacity.Get),
				)
			})
		})
		type railListKey struct {
			count     int
			pages     [12]app.Page
			localeRev uint64
		}
		railKeyFor := func(placement navPlacement) func() railListKey {
			return func() railListKey {
				v.entrySig.Get()
				v.entriesSig.Get()
				loc := v.localeSig.Get().rev
				links := p.Pages.navigation(p.State, placement)
				k := railListKey{count: len(links), localeRev: loc}
				for i, link := range links {
					if i >= len(k.pages) {
						break
					}
					k.pages[i] = link.Policy.Route.Page
				}
				return k
			}
		}

		ui.Box().Style(s.Height(55))
		ui.Column().Style(s.Gap(20)).Children(func() {
			ui.DynamicOn(railKeyFor(primaryNavigation), func(_ railListKey) {
				for _, link := range p.Pages.navigation(p.State, primaryNavigation) {
					p.railButton(link, width, labelOpacity)
				}
			})
		})
		ui.Spacer().Style(s.Grow(1))
		ui.Column().Style(s.Gap(16)).Children(func() {
			ui.Show(v.hasBgAudioSig, func() {
				p.railNowPlayingButton(width, labelOpacity)
			})
			ui.DynamicOn(railKeyFor(utilityNavigation), func(_ railListKey) {
				for _, link := range p.Pages.navigation(p.State, utilityNavigation) {
					p.railButton(link, width, labelOpacity)
				}
			})
		})
	})
}

func (p *PageContext) railButton(registration Registration, railW, labelOpacity *ui.Animated) {
	v := p.host
	link := registration.Navigation
	page := registration.Policy.Route.Page
	id := app.RailFocus(page)

	labelOf := func() string {
		v.localeSig.Get()
		if link.Label != nil {
			switch page {
			case app.Account:
				v.authSig.Get()
			case app.Library:
				v.activitySig.Get()
				v.entrySig.Get()
			}
			return link.Label(p)
		}
		if nav := p.text().Nav[page]; nav != "" {
			return nav
		}
		return link.Title
	}

	selected := ui.NewMemo(func() bool {
		return p.Pages.navigationOwner(v.rootRouteSig.Get()) == page
	})

	e := ui.Button("").Key(string(id)).
		Label(labelOf).
		Style(
			s.Width(func() s.Length { return s.Px(railW.Get() - 48) }),
			s.Height(66),
			s.Padding(0, 12),
			s.Radius(16),
			ui.Animate(&focusColorTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				colors, d := th.Colors, p.colors()
				background, foreground := s.Transparent, paint(colors.Text.Muted)
				borderW, borderColor := float32(0), s.Transparent
				if selected.Get() {
					background, foreground = withAlpha(colors.Text.Primary, 0x0e), paint(colors.Text.Primary)
				}
				if p.isFocused(id) {
					background, foreground = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
					if !th.Dark {
						borderW, borderColor = 1, d.focusBorder
					}
				}
				return s.Of(
					s.BorderWidth(borderW),
					s.BorderColor(borderColor),
					s.Background(background),
					s.TextColor(foreground),
				)
			}),
		).
		OnClick(func() {
			p.dispatch(func() {
				if p.State.Navigate(registration.Policy.Route) {
					p.State.Focus, p.State.Area = p.State.ContentFocus(), app.ContentArea
				}
			})
		})

	e.Children(func() {
		ui.Show(selected, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(-23), s.Top(21), s.Radius(4),
				s.Background(s.Palette.AccentHover),
				s.Width(4), s.Height(24),
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(40), s.Height(40), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if link.Symbol != nil {
					type symbolKey struct {
						accountID   string
						accountName string
						avatar      ui.ImageSource
					}
					ui.DynamicOn(func() symbolKey {
						v.authSig.Get()
						k := symbolKey{avatar: v.avatarSig.Get()}
						if v.Auth != nil {
							if acc, ok := currentAccount(v.Auth.Accounts()); ok {
								k.accountID, k.accountName = acc.ID, acc.Name
							}
						}
						return k
					}, func(_ symbolKey) {
						link.Symbol(p)
					})
				} else {
					ui.Icon(p.Assets.Icon(link.Icon)).Style(s.Width(26), s.Height(26))
				}
			})
			ui.Text(labelOf).Style(s.Width(180), s.MaxLines(1), s.FontSize(22), s.Opacity(labelOpacity.Get))
		})
	})
	p.bind(e, id, "rail")
}

func (p *PageContext) railNowPlayingButton(railW, labelOpacity *ui.Animated) {
	c := ui.Current()
	v := p.host

	currentTitle := func() string {
		media := v.pbMediaSig.Get()
		if media.ItemTitle != "" {
			return media.ItemTitle
		}
		return p.text().Playback.NowPlaying
	}
	accessLabel := func() string {
		nowPlayingLabel := p.text().Playback.NowPlaying
		if title := v.pbMediaSig.Get().ItemTitle; title != "" && title != nowPlayingLabel {
			return nowPlayingLabel + " · " + title
		}
		return nowPlayingLabel
	}

	e := ui.Button("").Key(string(railNowPlaying)).
		Label(accessLabel).
		Style(
			s.Width(func() s.Length { return s.Px(railW.Get() - 48) }),
			s.Height(66),
			s.Padding(0, 12),
			s.Radius(16),
			ui.Animate(&focusColorTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				colors, d := th.Colors, p.colors()
				background, foreground := s.Transparent, paint(colors.Text.Primary)
				borderW, borderColor := float32(0), s.Transparent
				if p.isFocused(railNowPlaying) {
					background, foreground = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
					if !th.Dark {
						borderW, borderColor = 1, d.focusBorder
					}
				}
				return s.Of(
					s.BorderWidth(borderW),
					s.BorderColor(borderColor),
					s.Background(background),
					s.TextColor(foreground),
				)
			}),
		).
		OnClick(func() {
			p.dispatch(func() { v.ResumeBackgroundAudio() })
		})

	coverMemo := ui.NewMemo(func() ui.ImageSource {
		v.catalogSig.Get()
		url := v.pbMediaSig.Get().ItemCover
		if url == "" {
			return nil
		}
		if bmp := p.catalogCover(url); bmp != nil {
			return bmp
		}
		if v.Catalog != nil {
			v.Catalog.PrepareArtwork([]string{url})
		}
		return nil
	})

	e.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true)).Children(func() {
				ui.Box().Key("rail-np-cover").Style(
					s.Width(40), s.Height(40), s.Radius(8), s.Overflow(s.Clip), s.BorderWidth(1),
					s.Background(p.surfacePanel),
					s.BorderColor(func() s.Color { return withAlpha(p.currentTheme().Colors.Text.Primary, 0x18) }),
				).Children(func() {
					ui.Show(func() bool { return coverMemo.Get() != nil }, func() {
						ui.Image(coverMemo).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					}, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(p.Assets.Icon("stage-audio")).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
						})
					})
				})
				ui.Row().Key("rail-np-eq").Style(
					s.Position(s.Absolute), s.Right(-2), s.Bottom(-2), s.Radius(8.5),
					s.BorderWidth(1), s.Justify(s.Center), s.Align(s.End), s.Padding(0, 0, 3, 0), s.Gap(2), s.Width(17), s.Height(17),
					s.Dynamic(func() s.Attr {
						colors := p.currentTheme().Colors
						badgeBg := paint(colors.Surface.Sidebar)
						badgeBorder := withAlpha(colors.Accent.Primary, 0x66)
						if p.isFocused(railNowPlaying) {
							badgeBg = paint(colors.Focus.Background)
							badgeBorder = withAlpha(colors.Focus.Foreground, 0x33)
						}
						return s.Of(s.Background(badgeBg), s.BorderColor(badgeBorder))
					}),
				).Children(func() {
					for i := range 3 {
						idx := i
						ui.Box().Key(idx).Style(
							s.Width(2), s.Radius(1),
							s.Height(func() s.Length {
								playing := v.pbPlayingSig.Get()
								v.pbClockSig.Get()
								barHeights := [3]float32{4, 7, 5}
								if playing {
									if v.reduceMotionEnabled() {
										barHeights = [3]float32{5, 9, 6}
									} else {
										frames := [4][3]float32{
											{5, 9, 6},
											{8, 5, 9},
											{6, 10, 5},
											{9, 6, 8},
										}
										barHeights = frames[(c.Now().UnixMilli()/int64(backgroundAudioPoll.Milliseconds()))%4]
									}
								}
								return s.Px(barHeights[idx])
							}),
							s.Background(func() s.Color {
								if p.isFocused(railNowPlaying) {
									return paint(p.currentTheme().Colors.Focus.Foreground)
								}
								return s.Palette.Accent
							}),
						)
					}
				})
			})
			ui.Text(currentTitle).Style(s.Width(180), s.MaxLines(1), s.FontSize(22), s.Opacity(labelOpacity.Get))
		})
	})
	p.bind(e, railNowPlaying, "rail")
}
