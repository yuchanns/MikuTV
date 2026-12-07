package tvui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/plugin"
	"github.com/yuchanns/MikuTV/internal/theme"
)

type pluginsViewMode uint8

const (
	pluginsViewInstalled pluginsViewMode = iota
	pluginsViewDiscover
)

const (
	pluginsDiscoverBtn     app.FocusID = "settings/plugins/discover"
	pluginsAddRepoBtn      app.FocusID = "settings/plugins/add-repo"
	pluginsCheckUpdatesBtn app.FocusID = "settings/plugins/check-updates"

	pluginsBackBtn         app.FocusID = "settings/plugins/back"
	pluginsRefreshTopBtn   app.FocusID = "settings/plugins/refresh-top"
	pluginsSearchInput     app.FocusID = "settings/plugins/search"
	pluginsSearchEdit      app.FocusID = "settings/plugins/search-edit"
	pluginsFilterAll       app.FocusID = "settings/plugins/filter/all"
	pluginsFilterSource    app.FocusID = "settings/plugins/filter/source"
	pluginsFilterTheme     app.FocusID = "settings/plugins/filter/theme"
	pluginsFilterLocale    app.FocusID = "settings/plugins/filter/locale"
	pluginsRetryBtn        app.FocusID = "settings/plugins/retry"
	pluginsEmptyAddRepoBtn app.FocusID = "settings/plugins/empty-add-repo"
	pluginsEmptyExitBtn    app.FocusID = "settings/plugins/empty-exit"

	pluginsDetailToggle  app.FocusID = "settings/plugins/detail-toggle"
	pluginsDetailVersion app.FocusID = "settings/plugins/detail-version"
	pluginsDetailSource  app.FocusID = "settings/plugins/detail-source"
	pluginsDetailRemove  app.FocusID = "settings/plugins/detail-remove"
	pluginsDetailCompat  app.FocusID = "settings/plugins/detail-compat"
	pluginsDetailInstall app.FocusID = "settings/plugins/detail-install"

	pluginSearchMaxLength  = 120
	pluginCatalogRowHeight = 94
	pluginCatalogListTop   = 420
)

func pluginsInstalledFocus(id string) app.FocusID {
	return app.FocusID("settings/plugins/installed/" + id)
}

func pluginsCatalogFocus(repo string) app.FocusID {
	return app.FocusID("settings/plugins/catalog/" + strings.ToLower(strings.TrimSpace(repo)))
}

type pluginsSettingsUI struct {
	view                   pluginsViewMode
	selectedInstalledID    string
	selectedCatalogRepo    string
	filter                 plugin.Kind
	query                  string
	input                  string
	editing                bool
	listScroll             float32
	pendingRestoreScroll   bool
	returnFocus            app.FocusID
	returnToThemePicker    bool
	returnToLanguagePicker bool
	repo                   pluginRepoDraft
	install                pluginInstallState
	update                 pluginUpdateState
	pendingAction          app.InstalledPlugin
}

func syncPluginsSettings(v *View) {
	if v.pluginsUI.view == pluginsViewDiscover && v.PluginCatalog != nil {
		v.PluginCatalog.EnsureLoaded()
	}
}

func (v *View) backFromPluginsSettings() bool {
	s := &v.pluginsUI
	if s.editing {
		s.editing = false
		s.input = s.query
		v.State.Focus, v.reveal = pluginsSearchInput, true
		return true
	}
	if s.selectedInstalledID != "" || s.selectedCatalogRepo != "" {
		v.closePluginDetail()
		return true
	}
	if s.view == pluginsViewDiscover {
		if s.returnToThemePicker {
			v.returnToAppearanceThemePicker("")
			return true
		}
		if s.returnToLanguagePicker {
			v.returnToAppearanceLanguagePicker("")
			return true
		}
		s.view = pluginsViewInstalled
		v.State.Focus, v.reveal = pluginsDiscoverBtn, true
		return true
	}
	return false
}

func (v *View) closePluginDetail() {
	s := &v.pluginsUI
	focus := s.returnFocus
	if focus == "" {
		if s.selectedInstalledID != "" {
			focus = pluginsInstalledFocus(s.selectedInstalledID)
		} else if s.selectedCatalogRepo != "" {
			focus = pluginsCatalogFocus(s.selectedCatalogRepo)
		} else {
			focus = pluginsDiscoverBtn
		}
	}
	s.selectedInstalledID = ""
	s.selectedCatalogRepo = ""
	s.pendingRestoreScroll = s.listScroll > 0
	v.State.Focus, v.reveal = focus, true
}

func (v *View) installedPlugins() []app.InstalledPlugin {
	if v.PluginCatalog != nil {
		snap := v.PluginCatalog.Snapshot()
		if len(snap.Installed) > 0 {
			return snap.Installed
		}
	}
	if v.State == nil {
		return nil
	}
	entries := v.State.Entries()
	out := make([]app.InstalledPlugin, 0, len(entries))
	for _, e := range entries {
		out = append(out, app.InstalledPlugin{
			ID:          e.ID,
			Name:        e.Name,
			Description: e.Description,
			Kind:        plugin.SourceKind,
			Version:     v.Version,
			Bundled:     true,
			Enabled:     true,
		})
	}
	return out
}

type pluginsSettingsPage struct{}

func (pluginsSettingsPage) Render(p *PageContext) {
	v := p.host
	s := &v.pluginsUI

	editingSig := ui.NewMemo(func() bool {
		v.pluginsSig.Get()
		return s.editing
	})

	type pluginsModeKey struct {
		view        pluginsViewMode
		installedID string
		catalogRepo string
	}
	modeMemo := ui.NewMemo(func() pluginsModeKey {
		v.pluginsSig.Get()
		return pluginsModeKey{
			view:        s.view,
			installedID: s.selectedInstalledID,
			catalogRepo: s.selectedCatalogRepo,
		}
	})

	ui.Watch(v.pluginsSig.Get, func(_, _ uint64) {
		if s.pendingRestoreScroll && v.activeScroll != nil {
			s.pendingRestoreScroll = false
			v.activeScroll.ScrollTo(0, s.listScroll)
		}
	})

	ui.DynamicOn(modeMemo.Get, func(mode pluginsModeKey) {
		if mode.installedID != "" {
			ui.Dynamic(func() {
				v.pluginsSig.Get()
				v.entrySig.Get()
				v.entriesSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				p.Theme = v.Theme
				if inst, ok := p.findInstalledPlugin(mode.installedID); ok {
					p.renderInstalledPluginDetail(inst)
					return
				}
				s.selectedInstalledID = ""
				p.renderPluginsInstalled()
			})
			return
		}
		if mode.catalogRepo != "" && v.PluginCatalog != nil {
			ui.Dynamic(func() {
				v.pluginsSig.Get()
				v.entrySig.Get()
				v.entriesSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				p.Theme = v.Theme
				if item, ok := v.PluginCatalog.FindCatalog(mode.catalogRepo); ok {
					p.renderCatalogPluginDetail(item)
					return
				}
				s.selectedCatalogRepo = ""
				p.renderPluginsInstalled()
			})
			return
		}
		if mode.view == pluginsViewDiscover {
			p.renderPluginsDiscover(editingSig)
			return
		}
		ui.Dynamic(func() {
			v.pluginsSig.Get()
			v.entrySig.Get()
			v.entriesSig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			p.renderPluginsInstalled()
		})
	})
}

func (p *PageContext) findInstalledPlugin(id string) (app.InstalledPlugin, bool) {
	for _, item := range p.host.installedPlugins() {
		if strings.EqualFold(item.ID, id) {
			return item, true
		}
	}
	return app.InstalledPlugin{}, false
}

func (p *PageContext) renderPluginsInstalled() {
	v := p.host
	l, colors, d := p.Assets.Text.Plugins, p.Theme.Colors, p.uiColors()
	installed := v.installedPlugins()

	firstListFocus := pluginsCheckUpdatesBtn
	if len(installed) > 0 {
		firstListFocus = pluginsInstalledFocus(installed[0].ID)
	}
	p.region("plugins-toolbar", focusEdges{
		app.Left: p.left,
		app.Down: {Focus: firstListFocus},
	})
	p.region("content", focusEdges{
		app.Left: p.left,
		app.Up:   {Focus: pluginsDiscoverBtn},
	})

	ui.Row().Key("plugins-installed-head").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(24), style.Margin(0, 0, 26, 0)).Children(func() {
		ui.Column().Style(style.Grow(1)).Children(func() {
			ui.Text(l.InstalledTitle).Style(style.FontSize(32), style.FontWeight(550), style.LineHeight(1.3))
			ui.Text(l.InstalledNote).Style(style.FontSize(19), style.LineHeight(1.7), style.Margin(10, 0, 0, 0), style.TextColor(paint(colors.Text.Muted)))
		})
		ui.Row().Style(style.Gap(12), style.NoShrink(true), style.Align(style.Center)).Children(func() {
			btnStyle := buttonAppearance{
				height: 52, padding: 24, radius: 13, fontSize: 19, fontWeight: 500, iconSize: 20, iconGap: 10,
				focusShadow: true,
				background:  d.secondaryFill, foreground: paint(colors.Text.Primary), border: d.secondaryBorder,
			}
			p.styledButton(l.DiscoverButton, "search", pluginsDiscoverBtn, "plugins-toolbar", func() {
				v.pluginsUI.view = pluginsViewDiscover
				v.pluginsUI.returnToThemePicker = false
				v.pluginsUI.returnToLanguagePicker = false
				v.pluginsUI.selectedInstalledID = ""
				v.pluginsUI.selectedCatalogRepo = ""
				if v.PluginCatalog != nil {
					v.PluginCatalog.EnsureLoaded()
				}
				p.State.Focus, v.reveal = pluginsFilterAll, true
			}, btnStyle)
			p.styledButton(l.AddRepoButton, "repository", pluginsAddRepoBtn, "plugins-toolbar", func() {
				v.openPluginRepoInput()
			}, btnStyle)
		})
	})

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))
	for _, item := range installed {
		inst := item
		focusID := pluginsInstalledFocus(inst.ID)
		note := p.installedPluginSubtitle(inst)
		status := p.installedPluginStatus(inst)
		var swatches *[6]theme.Color
		if inst.Kind == plugin.ThemeKind {
			sw := inst.Swatches
			swatches = &sw
		}
		p.pluginRowWithSwatches(focusID, "content", p.pluginKindIcon(inst.Kind), inst.Name, note, status, swatches, func() {
			if v.activeScroll != nil {
				v.pluginsUI.listScroll = v.activeScroll.Y()
			}
			v.pluginsUI.returnFocus = focusID
			v.pluginsUI.selectedInstalledID = inst.ID
			v.pluginsUI.selectedCatalogRepo = ""
			p.State.Focus, v.reveal = pluginsDetailToggle, true
		})
	}
	checkLabel := l.CheckUpdates
	if v.PluginCatalog != nil && v.PluginCatalog.Snapshot().CheckingUpdates {
		checkLabel = l.CheckingUpdates
	}
	p.pluginRow(pluginsCheckUpdatesBtn, "content", "refresh", checkLabel, "", "", func() {
		v.checkPluginUpdates()
	})
}

func (p *PageContext) pluginsDiscoverState() (app.PluginCatalogSnapshot, []plugin.CatalogItem, bool, int, app.FocusID, app.FocusID, string) {
	v := p.host
	s := &v.pluginsUI
	snap := app.PluginCatalogSnapshot{Status: app.PluginCatalogIdle}
	if v.PluginCatalog != nil {
		snap = v.PluginCatalog.Snapshot()
	}
	visible := snap.UninstalledItems(s.filter, s.query)
	hasQuery := strings.TrimSpace(s.query) != ""
	totalUninstalled := snap.TotalUninstalled()
	selectedTab := p.pluginFilterFocus(s.filter)
	var bodyFirstFocus app.FocusID
	switch {
	case snap.Status == app.PluginCatalogLoading && !snap.HasCache:
		bodyFirstFocus = ""
	case (snap.Status == app.PluginCatalogFailed || snap.Status == app.PluginCatalogOffline || snap.Status == app.PluginCatalogRateLimited) && !snap.HasCache:
		bodyFirstFocus = pluginsRetryBtn
	case totalUninstalled == 0 && !hasQuery:
		bodyFirstFocus = pluginsEmptyAddRepoBtn
	case len(visible) == 0:
		bodyFirstFocus = pluginsEmptyExitBtn
	default:
		bodyFirstFocus = pluginsCatalogFocus(visible[0].Repository)
	}
	searchRegion := "plugins-search"
	if bodyFirstFocus == "" {
		searchRegion = "content"
	}
	return snap, visible, hasQuery, totalUninstalled, selectedTab, bodyFirstFocus, searchRegion
}

func (p *PageContext) renderPluginsDiscover(editingSig *ui.Memo[bool]) {
	v := p.host
	s := &v.pluginsUI

	ui.Watch(v.pluginsSig.Get, func(_, _ uint64) {
		snap, visible, _, _, selectedTab, bodyFirstFocus, _ := p.pluginsDiscoverState()
		before := p.State.Focus
		p.restorePluginsDiscoverFocus(snap, visible, selectedTab, bodyFirstFocus)
		if p.State.Focus != before {
			v.syncNavState()
		}
	})

	// Top bar + heading
	ui.Dynamic(func() {
		v.pluginsSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		l, colors := p.Assets.Text.Plugins, p.Theme.Colors
		snap, _, _, _, selectedTab, bodyFirstFocus, _ := p.pluginsDiscoverState()

		topEdges := focusEdges{
			app.Left: p.left,
			app.Down: {Focus: pluginsSearchInput},
		}
		searchEdges := focusEdges{
			app.Left: p.left,
			app.Up:   {Focus: pluginsBackBtn},
			app.Down: {Focus: selectedTab},
		}
		tabEdges := focusEdges{
			app.Left: p.left,
			app.Up:   {Focus: pluginsSearchInput},
		}
		if bodyFirstFocus != "" {
			tabEdges[app.Down] = focusDestination{Focus: bodyFirstFocus}
		}
		contentEdges := focusEdges{
			app.Left: p.left,
			app.Up:   {Focus: selectedTab},
		}
		if bodyFirstFocus == "" {
			p.region("content", searchEdges)
		} else {
			p.region("plugins-search", searchEdges)
			p.region("content", contentEdges)
		}
		p.region("plugins-top", topEdges)
		p.region("plugins-tabs", tabEdges)

		showTopRefresh := snap.Status != app.PluginCatalogLoading &&
			(snap.Status == app.PluginCatalogOffline || snap.Status == app.PluginCatalogRateLimited || snap.HasCache)

		// Breadcrumb row
		backLabel := l.BackInstalled
		if s.returnToThemePicker {
			backLabel = l.BackThemePicker
		} else if s.returnToLanguagePicker {
			backLabel = l.BackLanguagePicker
		}
		ui.Row().Key("plugins-discover-top").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Margin(0, 0, 22, 0)).Children(func() {
			p.pluginBackButton(backLabel, "plugins-top", func() {
				s.editing = false
				if s.returnToThemePicker {
					v.returnToAppearanceThemePicker("")
					return
				}
				if s.returnToLanguagePicker {
					v.returnToAppearanceLanguagePicker("")
					return
				}
				s.view = pluginsViewInstalled
				p.State.Focus, v.reveal = pluginsDiscoverBtn, true
			})
			if showTopRefresh {
				isWarn := snap.Status == app.PluginCatalogOffline || snap.Status == app.PluginCatalogRateLimited
				btn := ui.Button("").Key(string(pluginsRefreshTopBtn)).Label(l.RefreshAction).
					Style(
						style.Height(40), style.Padding(0, 16), style.Radius(10), style.BorderWidth(0), style.BorderColor(style.Transparent),
						ui.Animate(&focusColorTransition),
						style.Dynamic(func() style.Attr {
							th := p.currentTheme()
							col, dd := th.Colors, deriveColors(th)
							bg, ink := dd.subtleFill, paint(col.Text.Secondary)
							if isWarn {
								ink = paint(col.Status.Warning.Foreground)
							}
							if p.isFocused(pluginsRefreshTopBtn) {
								bg, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
							}
							return style.Of(style.Background(bg), style.TextColor(ink))
						}),
					).
					OnClick(func() {
						p.dispatch(func() {
							if v.PluginCatalog != nil {
								v.PluginCatalog.Refresh()
							}
						})
					})
				p.bind(btn, pluginsRefreshTopBtn, "plugins-top")
				btn.Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Icon(p.Assets.Icon("refresh")).Style(style.Width(18), style.Height(18))
						ui.Text(l.RefreshAction).Style(style.FontSize(17))
					})
				})
			} else if snap.Status == app.PluginCatalogLoading && snap.HasCache {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					p.loadingSpinner(22)
					ui.Text(l.LoadingTitle).Style(style.FontSize(17), style.TextColor(paint(colors.Text.Muted)))
				})
			}
		})

		// Heading + intro
		intro := l.DiscoverNote
		if snap.HasCache {
			switch snap.Status {
			case app.PluginCatalogOffline:
				intro = l.OfflineCachedNote
			case app.PluginCatalogRateLimited:
				intro = l.RateLimitedCachedNote
			}
		}
		ui.Text(l.DiscoverTitle).Style(style.FontSize(32), style.FontWeight(550), style.LineHeight(1.3))
		ui.Text(intro).Style(style.FontSize(19), style.LineHeight(1.7), style.Margin(10, 0, 22, 0), style.TextColor(paint(colors.Text.Muted)))
	})

	// Search input (retained across keystrokes)
	p.renderPluginSearchBox(editingSig)

	// Kind filter tabs + Results / status body
	ui.Dynamic(func() {
		v.pluginsSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		l, colors, d := p.Assets.Text.Plugins, p.Theme.Colors, p.uiColors()
		snap, visible, hasQuery, totalUninstalled, _, _, _ := p.pluginsDiscoverState()

		p.renderPluginKindTabs()

		switch {
		case snap.Status == app.PluginCatalogLoading && !snap.HasCache:
			p.renderPluginStatusBox("spinner", l.LoadingTitle, "", "", "", "", nil)
		case (snap.Status == app.PluginCatalogFailed || snap.Status == app.PluginCatalogOffline || snap.Status == app.PluginCatalogRateLimited) && !snap.HasCache:
			note := l.ErrorNote
			if snap.Status == app.PluginCatalogRateLimited {
				note = l.RateLimitErrorNote
			}
			p.renderPluginStatusBox("wifi", l.ErrorTitle, note, l.ReloadAction, "refresh", pluginsRetryBtn, func() {
				if v.PluginCatalog != nil {
					v.PluginCatalog.Refresh()
				}
			})
		case totalUninstalled == 0 && !hasQuery:
			p.renderPluginStatusBox("plug", l.EmptyTitle, l.EmptyNote, l.AddRepoButton, "repository", pluginsEmptyAddRepoBtn, func() {
				v.openPluginRepoInput()
			})
		case len(visible) == 0:
			if hasQuery {
				p.renderPluginStatusBox("search", l.NoMatchTitle, l.NoMatchNote, l.ClearSearch, "", pluginsEmptyExitBtn, func() {
					s.query = ""
					s.input = ""
					p.State.Focus, v.reveal = pluginsSearchInput, true
				})
			} else if s.filter != "" {
				p.renderPluginStatusBox("search", l.NoMoreTitle, l.NoMoreNote, l.ShowAll, "", pluginsEmptyExitBtn, func() {
					s.filter = ""
					p.State.Focus, v.reveal = pluginsFilterAll, true
				})
			} else {
				p.renderPluginStatusBox("search", l.NoMoreTitle, l.NoMoreNote, l.BackInstalled, "", pluginsEmptyExitBtn, func() {
					s.view = pluginsViewInstalled
					p.State.Focus, v.reveal = pluginsDiscoverBtn, true
				})
			}
		default:
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))
			scroll := p.scroll()
			type catalogWindow struct {
				first, end, focusedIdx int
				needMore               bool
			}
			windowMemo := ui.NewMemo(func() catalogWindow {
				scrollY := scroll.Y()
				first, end := visibleItemRange(scrollY-pluginCatalogListTop, p.Height, pluginCatalogRowHeight, len(visible), 3)
				focusedIdx := -1
				curFocus := v.focusSig.Get()
				for idx, entry := range visible {
					if curFocus == pluginsCatalogFocus(entry.Repository) {
						focusedIdx = idx
						break
					}
				}
				nearEnd := len(visible) > 0 && (end >= len(visible) || (focusedIdx >= 0 && focusedIdx >= len(visible)-2))
				needMore := p.active && snap.HasMore && !snap.LoadingMore && snap.Status == app.PluginCatalogReady && nearEnd && v.PluginCatalog != nil
				return catalogWindow{first: first, end: end, focusedIdx: focusedIdx, needMore: needMore}
			})
			ui.Watch(windowMemo.Get, func(w, _ catalogWindow) {
				if w.needMore && v.PluginCatalog != nil {
					v.PluginCatalog.LoadMore()
				}
			})
			renderCatalogItem := func(idx int, item plugin.CatalogItem) {
				focusID := pluginsCatalogFocus(item.Repository)
				note := p.catalogPluginSubtitle(item)
				status := p.catalogPluginStatus(item)
				var swatches *[6]theme.Color
				if item.Manifest.Kind == plugin.ThemeKind {
					sw := item.Swatches
					swatches = &sw
				}
				ui.Box().Key("catalog-slot/"+item.Repository).Style(style.Position(style.Absolute), style.Top(float32(idx*pluginCatalogRowHeight)), style.Left(0), style.Right(0), style.Height(pluginCatalogRowHeight)).Children(func() {
					p.pluginRowWithSwatches(focusID, "content", p.pluginKindIcon(item.Manifest.Kind), item.Manifest.Name, note, status, swatches, func() {
						if v.activeScroll != nil {
							s.listScroll = v.activeScroll.Y()
						}
						s.returnFocus = focusID
						s.selectedInstalledID = ""
						s.selectedCatalogRepo = item.Repository
						if item.Compatibility.Compatible {
							p.State.Focus, v.reveal = pluginsDetailInstall, true
						} else {
							p.State.Focus, v.reveal = pluginsBackBtn, true
						}
					})
				})
			}
			ui.Box().Key("plugins-discover-virtual").Style(style.Width(style.Fill), style.Height(float32(len(visible)*pluginCatalogRowHeight))).Children(func() {
				ui.DynamicOn(func() [3]int {
					w := windowMemo.Get()
					extra := -1
					if w.focusedIdx >= 0 && (w.focusedIdx < w.first || w.focusedIdx >= w.end) {
						extra = w.focusedIdx
					}
					return [3]int{w.first, w.end, extra}
				}, func(w [3]int) {
					first, end, focusedIdx := w[0], w[1], w[2]
					for idx := first; idx < end; idx++ {
						renderCatalogItem(idx, visible[idx])
					}
					if focusedIdx >= 0 && (focusedIdx < first || focusedIdx >= end) {
						renderCatalogItem(focusedIdx, visible[focusedIdx])
					}
				})
			})
			if snap.LoadingMore {
				ui.Row().Style(style.Width(style.Fill), style.Padding(20, 0), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					p.loadingSpinner(20)
					ui.Text(l.LoadingMore).Style(style.FontSize(18), style.TextColor(paint(colors.Text.Muted)))
				})
			}
		}
	})
}

func (p *PageContext) renderPluginSearchBox(editingSig *ui.Memo[bool]) {
	v := p.host
	s := &v.pluginsUI

	ui.Show(editingSig, func() {
		searchInputSig := ui.NewSignal(s.input).OwnedWrite()
		l, colors := p.Assets.Text.Plugins, v.Theme.Colors
		ui.Row().Key("plugins-search-edit-box").Style(
			style.Width(style.Fill), style.Height(64), style.Padding(0, 22), style.Gap(16), style.Align(style.Center),
			style.Radius(12), style.Background(paint(colors.Surface.Input)),
			style.BorderWidth(1), style.BorderColor(paint(colors.Focus.Ring)),
			style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: paint(colors.Focus.Ring)}),
			style.Margin(0, 0, 24, 0),
		).Children(func() {
			ui.Icon(p.Assets.Icon("search")).Style(style.Width(24), style.Height(24), style.TextColor(paint(colors.Text.Secondary)))
			field := ui.TextInput(searchInputSig).
				Placeholder(l.SearchPlaceholder).
				MaxLength(pluginSearchMaxLength).ReturnKey(ui.ReturnSearch).
				OnChange(func() {
					val := searchInputSig.Peek()
					s.input = val
					s.query = strings.TrimSpace(val)
					v.NotifyPlugins()
				}).
				OnTextKey(func(key ui.TextKey) bool {
					switch key.Key {
					case ui.KeyEnter:
						v.dispatch(func() {
							s.query = strings.TrimSpace(key.Text())
							s.input = s.query
							s.editing = false
							v.moveFocus(pluginsSearchInput, app.Left, false)
						})
						return true
					case ui.KeyEscape:
						v.dispatch(func() {
							s.editing = false
							s.input = s.query
							v.moveFocus(pluginsSearchInput, app.Left, false)
						})
						return true
					default:
						return false
					}
				})
			el := field.Key("plugins-search-input").Style(
				style.Grow(1), style.MinWidth(0), style.Height(44), style.Padding(0, 0),
				style.BorderWidth(0), style.BorderColor(style.Transparent), style.Background(style.Transparent),
				style.FontSize(22), style.TextColor(paint(colors.Text.Primary)), style.PlaceholderColor(paint(colors.Text.Muted)),
			).Label(l.SearchPlaceholder)
			p.bindTextInput(el, pluginsSearchEdit, "plugins-search")
			if p.active {
				el.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		})
	}, func() {
		ui.Dynamic(func() {
			v.pluginsSig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			l, colors := p.Assets.Text.Plugins, p.Theme.Colors
			_, _, _, _, _, _, region := p.pluginsDiscoverState()
			display := s.query
			ink := paint(colors.Text.Primary)
			if display == "" {
				display = l.SearchPlaceholder
				ink = paint(colors.Text.Muted)
			}
			btn := ui.Button("").Key(string(pluginsSearchInput)).Label(display).
				Style(
					style.Width(style.Fill), style.Height(64), style.Padding(0, 22), style.Radius(12),
					style.Background(paint(colors.Surface.Input)), style.BorderWidth(1), style.TextColor(ink), style.Margin(0, 0, 24, 0),
					style.Dynamic(func() style.Attr {
						th := p.currentTheme()
						dd := deriveColors(th)
						if p.isFocused(pluginsSearchInput) {
							ring := paint(th.Colors.Focus.Ring)
							return style.Of(style.BorderColor(ring), style.Shadow(style.BoxShadow{Spread: 3, Color: ring}))
						}
						return style.Of(style.BorderColor(dd.strongBorder), style.Shadow(style.BoxShadow{}))
					}),
				).
				OnClick(func() {
					p.dispatch(func() {
						s.input = s.query
						s.editing = true
						p.State.Focus = pluginsSearchEdit
					})
				})
			p.bind(btn, pluginsSearchInput, region)
			btn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
					ui.Icon(p.Assets.Icon("search")).Style(style.Width(24), style.Height(24), style.TextColor(paint(colors.Text.Secondary)))
					ui.Text(display).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.FontSize(22), style.TextColor(ink))
				})
			})
		})
	})
}

func (p *PageContext) renderPluginKindTabs() {
	v := p.host
	s := &v.pluginsUI
	l, colors := p.Assets.Text.Plugins, p.Theme.Colors

	tabs := [...]struct {
		kind  plugin.Kind
		id    app.FocusID
		label string
	}{
		{"", pluginsFilterAll, l.FilterAll},
		{plugin.SourceKind, pluginsFilterSource, l.FilterSource},
		{plugin.ThemeKind, pluginsFilterTheme, l.FilterTheme},
		{plugin.LocaleKind, pluginsFilterLocale, l.FilterLocale},
	}

	ui.Row().Key("plugins-kind-tabs").Style(style.Gap(24), style.Margin(0, 0, 24, 0), style.Align(style.Center)).Children(func() {
		for _, tab := range tabs {
			tabID := tab.id
			kindVal := tab.kind
			selected := s.filter == tab.kind
			btn := ui.Button("").Key(string(tabID)).Label(tab.label).Style(
				style.Height(48), style.Padding(0, 12), style.Radius(10), style.BorderWidth(0), style.BorderColor(style.Transparent),
				ui.Animate(&focusColorTransition),
				style.Dynamic(func() style.Attr {
					th := p.currentTheme()
					col := th.Colors
					bg, ink := style.Transparent, paint(col.Text.Secondary)
					if selected {
						ink = paint(col.Accent.Soft)
					}
					if p.isFocused(tabID) {
						bg, ink = paint(col.Focus.Background), paint(col.Focus.Foreground)
					}
					return style.Of(style.Background(bg), style.TextColor(ink))
				}),
			).AccessSelected(selected).OnClick(func() {
				p.dispatch(func() {
					s.filter = kindVal
				})
			})
			p.bind(btn, tabID, "plugins-tabs")
			btn.Children(func() {
				ui.Column().Style(style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
					ui.Text(tab.label).Style(style.FontSize(21), style.FontWeight(500))
					ui.Show(func() bool { return selected && !p.isFocused(tabID) }, func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(1.5), style.Background(paint(colors.Accent.Primary)))
					}, func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Background(style.Transparent))
					})
				})
			})
		}
	})
}

func (p *PageContext) renderInstalledPluginDetail(item app.InstalledPlugin) {
	v := p.host
	l, colors, d := p.Assets.Text.Plugins, p.Theme.Colors, p.uiColors()

	p.region("plugins-top", focusEdges{
		app.Left: p.left,
		app.Down: {Focus: pluginsDetailToggle},
	})
	p.region("content", focusEdges{
		app.Left: p.left,
		app.Up:   {Focus: pluginsBackBtn},
	})

	ui.Row().Key("plugins-detail-top").Style(style.Width(style.Fill), style.Align(style.Center), style.Margin(0, 0, 22, 0)).Children(func() {
		p.pluginBackButton(l.BackManage, "plugins-top", v.closePluginDetail)
	})

	subtitle := p.pluginKindLabel(item.Kind)
	if desc := strings.TrimSpace(item.Description); desc != "" {
		subtitle += " \u00b7 " + desc
	}
	ui.Text(item.Name).Style(style.FontSize(32), style.FontWeight(550), style.LineHeight(1.3))
	ui.Text(subtitle).Style(style.FontSize(19), style.LineHeight(1.7), style.Margin(10, 0, 26, 0), style.TextColor(paint(colors.Text.Muted)))
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))

	toggleIcon := "plug"
	toggleNote := l.EnableReadyNote
	switch item.Kind {
	case plugin.ThemeKind:
		toggleIcon = "palette"
		if item.Enabled {
			toggleNote = l.ThemeEnableActiveNote
		} else {
			toggleNote = l.ThemeEnableReadyNote
		}
	case plugin.LocaleKind:
		toggleIcon = "globe"
		if item.Enabled {
			toggleNote = l.LocaleEnableActiveNote
		} else {
			toggleNote = l.LocaleEnableReadyNote
		}
	default:
		if !item.Enabled {
			toggleNote = l.EnableDisabledNote
		} else if p.State != nil && p.State.CurrentEntry == item.ID {
			toggleNote = l.EnableCurrentNote
		}
	}
	instItem := item
	p.settingsToggleRow(pluginsDetailToggle, toggleIcon, l.EnableLabel, toggleNote, item.Enabled, func() {
		if instItem.Enabled {
			v.openPluginDisableDialog(instItem)
		} else {
			v.enablePlugin(instItem)
		}
	})

	versionIcon := "info"
	versionNote := l.BuiltinUpdateNote
	if !item.Bundled {
		versionIcon = "refresh"
		switch {
		case v.PluginCatalog != nil && v.PluginCatalog.Snapshot().CheckingUpdates:
			versionNote = l.CheckingUpdates
		case item.AvailableUpdate != nil && item.AvailableUpdate.IncompatibleKind:
			versionNote = l.UpdateErrKindChanged
		case item.AvailableUpdate != nil && !item.AvailableUpdate.Item.Compatibility.Compatible:
			versionNote = p.compatibilityDetailNote(item.AvailableUpdate.Item.Compatibility)
		case item.AvailableUpdate != nil:
			versionNote = fmt.Sprintf(l.UpdateAvailableNote, item.AvailableUpdate.Item.Manifest.Version)
		default:
			versionNote = l.CheckSingleUpdateNote
		}
	}
	p.pluginRow(pluginsDetailVersion, "content", versionIcon, l.VersionLabel, versionNote, item.Version, func() {
		v.openPluginUpdateDialog(instItem)
	})

	repo := item.Repository
	if item.Bundled || repo == "" {
		repo = l.BuiltinRepo
	}
	p.pluginRow(pluginsDetailSource, "content", "repository", l.SourceLabel, "", repo, func() {})

	if !item.Bundled {
		removeNote := l.RemoveNote
		switch item.Kind {
		case plugin.ThemeKind:
			removeNote = l.ThemeRemoveNote
		case plugin.LocaleKind:
			removeNote = l.LocaleRemoveNote
		}
		p.pluginRow(pluginsDetailRemove, "content", "trash", l.RemoveLabel, removeNote, "", func() {
			v.openPluginRemoveDialog(instItem)
		})
	}
}

func (p *PageContext) renderCatalogPluginDetail(item plugin.CatalogItem) {
	v := p.host
	l, colors, d := p.Assets.Text.Plugins, p.Theme.Colors, p.uiColors()

	downFocus := pluginsDetailVersion
	if item.Compatibility.Compatible {
		downFocus = pluginsDetailInstall
	}
	p.region("plugins-top", focusEdges{
		app.Left: p.left,
		app.Down: {Focus: downFocus},
	})
	p.region("content", focusEdges{
		app.Left: p.left,
		app.Up:   {Focus: pluginsBackBtn},
	})

	ui.Row().Key("plugins-catalog-detail-top").Style(style.Width(style.Fill), style.Align(style.Center), style.Margin(0, 0, 22, 0)).Children(func() {
		p.pluginBackButton(l.BackDiscover, "plugins-top", v.closePluginDetail)
	})

	desc := strings.TrimSpace(item.Manifest.Description)
	if desc == "" {
		desc = strings.TrimSpace(item.RepoDescription)
	}
	if !item.Compatibility.Compatible {
		desc = p.compatibilityDetailNote(item.Compatibility)
	}
	subtitle := p.pluginKindLabel(item.Manifest.Kind)
	if desc != "" {
		subtitle += " \u00b7 " + desc
	}
	ui.Text(item.Manifest.Name).Style(style.FontSize(32), style.FontWeight(550), style.LineHeight(1.3))
	ui.Text(subtitle).Style(style.FontSize(19), style.LineHeight(1.7), style.Margin(10, 0, 26, 0), style.TextColor(paint(colors.Text.Muted)))
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(d.subtleBorder))

	versionNote := ""
	if tag := strings.TrimSpace(item.Release.TagName); tag != "" && strings.TrimPrefix(tag, "v") != item.Manifest.Version {
		versionNote = tag
	}
	p.pluginRow(pluginsDetailVersion, "content", "info", l.VersionLabel, versionNote, item.Manifest.Version, func() {})
	p.pluginRow(pluginsDetailSource, "content", "repository", l.SourceLabel, "", item.Repository, func() {})

	compatIcon := "lock"
	compatValue := p.catalogPluginStatus(item)
	if item.Compatibility.Compatible {
		compatIcon = "sparkles"
		compatValue = l.CompatOK
	}
	p.pluginRow(pluginsDetailCompat, "content", compatIcon, l.CompatLabel, p.compatibilityDetailNote(item.Compatibility), compatValue, func() {})

	if item.Compatibility.Compatible {
		installNote := l.InstallNote
		switch item.Manifest.Kind {
		case plugin.ThemeKind:
			installNote = l.ThemeInstallNote
		case plugin.LocaleKind:
			installNote = l.LocaleInstallNote
		}
		p.pluginRow(pluginsDetailInstall, "content", "plus", l.InstallLabel, installNote, "", func() {
			v.openPluginInstallConfirm(item)
		})
	}
}

func (p *PageContext) renderPluginStatusBox(iconName, title, note, btnLabel, btnIcon string, btnID app.FocusID, onAction func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	ui.Column().Key("plugins-status-box").Style(style.Width(style.Fill), style.Padding(64, 24), style.Align(style.Center), style.Gap(14)).Children(func() {
		if iconName == "spinner" {
			p.loadingSpinner(48)
		} else {
			ui.Icon(p.Assets.Icon(iconName)).Style(style.Width(44), style.Height(44), style.TextColor(paint(colors.Accent.Soft)))
		}
		ui.Text(title).Style(style.FontSize(26), style.FontWeight(500), style.TextColor(paint(colors.Text.Primary)))
		if note != "" {
			ui.Text(note).Style(style.FontSize(18), style.LineHeight(1.6), style.TextColor(paint(colors.Text.Muted)))
		}
		if btnLabel != "" && btnID != "" && onAction != nil {
			ui.Box().Style(style.Height(10))
			p.styledButton(btnLabel, btnIcon, btnID, "content", onAction, buttonAppearance{
				height: 54, padding: 28, radius: 13, fontSize: 20, fontWeight: 500, iconSize: 20, iconGap: 10,
				focusShadow: true,
				background:  d.secondaryFill, foreground: paint(colors.Text.Primary), border: d.secondaryBorder,
			}).Style(style.AlignSelf(style.Center))
		}
	})
}

func (p *PageContext) pluginBackButton(label, region string, action func()) {
	btn := ui.Button("").Key(string(pluginsBackBtn)).Label(label).Style(
		style.Height(40), style.Padding(0, 4), style.Radius(8), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent),
		ui.Animate(&focusColorTransition),
		style.TextColor(func() style.Color {
			th := p.currentTheme()
			if p.isFocused(pluginsBackBtn) {
				return paint(th.Colors.Text.Primary)
			}
			return paint(th.Colors.Text.Secondary)
		}),
	).OnClick(func() { p.dispatch(action) })
	p.bind(btn, pluginsBackBtn, region)
	btn.Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Icon(p.Assets.Icon("back")).Style(style.Width(20), style.Height(20))
			ui.Text(label).Style(style.FontSize(19))
		})
	})
}

func (p *PageContext) pluginRow(id app.FocusID, region, iconName, label, note, value string, action func()) {
	p.pluginRowWithSwatches(id, region, iconName, label, note, value, nil, action)
}

func (p *PageContext) pluginRowWithSwatches(id app.FocusID, region, iconName, label, note, value string, swatches *[6]theme.Color, action func()) {
	p.settingsRow(settingsRowOptions{
		id:         id,
		region:     region,
		icon:       iconName,
		label:      label,
		note:       note,
		value:      value,
		singleLine: true,
		swatches:   swatches,
		action:     action,
	})
}

func (p *PageContext) restorePluginsDiscoverFocus(snap app.PluginCatalogSnapshot, visible []plugin.CatalogItem, selectedTab, bodyFirst app.FocusID) {
	if !p.active || p.host.pluginsUI.editing {
		return
	}
	fallback := bodyFirst
	if fallback == "" {
		fallback = selectedTab
	}
	focus := p.State.Focus
	switch {
	case focus == pluginsRetryBtn && bodyFirst != pluginsRetryBtn:
		p.State.Focus = fallback
	case focus == pluginsEmptyAddRepoBtn && bodyFirst != pluginsEmptyAddRepoBtn:
		p.State.Focus = fallback
	case focus == pluginsEmptyExitBtn && bodyFirst != pluginsEmptyExitBtn:
		p.State.Focus = fallback
	case strings.HasPrefix(string(focus), "settings/plugins/catalog/"):
		found := false
		for _, item := range visible {
			if pluginsCatalogFocus(item.Repository) == focus {
				found = true
				break
			}
		}
		if !found {
			p.State.Focus = fallback
		}
	}
}

func (p *PageContext) pluginFilterFocus(kind plugin.Kind) app.FocusID {
	switch kind {
	case plugin.SourceKind:
		return pluginsFilterSource
	case plugin.ThemeKind:
		return pluginsFilterTheme
	case plugin.LocaleKind:
		return pluginsFilterLocale
	default:
		return pluginsFilterAll
	}
}

func (p *PageContext) pluginKindIcon(kind plugin.Kind) string {
	switch kind {
	case plugin.ThemeKind:
		return "palette"
	case plugin.LocaleKind:
		return "globe"
	case plugin.SourceKind:
		return "tv"
	default:
		return "plug"
	}
}

func (p *PageContext) pluginKindLabel(kind plugin.Kind) string {
	l := p.Assets.Text.Plugins
	switch kind {
	case plugin.SourceKind:
		return l.KindSource
	case plugin.ThemeKind:
		return l.KindTheme
	case plugin.LocaleKind:
		return l.KindLocale
	default:
		return l.KindUnknown
	}
}

func (p *PageContext) installedPluginSubtitle(item app.InstalledPlugin) string {
	l := p.Assets.Text.Plugins
	parts := []string{p.pluginKindLabel(item.Kind)}
	if item.Bundled {
		parts = append(parts, l.BuiltinTag)
	} else if desc := strings.TrimSpace(item.Description); desc != "" {
		parts = append(parts, desc)
	}
	if item.Version != "" {
		parts = append(parts, item.Version)
	}
	if !item.Bundled && item.AvailableUpdate != nil && item.AvailableUpdate.Applicable() {
		parts = append(parts, l.UpdateAvailableTag)
	}
	return strings.Join(parts, " \u00b7 ")
}

func (p *PageContext) installedPluginStatus(item app.InstalledPlugin) string {
	l := p.Assets.Text.Plugins
	if item.Kind == plugin.ThemeKind {
		if item.Enabled {
			return l.StatusCurrentTheme
		}
		return l.StatusInstalled
	}
	if item.Kind == plugin.LocaleKind {
		if item.Enabled {
			return l.StatusCurrentLocale
		}
		return l.StatusInstalled
	}
	if !item.Enabled {
		return l.StatusOff
	}
	if p.State != nil && item.Kind == plugin.SourceKind && p.State.CurrentEntry == item.ID {
		return l.StatusCurrentEntry
	}
	return l.StatusEnabled
}

func (p *PageContext) catalogPluginSubtitle(item plugin.CatalogItem) string {
	parts := []string{p.pluginKindLabel(item.Manifest.Kind)}
	desc := strings.TrimSpace(item.Manifest.Description)
	if desc == "" {
		desc = strings.TrimSpace(item.RepoDescription)
	}
	if desc == "" {
		desc = item.Repository
	}
	if desc != "" {
		parts = append(parts, desc)
	}
	if item.Manifest.Version != "" {
		parts = append(parts, item.Manifest.Version)
	}
	return strings.Join(parts, " \u00b7 ")
}

func (p *PageContext) catalogPluginStatus(item plugin.CatalogItem) string {
	l := p.Assets.Text.Plugins
	if item.Compatibility.Compatible {
		return l.StatusUninstalled
	}
	switch item.Compatibility.Code {
	case plugin.IncompatibleAppVersion:
		return l.StatusNeedAppUpdate
	case plugin.IncompatibleThemeUnavailable:
		return l.StatusThemeUnavailable
	default:
		return l.StatusIncompatible
	}
}

func (p *PageContext) compatibilityDetailNote(compat plugin.Compatibility) string {
	l := p.Assets.Text.Plugins
	if compat.Compatible {
		return l.CompatOKNote
	}
	switch compat.Code {
	case plugin.IncompatibleAppVersion:
		if compat.RequiredAppVersion != "" {
			return fmt.Sprintf(l.CompatNeedAppNote, compat.RequiredAppVersion)
		}
		return l.CompatProtocolNote
	case plugin.IncompatibleThemeUnavailable:
		return l.CompatThemeNote
	case plugin.IncompatibleProtocol:
		return l.CompatProtocolNote
	case plugin.IncompatibleAuth:
		return l.CompatAuthNote
	default:
		return l.CompatInvalidNote
	}
}
