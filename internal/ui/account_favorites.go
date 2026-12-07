package tvui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	favoriteTabs   = "favorite-tabs"
	favoriteHeader = "favorite-header"
	favoriteCards  = "favorite-cards"
	favoriteTools  = "favorite-tools"
	favoriteStatus = "favorite-status"
)

func (p *PageContext) renderLibrary(query provider.AccountQuery) {
	if p.active && p.State.Focus == "" {
		p.State.Focus = app.ContentAction
	}
	activity, text := p.host.Activity, p.Assets.Text
	var snapshot app.AccountSnapshot
	guest := activity == nil || !activity.SignedIn()
	available := !guest && activity.Available(query.Section)
	if available {
		snapshot = activity.Snapshot(query)
	}
	directory := query.Section == provider.AccountFavorites && query.Folder == ""
	rows := snapshot.Page.Rows
	managing := len(rows) != 0 && p.host.favorites.management.query == query
	total := len(snapshot.Page.Rows)
	if snapshot.Page.Total != nil {
		total = *snapshot.Page.Total
	}
	activeTab := app.FocusID("library/tab/" + query.Section)
	hasHeaderAction := available && p.canManageLibrary(query) && (directory || query.Folder != "" || hasRemovableLibraryRows(rows, managing))
	if p.active && !guest && available && !hasHeaderAction && p.State.Focus == app.ContentAction {
		switch {
		case query.Folder != "":
			p.State.Focus = "favorites/back"
		case query.Section == provider.AccountWatchLater && len(rows) > 0:
			p.State.Focus = libraryPlayAll
		default:
			p.State.Focus = activeTab
		}
	}
	belowHeader := focusDestination{Focus: libraryPlayAll, Region: favoriteCards}
	if query.Section != provider.AccountWatchLater {
		belowHeader = focusDestination{Region: favoriteCards}
	}
	aboveCards := focusDestination{Focus: app.ContentAction, Region: favoriteHeader}
	if !hasHeaderAction {
		switch {
		case query.Section == provider.AccountWatchLater && len(rows) > 0:
			aboveCards = focusDestination{Focus: libraryPlayAll, Region: libraryMeta}
		case query.Folder != "":
			aboveCards = focusDestination{Focus: "favorites/back", Region: favoriteHeader}
		default:
			aboveCards = focusDestination{Focus: activeTab, Region: favoriteTabs}
		}
	}
	if managing {
		belowHeader = focusDestination{Region: favoriteTools}
		aboveCards = belowHeader
	}
	if len(rows) == 0 {
		belowHeader = focusDestination{Region: favoriteStatus}
	}
	if p.active && available && !directory && !managing && snapshot.Phase == app.CatalogReady &&
		strings.HasPrefix(string(p.State.Focus), "account/") {
		found := false
		for _, row := range rows {
			if libraryCardFocus(query, row) == p.State.Focus {
				found = true
				break
			}
		}
		if !found {
			if len(rows) > 0 {
				p.State.Focus = libraryCardFocus(query, rows[0])
			} else {
				p.State.Focus = activeTab
			}
			p.host.reveal = true
		}
	}
	emptyFocus := app.ContentAction
	if query.Folder != "" {
		emptyFocus = "library/empty-action"
	}
	tabsDown := focusDestination{Focus: app.ContentAction, Region: belowHeader.Region}
	if !hasHeaderAction {
		if query.Folder != "" {
			tabsDown = focusDestination{Focus: "favorites/back", Region: favoriteHeader}
		} else {
			tabsDown = belowHeader
		}
	}
	p.region(favoriteTabs, focusEdges{app.Down: tabsDown})
	p.region(favoriteHeader, focusEdges{app.Up: {Focus: activeTab}, app.Down: belowHeader})
	p.region(favoriteTools, focusEdges{app.Up: {Focus: libraryManageID(query.Folder != "")}, app.Down: {Region: favoriteCards}})
	metaUp := focusDestination{Focus: activeTab, Region: favoriteTabs}
	if hasHeaderAction {
		metaUp = focusDestination{Focus: app.ContentAction, Region: favoriteHeader}
	} else if query.Folder != "" {
		metaUp = focusDestination{Focus: "favorites/back", Region: favoriteHeader}
	}
	p.region(libraryMeta, focusEdges{app.Up: metaUp, app.Down: {Region: favoriteCards}})
	p.region(favoriteCards, focusEdges{app.Up: aboveCards, app.Down: {Region: favoriteStatus}})
	p.region(favoriteStatus, focusEdges{app.Up: {Focus: activeTab, Region: favoriteCards}})
	headingHeight, actionTop, metaTop := float32(266), float32(110), float32(203)
	switch {
	case query.Folder != "":
		headingHeight, actionTop, metaTop = 318, 160, 244
		if managing {
			headingHeight, metaTop = 334, 251
		}
	case directory || len(rows) == 0:
		headingHeight = 216
	case managing:
		headingHeight, metaTop = 282, 201
	}
	ui.Column().Key("library").Style(s.Width(s.Fill), s.Padding(0, 0, 64, 0), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.renderLibraryTabs(query.Section)
		ui.Column().Key("library-body/" + string(query.Section) + "/" + query.Folder).Style(s.Width(s.Fill)).Children(func() {
			if guest {
				guestTitle, guestNote := p.libraryGuestText()
				p.libraryEmpty("library", guestTitle, guestNote,
					p.signInActionLabel(), "user", emptyFocus, func() { p.State.Push(app.Route{Page: app.Account}) })
				return
			}
			ui.Box().Key("library-heading").Style(s.Width(s.Fill), s.Height(headingHeight)).Children(func() {
				ui.Row().Style(s.Position(s.Absolute), s.Top(actionTop), s.Right(83), s.Gap(16)).Children(func() {
					if available {
						p.libraryHeaderActions(query, rows, managing)
					}
				})
				p.libraryHeading(activity.Folder(), query.Folder != "", total)
				switch {
				case managing:
					p.favoriteManagementBar(snapshot, metaTop)
				case !directory && len(rows) != 0:
					p.libraryCollectionMeta(query, total, metaTop)
				}
			})
			if !available {
				p.libraryEmpty("library", text.Activity.LibraryUnavailable, "", text.Activity.DiscoverContent, "", emptyFocus, p.openLibraryHome)
				return
			}
			if len(rows) == 0 && !directory {
				switch snapshot.Phase {
				case app.CatalogIdle, app.CatalogLoading:
					p.libraryEmpty("spinner", text.LoadingTitle, "", "", "", "", nil)
				case app.CatalogFailed:
					p.libraryEmpty("", text.FailedTitle, p.requestError(snapshot.Error), text.Retry, "", emptyFocus, func() { activity.Retry(query) })
				case app.CatalogCanceled:
					p.libraryEmpty("", text.CanceledTitle, "", text.Retry, "", emptyFocus, func() { activity.Retry(query) })
				default:
					t := text.Activity
					emptyTitle, emptyNote := p.libraryEmptyText(query.Section)
					icon := "library"
					if query.Section == provider.AccountTracking {
						icon = "series"
					}
					p.libraryEmpty(icon, emptyTitle, emptyNote, t.DiscoverContent, "", emptyFocus, p.openLibraryHome)
				}
				return
			}
			p.libraryGrid(query, snapshot, 102+headingHeight, managing)
			p.favoritePageStatus(query, snapshot)
		})
	})
}

const libraryMeta = "library-meta"
const libraryPlayAll app.FocusID = "library/play-all"

func (p *PageContext) openLibraryHome() { p.State.Navigate(app.Route{Page: app.Home}) }

func (p *PageContext) libraryEmpty(icon, title, note, action, actionIcon string, focus app.FocusID, run func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	if icon == "" {
		icon = "library"
	}
	top := float32(55)
	style := buttonAppearance{height: 62, padding: 27, radius: 12, fontSize: 22, fontWeight: 550, iconSize: 24, iconGap: 13,
		background: d.secondaryFill, foreground: d.secondaryText,
		border: d.secondaryBorder}
	if actionIcon != "" {
		top = 105
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(top, 0, 40, 0), s.Align(s.Center)).Children(func() {
		if icon == "spinner" {
			p.loadingSpinner(52)
		} else {
			ui.Icon(p.Assets.Icon(icon)).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
		}
		ui.Text(title).Style(s.Margin(32, 0, 18, 0), s.FontSize(36), s.FontWeight(450), s.LineHeight(1.39))
		if note != "" {
			ui.Text(note).Style(s.Margin(0, 0, 34, 0), s.FontSize(21), s.LineHeight(1.38), s.TextColor(paint(colors.Text.Muted)))
		}
		if action != "" && run != nil {
			p.styledButton(action, actionIcon, focus, favoriteStatus, run, style).Style(s.AlignSelf(s.Center))
		}
	})
}

func (p *PageContext) renderLibraryTabs(active provider.AccountSection) {
	colors := p.Theme.Colors
	entry, _ := p.State.Current()
	ui.Box().Key("favorite-tabs").Style(s.Width(s.Fill), s.Height(102)).Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(45), s.Left(78), s.Height(61), s.Gap(18)).Children(func() {
			for _, section := range libraryTabs {
				if !entry.Capabilities.Has(section.Capability()) {
					continue
				}
				sec := section
				title := p.librarySectionLabel(sec)
				id := app.FocusID("library/tab/" + sec)
				selected := sec == active
				width := float32(148)
				if sec == provider.AccountFavorites && utf8.RuneCountInString(title) <= 3 {
					width = 123
				}
				button := ui.Button("").Key(string(id)).Label(title).Role(ui.RoleTab).AccessSelected(selected).
					Style(
						s.Width(width), s.Height(61), s.Padding(0, 0), s.Align(s.Center), s.Justify(s.Center), s.Radius(30),
						ui.Animate(&focusColorTransition),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							col, dd := th.Colors, deriveColors(th)
							background, foreground := s.Transparent, paint(col.Text.Muted)
							borderW, borderColor := float32(0), s.Transparent
							if selected {
								background, foreground = withAlpha(col.Text.Primary, 0x12), paint(col.Text.Primary)
							}
							if p.isFocused(id) {
								background, foreground = dd.tabFocusFill, paint(col.Text.Primary)
								if !th.Dark {
									borderW, borderColor = 1, dd.focusBorder
								}
							}
							return s.Of(s.BorderWidth(borderW), s.BorderColor(borderColor), s.Background(background), s.TextColor(foreground))
						}),
					).
					OnClick(func() {
						p.dispatch(func() {
							if p.State.Navigate(libraryRoute(sec)) {
								p.host.favorites.management = favoriteManagement{}
								p.State.Focus = id
							}
						})
					})
				p.bind(button, id, favoriteTabs)
				button.Children(func() {
					ui.Text(title).Style(s.FontSize(24), s.LetterSpacing(1))
					ui.Show(func() bool { return selected || p.isFocused(id) }, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Bottom(2), s.Left((width-15)/2), s.Radius(2), s.Background(paint(colors.Accent.Primary)), s.Width(15), s.Height(3))
					})
				})
			}
		})
	})
}

func (p *PageContext) libraryHeading(folder provider.AccountRow, inFolder bool, total int) {
	text, colors := p.Assets.Text.Activity, p.Theme.Colors
	secondary := paint(colors.Text.Muted)
	if !inFolder {
		ui.Text(text.FavoritesTitle).Style(s.Position(s.Absolute), s.Top(39), s.Left(103), s.FontSize(51), s.FontWeight(550), s.LetterSpacing(1))
		ui.Text(text.FavoritesNote).Style(s.Position(s.Absolute), s.Top(132), s.Left(103), s.FontSize(22), s.TextColor(secondary))
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(42), s.Left(103)).Children(func() {
		p.libraryTextLink(p.libraryFoldersBackLabel(), "back", "favorites/back", favoriteHeader, func() {
			p.State.Back()
		})
	})
	ui.Text(folder.Title).Style(s.Position(s.Absolute), s.Top(88), s.Left(103), s.FontSize(51), s.FontWeight(550), s.LetterSpacing(1))
	count := fmt.Sprintf(text.FolderCount, total)
	note := count
	if visibility, _ := p.favoriteVisibility(folder); visibility != "" {
		note += " \u00b7 " + visibility
	}
	ui.Text(note).Style(s.Position(s.Absolute), s.Top(180), s.Left(103), s.FontSize(22), s.TextColor(secondary))
}

func (p *PageContext) libraryCollectionMeta(query provider.AccountQuery, total int, top float32) {
	text, colors := p.Assets.Text.Activity, p.Theme.Colors
	label := p.librarySectionLabel(query.Section)
	if query.Folder != "" {
		label = text.FolderContents
		top += 8
	}
	ui.Row().Style(s.Position(s.Absolute), s.Top(top), s.Left(103), s.Right(83), s.Height(48), s.Gap(20), s.Align(s.Baseline)).Children(func() {
		ui.Text(label).Style(s.FontSize(26), s.FontWeight(400))
		ui.Textf(text.FolderCount, total).Style(s.FontSize(18), s.TextColor(paint(colors.Text.Muted)))
	})
	rows := p.host.Activity.Snapshot(query).Page.Rows
	if query.Section == provider.AccountWatchLater {
		ui.Box().Style(s.Position(s.Absolute), s.Top(top+2), s.Right(83)).Children(func() {
			p.libraryTextLink(text.PlayAll, "play", libraryPlayAll, libraryMeta, func() {
				p.playWatchLater(rows)
			})
		})
	}
}

func (p *PageContext) libraryTextLink(label, icon string, id app.FocusID, region string, action func()) {
	inkFn := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return paint(th.Colors.Focus.Foreground)
		}
		return paint(th.Colors.Text.Secondary)
	}
	button := ui.Button("").Key(string(id)).Label(label).Style(
		s.Height(38), s.Padding(0, 14), s.Radius(19),
		ui.Animate(&focusColorTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			if p.isFocused(id) {
				return s.Of(
					s.BorderWidth(2), s.BorderColor(paint(th.Colors.Focus.Ring)),
					s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)),
				)
			}
			return s.Of(
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Secondary)),
			)
		}),
	).OnClick(func() { p.dispatch(action) })
	p.bind(button, id, region)
	button.Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(p.Assets.Icon(icon)).Style(s.Width(20), s.Height(20), s.TextColor(inkFn))
			ui.Text(label).Style(s.FontSize(19), s.TextColor(inkFn))
		})
	})
}

func (p *PageContext) favoriteVisibility(row provider.AccountRow) (string, string) {
	if row.Private == nil {
		return "", ""
	}
	if *row.Private {
		return p.Assets.Text.Activity.FolderPrivate, "lock"
	}
	return p.Assets.Text.Activity.FolderPublic, "user"
}

func favoriteFocus(row provider.AccountRow, directory bool) app.FocusID {
	if directory {
		return app.FocusID("account/folder/" + row.ID)
	}
	return app.FocusID("account/favorite/" + row.ID)
}

func libraryCardFocus(query provider.AccountQuery, item provider.AccountRow) app.FocusID {
	if query.Section == provider.AccountFavorites {
		return favoriteFocus(item, query.Folder == "")
	}
	return app.FocusID("account/" + string(query.Section) + "/" + item.ID)
}

func (p *PageContext) libraryGrid(query provider.AccountQuery, snapshot app.AccountSnapshot, top float32, managing bool) {
	items := snapshot.Page.Rows
	directory := query.Section == provider.AccountFavorites && query.Folder == ""
	columns, gap, cover, stride := 4, float32(30), float32(208), float32(319)
	if directory {
		columns, gap, cover, stride = 3, 40, 260, 385
	}
	rows := (len(items) + columns - 1) / columns
	width := max(1, (p.Width-186-float32(columns-1)*gap)/float32(columns))
	scroll := p.scroll()

	type libraryWindow struct {
		first, end, focused int
		needMore            bool
	}
	windowMemo := ui.NewMemo(func() libraryWindow {
		y := scroll.Y() - top
		first := min(rows, max(0, int(y/stride)-1))
		end := min(rows, max(first, int((y+p.Height)/stride)+2))
		focused := -1
		curFocus := p.host.focusSig.Get()
		for index, item := range items {
			if curFocus == libraryCardFocus(query, item) {
				focused = index / columns
				break
			}
		}
		needMore := p.active && snapshot.Phase == app.CatalogReady && snapshot.Page.NextCursor != "" &&
			(y+p.Height+stride >= float32(rows)*stride || managing && p.host.favorites.management.all)
		return libraryWindow{first: first, end: end, focused: focused, needMore: needMore}
	})
	ui.Watch(windowMemo.Get, func(w, _ libraryWindow) {
		if w.needMore {
			p.host.Activity.More(query)
		}
		window := items[min(len(items), w.first*columns):min(len(items), w.end*columns)]
		p.prepareAccountArtwork(window)
		if p.active && query.Section == provider.AccountHistory {
			p.host.Activity.PrepareHistoryViews(window)
		}
	})

	ui.Box().Key("favorite-grid").Style(s.Width(s.Fill), s.Height(float32(rows)*stride)).Children(func() {
		ui.DynamicOn(func() [3]int {
			w := windowMemo.Get()
			extra := -1
			if w.focused >= 0 && (w.focused < w.first || w.focused >= w.end) {
				extra = w.focused
			}
			return [3]int{w.first, w.end, extra}
		}, func(w [3]int) {
			first, end, focused := w[0], w[1], w[2]
			draw := func(row int) {
				ui.Row().Key(row).Style(s.Position(s.Absolute), s.Top(float32(row)*stride), s.Left(103), s.Right(83), s.Height(stride), s.Gap(gap)).Children(func() {
					for _, item := range items[row*columns : min((row+1)*columns, len(items))] {
						p.libraryCard(query, items, item, directory, width, cover, managing)
					}
				})
			}
			for row := first; row < end; row++ {
				draw(row)
			}
			if focused >= 0 && (focused < first || focused >= end) {
				draw(focused)
			}
		})
	})
}

func (p *PageContext) prepareAccountArtwork(items []provider.AccountRow) {
	if p.host.Catalog == nil {
		return
	}
	locations := make([]string, 0, 2*len(items))
	for _, item := range items {
		if item.CoverURL != "" {
			locations = append(locations, item.CoverURL)
		}
	}
	for _, item := range items {
		if item.CreatorAvatarURL != "" {
			locations = append(locations, item.CreatorAvatarURL)
		}
	}
	p.host.Catalog.PrepareArtwork(locations)
	p.pruneCatalogBitmaps()
}

func (p *PageContext) libraryCard(query provider.AccountQuery, allRows []provider.AccountRow, item provider.AccountRow, directory bool, width, cover float32, managing bool) {
	colors := p.Theme.Colors
	var quality string
	if query.Section == provider.AccountHistory && item.Ref != nil {
		views, itemQuality := p.host.Activity.HistoryMetadata(*item.Ref)
		quality = itemQuality
		if item.Views == nil {
			item.Views = views
		}
	}
	id := libraryCardFocus(query, item)
	button := ui.Button("").Key(string(id)).Label(item.Title).Style(s.Width(width), s.Height(cover+107), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.NoShrink(true))
	selected := managing && p.host.favorites.management.selected(item.RemovalID)
	if managing {
		button.AccessSelected(selected).OnClick(func() {
			p.dispatch(func() { p.toggleFavoriteSelection(item.RemovalID) })
		})
	} else if directory && item.Ref != nil && item.Ref.Kind == provider.CollectionKind && item.Ref.EntryID == p.State.CurrentEntry {
		button.OnClick(func() {
			p.dispatch(func() {
				p.host.favorites.management = favoriteManagement{}
				p.host.Activity.SetFolder(item)
				p.State.Push(app.Route{Page: app.Library, Section: favoriteFolderSection})
			})
		})
	}
	if !managing && !directory && item.Ref != nil && item.Ref.EntryID == p.State.CurrentEntry && p.canOpenVideoDetail(*item.Ref) {
		media := provider.MediaItem{Ref: *item.Ref, Title: item.Title, CoverURL: item.CoverURL,
			DurationSeconds: item.DurationSeconds, Views: item.Views}
		if item.Item != nil {
			media = *item.Item
		}
		button.OnClick(func() {
			p.dispatch(func() {
				entry, _ := p.State.Current()
				queueSection := (query.Section == provider.AccountFavorites && query.Folder != "") ||
					query.Section == provider.AccountWatchLater ||
					(query.Section == provider.AccountHistory && entry.Capabilities.Has(provider.PlaybackModes))
				if queueSection {
					queue := make([]playbackItem, 0, len(allRows))
					clickedIdx := -1
					for _, row := range allRows {
						if row.Ref == nil || !p.canPlay(*row.Ref) {
							continue
						}
						m := provider.MediaItem{Ref: *row.Ref, Title: row.Title, CoverURL: row.CoverURL,
							DurationSeconds: row.DurationSeconds, Views: row.Views}
						if row.Item != nil {
							m = *row.Item
						}
						if row.ID == item.ID && *row.Ref == *item.Ref && clickedIdx < 0 {
							clickedIdx = len(queue)
						}
						queue = append(queue, playbackItem{item: m})
					}
					if clickedIdx >= 0 && len(queue) > 1 {
						p.openVideoDetailInQueue(media, queue, clickedIdx)
						return
					}
				}
				p.openVideoDetail(media)
			})
		})
	}
	p.bind(button, id, favoriteCards)
	button.Children(func() {
		radius, title, margin, spacing := float32(13), float32(21), float32(16), float32(.3)
		weight := 500
		if directory {
			radius, title, margin, spacing, weight = 18, 28, 25, 0, 450
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d := p.uiColors()
			posterAttrs := []s.Attr{s.Width(s.Fill), s.Height(cover), s.Radius(radius), s.Background(d.coverFill)}
			if directory {
				posterAttrs = append(posterAttrs, ui.GradientFill(ui.LinearGradient{From: paint(colors.Decoration.CardStart), To: paint(colors.Decoration.CardEnd), Angle: 130}))
			} else {
				posterAttrs = append(posterAttrs, s.Dynamic(func() s.Attr {
					if p.isFocused(id) {
						return s.Shadow(s.BoxShadow{Spread: 4, Color: paint(p.currentTheme().Colors.Focus.Ring)})
					}
					return s.Shadow(s.BoxShadow{})
				}))
			}
			poster := ui.Box().Style(posterAttrs...)
			poster.Children(func() {
				if directory {
					ui.Show(func() bool { return p.isFocused(id) }, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Top(-7), s.Right(-7), s.Bottom(-7), s.Left(-7), s.Radius(radius+7), s.BorderWidth(3), s.BorderColor(paint(colors.Focus.Ring)))
					})
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius), s.Overflow(s.Clip)).Children(func() {
					shade, fade := d.coverShade, float32(.55)
					if directory {
						fade = .8
					}
					coverImg := p.coverImage(item.CoverURL)
					ui.Show(func() bool { return coverImg() != nil }, func() {
						imgAttrs := []s.Attr{s.Width(s.Fill), s.Height(s.Fill)}
						if directory {
							imgAttrs = append(imgAttrs, s.Opacity(.8))
						}
						ui.Image(coverImg).Fit(ui.Cover).Style(imgAttrs...)
					}, func() {
						if directory {
							ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(p.Assets.Icon("folder")).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
							})
						} else {
							ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), ui.GradientFill(ui.LinearGradient{From: paint(colors.Decoration.CardStart), To: paint(colors.Decoration.CardEnd), Angle: 110})).Children(func() {
								ui.Icon(p.Assets.Icon("play")).Style(s.Width(50), s.Height(50), s.TextColor(paint(colors.Text.Muted)))
							})
						}
					})
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: shade}, {Color: s.Transparent, At: fade}},
					}))
					if query.Section == provider.AccountHistory {
						var progress float32
						if item.Finished {
							progress = 1
						} else if item.ProgressSeconds != nil && item.DurationSeconds != nil && *item.DurationSeconds > 0 {
							progress = min(1, float32(*item.ProgressSeconds)/float32(*item.DurationSeconds))
						}
						if progress > 0 {
							ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(3), s.Background(paint(colors.Playback.Track))).Children(func() {
								ui.Box().Style(s.Width(progress*width), s.Height(3), s.Background(paint(colors.Accent.Primary)))
							})
						}
					}
				})
				if directory {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Radius(radius), s.BorderWidth(1), s.BorderColor(paint(colors.Border.Subtle)))
					if item.Count != nil {
						ui.Text(strconv.Itoa(*item.Count)).Style(s.Position(s.Absolute), s.Right(22), s.Bottom(20), s.FontSize(26), s.TextColor(paint(colors.Playback.Foreground)))
					}
				}
				if quality != "" {
					ui.Text(quality).Style(s.Position(s.Absolute), s.Top(12), s.Left(12), s.Padding(4, 7), s.Radius(4), s.Background(d.badgeFill), s.BorderWidth(1), s.BorderColor(d.badgeBorder), s.TextColor(paint(colors.Playback.Foreground)), s.FontSize(11), s.LetterSpacing(1))
				}
				if !directory && item.DurationSeconds != nil {
					ui.Text(catalogDuration(*item.DurationSeconds)).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(14), s.FontSize(14), s.LetterSpacing(.7), s.TextColor(paint(colors.Playback.Foreground)))
				}
				if managing && item.RemovalID != "" {
					p.favoriteSelectionMark(selected)
				}
			})
			titleBottom := float32(10)
			if directory {
				titleBottom = 17
			}
			ui.Text(item.Title).Style(s.Width(s.Fill), s.SingleLine(true), s.Margin(margin, 0, titleBottom, 0), s.FontSize(title), s.FontWeight(s.Weight(
				weight)), s.LetterSpacing(spacing))
			p.favoriteCardMetadata(item, directory)
		})
	})
}

func (p *PageContext) favoriteCardMetadata(item provider.AccountRow, directory bool) {
	colors := p.Theme.Colors
	if directory {
		if label, icon := p.favoriteVisibility(item); label != "" {
			ink := paint(colors.Text.Muted)
			ui.Row().Style(s.Margin(0, 0, 0, 3), s.Gap(9), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon(icon)).Style(s.Width(17), s.Height(17), s.TextColor(ink))
				ui.Text(label).Style(s.FontSize(17), s.TextColor(ink))
			})
		}
		return
	}
	ink := paint(colors.Text.Secondary)
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
		if item.CreatorAvatarURL != "" && item.Subtitle != "" {
			ui.Box().Style(s.Width(17), s.Height(17), s.NoShrink(true), s.Radius(8.5), s.Overflow(s.Clip), s.Background(withAlpha(p.Theme.Colors.Text.Secondary, 0x40))).Children(func() {
				avatarImg := p.coverImage(item.CreatorAvatarURL)
				ui.Show(func() bool { return avatarImg() != nil }, func() {
					ui.Image(avatarImg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		}
		if item.Subtitle != "" {
			ui.Text(item.Subtitle).Style(s.Shrink(1), s.SingleLine(true), s.FontSize(15), s.TextColor(ink))
		}
		if item.Views != nil {
			if item.Subtitle != "" {
				ui.Text("\u00b7").Style(s.FontSize(15), s.TextColor(ink))
			}
			ui.Text(catalogViews(*item.Views, p.Assets.Text.Home)+p.Assets.Text.Home.Plays).Style(s.FontSize(15), s.TextColor(ink))
		}
	})
}
