package tvui

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
	"github.com/yuchanns/MikuTV/internal/topshelf"
)

const (
	focusDuration     = 140 * time.Millisecond
	railDuration      = 220 * time.Millisecond
	focusBottomMargin = 64
	screenBottomInset = 80
)

var focusScroll = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}

type pageTransition struct {
	transition ui.Transition
	enter      []style.Attr
	exit       []style.Attr
}

func (t pageTransition) attr(reduceMotion bool) style.Attr {
	if reduceMotion || t.transition.Animation.Duration <= 0 {
		return style.Attr{}
	}
	tr := t.transition
	attrs := make([]style.Attr, 0, 3)
	attrs = append(attrs, ui.Animate(&tr))
	if len(t.enter) > 0 {
		attrs = append(attrs, style.Enter(t.enter...))
	}
	if len(t.exit) > 0 {
		attrs = append(attrs, style.Exit(t.exit...))
	}
	return style.Of(attrs...)
}

func (t pageTransition) fadeAttr(reduceMotion bool) style.Attr {
	if reduceMotion || t.transition.Animation.Duration <= 0 {
		return style.Attr{}
	}
	tr := ui.Transition{
		Animation: t.transition.Animation,
		Opacity:   true,
	}
	return style.Of(ui.Animate(&tr), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
}

var menuTransition = pageTransition{
	transition: ui.Transition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Position:  true,
	},
	enter: []style.Attr{style.Opacity(0), style.Y(14)},
	exit:  []style.Attr{style.Opacity(0), style.Y(-8)},
}

var videoDetailTransition = pageTransition{
	transition: ui.Transition{
		Animation:      ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseInOut},
		Opacity:        true,
		Pose:           true,
		Position:       true,
		CacheTransform: true,
	},
	enter: []style.Attr{style.Opacity(0), style.Scale(0.90)},
	exit:  []style.Attr{style.Opacity(0), style.Scale(0.90)},
}

type scrollKey struct {
	entry string
	route app.Route
}

type navigationTrace struct {
	entry string
	route app.Route
	focus app.FocusID
}

type rootScreenDesc struct {
	entry      string
	screenKey  app.Route
	fullScreen bool
}

type modalLayerDesc struct {
	entry string
	route app.Route
	depth int
}

type Options struct {
	State            *app.State
	Catalog          *app.Catalog
	Search           *app.CatalogSearch
	Following        *app.FollowingFeed
	Series           *app.SeriesCatalog
	Live             *app.LiveCatalog
	LiveChat         *app.LiveChat
	Auth             *app.Auth
	Activity         *app.AccountActivity
	PrivateMessages  *app.PrivateMessages
	DanmakuRules     *app.DanmakuRules
	PlaybackSettings *app.PlaybackSettings
	Appearance       *app.AppearanceSettings
	Locale           *app.LocaleSettings
	PluginCatalog    *app.PluginCatalog
	Pages            *Pages
	Assets           *Assets
	Preferences      app.PreferencesStore
	Theme            theme.Theme
	Version          string
	About            app.AboutInfo
	TopShelf         topshelf.Store
}

type View struct {
	State               *app.State
	Catalog             *app.Catalog
	Search              *app.CatalogSearch
	Following           *app.FollowingFeed
	Series              *app.SeriesCatalog
	Live                *app.LiveCatalog
	LiveChat            *app.LiveChat
	Auth                *app.Auth
	Activity            *app.AccountActivity
	PrivateMessages     *app.PrivateMessages
	DanmakuRules        *app.DanmakuRules
	PlaybackSettings    *app.PlaybackSettings
	Appearance          *app.AppearanceSettings
	Locale              *app.LocaleSettings
	PluginCatalog       *app.PluginCatalog
	Playback            *app.Playback
	Pages               *Pages
	Assets              *Assets
	Preferences         app.PreferencesStore
	Theme               theme.Theme
	Version             string
	About               app.AboutInfo
	TopShelf            topshelf.Store
	Trace               bool
	projectQRURL        string
	projectQRImage      *ui.Bitmap
	lastTopShelfHash    [32]byte
	hasTopShelfHash     bool
	lastTopShelfErrHash [32]byte
	hasTopShelfErrHash  bool
	topShelfMu          sync.Mutex
	topShelfLoaded      bool
	topShelfInflight    bool
	topShelfPending     *topShelfWrite
	topShelfDone        chan struct{}
	topShelfSnapshot    topshelf.Snapshot
	pendingTopShelfURL  string
	lastOpenedURL       string
	lastOpenedAt        time.Time
	lastNavigation      navigationTrace
	native              ui.Theme
	focus               focusController
	scrolls             map[scrollKey]*ui.ScrollState
	activeScroll        *ui.ScrollState
	drawnRevision       uint64
	reveal              bool
	revealPendingID     uint64
	railSpan            float32
	notice              string
	noticeRev           uint64
	qrPayload           string
	qrImage             *ui.Bitmap
	qrHasAction         bool
	credDraft           credentialsDraft
	accountAvatar       *app.AccountAvatar
	avatarImage         *ui.Bitmap
	profileGlow         *ui.Bitmap
	cardGlow            *ui.Bitmap
	home                catalogHome
	homeStates          map[string]catalogHome
	entryGeneration     uint64
	search              searchViewState
	following           followingViewState
	series              seriesViewState
	live                liveViewState
	videoDetail         videoDetailState
	videoDetailStack    []videoDetailState
	creator             *creatorState
	creatorStack        []*creatorState
	player              playbackView
	favorites           favoritesUI
	playbackUI          playbackSettingsUI
	danmakuUI           danmakuSettingsUI
	appearanceUI        appearanceSettingsUI
	privacyUI           privacySettingsUI
	pluginsUI           pluginsSettingsUI
	settingsFeedback    videoDetailFeedback

	accountDetailsPhone bool
	openNotice          provider.AccountRow
	noticeFeedback      videoDetailFeedback
	messagesTab         messagesTabKind
	privateUI           privateMessagesUI
	commentLightbox     *commentLightboxState

	viewSignals
	dispatching int
	clockNow    func() time.Time
}

func (v *View) now() time.Time {
	if v != nil && v.clockNow != nil {
		if t := v.clockNow(); !t.IsZero() {
			return t
		}
	}
	return time.Now()
}

func NewView(options Options) *View {
	danmakuRules := options.DanmakuRules
	if danmakuRules == nil {
		danmakuRules = app.NewDanmakuRules(options.Preferences, nil, nil)
	}
	playbackSettings := options.PlaybackSettings
	if playbackSettings == nil {
		playbackSettings = app.NewPlaybackSettings(options.Preferences, nil)
	}
	v := &View{
		State: options.State, Catalog: options.Catalog, Search: options.Search, Following: options.Following, Series: options.Series, Live: options.Live, LiveChat: options.LiveChat, Auth: options.Auth, Activity: options.Activity, PrivateMessages: options.PrivateMessages, DanmakuRules: danmakuRules, PlaybackSettings: playbackSettings, Appearance: options.Appearance, Locale: options.Locale, PluginCatalog: options.PluginCatalog,
		Pages: options.Pages, Assets: options.Assets, Preferences: options.Preferences,
		Version: options.Version, About: options.About.Normalized(options.Version), TopShelf: options.TopShelf, scrolls: make(map[scrollKey]*ui.ScrollState),
	}
	v.ensureSignals()
	if v.Catalog != nil {
		v.Catalog.SetOnArtworkChange(v.NotifyArtwork)
	}
	v.SetTheme(options.Theme)
	v.syncNavState()
	if v.Auth != nil {
		v.Auth.SetOnSettled(func() {
			if v.Catalog != nil {
				if v.home.tab != "" || v.home.filter != "" {
					v.Catalog.Show(v.home.tab, v.home.filter)
				} else {
					v.Catalog.EnsureLoaded()
				}
			}
			v.SyncTopShelf()
			v.FlushPendingTopShelfURL()
			v.NotifyAuth()
			v.NotifyCatalog()
		})
	}
	return v
}

func rootScreenKey(route app.Route) app.Route {
	if route.Page == app.Settings || route.Page == app.Library {
		return app.Route{Page: route.Page}
	}
	return route
}

func (v *View) syncFocusSignals(reveal bool) {
	v.ensureSignals()
	if v.State == nil {
		return
	}
	v.focusSig.Set(v.State.Focus)
	v.areaSig.Set(v.State.Area)
	if reveal {
		v.focusSeqSig.Set(v.focusSeqSig.Peek() + 1)
	}
	if v.Trace {
		next := navigationTrace{entry: v.State.CurrentEntry, route: v.State.Route, focus: v.State.Focus}
		if next != v.lastNavigation {
			log.Printf("navigation: entry=%s page=%s section=%s focus=%s", next.entry, next.route.Page, next.route.Section, next.focus)
			v.lastNavigation = next
		}
	}
}

func (v *View) reconcileFocus() {
	if v == nil || v.State == nil {
		return
	}
	v.ensureSignals()
	if v.State.Focus != v.focusSig.Peek() || v.State.Area != v.areaSig.Peek() {
		v.syncFocusSignals(v.reveal)
	}
}

func (v *View) syncNavState() {
	v.ensureSignals()
	prevSync := v.focus.syncing
	v.focus.syncing = true
	defer func() { v.focus.syncing = prevSync }()

	if v.Auth != nil {
		v.syncAccountAvatar()
	}
	v.noticeSig.Set(v.notice)
	v.noticeRevSig.Set(v.noticeRev)
	v.hasBgAudioSig.Set(v.HasBackgroundAudio())
	if v.State != nil && v.Pages != nil {
		layers := v.State.Layers()
		if len(layers) > 0 {
			root := layers[0].Route
			top := layers[len(layers)-1].Route
			rootReg := v.Pages.components[root]
			v.entrySig.Set(v.State.CurrentEntry)
			v.rootScreenSig.Set(rootScreenDesc{
				entry:      v.State.CurrentEntry,
				screenKey:  rootScreenKey(root),
				fullScreen: rootReg.FullScreen,
			})
			v.rootRouteSig.Set(root)
			v.topRouteSig.Set(top)
			var modals []modalLayerDesc
			if len(layers) > 1 {
				modals = make([]modalLayerDesc, len(layers)-1)
				for i, loc := range layers[1:] {
					modals[i] = modalLayerDesc{
						entry: v.State.CurrentEntry,
						route: loc.Route,
						depth: i,
					}
				}
			}
			v.modalLayersSig.Set(modals)
			if v.drawnRevision != v.State.Revision {
				v.drawnRevision = v.State.Revision
				if scroll := v.scrolls[scrollKey{v.State.CurrentEntry, root}]; scroll != nil {
					scroll.ScrollTo(layers[0].X, layers[0].Y)
				}
			}
		}
	}
	if v.State != nil {
		v.syncFocusSignals(v.reveal)
	}
}

// SetTheme atomically replaces the active resolved theme without resetting routes,
// focus, playback, or account sessions (§7.2).
func (v *View) SetTheme(next theme.Theme) {
	v.Theme = next
	v.native = nativeTheme(next)
	derived := deriveColors(next)
	v.profileGlow = accountGlow(derived.profileGlow, 0.15, 0.65)
	v.cardGlow = accountGlow(withAlpha(next.Colors.Accent.Primary, 0x29), 1, 0.75)
	v.ensureSignals()
	v.themeSig.Set(next)
	v.colorsSig.Set(derived)
}

// SetLocale atomically hot-swaps UI strings, sidebar navigation labels, and
// script-appropriate font preferences without resetting routes or playback.
func (v *View) SetLocale(tag string, overrideJSON []byte) error {
	if v == nil || v.Assets == nil {
		return nil
	}
	if err := v.Assets.ApplyLocale(tag, overrideJSON); err != nil {
		return err
	}
	if v.Pages != nil {
		v.Pages.RefreshLabels(v.Assets)
	}
	v.ensureSignals()
	v.localeSig.Set(v.currentLocaleState(v.localeSig.Peek().rev + 1))
	return nil
}

func (v *View) Render() {
	c := ui.Current()
	v.clockNow = c.Now
	// Prime MyGo's lazy held-keys listener at mount time so the very first key hold
	// is tracked by c.KeyDown(...) in advanceCatalogHold.
	ui.Untrack(func() []ui.Key { return c.KeysDown() })
	v.ensureSignals()
	// Own the focus selector under the mounted window root, seeded with the current focus.
	v.focusSel = ui.NewSelector(v.focusSig)
	ui.OnCleanup(func() { v.focusSel = nil })
	c.OnWindowBack(v.goBack)

	// Keep native window theme and system reduce-motion preference synchronized.
	ui.Effect(func() {
		v.themeSig.Get()
		c.SetTheme(&v.native)
	})
	ui.Watch(func() bool {
		return c.Preferences().ReduceMotion
	}, func(reduce, _ bool) {
		v.sysReduceMotionSig.Set(reduce)
	})

	// Keep root background transparency synchronized for video playback / inline preview.
	isTransparent := ui.NewMemo(func() bool {
		v.rootScreenSig.Get()
		v.topRouteSig.Get()
		v.areaSig.Get()
		v.focusSig.Get()
		v.pbPreviewSig.Get()
		v.appearanceSig.Get()
		v.sysReduceMotionSig.Get()
		layers := v.State.Layers()
		if len(layers) == 0 {
			return false
		}
		if v.Pages.components[layers[0].Route].TransparentCanvas {
			return true
		}
		return v.homePreviewShowing(layers)
	})
	ui.Watch(isTransparent.Get, func(transparent, _ bool) {
		if transparent {
			c.Root().Style(style.Background(style.Transparent))
		} else {
			c.Root().Style(style.Background(style.Palette.Background))
		}
	})

	// Stop inline preview whenever route/area/settings disallow it, and tick while active.
	type inlineWatchKey struct {
		root    app.Route
		top     app.Route
		modals  int
		area    app.FocusArea
		preview app.InlinePreviewState
		appear  uint64
		reduce  bool
	}
	ui.Watch(func() inlineWatchKey {
		return inlineWatchKey{
			root:    v.rootRouteSig.Get(),
			top:     v.topRouteSig.Get(),
			modals:  len(v.modalLayersSig.Get()),
			area:    v.areaSig.Get(),
			preview: v.pbPreviewSig.Get(),
			appear:  v.appearanceSig.Get(),
			reduce:  v.sysReduceMotionSig.Get(),
		}
	}, func(k inlineWatchKey, _ inlineWatchKey) {
		layers := v.State.Layers()
		if len(layers) != 1 || layers[0].Page != app.Home || v.State.Area != app.ContentArea || !v.hoverPreviewEnabled() || v.reduceMotionEnabled() {
			v.stopHomePreview()
			return
		}
		if v.Playback != nil && v.Playback.InlinePreviewState().Active {
			v.Playback.TickInlinePreview(c.Now())
			loop := ui.OnFrame(func(f ui.Frame) bool {
				if v.Playback == nil || !v.Playback.InlinePreviewState().Active {
					return false
				}
				v.Playback.TickInlinePreview(f.Now)
				return v.Playback != nil && v.Playback.InlinePreviewState().Active
			})
			ui.OnCleanup(loop.Stop)
		}
	})

	// Drive background audio polling timer while background playback is active.
	var bgCancel func()
	stopBgPoll := func() {
		if bgCancel != nil {
			bgCancel()
			bgCancel = nil
		}
	}
	ui.OnCleanup(stopBgPoll)
	var scheduleBgPoll func()
	scheduleBgPoll = func() {
		if bgCancel != nil || !v.hasBackgroundPlaybackSession() || v.Playback == nil {
			return
		}
		st := v.Playback.State()
		if st.Playing || st.Loading || st.Switching {
			bgCancel = c.After(backgroundAudioPoll, func() {
				bgCancel = nil
				if !v.hasBackgroundPlaybackSession() {
					return
				}
				v.tickBackgroundAudio()
				scheduleBgPoll()
			})
		}
	}
	type bgAudioKey struct {
		active bool
		top    app.Route
	}
	ui.Watch(func() bgAudioKey {
		return bgAudioKey{
			active: v.hasBgAudioSig.Get(),
			top:    v.topRouteSig.Get(),
		}
	}, func(_ bgAudioKey, _ bgAudioKey) {
		stopBgPoll()
		if !v.hasBackgroundPlaybackSession() {
			return
		}
		v.tickBackgroundAudio()
		scheduleBgPoll()
	})
	type bgPlayStateKey struct {
		playing   bool
		loading   bool
		switching bool
	}
	ui.Watch(func() bgPlayStateKey {
		m := v.pbMediaSig.Get()
		return bgPlayStateKey{playing: v.pbPlayingSig.Get(), loading: m.Loading, switching: m.Switching}
	}, func(_, _ bgPlayStateKey) {
		if !v.hasBackgroundPlaybackSession() {
			stopBgPoll()
			return
		}
		v.syncNowPlaying(c.Now())
		scheduleBgPoll()
	})

	// Drive catalog hold scrolling smoothly on each frame while a directional hold is active.
	ui.Watch(v.holdKeySig.Get, func(key, _ ui.Key) {
		if key == ui.KeyUnknown {
			return
		}
		loop := ui.OnFrame(func(f ui.Frame) bool {
			return v.advanceCatalogHold(f.Now)
		})
		v.home.hold.loop = loop
		ui.OnCleanup(loop.Stop)
	})

	v.focus.begin()
	rootScope := v.focus.currentScope()
	v.activeScroll = nil

	screen := ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Overflow(style.Clip),
		style.Font(func() string { return v.localeSig.Get().font }),
		style.Dynamic(func() style.Attr {
			th := v.themeSig.Get()
			if isTransparent.Get() {
				return style.Background(style.Transparent)
			}
			if !th.Dark {
				return style.Of(
					style.Background(style.Palette.Background),
					ui.GradientFill(ui.LinearGradient{
						From:  paint(th.Colors.Surface.Raised),
						To:    paint(th.Colors.Surface.Canvas),
						Angle: 145,
					}),
				)
			}
			return style.Background(style.Palette.Background)
		}),
	).Blur(func() float64 {
		v.lightboxSig.Get()
		return float64(v.modalBlur(v.topRouteSig.Get()))
	}).Lang(func() string {
		return v.localeSig.Get().tag
	})

	screen.Children(func() {
		// Home inline-preview cutout underlay.
		ui.Box().Key("home-preview-underlay").
			Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(0)).
			IgnoreInput(true).
			Children(func() {
				showHole := ui.NewMemo(func() bool {
					v.rootScreenSig.Get()
					v.topRouteSig.Get()
					v.areaSig.Get()
					v.focusSig.Get()
					v.pbPreviewSig.Get()
					v.appearanceSig.Get()
					v.sysReduceMotionSig.Get()
					return v.homePreviewShowing(v.State.Layers())
				})
				ui.Show(showHole, func() {
					ui.Box().Key("home-preview-rail-bg").Style(
						style.Position(style.Absolute), style.Left(0), style.Top(0),
						style.Background(style.Palette.Background),
						style.Width(func() style.Length {
							if w := v.railSpanSig.Get(); w > 0 {
								return style.Px(w)
							}
							return style.Px(collapsedRailWidth)
						}),
						style.Height(func() style.Length { return style.Px(c.Size().Get().Height) }),
					)
					ui.Box().Key("home-preview-bottom-bg").Style(
						style.Position(style.Absolute), style.Right(0), style.Bottom(0),
						style.Background(style.Palette.Background),
						style.Dynamic(func() style.Attr {
							sz := c.Size().Get()
							railW := v.railSpanSig.Get()
							if railW <= 0 {
								railW = collapsedRailWidth
							}
							var scrollY float32
							if sc := v.scrolls[scrollKey{v.entrySig.Get(), v.rootRouteSig.Get()}]; sc != nil {
								scrollY = sc.Y()
							}
							heroBottom := max(0, float32(homeArtHeight)-scrollY)
							if heroBottom >= sz.Height {
								return style.Invisible(true)
							}
							return style.Of(style.Left(railW), style.Top(heroBottom))
						}),
					)
				})
			})

		// Preserved focus underlay for VideoDetail / Creator entrance animations.
		type entranceKey struct {
			root      app.Route
			hasModals bool
			from      app.Location
			w, h      float32
		}
		ui.DynamicOn(func() entranceKey {
			rootDesc := v.rootScreenSig.Get()
			modals := v.modalLayersSig.Get()
			rootReg := v.Pages.components[rootDesc.screenKey]
			if !rootReg.PreserveFocusUnderlay || len(modals) != 0 {
				return entranceKey{}
			}
			sz := c.Size().Get()
			var from app.Location
			if rootDesc.screenKey.Page == app.Creator {
				v.creatorSig.Get()
				if v.creator != nil {
					from = v.creator.entrance.from
				}
			} else {
				v.videoDetailSig.Get()
				from = v.videoDetail.entrance.from
			}
			return entranceKey{root: rootDesc.screenKey, from: from, w: sz.Width, h: sz.Height}
		}, func(k entranceKey) {
			if k.from.Page == "" {
				return
			}
			if k.root.Page == app.Creator {
				if v.creator != nil {
					v.renderPageEntrance(&v.creator.entrance, k.w, k.h)
				}
			} else {
				v.renderPageEntrance(&v.videoDetail.entrance, k.w, k.h)
			}
		})

		// Root screen: full-screen routes vs shell with persistent navigation rail.
		isFullScreen := ui.NewMemo(func() bool {
			return v.rootScreenSig.Get().fullScreen
		})
		ui.Show(isFullScreen, func() {
			ui.DynamicOn(v.rootScreenSig.Get, func(desc rootScreenDesc) {
				if !desc.fullScreen {
					return
				}
				v.renderScreenHost(desc, rootScope, true)
			})
		}, func() {
			rootInactive := func() bool {
				return v.activeScopeSig.Get() != rootScope
			}
			row := ui.Row().Key("shell-root").
				Style(style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(1)).
				IgnoreInput(rootInactive).
				AccessHidden(rootInactive)
			row.Children(func() {
				railPage := v.context(app.Location{Route: v.rootRouteSig.Peek()}, rootScope, true, 0, 0)
				navigationRail{}.Render(railPage)
				ui.Box().Key("main").Style(
					style.NoShrink(true),
					style.Overflow(style.Clip),
					style.Dynamic(func() style.Attr {
						sz := c.Size().Get()
						return style.Of(style.Width(sz.Width-collapsedRailWidth), style.Height(sz.Height))
					}),
				).Children(func() {
					ui.DynamicOn(v.rootScreenSig.Get, func(desc rootScreenDesc) {
						if desc.fullScreen {
							return
						}
						v.renderScreenHost(desc, rootScope, false)
					})
				})
			})
		})

		// Active page feedback toasts (subscribes only to route + feedback signal).
		type feedbackKey struct {
			page app.Page
			rev  uint64
		}
		ui.DynamicOn(func() feedbackKey {
			return feedbackKey{page: v.topRouteSig.Get().Page, rev: v.feedbackSig.Get()}
		}, func(k feedbackKey) {
			v.renderActiveFeedback(k.page)
		})

		// Transient bottom-right notice pill. Each notice (keyed by its
		// revision) stays for the toast hold, then clears itself; a move
		// still clears it at once.
		ui.DynamicOn(func() noticeKey {
			return noticeKey{text: v.noticeSig.Get(), rev: v.noticeRevSig.Get()}
		}, v.renderNotice)

		// Plugin self-healing recovery banner (subscribes only to recoverySig).
		v.renderPluginRecoveryBanner()
	})

	// Modal overlay stack rendered above the (blurred) root screen.
	ui.For(v.modalLayersSig, func(m modalLayerDesc) modalLayerDesc {
		return m
	}, func(m modalLayerDesc) {
		v.renderModalLayer(m)
	})

	// Fullscreen comment image lightbox overlay (mounted above root + modal layers).
	hasLightbox := ui.NewMemo(func() bool {
		v.lightboxSig.Get()
		return v.commentLightbox != nil && len(v.commentLightbox.images) > 0
	})
	ui.Show(hasLightbox, func() {
		v.renderCommentLightbox()
	})
}

func (v *View) renderScreenHost(desc rootScreenDesc, scope *focusScope, fullScreen bool) {
	c := ui.Current()
	route := desc.screenKey
	if v.State != nil {
		if layers := v.State.Layers(); len(layers) > 0 && rootScreenKey(layers[0].Route) == desc.screenKey {
			route = layers[0].Route
		}
	}
	if rootScreenKey(route) != desc.screenKey {
		route = desc.screenKey
	}
	chain := v.Pages.Routes.Ancestors(route)
	rootReg := v.Pages.components[chain[0]]

	makePage := func(curRoute app.Route) *PageContext {
		sz := c.Size().Peek()
		w := sz.Width
		if !fullScreen {
			w -= collapsedRailWidth
		}
		loc := app.Location{Route: curRoute}
		if layers := v.State.Layers(); len(layers) > 0 && layers[0].Route == curRoute {
			loc = layers[0]
		}
		return v.context(loc, scope, true, w, sz.Height)
	}

	if rootReg.RawScreen && rootReg.FullScreen {
		v.Pages.render(makePage(route))
		return
	}

	loc := app.Location{Route: route}
	if layers := v.State.Layers(); len(layers) > 0 && layers[0].Route == route {
		loc = layers[0]
	}
	scroll := v.scrollFor(loc, true)
	ui.OnCleanup(func() {
		if v.activeScroll == scroll {
			v.activeScroll = nil
		}
	})

	insets := [4]float32{148, 83, screenBottomInset, 103}
	if override := rootReg.ScreenInsets; override != nil {
		insets = *override
	}
	insets[2] = max(insets[2], screenBottomInset)

	transition := menuTransition
	hasCustomTransition := rootReg.Transition != nil
	if hasCustomTransition {
		transition = *rootReg.Transition
	}

	screenAttrs := []style.Attr{
		style.Width(style.Fill),
		style.Height(style.Fill),
		transition.attr(v.reduceMotionEnabled()),
	}
	if hasCustomTransition {
		screenAttrs = append(screenAttrs,
			style.Position(style.Absolute),
			style.Left(0),
			style.Top(0),
			style.ZIndex(1),
			style.Background(style.Palette.Background),
		)
	}

	renderRouteContent := func(curRoute app.Route) {
		page := makePage(curRoute)
		curReg := v.Pages.components[curRoute]
		if rootReg.RawScreen || curReg.RawScreen {
			v.Pages.render(page)
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Padding(insets[0], insets[1], insets[2], insets[3]), style.Gap(44)).
			Children(func() { v.Pages.render(page) })
	}

	screen := ui.ScrollView().Key(desc.screenKey).Style(screenAttrs...).TrackScroll(scroll)
	screen.Children(func() {
		// Settings & Library keep their outer ScrollView mounted across section switches.
		if desc.screenKey.Page == app.Settings || desc.screenKey.Page == app.Library {
			ui.DynamicOn(v.rootRouteSig.Get, func(secRoute app.Route) {
				if rootScreenKey(secRoute) != desc.screenKey {
					return
				}
				renderRouteContent(secRoute)
			})
			return
		}
		renderRouteContent(route)
	})
}

func (v *View) renderActiveFeedback(page app.Page) {
	var active *videoDetailFeedback
	switch page {
	case app.VideoDetail:
		active = &v.videoDetail.feedback
	case app.Creator:
		if v.creator != nil {
			active = &v.creator.feedback
		}
	case app.Series, app.SeriesCalendar, app.SeriesIndex, app.SeriesAll:
		active = &v.series.feedback
	case app.AccountMessages:
		active = &v.noticeFeedback
	case app.Settings:
		active = &v.settingsFeedback
	}
	slots := []*videoDetailFeedback{
		&v.videoDetail.feedback,
		&v.series.feedback,
		&v.noticeFeedback,
		&v.settingsFeedback,
	}
	if v.creator != nil {
		slots = append(slots, &v.creator.feedback)
	}
	for _, slot := range slots {
		if slot != active {
			*slot = videoDetailFeedback{}
		}
	}
	if active == &v.videoDetail.feedback {
		v.renderVideoDetailFeedback()
	} else if active != nil {
		v.renderFeedbackToast(active)
	}
}

func (v *View) renderPluginRecoveryBanner() {
	c := ui.Current()
	expired := ui.NewSignal(false)
	ui.Watch(v.recoverySig.Get, func(rec, _ app.PluginRecoveryState) {
		expired.Set(false)
		var ttl time.Duration
		switch rec.Phase {
		case app.PluginRecoveryDone:
			ttl = 6 * time.Second
		case app.PluginRecoveryPartial:
			ttl = 10 * time.Second
		default:
			return
		}
		remaining := ttl - time.Since(rec.UpdatedAt)
		if remaining <= 0 {
			expired.Set(true)
			return
		}
		cancel := c.After(remaining, func() { expired.Set(true) })
		ui.OnCleanup(cancel)
	})

	visible := ui.NewMemo(func() bool {
		if v.PluginCatalog == nil || v.Assets == nil || expired.Get() {
			return false
		}
		rec := v.recoverySig.Get()
		return rec.Phase != app.PluginRecoveryNone && rec.Total > 0
	})
	message := func() string {
		rec := v.recoverySig.Get()
		text := v.localeSig.Get().text.Plugins
		switch rec.Phase {
		case app.PluginRecoveryRunning:
			done := rec.Restored + rec.Failed
			if done > 0 && done < rec.Total {
				return fmt.Sprintf(text.RecoveryBannerRunning, done, rec.Total)
			}
			return fmt.Sprintf(text.RecoveryBannerStarting, rec.Total)
		case app.PluginRecoveryDone:
			return fmt.Sprintf(text.RecoveryBannerDone, rec.Restored)
		case app.PluginRecoveryPartial:
			return fmt.Sprintf(text.RecoveryBannerPartial, rec.Restored, rec.Total)
		default:
			return ""
		}
	}

	ui.Show(visible, func() {
		ui.Column().Key("plugin-recovery-banner").
			Style(style.Position(style.Absolute), style.Left(collapsedRailWidth), style.Right(0), style.Top(28), style.Align(style.Center), style.ZIndex(200)).
			PassThrough(true).
			Children(func() {
				pill := ui.Row().Key("plugin-recovery-pill").
					Style(
						style.Align(style.Center),
						style.Gap(14),
						style.Padding(14, 24),
						style.Radius(18),
						style.BorderWidth(1),
						style.Dynamic(func() style.Attr {
							th := v.themeSig.Get()
							d := v.colorsSig.Get()
							attrs := []style.Attr{
								style.Background(d.toastFill),
								style.BorderColor(d.toastBorder),
								style.MaxWidth(c.Size().Get().Width - collapsedRailWidth - 120),
							}
							if th.Dark {
								attrs = append(attrs, style.Shadow(style.BoxShadow{
									Y: 12, Blur: 40, Color: withAlpha(th.Colors.Overlay.Shadow, 0x44),
								}))
							}
							return style.Of(attrs...)
						}),
					).Material(glass.Blur{Radius: 25}).Role(ui.RoleStatus).PassThrough(true)
				pill.Children(func() {
					ui.Box().Key("plugin-recovery-dot").Style(
						style.Width(10), style.Height(10), style.Radius(5), style.NoShrink(true),
						style.Background(func() style.Color {
							switch v.recoverySig.Get().Phase {
							case app.PluginRecoveryDone:
								return style.Palette.Success
							case app.PluginRecoveryPartial:
								return style.Palette.Warning
							default:
								return style.Palette.Accent
							}
						}),
					).PassThrough(true)
					ui.Text(message).Key("plugin-recovery-text").Style(
						style.FontSize(22),
						style.TextColor(func() style.Color { return v.colorsSig.Get().toastText }),
					).PassThrough(true)
				})
			})
	})
}

func (v *View) renderUnderlayPage(location app.Location, width, height float32) {
	if v.Pages.components[location.Route].FullScreen {
		page := v.context(location, nil, false, width, height)
		v.Pages.render(page)
		return
	}
	page := v.context(location, nil, false, width-collapsedRailWidth, height)
	ui.Row().Key("shell-underlay").Style(style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(0)).IgnoreInput(true).AccessHidden(true).Children(func() {
		ui.Box().Style(
			style.Width(collapsedRailWidth), style.Height(height), style.NoShrink(true),
			style.Background(func() style.Color { return paint(v.themeSig.Get().Colors.Surface.Sidebar) }),
		)
		ui.Box().Style(style.Width(width-collapsedRailWidth), style.Height(height), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
			v.Pages.render(page)
		})
	})
}

func (v *View) syncAccountAvatar() {
	avatar := v.Auth.Avatar()
	if v.accountAvatar == avatar {
		return
	}
	v.accountAvatar, v.avatarImage = avatar, nil
	if avatar != nil {
		v.avatarImage = ui.NewBitmap(avatar.Image)
	}
	if v.avatarSig != nil {
		if v.avatarImage != nil {
			v.avatarSig.Set(v.avatarImage)
		} else {
			v.avatarSig.Set(nil)
		}
	}
}

func (v *View) context(location app.Location, scope *focusScope, active bool, width, height float32) *PageContext {
	owner := v.Pages.navigationOwner(location.Route)
	left := focusDestination{}
	if owner != "" {
		left.Focus = app.RailFocus(owner)
	}
	return &PageContext{
		State: v.State, Pages: v.Pages, Assets: v.Assets, Theme: v.Theme, Preferences: v.Preferences,
		Version: v.Version, Location: location, Width: width, Height: height,
		active: active, scope: scope, host: v, left: left,
	}
}

func (v *View) scrollFor(location app.Location, active bool) *ui.ScrollState {
	if v.scrolls == nil {
		v.scrolls = make(map[scrollKey]*ui.ScrollState)
	}
	key := scrollKey{v.State.CurrentEntry, location.Route}
	scroll := v.scrolls[key]
	if scroll == nil {
		scroll = ui.NewScrollState()
		v.scrolls[key] = scroll
		if location.X != 0 || location.Y != 0 {
			scroll.ScrollTo(location.X, location.Y)
		}
	}
	if active {
		v.activeScroll = scroll
	}
	return scroll
}

func (v *View) recordCurrentPosition() {
	v.dispatching++
	defer func() { v.dispatching-- }()
	position := v.State.Position
	position.Focus, position.Area = v.State.Focus, v.focus.area(v.State.Focus)
	if scroll := v.activeScroll; scroll != nil {
		position.X, position.Y = scroll.X(), scroll.Y()
	}
	v.State.RecordPosition(position)
}

func (v *View) dispatchMove(direction app.Direction) {
	v.dispatching++
	v.stopCatalogHold()
	if v.notice != "" {
		v.notice = ""
		if v.noticeSig != nil {
			v.noticeSig.Set("")
		}
	}
	v.recordCurrentPosition()
	previous := v.State.Route
	if previous.Page == app.Home {
		v.home.rotateAt = time.Time{}
	}
	v.move(direction)
	routeChanged := previous != v.State.Route
	if routeChanged {
		if leave := v.Pages.components[previous].Leave; leave != nil {
			leave(v)
		}
		v.SyncEntry()
	}
	v.dispatching--
	if v.dispatching == 0 {
		v.syncNavState()
		if routeChanged {
			v.notifyActiveDomain()
		} else if v.State.Route.Page == app.Player {
			bumpSignal(v.pbPulseSig)
			v.syncPlaybackSignals()
		}
	}
}

func (v *View) dispatch(action func()) {
	v.dispatching++
	v.stopCatalogHold()
	v.notice = ""
	v.recordCurrentPosition()
	previous := v.State.Route
	if previous.Page == app.Home {
		v.home.rotateAt = time.Time{}
	}
	action()
	if previous != v.State.Route {
		if leave := v.Pages.components[previous].Leave; leave != nil {
			leave(v)
		}
	}
	v.SyncEntry()
	v.dispatching--
	if v.dispatching == 0 {
		v.syncNavState()
		v.notifyActiveDomain()
	}
}

func (v *View) goBack() bool {
	if v.commentLightbox != nil {
		v.dispatch(func() { v.closeCommentLightbox() })
		return true
	}
	if !v.State.CanGoBack() {
		return false
	}
	v.dispatch(func() {
		back := v.Pages.components[v.State.Route].Back
		if back != nil && back(v) {
			return
		}
		v.State.Back()
	})
	return true
}

func (v *View) SyncEntry() {
	entry, _ := v.State.Current()
	if entry.ID != v.home.entry || entry.Generation != v.entryGeneration {
		if v.home.entry != "" && v.home.entry != entry.ID {
			if v.homeStates == nil {
				v.homeStates = make(map[string]catalogHome)
			}
			saved := v.home
			saved.images, saved.imageClock = nil, 0
			saved.hold = catalogHold{}
			saved.featureInfo = catalogFeatureInfo{}
			saved.heroPreview = catalogHeroPreview{}
			saved.rotateAt = time.Time{}
			v.homeStates[v.home.entry] = saved
		}
		if v.home.entry != "" {
			v.clearCommentLightbox()
			v.closeAllVideoDetails()
			v.closeAllCreators()
		}
		if v.series.trackPending != nil {
			v.series.trackPending()
			v.series.trackPending = nil
		}
		v.series.signInAction = nil
		v.series.feedback = videoDetailFeedback{}
		v.stopHomePreview()
		if v.hasPlaybackSession() && (v.home.entry != "" || v.Playback.State().Target.Ref.EntryID != entry.ID) {
			v.closePlayback()
		}
		v.home.featureInfo.stop()
		if prev, ok := v.homeStates[entry.ID]; ok && entry.ID != v.home.entry {
			v.home = prev
		} else {
			v.home = catalogHome{entry: entry.ID}
		}
		v.entryGeneration = entry.Generation
	}
	var service provider.Authenticator
	if v.Catalog != nil {
		v.Catalog.Open(entry)
		if entry.Capabilities.Has(provider.SignIn) {
			service = v.Catalog.Authenticator()
		}
	}
	if v.Auth != nil {
		v.Auth.Bind(entry, service)
	}
	if v.Catalog != nil && (v.Auth == nil || !entry.Capabilities.Has(provider.SignIn) || v.Auth.Accounts().Ready) {
		if v.home.tab != "" || v.home.filter != "" {
			v.Catalog.Show(v.home.tab, v.home.filter)
		} else {
			v.Catalog.EnsureLoaded()
		}
	}
	v.SyncAccountActivity()
}

func (v *View) SyncAccountActivity() {
	entry, _ := v.State.Current()
	owner := ""
	if v.Auth != nil {
		owner = v.Auth.Accounts().CurrentID
	}
	if v.Activity != nil && v.Catalog != nil && v.Activity.Bind(entry, owner, v.Catalog.AccountReader()) {
		v.favorites = favoritesUI{}
	}
	if v.PrivateMessages != nil {
		var reader provider.PrivateMessageReader
		var writer provider.PrivateMessageWriter
		if v.Catalog != nil {
			reader = v.Catalog.PrivateMessageReader()
			writer = v.Catalog.PrivateMessageWriter()
		}
		if v.PrivateMessages.Bind(entry, owner, reader, writer) {
			v.privateUI = privateMessagesUI{}
			if v.State.Page == app.PrivateMessageCompose {
				v.State.Back()
			}
		}
	}
	if v.Search != nil {
		var searcher provider.CatalogSearcher
		var suggester provider.CatalogSearchSuggester
		if v.Catalog != nil {
			searcher = v.Catalog.Searcher()
			suggester = v.Catalog.SearchSuggester()
		}
		if v.Search.Bind(entry, owner, searcher, suggester) {
			v.search = searchViewState{}
		}
	}
	if v.Following != nil {
		var reader provider.FollowingReader
		if v.Catalog != nil {
			reader = v.Catalog.FollowingReader()
		}
		if v.Following.Bind(entry, owner, reader) {
			v.following = followingViewState{}
		}
	}
	if v.Series != nil {
		var reader provider.SeriesReader
		if v.Catalog != nil {
			reader = v.Catalog.SeriesReader()
		}
		if v.Series.Bind(entry, owner, reader) {
			v.series = seriesViewState{}
		}
	}
	if v.Live != nil {
		var reader provider.LiveReader
		if v.Catalog != nil {
			reader = v.Catalog.LiveReader()
		}
		if v.Live.Bind(entry, owner, reader) {
			v.live = liveViewState{}
		}
	}
	if v.LiveChat != nil {
		var client provider.LiveChatClient
		if v.Catalog != nil {
			client = v.Catalog.LiveChatClient()
		}
		v.LiveChat.SetContext(entry.ID, entry.Generation, owner, client, entry.Capabilities.Has(provider.LiveChat))
	}
	if v.DanmakuRules != nil {
		prev := v.DanmakuRules.Snapshot()
		v.DanmakuRules.SetScope(entry.ID, entry.Capabilities, owner, v.Catalog)
		if prev.EntryID != entry.ID || prev.Owner != owner {
			v.danmakuUI.draft = danmakuRuleDraft{}
			if v.State.Page == app.DanmakuRuleEditor {
				v.State.Back()
			}
		}
	}
	if v.HasBackgroundAudio() && v.Playback.Owner() != owner {
		v.closePlayback()
	}
	if v.State.Page == app.PrivacyConfirm && (v.privacyUI.confirmEntry != entry.ID || v.privacyUI.confirmOwner != owner) {
		v.State.Back()
	}
	v.ensureAvailableSettingsSection()
	if sync := v.Pages.components[v.State.Route].Sync; sync != nil {
		sync(v)
	}
	v.SyncTopShelf()
	v.FlushPendingTopShelfURL()
}
