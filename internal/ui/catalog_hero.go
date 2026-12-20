package tvui

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	homePlayAction           app.FocusID = "home/play"
	homeDetailAction         app.FocusID = "home/details"
	homeLaterAction          app.FocusID = "home/watch-later"
	homeHeroPreviewDelay                 = 1200 * time.Millisecond
	homeHeroPreviewMaxScroll             = 260
)

type catalogHeroPreview struct {
	ref    provider.MediaRef
	due    time.Time
	failed map[provider.MediaRef]bool
	logged provider.MediaRef
}

func (hp *catalogHeroPreview) reset() {
	hp.ref, hp.due, hp.failed, hp.logged = provider.MediaRef{}, time.Time{}, nil, provider.MediaRef{}
}

func catalogPreviewEligibleFocus(focus app.FocusID) bool {
	switch focus {
	case homePlayAction, homeDetailAction, homeLaterAction:
		return true
	}
	key := string(focus)
	return strings.HasPrefix(key, "home/feature/") || strings.HasPrefix(key, "home/card/")
}

func (v *View) stopHomePreview() {
	v.home.heroPreview.ref = provider.MediaRef{}
	v.home.heroPreview.due = time.Time{}
	v.home.heroPreview.logged = provider.MediaRef{}
	if v.Playback != nil && v.Playback.InlinePreviewState().Active {
		if v.Trace {
			log.Printf("hero-preview: stop")
		}
		v.Playback.StopInlinePreview()
	}
}

func (v *View) homePreviewPlayingFor(ref provider.MediaRef) bool {
	if v.Playback == nil || ref.ID == "" {
		return false
	}
	ps := v.Playback.InlinePreviewState()
	return ps.Active && ps.HasFrame && ps.Target.Ref == ref
}

func (v *View) homePreviewShowing(layers []app.Location) bool {
	if len(layers) != 1 || layers[0].Page != app.Home || v.home.tab != "" || v.State.Area != app.ContentArea ||
		!v.hoverPreviewEnabled() || v.Playback == nil || v.Playback.Active() {
		return false
	}
	if len(v.home.featured) == 0 || v.home.selected < 0 || v.home.selected >= len(v.home.featured) {
		return false
	}
	item := v.home.featured[v.home.selected]
	return v.homePreviewPlayingFor(item.Ref)
}

func (p *PageContext) syncCatalogHeroPreview(snapshot app.CatalogSnapshot, scrollY float32) {
	c := ui.Current()
	v := p.host
	home := &v.home
	hp := &home.heroPreview
	entry, _ := p.State.Current()
	if !p.active || p.State.Area != app.ContentArea || !v.hoverPreviewEnabled() || v.reduceMotionEnabled() ||
		home.tab != "" || len(home.featured) == 0 || scrollY >= homeHeroPreviewMaxScroll ||
		snapshot.Phase != app.CatalogReady || v.Playback == nil || v.Playback.Active() ||
		!entry.Capabilities.Has(provider.ResolvePlayback) || !catalogPreviewEligibleFocus(p.State.Focus) {
		v.stopHomePreview()
		return
	}
	item := home.featured[home.selected]
	if !item.Ref.Kind.Valid() || item.Ref.EntryID != entry.ID || hp.failed[item.Ref] {
		v.stopHomePreview()
		return
	}
	if item.Ref != hp.ref {
		v.stopHomePreview()
		hp.ref = item.Ref
		hp.due = c.Now().Add(homeHeroPreviewDelay)
	}
	ps := v.Playback.InlinePreviewState()
	if ps.Target.Ref == item.Ref && ps.Failed {
		if hp.failed == nil {
			hp.failed = make(map[provider.MediaRef]bool)
		}
		hp.failed[item.Ref] = true
		v.stopHomePreview()
		return
	}
	if ps.Active && ps.Target.Ref == item.Ref {
		railW := v.railSpan
		if railW <= 0 {
			railW = collapsedRailWidth
		}
		totalW := p.Width + collapsedRailWidth
		heroH := max(0, float32(homeArtHeight)-scrollY)
		v.Playback.SetInlinePreviewRect(player.ViewportRect{
			X:     float64(railW),
			Y:     0,
			W:     float64(max(0, totalW-railW)),
			H:     float64(heroH),
			Cover: true,
		})
		v.Playback.TickInlinePreview(c.Now())
		ps = v.Playback.InlinePreviewState()
		if ps.HasFrame && hp.logged != item.Ref {
			hp.logged = item.Ref
			if v.Trace {
				log.Printf("hero-preview: ready ref=%s", item.Ref.ID)
			}
		}
		delay := 120 * time.Millisecond
		if ps.HasFrame {
			delay = 250 * time.Millisecond
		}
		cancel := c.After(delay, func() {
			v.syncPlaybackSignals()
			bumpSignal(v.homeTimerSig)
		})
		ui.OnCleanup(cancel)
		return
	}
	if remaining := hp.due.Sub(c.Now()); remaining > 0 {
		cancel := c.After(remaining, func() {
			bumpSignal(v.homeTimerSig)
		})
		ui.OnCleanup(cancel)
		return
	}
	railW := v.railSpan
	if railW <= 0 {
		railW = collapsedRailWidth
	}
	totalW := p.Width + collapsedRailWidth
	heroH := max(0, float32(homeArtHeight)-scrollY)
	if v.Trace {
		log.Printf("hero-preview: start ref=%s", item.Ref.ID)
	}
	v.Playback.StartInlinePreview(provider.PlaybackTarget{Ref: item.Ref})
	v.Playback.SetInlinePreviewRect(player.ViewportRect{
		X:     float64(railW),
		Y:     0,
		W:     float64(max(0, totalW-railW)),
		H:     float64(heroH),
		Cover: true,
	})
	cancel := c.After(120*time.Millisecond, func() {
		v.syncPlaybackSignals()
		bumpSignal(v.homeTimerSig)
	})
	ui.OnCleanup(cancel)
}

type catalogFeatureInfo struct {
	ref    provider.MediaRef
	due    time.Time
	cancel context.CancelFunc
	loaded map[provider.MediaRef]provider.MediaItem
}

func (info *catalogFeatureInfo) stop() {
	if info.cancel != nil {
		info.cancel()
	}
	info.ref, info.due, info.cancel = provider.MediaRef{}, time.Time{}, nil
}

func (info *catalogFeatureInfo) reset() {
	info.stop()
	info.loaded = nil
}

func (p *PageContext) syncCatalogFeatureInfo(snapshot app.CatalogSnapshot, scrollY float32) {
	c := ui.Current()
	home := &p.host.home
	info := &home.featureInfo
	entry, _ := p.State.Current()
	if !p.active || !p.host.hoverPreviewEnabled() || home.tab != "" || len(home.featured) == 0 || scrollY >= homeHeroHeight ||
		snapshot.Phase != app.CatalogReady || !entry.Capabilities.Has(provider.GetCatalogItem) {
		info.stop()
		return
	}
	item := home.featured[home.selected]
	if item.Ref != info.ref {
		info.stop()
		info.ref, info.due = item.Ref, c.Now().Add(450*time.Millisecond)
	}
	if _, seen := info.loaded[item.Ref]; seen || info.cancel != nil ||
		(item.Category != "" && item.Subtitle != "" && item.Quality != "") {
		return
	}
	if remaining := info.due.Sub(c.Now()); remaining > 0 {
		cancel := c.After(remaining, func() {
			bumpSignal(p.host.homeTimerSig)
		})
		ui.OnCleanup(cancel)
		return
	}
	info.cancel = p.host.Catalog.ReadItem(item.Ref, func(loaded provider.MediaItem, _ error) {
		if info.loaded == nil {
			info.loaded = make(map[provider.MediaRef]provider.MediaItem)
		}
		info.loaded[item.Ref], info.cancel = loaded, nil
		bumpSignal(p.host.homeFeatureSig)
	})
}

func (p *PageContext) catalogBackdrop() {
	v := p.host
	home := &v.home
	colors := p.Theme.Colors
	canvas := paint(colors.Surface.Canvas)
	scroll := p.scroll()

	visible := ui.NewMemo(func() bool {
		v.homeFeatureSig.Get()
		return home.tab == "" && len(home.featured) != 0 && scroll.Y() < homeArtHeight
	})

	ui.Show(visible, func() {
		fadeAnim := ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
		artOpacity := func() float32 {
			v.homeFeatureSig.Get()
			v.pbPreviewSig.Get()
			if len(home.featured) > 0 && home.selected >= 0 && home.selected < len(home.featured) &&
				v.homePreviewPlayingFor(home.featured[home.selected].Ref) {
				return 0
			}
			return 1
		}
		fade := ui.NewAnimated(ui.Untrack(artOpacity), fadeAnim)
		ui.Watch(artOpacity, func(target, _ float32) {
			if v.reduceMotionEnabled() {
				fade.Jump(target)
			} else {
				fade.Animate(target, fadeAnim)
			}
		})

		ui.Box().Key("home-backdrop").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(homeArtHeight), s.Overflow(s.Clip)).Children(func() {
			_, exit := p.catalogSlide()
			track := ui.Box().Key("home-art-track").Style(s.Width(s.Fill), s.Height(s.Fill), ui.LiveOpacity(fade))
			if len(exit) > 0 {
				track.ChildExit(exit...)
			}
			track.Children(func() {
				ui.DynamicOn(func() provider.MediaRef {
					v.homeFeatureSig.Get()
					if len(home.featured) == 0 || home.selected < 0 || home.selected >= len(home.featured) {
						return provider.MediaRef{}
					}
					return home.featured[home.selected].Ref
				}, func(ref provider.MediaRef) {
					if ref.ID == "" || len(home.featured) == 0 || home.selected < 0 || home.selected >= len(home.featured) {
						return
					}
					item := home.featured[home.selected]
					transition, _ := p.catalogSlide()
					backdropImg := ui.NewMemo(func() ui.ImageSource {
						v.artworkSig.Get()
						v.homeFeatureSig.Get()
						cur := item
						if len(home.featured) > 0 && home.selected >= 0 && home.selected < len(home.featured) && home.featured[home.selected].Ref == ref {
							cur = home.featured[home.selected]
						}
						if img := p.catalogBitmap(catalogImageKey{location: cur.BackdropURL, backdrop: true}); img != nil {
							return img
						}
						if img := p.catalogCover(cur.CoverURL); img != nil {
							return img
						}
						return nil
					})
					ui.Box().Key(item.Ref).Style(
						s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
						transition.attr(v.reduceMotionEnabled()),
					).Children(func() {
						ui.Show(func() bool { return backdropImg.Get() != nil }, func() {
							ui.Image(backdropImg).Fit(ui.Cover).ObjectPosition(0.6, 0.46).Style(
								s.Width(s.Fill), s.Height(s.Fill),
								ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond}, Opacity: true}),
								s.Enter(s.Opacity(0)),
							)
						})
					})
				})
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
				Angle: 90, Stops: []ui.GradientStop{
					{Color: canvas, At: 0},
					{Color: withAlpha(colors.Surface.Canvas, 0xed), At: 0.08},
					{Color: withAlpha(colors.Surface.Canvas, 0x77), At: 0.43},
					{Color: withAlpha(colors.Surface.Canvas, 0), At: 0.71},
				},
			}))
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
				Angle: 180, Stops: []ui.GradientStop{
					{Color: withAlpha(colors.Surface.Canvas, 0x66), At: 0},
					{Color: withAlpha(colors.Surface.Canvas, 0), At: 0.22},
					{Color: withAlpha(colors.Surface.Canvas, 0), At: 0.55},
					{Color: withAlpha(colors.Surface.Canvas, 0xe8), At: 0.93},
					{Color: canvas, At: 1},
				},
			}))
		})
	})
}

func (p *PageContext) catalogSlide() (pageTransition, []s.Attr) {
	if p.host.reduceMotionEnabled() {
		return pageTransition{}, nil
	}
	distance := p.Width
	if p.host.home.featureStep < 0 {
		distance = -distance
	}
	exit := []s.Attr{s.X(-distance)}
	return pageTransition{
		transition: ui.Transition{
			Animation: ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.EaseInOut},
			Pose:      true,
			Position:  true,
		},
		enter: []s.Attr{s.X(distance)},
		exit:  exit,
	}, exit
}

type heroRenderKey struct {
	scrolled    bool
	empty       bool
	count       int
	selected    int
	ref         provider.MediaRef
	title       string
	subtitle    string
	category    string
	quality     string
	hasDuration bool
	duration    int64
	hasProgress bool
	progress    int64
	backdropURL string
	coverURL    string
}

func (p *PageContext) catalogHero(current app.CatalogSnapshot) {
	v := p.host
	home, colors := &v.home, p.Theme.Colors
	scroll := p.scroll()

	ui.Box().Key("catalog-hero").Style(s.Width(s.Fill), s.Height(homeHeroHeight)).Children(func() {
		ui.DynamicOn(func() heroRenderKey {
			v.homeFeatureSig.Get()
			scrolled := scroll.Y() >= homeHeaderHeight+homeHeroHeight+homeShelfHeight
			if len(home.featured) == 0 {
				return heroRenderKey{empty: true, scrolled: scrolled}
			}
			if scrolled {
				return heroRenderKey{scrolled: true, count: len(home.featured), selected: home.selected}
			}
			idx := min(max(home.selected, 0), len(home.featured)-1)
			item := home.featured[idx]
			if info := home.featureInfo.loaded[item.Ref]; info.Title != "" {
				if item.Category == "" {
					item.Category = info.Category
				}
				if item.Quality == "" {
					item.Quality = info.Quality
				}
				if item.Subtitle == "" {
					item.Subtitle = info.Subtitle
				}
			}
			k := heroRenderKey{
				count:       len(home.featured),
				selected:    idx,
				ref:         item.Ref,
				title:       item.Title,
				subtitle:    item.Subtitle,
				category:    item.Category,
				quality:     item.Quality,
				backdropURL: item.BackdropURL,
				coverURL:    item.CoverURL,
			}
			if item.DurationSeconds != nil {
				k.hasDuration = true
				k.duration = *item.DurationSeconds
			}
			if item.ProgressSeconds != nil {
				k.hasProgress = true
				k.progress = *item.ProgressSeconds
			}
			return k
		}, func(k heroRenderKey) {
			if k.empty || len(home.featured) == 0 {
				entry, _ := p.State.Current()
				if current.Phase == app.CatalogFailed && current.Error == provider.NeedsSignIn && entry.Capabilities.Has(provider.SignIn) {
					p.catalogGuestHero(entry)
					return
				}
				ui.Box().Style(s.Position(s.Absolute), s.Top(76), s.Left(103)).Children(func() {
					p.catalogStatus(current)
				})
				p.catalogHeroActions(nil)
				return
			}
			if k.scrolled {
				return
			}
			item := home.featured[home.selected]
			if info := home.featureInfo.loaded[item.Ref]; info.Title != "" {
				if item.Category == "" {
					item.Category = info.Category
				}
				if item.Quality == "" {
					item.Quality = info.Quality
				}
				if item.Subtitle == "" {
					item.Subtitle = info.Subtitle
				}
			}
			p.catalogHeroCopy(item, home.selected)
			p.catalogHeroActions(&item)
			ui.Text(p.Assets.Text.Home.HeroCaption).Style(s.Position(s.Absolute), s.Right(83), s.Bottom(76), s.FontSize(13), s.LetterSpacing(3), s.TextColor(withAlpha(colors.Text.Secondary, 0xb3)))
			p.catalogPager()
		})
	})
}

func (p *PageContext) catalogGuestHero(entry app.Entry) {
	colors := p.Theme.Colors
	title := entry.Auth.GuestTitle
	if title == "" {
		title = entry.Name
	}
	if title == "" {
		title = p.Assets.Text.Auth.AccountTitle
	}
	desc := entry.Auth.GuestDescription
	if desc == "" {
		desc = p.Assets.Text.Activity.SignInNeeded
	}
	ui.Column().Key("catalog-guest-hero").Style(s.Position(s.Absolute), s.Top(112), s.Left(103), s.Width(min(760, p.Width-186)), s.Gap(22)).Children(func() {
		ui.Row().Style(s.Height(19), s.Gap(15), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(24), s.Height(1), s.Background(paint(colors.Accent.Soft)))
			ui.Text("SIGN IN").Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(5), s.TextColor(paint(colors.Text.Secondary)))
		})
		ui.Text(title).Style(s.FontSize(60), s.FontWeight(650), s.LineHeight(1.2), s.MaxLines(2))
		ui.Text(desc).Style(s.FontSize(22), s.LineHeight(1.7), s.MaxLines(3), s.TextColor(paint(colors.Text.Secondary)))
	})
	ui.Row().Style(s.Position(s.Absolute), s.Left(103), s.Top(498), s.Gap(16), s.Align(s.Center)).Children(func() {
		appearance := p.playButtonAppearance()
		appearance.padding = 28
		p.styledButton(p.signInActionLabel(), "user", homePlayAction, homeHero, func() {
			p.host.openSignIn()
		}, appearance).Style(s.Align(s.Center), s.Justify(s.Center))
	})
}

func (p *PageContext) catalogHeroCopy(item provider.MediaItem, selected int) {
	c := ui.Current()
	colors := p.Theme.Colors
	transition, exit := p.catalogSlide()
	track := ui.Box().Key("hero-copy-track").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Height(498), s.Overflow(s.Clip))
	if len(exit) > 0 {
		track.ChildExit(exit...)
	}
	track.Children(func() {
		ui.Box().Key(item.Ref).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			transition.attr(p.host.reduceMotionEnabled()),
		).Children(func() {
			ui.Row().Style(s.Position(s.Absolute), s.Top(76), s.Left(103), s.Height(19), s.Gap(15), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(24), s.Height(1), s.Background(paint(colors.Accent.Soft)))
				ui.Text(catalogEyebrow(c.Now(), selected, p.Assets.Text.Home)).Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(5), s.TextColor(paint(colors.Text.Secondary)))
			})
			p.catalogHeadline(item.Title)
			ui.Box().Style(s.Position(s.Absolute), s.Top(346), s.Left(103), s.Height(27)).Children(func() {
				p.catalogHeroMetadata(item)
			})
			if item.Subtitle != "" {
				ui.Text(item.Subtitle).Style(s.Position(s.Absolute), s.Top(389), s.Left(103), s.Width(min(690, p.Width-186)), s.FontSize(21), s.LineHeight(1.8), s.MaxLines(2), s.TextColor(paint(colors.Text.Secondary)))
			}
		})
	})
}

func (p *PageContext) catalogHeadline(title string) {
	width := min(767, p.Width-186)
	if strings.Contains(title, "\n") {
		for index, line := range strings.SplitN(title, "\n", 3) {
			if index == 2 {
				break
			}
			ui.Text(line).Style(s.Position(s.Absolute), s.Top(112+101*float32(index)), s.Left(103), s.Width(width), s.FontSize(86), s.FontWeight(650), s.LetterSpacing(4), s.LineHeight(1.17), s.MaxLines(1))
		}
		return
	}
	ui.Text(title).Style(s.Position(s.Absolute), s.Top(108), s.Left(103), s.Width(width), s.FontSize(84), s.FontWeight(650), s.LetterSpacing(4), s.LineHeight(1.17), s.MaxLines(2))
}

func catalogEyebrow(now time.Time, index int, labels homeLabels) string {
	label := labels.EyebrowAfterHours
	switch hour := now.Hour(); {
	case hour >= 5 && hour < 11:
		label = labels.EyebrowMorning
	case hour >= 11 && hour < 14:
		label = labels.EyebrowMidday
	case hour >= 14 && hour < 18:
		label = labels.EyebrowAfternoon
	case hour >= 18 && hour < 23:
		label = labels.EyebrowTonight
	}
	return fmt.Sprintf("%s / %02d", label, index+1)
}

func (p *PageContext) catalogHeroMetadata(item provider.MediaItem) {
	colors, d := p.Theme.Colors, p.uiColors()
	secondary := d.secondaryText
	ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
		if item.Quality != "" {
			ui.Text(item.Quality).Style(s.Padding(3, 7), s.Radius(4), s.FontSize(13), s.LetterSpacing(1), s.FontWeight(600), s.BorderWidth(1), s.BorderColor(paint(colors.Border.Strong)), s.TextColor(secondary))
		}
		if item.Category != "" {
			ui.Text(item.Category).Style(s.FontSize(19), s.TextColor(secondary))
		}
		if item.DurationSeconds != nil {
			if item.Category != "" {
				ui.Box().Style(s.Width(3), s.Height(3), s.Radius(2), s.Background(secondary))
			}
			ui.Text(catalogDuration(*item.DurationSeconds)).Style(s.FontSize(19), s.TextColor(secondary))
		}
	})
}

func (p *PageContext) catalogHeroActions(item *provider.MediaItem) {
	text, d := p.Assets.Text.Home, p.uiColors()
	entry, _ := p.State.Current()
	ui.Row().Style(s.Position(s.Absolute), s.Left(103), s.Top(498), s.Gap(16), s.Align(s.Center)).Children(func() {
		p.styledButton(text.Play, "play-filled", homePlayAction, homeHero, func() {
			if item != nil && p.canPlay(item.Ref) {
				if queue, idx := p.playbackQueueFromList(*item, p.host.home.featured, p.host.home.selected); len(queue) > 1 {
					p.openPlayback(queue, idx, true, nil)
					return
				}
				p.openPlayback([]playbackItem{{item: *item}}, 0, false, nil)
				return
			}
			p.openCatalogAction("play", text.Play, nil)
		}, p.playButtonAppearance()).Style(s.Width(179), s.Align(s.Center), s.Justify(s.Center))
		if item != nil && p.canOpenVideoDetail(item.Ref) {
			p.styledButton(text.Details, "info", homeDetailAction, homeHero, func() {
				p.openMediaFromList(*item, p.host.home.featured, p.host.home.selected)
			}, buttonAppearance{
				height: 62, padding: 0, radius: 12, fontSize: 22, iconSize: 28, iconGap: 13, fontWeight: 550,
				background: d.secondaryFill, foreground: d.secondaryText,
				border: d.secondaryBorder,
			}).Style(s.Width(185), s.Align(s.Center), s.Justify(s.Center))
		}
		if item != nil && p.canEditWatchLater(entry) {
			featured := *item
			button := ui.Button("").Key(string(homeLaterAction)).Label(text.Later).Style(
				s.Width(62), s.Height(62), s.Radius(12), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center),
				ui.Animate(&focusColorTransition),
				s.Dynamic(func() s.Attr {
					th := p.currentTheme()
					colors, dd := th.Colors, deriveColors(th)
					bg, ink, borderColor := dd.secondaryFill, paint(colors.Text.Primary), dd.secondaryBorder
					if p.isFocused(homeLaterAction) {
						bg, ink = paint(colors.Focus.Background), paint(colors.Focus.Foreground)
						if !th.Dark && dd.focusBorder.A != 0 {
							borderColor = dd.focusBorder
						}
					}
					return s.Of(s.BorderColor(borderColor), s.Background(bg), s.TextColor(ink))
				}),
			).OnClick(func() { p.dispatch(func() { p.addCatalogWatchLater(featured) }) })
			p.bind(button, homeLaterAction, homeHero)
			button.Children(func() { ui.Icon(p.Assets.Icon("plus")).Style(s.Width(28), s.Height(28)) })
		}
	})
}

func (p *PageContext) addCatalogWatchLater(item provider.MediaItem) {
	v := p.host
	if v.Auth == nil || v.Auth.Accounts().CurrentID == "" {
		v.openSignIn()
		return
	}
	v.Catalog.EditVideo(provider.VideoEdit{
		Ref: item.Ref, Interaction: provider.VideoWatchLater, Enabled: true,
	}, func(_ provider.VideoEditResult, err error) {
		if err != nil {
			v.setNotice(p.videoOperationError(err, p.Assets.Text.Detail.UpdateFailed))
			v.Notify()
			return
		}
		v.setNotice(p.Assets.Text.Detail.LaterAdded)
		if v.Activity != nil {
			v.Activity.Refresh(provider.AccountQuery{Section: provider.AccountWatchLater})
		}
		v.Notify()
	})
}

func (p *PageContext) catalogPager() {
	home, text, colors := &p.host.home, p.Assets.Text.Home, p.Theme.Colors
	ui.Row().Key("hero-pager").Style(s.Position(s.Absolute), s.Right(83), s.Bottom(19), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Textf("%02d / %02d", home.selected+1, len(home.featured)).Style(s.Margin(0, 20, 0, 0), s.FontSize(13), s.LetterSpacing(3), s.TextColor(paint(colors.Text.Secondary)))
		for i := range home.featured {
			idx := i
			id := homeFeatureID(idx)
			length, fill := float32(34), withAlpha(colors.Text.Muted, 0x66)
			if idx == home.selected {
				length, fill = 65, paint(colors.Focus.Background)
			}
			button := ui.Button("").Key(string(id)).Label(fmt.Sprintf(text.Feature, idx+1)).
				Style(s.Width(length), s.Height(24), s.Padding(0, 0), s.Radius(4), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).
				OnClick(func() {
					p.dispatch(func() {
						home.featureStep = 1
						if idx < home.selected {
							home.featureStep = -1
						}
						p.setHomeFocus(id, false)
					})
				})
			p.bind(button, id, homePager)
			button.Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(10.5), s.Height(3), s.Radius(2), s.Background(fill))
				ui.Show(func() bool { return p.isFocused(id) }, func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), s.Radius(4), s.BorderWidth(1), s.BorderColor(func() s.Color {
						return paint(p.currentTheme().Colors.Focus.Ring)
					}))
				})
			})
		}
	})
}
