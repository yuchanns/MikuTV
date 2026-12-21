package tvui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	searchInputFocus    app.FocusID = app.ContentAction
	searchInputEdit     app.FocusID = "search/input-edit"
	searchFilterFocus   app.FocusID = "search/filter"
	searchRetryFocus    app.FocusID = "search/retry"
	searchInputRegion               = "search/input"
	searchHistoryRegion             = "search/history"
	searchSuggestRegion             = "search/suggest"
	searchHotRegion                 = "search/hot"
	searchSortRegion                = "search/sort"
	searchKindsRegion               = "search/kinds"
	searchResultsRegion             = "search/results"
	searchStatusRegion              = "search/status"

	searchLeftPadding     float32 = 103
	searchRightPadding    float32 = 85
	searchLeftWidth       float32 = 450
	searchColumnGap       float32 = 68
	searchGridGap         float32 = 26
	searchCoverHeight     float32 = 205
	searchCardHeight      float32 = 280
	searchCreatorHeight   float32 = 228
	searchMaxHistoryChips         = 6
	searchHistoryPerRow           = 3
	searchMaxSuggestRows          = 5
	searchMaxHotRows              = 5
	searchQueryMaxLength          = 100
)

var defaultSearchKinds = [...]provider.SearchKind{
	provider.SearchAll,
	provider.SearchVideo,
	provider.SearchCreator,
	provider.SearchSeries,
	provider.SearchLive,
}

type searchViewState struct {
	editing     bool
	input       string
	filterDraft searchFilterDraft
	lastResult  app.FocusID
}

type searchPage struct{}

func syncSearch(v *View) {
	if v.Search != nil {
		v.Search.EnsureLoaded()
	}
}

func (v *View) backFromSearch() bool {
	if v.search.editing {
		v.search.editing = false
		v.moveFocus(searchInputFocus, app.Left, false)
		return true
	}
	if v.State.Area != app.ContentArea {
		return false
	}
	scroll := v.activeScroll
	scrolled := scroll != nil && scroll.Y() > 0
	if v.State.Focus == searchInputFocus && !scrolled {
		return false
	}
	if scroll != nil && scroll.Y() > 0 {
		scroll.ScrollTo(0, 0, homeReturnScroll)
	}
	v.moveFocus(searchInputFocus, app.Up, false)
	return true
}

func searchHistoryFocus(index int) app.FocusID {
	return app.FocusID("search/history/" + strconv.Itoa(index))
}

func searchSuggestFocus(index int) app.FocusID {
	return app.FocusID("search/suggest/" + strconv.Itoa(index))
}

func searchHotFocus(index int) app.FocusID {
	return app.FocusID("search/hot/" + strconv.Itoa(index))
}

func searchKindFocus(kind provider.SearchKind) app.FocusID {
	return app.FocusID("search/kind/" + string(kind))
}

func searchItemFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("search/item/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func searchCreatorFocus(id string) app.FocusID {
	return app.FocusID("search/creator/" + url.PathEscape(id))
}

func searchKindsList(entry app.Entry, snapshot app.SearchSnapshot) []provider.SearchKind {
	if len(snapshot.Kinds) != 0 {
		return snapshot.Kinds
	}
	kinds := make([]provider.SearchKind, 0, len(defaultSearchKinds))
	kinds = append(kinds, provider.SearchAll, provider.SearchVideo, provider.SearchCreator, provider.SearchSeries)
	if entry.Capabilities.Has(provider.BrowseLive) {
		kinds = append(kinds, provider.SearchLive)
	}
	return kinds
}

func searchKindSupportsFilters(kind provider.SearchKind) bool {
	return kind == "" || kind == provider.SearchAll || kind == provider.SearchVideo
}

func (p *PageContext) searchKindLabel(kind provider.SearchKind) string {
	text := p.Assets.Text.Search
	switch kind {
	case provider.SearchVideo:
		return p.sourceSearchVideoLabel()
	case provider.SearchCreator:
		return p.sourceSearchCreatorLabel()
	case provider.SearchSeries:
		return p.sourceSearchSeriesLabel()
	case provider.SearchLive:
		return text.KindLive
	default:
		return text.KindAll
	}
}

func (searchPage) Render(p *PageContext) {
	v := p.host
	state := &v.search
	editingSig := ui.NewMemo(func() bool {
		v.searchSig.Get()
		return state.editing
	})

	searchSnap := func() (entry app.Entry, current app.SearchSnapshot, activeKind provider.SearchKind, kinds []provider.SearchKind, history, suggestions, hot []string, hasFilters bool, ok bool) {
		entry, _ = p.State.Current()
		if !entry.Capabilities.Has(provider.SearchCatalog) || v.Search == nil {
			return entry, current, "", nil, nil, nil, nil, false, false
		}
		current = v.Search.Snapshot()
		if current.Phase == app.CatalogIdle {
			current.Phase = app.CatalogLoading
		}
		activeKind = current.Request.Kind
		if activeKind == "" {
			activeKind = provider.SearchAll
		}
		kinds = searchKindsList(entry, current)
		history = current.History[:min(len(current.History), searchMaxHistoryChips)]
		if current.Request.Query != "" && len(current.Suggestions) != 0 {
			suggestions = current.Suggestions[:min(len(current.Suggestions), searchMaxSuggestRows)]
		}
		if len(suggestions) == 0 && len(current.HotKeywords) != 0 {
			hot = current.HotKeywords[:min(len(current.HotKeywords), searchMaxHotRows)]
		}
		hasFilters = searchKindSupportsFilters(activeKind)
		return entry, current, activeKind, kinds, history, suggestions, hot, hasFilters, true
	}

	pageCtx := func() *PageContext {
		cp := *p
		cp.Theme = v.themeSig.Peek()
		cp.active = p.active && (p.scope == nil || v.activeScopeSig.Peek() == p.scope)
		return &cp
	}

	type searchPanelKey struct {
		searchRev uint64
		entryID   string
		theme     pageThemeKey
		localeRev uint64
	}
	searchKey := func() searchPanelKey {
		return searchPanelKey{
			searchRev: v.searchSig.Get(),
			entryID:   v.entrySig.Get(),
			theme:     p.pageTheme(),
			localeRev: v.localeSig.Get().rev,
		}
	}
	type searchUnavailableKey struct {
		entryID   string
		theme     pageThemeKey
		localeRev uint64
	}

	ui.Show(func() bool {
		v.entrySig.Get()
		v.entriesSig.Get()
		entry, _ := p.State.Current()
		return entry.Capabilities.Has(provider.SearchCatalog) && v.Search != nil
	}, func() {
		rightWidth := max(260, p.Width-searchLeftPadding-searchLeftWidth-searchColumnGap-searchRightPadding)
		cardWidth := max(120, (rightWidth-searchGridGap)/2)
		resultsTop := float32(homeHeaderHeight + 250 + 43 + 19 + 43 + 22)

		ui.Column().Key("search-page").Style(
			s.Width(s.Fill), s.Padding(0, 0, screenBottomInset, 0),
			s.Font(p.uiFont),
		).Lang(p.langTag).Children(func() {
			ui.Box().Style(s.Height(homeHeaderHeight))
			ui.Column().Key("search-title").Style(s.Width(s.Fill), s.Padding(48, searchRightPadding, 8, searchLeftPadding)).Children(func() {
				ui.Row().Style(s.Height(22), s.Gap(15), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(24), s.Height(1), s.Background(func() s.Color { return paint(p.currentTheme().Colors.Accent.Soft) }))
					ui.Text(func() string { return p.text().Search.Eyebrow }).Style(s.FontSize(16), s.FontWeight(500), s.LetterSpacing(3), s.TextColor(p.textSecondary))
				})
				ui.Text(func() string { return p.text().Search.Title }).Style(s.Margin(22, 0, 17, 0), s.FontSize(48), s.FontWeight(550), s.LetterSpacing(2))
				ui.Text(func() string {
					v.entrySig.Get()
					v.localeSig.Get()
					return p.sourceSearchHint()
				}).Style(s.FontSize(21), s.LineHeight(1.7), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Key("search-layout").Style(s.Width(s.Fill), s.Padding(32, searchRightPadding, 0, searchLeftPadding), s.Gap(searchColumnGap), s.Align(s.Start)).Children(func() {
				ui.Column().Key("search-left").Style(s.Width(searchLeftWidth), s.NoShrink(true)).Children(func() {
					p.searchBox(editingSig)
					ui.DynamicOn(searchKey, func(searchPanelKey) {
						_, current, activeKind, _, history, suggestions, hot, hasFilters, ok := searchSnap()
						if !ok {
							return
						}
						cp := pageCtx()
						cp.restoreSearchFocus(current, history, suggestions, hot, activeKind, hasFilters)
						cp.searchRegions(current, history, suggestions, hot, activeKind, hasFilters)
						text := cp.Assets.Text.Search
						if len(history) != 0 {
							cp.searchHistorySection(history)
						}
						if len(suggestions) != 0 {
							cp.searchKeywordList(text.Suggestions, suggestions, searchSuggestRegion, searchSuggestFocus)
						} else if len(hot) != 0 {
							cp.searchKeywordList(text.HotSearch, hot, searchHotRegion, searchHotFocus)
						}
					})
				})
				ui.Column().Key("search-side").Style(s.Width(rightWidth), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(searchKey, func(searchPanelKey) {
						_, current, activeKind, kinds, _, _, _, hasFilters, ok := searchSnap()
						if !ok {
							return
						}
						cp := pageCtx()
						rowHeight := searchCardHeight
						if activeKind == provider.SearchCreator {
							rowHeight = searchCreatorHeight
						}
						stride := rowHeight + searchGridGap
						count := current.ResultCount()
						loadingTail := current.Appending && current.Phase == app.CatalogLoading
						slots := count
						if loadingTail {
							slots = count + 2 - count%2
						}
						totalRows := (slots + 1) / 2
						cp.searchSideHeader(current, hasFilters)
						cp.searchKindTabs(kinds, activeKind)
						cp.searchResultsBody(current, activeKind, rightWidth, cardWidth, rowHeight, stride, resultsTop, totalRows, slots)
					})
				})
			})
		})
	}, func() {
		ui.DynamicOn(func() searchUnavailableKey {
			return searchUnavailableKey{
				entryID:   v.entrySig.Get(),
				theme:     p.pageTheme(),
				localeRev: v.localeSig.Get().rev,
			}
		}, func(searchUnavailableKey) {
			pageCtx().renderUnavailableContent()
		})
	})
}

func (p *PageContext) searchRegions(current app.SearchSnapshot, history, suggestions, hot []string, activeKind provider.SearchKind, hasFilters bool) {
	belowInput := focusDestination{}
	if len(history) != 0 {
		belowInput = focusDestination{Focus: searchHistoryFocus(0), Region: searchHistoryRegion}
	} else if len(suggestions) != 0 {
		belowInput = focusDestination{Focus: searchSuggestFocus(0), Region: searchSuggestRegion}
	} else if len(hot) != 0 {
		belowInput = focusDestination{Focus: searchHotFocus(0), Region: searchHotRegion}
	}
	rightFromLeft := focusDestination{Focus: searchKindFocus(activeKind), Region: searchKindsRegion}
	if current.ResultCount() > 0 {
		if hasFilters {
			rightFromLeft = focusDestination{Focus: searchKindFocus(activeKind), Region: searchKindsRegion}
		}
	}
	p.region(searchInputRegion, focusEdges{
		app.Right: rightFromLeft,
		app.Down:  belowInput,
	})
	belowHistory := focusDestination{}
	if len(suggestions) != 0 {
		belowHistory = focusDestination{Focus: searchSuggestFocus(0), Region: searchSuggestRegion}
	} else if len(hot) != 0 {
		belowHistory = focusDestination{Focus: searchHotFocus(0), Region: searchHotRegion}
	}
	p.region(searchHistoryRegion, focusEdges{
		app.Up:    {Focus: searchInputFocus},
		app.Right: {Focus: searchKindFocus(activeKind), Region: searchKindsRegion},
		app.Down:  belowHistory,
	})
	aboveList := focusDestination{Focus: searchInputFocus}
	if len(history) != 0 {
		aboveList = focusDestination{Focus: searchHistoryFocus(len(history) - 1), Region: searchHistoryRegion}
	}
	rightFromList := focusDestination{Region: searchResultsRegion}
	if current.ResultCount() == 0 {
		rightFromList = focusDestination{Focus: searchKindFocus(activeKind), Region: searchKindsRegion}
	}
	p.region(searchSuggestRegion, focusEdges{
		app.Up:    aboveList,
		app.Right: rightFromList,
	})
	p.region(searchHotRegion, focusEdges{
		app.Up:    aboveList,
		app.Right: rightFromList,
	})
	p.region(searchSortRegion, focusEdges{
		app.Left: {Focus: searchInputFocus},
		app.Down: {Focus: searchKindFocus(activeKind), Region: searchKindsRegion},
	})
	kindsEdges := focusEdges{
		app.Left: {Focus: searchInputFocus},
	}
	if hasFilters {
		kindsEdges[app.Up] = focusDestination{Focus: searchFilterFocus}
	}
	if current.ResultCount() > 0 {
		kindsEdges[app.Down] = focusDestination{Region: searchResultsRegion}
	} else {
		kindsEdges[app.Down] = focusDestination{Region: searchStatusRegion}
	}
	p.region(searchKindsRegion, kindsEdges)
	leftFromResults := focusDestination{Focus: searchInputFocus}
	if len(suggestions) != 0 {
		leftFromResults = focusDestination{Focus: searchSuggestFocus(0), Region: searchSuggestRegion}
	} else if len(hot) != 0 {
		leftFromResults = focusDestination{Focus: searchHotFocus(0), Region: searchHotRegion}
	} else if len(history) != 0 {
		leftFromResults = focusDestination{Focus: searchHistoryFocus(0), Region: searchHistoryRegion}
	}
	p.region(searchResultsRegion, focusEdges{
		app.Left: leftFromResults,
		app.Up:   {Focus: searchKindFocus(activeKind), Region: searchKindsRegion},
		app.Down: {Region: searchStatusRegion},
	})
	upFromStatus := focusDestination{Focus: searchKindFocus(activeKind), Region: searchKindsRegion}
	if current.ResultCount() > 0 {
		upFromStatus = focusDestination{Region: searchResultsRegion}
	}
	p.region(searchStatusRegion, focusEdges{
		app.Left: {Focus: searchInputFocus},
		app.Up:   upFromStatus,
	})
}

func (p *PageContext) restoreSearchFocus(current app.SearchSnapshot, history, suggestions, hot []string, activeKind provider.SearchKind, hasFilters bool) {
	if !p.active || p.host.search.editing {
		return
	}
	focus := p.State.Focus
	switch {
	case focus == searchFilterFocus && !hasFilters:
		p.State.Focus = searchKindFocus(activeKind)
	case focus == searchRetryFocus && current.Phase != app.CatalogFailed && current.Phase != app.CatalogCanceled:
		p.State.Focus = searchInputFocus
	case strings.HasPrefix(string(focus), "search/history/"):
		if idx, err := strconv.Atoi(strings.TrimPrefix(string(focus), "search/history/")); err != nil || idx < 0 || idx >= len(history) {
			p.State.Focus = searchInputFocus
		}
	case strings.HasPrefix(string(focus), "search/suggest/"):
		if idx, err := strconv.Atoi(strings.TrimPrefix(string(focus), "search/suggest/")); err != nil || idx < 0 || idx >= len(suggestions) {
			p.State.Focus = searchInputFocus
		}
	case strings.HasPrefix(string(focus), "search/hot/"):
		if idx, err := strconv.Atoi(strings.TrimPrefix(string(focus), "search/hot/")); err != nil || idx < 0 || idx >= len(hot) {
			p.State.Focus = searchInputFocus
		}
	case strings.HasPrefix(string(focus), "search/item/"):
		found := false
		if activeKind != provider.SearchCreator {
			for _, item := range current.Page.Items {
				if searchItemFocus(item.Ref) == focus {
					found = true
					p.host.search.lastResult = focus
					break
				}
			}
		}
		if !found {
			p.State.Focus = searchKindFocus(activeKind)
		}
	case strings.HasPrefix(string(focus), "search/creator/"):
		found := false
		if activeKind == provider.SearchCreator {
			for _, creator := range current.Page.Creators {
				if searchCreatorFocus(creator.Creator.ID) == focus {
					found = true
					p.host.search.lastResult = focus
					break
				}
			}
		}
		if !found {
			p.State.Focus = searchKindFocus(activeKind)
		}
	}
}

func (p *PageContext) searchBox(editingSig *ui.Memo[bool]) {
	v := p.host
	state := &v.search
	ui.Show(editingSig.Get, func() {
		inputSig := ui.NewSignal(state.input)
		ui.Row().Key("search-box-edit").Style(
			s.Width(searchLeftWidth), s.Height(72), s.Padding(0, 20), s.Gap(15), s.Align(s.Center), s.Radius(14),
			s.Background(p.surfaceInput), s.BorderWidth(1), s.BorderColor(s.Palette.Focus),
			s.Dynamic(func() s.Attr {
				return s.Shadow(s.BoxShadow{Spread: 3, Color: paint(p.currentTheme().Colors.Focus.Ring)})
			}),
		).Children(func() {
			ui.Icon(p.Assets.Icon("search")).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted))
			field := ui.TextInput(inputSig).
				Placeholder(p.sourceSearchPlaceholder()).
				MaxLength(searchQueryMaxLength).ReturnKey(ui.ReturnSearch).
				OnChange(func() {
					state.input = inputSig.Peek()
					if v.Search != nil {
						v.Search.Suggest(state.input)
					}
				}).
				OnTextKey(func(key ui.TextKey) bool {
					switch key.Key {
					case ui.KeyEnter:
						query := key.Text()
						p.dispatch(func() {
							state.editing = false
							state.input = strings.TrimSpace(query)
							v.moveFocus(searchInputFocus, app.Left, false)
							if v.Search != nil {
								v.Search.Submit(query)
							}
						})
						return true
					case ui.KeyEscape:
						p.dispatch(func() {
							state.editing = false
							v.moveFocus(searchInputFocus, app.Left, false)
						})
						return true
					default:
						return false
					}
				})
			el := field.Key("search-input").Style(
				s.Grow(1), s.MinWidth(0), s.Height(50), s.Padding(0, 0),
				s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.FontSize(27),
				s.TextColor(s.Palette.Text), s.PlaceholderColor(s.Palette.TextMuted),
			).Label(p.sourceSearchPlaceholder()).FocusRing(false)
			if p.active {
				el.AutoFocus()
			}
			p.bindTextInput(el, searchInputEdit, searchInputRegion)
		})
	}, func() {
		displayText := func() (string, bool) {
			v.searchSig.Get()
			v.entrySig.Get()
			v.localeSig.Get()
			if v.Search != nil {
				if q := v.Search.Snapshot().Request.Query; q != "" {
					return q, true
				}
			}
			return p.sourceSearchPlaceholder(), false
		}
		inkFn := func() s.Color {
			_, hasQuery := displayText()
			if hasQuery {
				return paint(p.currentTheme().Colors.Text.Primary)
			}
			return paint(p.currentTheme().Colors.Text.Muted)
		}
		button := ui.Button("").Key(string(searchInputFocus)).Label(func() string {
			text, _ := displayText()
			return text
		}).
			Style(
				s.Width(searchLeftWidth), s.Height(72), s.Padding(0, 20), s.Radius(14),
				s.Background(func() s.Color { return p.colors().subtleFill }), s.BorderWidth(1), s.TextColor(inkFn),
				s.Dynamic(func() s.Attr {
					if p.isFocused(searchInputFocus) {
						ring := paint(p.currentTheme().Colors.Focus.Ring)
						return s.Of(s.BorderColor(ring), s.Shadow(s.BoxShadow{Spread: 3, Color: ring}))
					}
					return s.BorderColor(p.colors().strongBorder)
				}),
			).
			OnClick(func() {
				p.dispatch(func() {
					var query string
					if v.Search != nil {
						query = v.Search.Snapshot().Request.Query
					}
					state.input = query
					state.editing = true
					p.State.Focus = searchInputEdit
				})
			})
		p.bind(button, searchInputFocus, searchInputRegion)
		button.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(15), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("search")).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string {
					text, _ := displayText()
					return text
				}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(27), s.TextColor(inkFn))
			})
		})
	})
}

func (p *PageContext) searchHistorySection(history []string) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text.Search
	ui.Column().Key("search-history").Style(s.Width(s.Fill), s.Margin(23, 0, 0, 0)).Children(func() {
		ui.Text(text.History).Style(s.FontSize(16), s.TextColor(paint(colors.Text.Muted)), s.Margin(0, 0, 15, 0))
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for row := 0; row < len(history); row += searchHistoryPerRow {
				end := min(row+searchHistoryPerRow, len(history))
				ui.Row().Key(row).Style(s.Gap(10)).Children(func() {
					for i := row; i < end; i++ {
						term := history[i]
						id := searchHistoryFocus(i)
						chip := ui.Button("").Key(string(id)).Label(term).
							Style(
								s.Height(42), s.MaxWidth(143), s.Padding(0, 17), s.Radius(21),
								s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Dynamic(func() s.Attr {
									if p.isFocused(id) {
										return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)), s.BorderColor(s.Transparent))
									}
									return s.Of(s.Background(d.subtleFill), s.TextColor(paint(colors.Text.Secondary)), s.BorderColor(paint(colors.Border.Subtle)))
								}),
								ui.Animate(&focusColorTransition),
							).
							OnClick(func() {
								p.dispatch(func() {
									p.host.Search.Submit(term)
								})
							})
						p.bind(chip, id, searchHistoryRegion)
						chip.Children(func() {
							ui.Text(term).Style(s.SingleLine(true), s.FontSize(17))
						})
					}
				})
			}
		})
	})
}

func (p *PageContext) searchKeywordList(heading string, keywords []string, region string, idOf func(int) app.FocusID) {
	colors := p.Theme.Colors
	ui.Column().Key(region).Style(s.Width(s.Fill), s.Margin(31, 0, 0, 0)).Children(func() {
		ui.Text(heading).Style(s.FontSize(16), s.TextColor(paint(colors.Text.Muted)), s.Margin(0, 0, 10, 0))
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for i, term := range keywords {
				term := term
				id := idOf(i)
				row := ui.Button("").Key(string(id)).Label(term).
					Style(
						s.Width(s.Fill), s.Height(52), s.Padding(0, 12), s.Radius(8),
						s.BorderWidth(0), s.BorderColor(s.Transparent),
						s.Dynamic(func() s.Attr {
							if p.isFocused(id) {
								return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)))
							}
							return s.Of(s.Background(s.Transparent), s.TextColor(paint(colors.Text.Secondary)))
						}),
						ui.Animate(&focusColorTransition),
					).
					OnClick(func() {
						p.dispatch(func() {
							p.host.Search.Submit(term)
						})
					})
				p.bind(row, id, region)
				row.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(13), s.Align(s.Center)).Children(func() {
						ui.Icon(p.Assets.Icon("search")).Style(s.Width(18), s.Height(18))
						ui.Text(term).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(21))
					})
				})
			}
		})
	})
}

func (p *PageContext) searchSideHeader(current app.SearchSnapshot, hasFilters bool) {
	text, colors, d := p.Assets.Text.Search, p.Theme.Colors, p.uiColors()
	heading := text.PopularHeading
	if current.Request.Query != "" {
		heading = fmt.Sprintf(text.ResultsHeading, current.DisplayTotal())
	}
	ui.Row().Key("search-title-line").Style(s.Width(s.Fill), s.Height(43), s.Margin(0, 0, 19, 0), s.Align(s.Center)).Children(func() {
		ui.Text(heading).Style(s.FontSize(25), s.FontWeight(500), s.SingleLine(true)).Role(ui.RoleHeading).Level(2)
		ui.Spacer().Style(s.Grow(1))
		if hasFilters {
			label := p.searchSortLabel(current.Request.Sort)
			if current.Request.Duration != "" && current.Request.Duration != provider.SearchDurationAll {
				label += " \u00b7 " + p.searchDurationLabel(current.Request.Duration)
			}
			btn := ui.Button(label).Key(string(searchFilterFocus)).Label(label).
				Style(
					s.Height(43), s.Padding(0, 17), s.Radius(22), s.FontSize(17),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if p.isFocused(searchFilterFocus) {
							return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)), s.BorderColor(s.Transparent))
						}
						return s.Of(s.Background(d.subtleFill), s.TextColor(paint(colors.Text.Secondary)), s.BorderColor(paint(colors.Border.Subtle)))
					}),
					ui.Animate(&focusColorTransition),
				).
				OnClick(func() { p.dispatch(p.openSearchFilters) })
			p.bind(btn, searchFilterFocus, searchSortRegion)
		}
	})
}

func (p *PageContext) searchKindTabs(kinds []provider.SearchKind, active provider.SearchKind) {
	colors, d := p.Theme.Colors, p.uiColors()
	ui.Row().Key("search-kinds").Style(s.Width(s.Fill), s.Height(43), s.Margin(0, 0, 22, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
		for _, kind := range kinds {
			kind := kind
			id := searchKindFocus(kind)
			label := p.searchKindLabel(kind)
			selected := kind == active
			chip := ui.Button(label).Key(string(id)).Label(label).Role(ui.RoleTab).AccessSelected(selected).
				Style(
					s.Height(43), s.Padding(0, 17), s.Radius(22), s.FontSize(17),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						focused := p.isFocused(id)
						focusInRow := strings.HasPrefix(string(p.paintFocus()), "search/kind/")
						bg, fg, bd := d.subtleFill, paint(colors.Text.Secondary), paint(colors.Border.Subtle)
						if selected {
							if focusInRow && !focused {
								bg, fg, bd = paint(colors.Selected.Background), paint(colors.Selected.Foreground), s.Transparent
							} else {
								bg, fg, bd = withAlpha(colors.Focus.Background, 0xee), paint(colors.Focus.Foreground), s.Transparent
							}
						}
						if focused {
							bg, fg, bd = paint(colors.Focus.Background), paint(colors.Focus.Foreground), s.Transparent
						}
						return s.Of(s.Background(bg), s.TextColor(fg), s.BorderColor(bd))
					}),
					ui.Animate(&focusColorTransition),
				).
				OnClick(func() {
					p.dispatch(func() {
						p.host.Search.SelectKind(kind)
					})
				})
			p.bind(chip, id, searchKindsRegion)
		}
	})
}

func (p *PageContext) searchResultsBody(current app.SearchSnapshot, activeKind provider.SearchKind, rightWidth, cardWidth, rowHeight, stride, resultsTop float32, totalRows, slots int) {
	text, colors := p.Assets.Text, p.Theme.Colors
	count := current.ResultCount()
	if count == 0 {
		switch current.Phase {
		case app.CatalogIdle, app.CatalogLoading:
			ui.Column().Key("search-loading").Style(s.Width(s.Fill), s.Padding(90, 20, 40, 20), s.Align(s.Center), s.Gap(20)).Children(func() {
				ui.Text(text.LoadingTitle).Style(s.FontSize(25), s.TextColor(paint(colors.Text.Secondary)))
			})
		case app.CatalogFailed:
			note := p.requestError(current.Error)
			ui.Column().Key("search-failed").Style(s.Width(s.Fill), s.Padding(90, 20, 40, 20), s.Align(s.Center), s.Gap(18)).Children(func() {
				ui.Text(text.FailedTitle).Style(s.FontSize(25), s.TextColor(paint(colors.Text.Secondary)))
				if note != "" {
					ui.Text(note).Style(s.FontSize(19), s.TextColor(paint(colors.Text.Muted)))
				}
				p.button(text.Retry, searchRetryFocus, searchStatusRegion, p.host.Search.Retry).Style(s.AlignSelf(s.Center))
			})
		case app.CatalogCanceled:
			ui.Column().Key("search-canceled").Style(s.Width(s.Fill), s.Padding(90, 20, 40, 20), s.Align(s.Center), s.Gap(18)).Children(func() {
				ui.Text(text.CanceledTitle).Style(s.FontSize(25), s.TextColor(paint(colors.Text.Secondary)))
				p.button(text.Retry, searchRetryFocus, searchStatusRegion, p.host.Search.Retry).Style(s.AlignSelf(s.Center))
			})
		default:
			ui.Column().Key("search-empty").Style(s.Width(s.Fill), s.Padding(90, 20, 40, 20), s.Align(s.Center), s.Gap(14)).Children(func() {
				ui.Icon(p.Assets.Icon("library")).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Text.Muted)))
				ui.Text(text.Search.NoResults).Style(s.Margin(16, 0, 0, 0), s.FontSize(25), s.TextColor(paint(colors.Text.Secondary)))
				ui.Text(text.Search.NoResultsHint).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Muted)))
			})
		}
		return
	}

	gridHeight := max(0, float32(totalRows)*stride-searchGridGap)
	paging := current.CanLoadMore() || (current.Appending && current.Phase == app.CatalogLoading)
	appendFailed := current.Appending && (current.Phase == app.CatalogFailed || current.Phase == app.CatalogCanceled)
	lastRow := (count - 1) / 2
	scroll := p.scroll()

	type searchWindowKey struct {
		firstRow   int
		endRow     int
		focusedRow int
	}
	windowMemo := ui.NewMemo(func() searchWindowKey {
		scrollY := scroll.Y()
		firstRow, endRow := visibleItemRange(scrollY-resultsTop, p.Height, stride, totalRows, 1)
		focusedRow := p.searchFocusedRowFor(p.host.focusSig.Get(), current, activeKind)
		return searchWindowKey{firstRow: firstRow, endRow: endRow, focusedRow: focusedRow}
	})

	ui.Watch(windowMemo.Get, func(k searchWindowKey, _ searchWindowKey) {
		p.prepareSearchArtwork(current, activeKind, k.firstRow, k.endRow, k.focusedRow)
		if p.active && current.CanLoadMore() && count > 0 && k.endRow >= totalRows {
			p.host.Search.LoadMore()
		}
	})

	ui.Box().Key("search-grid").Style(s.Width(rightWidth), s.Height(gridHeight)).Children(func() {
		virtualFor(func() []int {
			k := windowMemo.Get()
			return virtualWindowIndices(k.firstRow, k.endRow, k.focusedRow, 0, totalRows)
		}, func(row int) {
			start := row * 2
			end := min(start+2, slots)
			atTail := row == lastRow
			ui.Row().Key("search-row/"+strconv.Itoa(row)).Style(s.Position(s.Absolute), s.Left(0), s.Top(float32(row)*stride), s.Width(rightWidth), s.Height(rowHeight), s.Gap(searchGridGap)).Children(func() {
				for index := start; index < end; index++ {
					var dir func(app.Direction) bool
					if atTail && (paging || appendFailed) {
						dir = func(key app.Direction) bool {
							if key != app.Down {
								return false
							}
							if paging {
								p.host.Search.LoadMore()
								return true
							}
							p.host.moveFocus(searchRetryFocus, app.Down, true)
							return true
						}
					}
					if index >= count {
						p.catalogSkeleton(catalogCardSize{width: cardWidth, height: rowHeight, cover: min(searchCoverHeight, rowHeight-60)})
						continue
					}
					if activeKind == provider.SearchCreator {
						p.searchCreatorCard(current.Page.Creators[index], cardWidth, dir)
					} else {
						p.searchMediaCard(current.Page.Items[index], current.Page.Items, index, cardWidth, dir)
					}
				}
			})
		})
	})

	if appendFailed {
		ui.Row().Key("search-append-failed").Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.Gap(18), s.Align(s.Center)).Children(func() {
			p.button(text.Retry, searchRetryFocus, searchStatusRegion, p.host.Search.Retry)
			label := text.Search.MoreFailed
			if current.Error == provider.RateLimited {
				label = text.Home.RateLimited
			}
			ui.Text(label).Style(s.FontSize(19), s.TextColor(paint(colors.Status.Error.Foreground)))
		})
	}
}

func (p *PageContext) searchMediaCard(item provider.MediaItem, list []provider.MediaItem, index int, width float32, direction func(app.Direction) bool) {
	id := searchItemFocus(item.Ref)
	size := catalogCardSize{width: width, height: searchCardHeight, cover: searchCoverHeight, title: 21}
	if (item.Ref.Kind == provider.Video || item.Ref.Kind == provider.Series || item.Ref.Kind == provider.Course) && p.canOpenVideoDetail(item.Ref) {
		p.catalogCardInList(id, searchResultsRegion, item, list, index, size, direction)
		return
	}
	colors, d := p.Theme.Colors, p.uiColors()
	card := ui.Button("").Key(string(id)).Style(s.Width(size.width), s.Height(size.height), s.NoShrink(true), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).Label(item.Title).
		OnClick(func() {
			p.dispatch(func() {
				if item.Ref.Kind == provider.Live && p.canPlay(item.Ref) {
					p.openLivePlayback(item, false)
					return
				}
				p.host.setNotice(p.Assets.Text.Search.DetailPending)
			})
		})
	p.bindDirection(card, id, searchResultsRegion, direction)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			cover := ui.Box().Key("card-cover").Style(s.Width(s.Fill), s.Height(size.cover), s.Radius(13), s.Overflow(s.Clip), s.Background(d.coverFill))
			cover.Children(func() {
				coverImg := p.coverImage(item.CoverURL)
				ui.Show(func() bool { return coverImg() != nil }, func() {
					zoom := ui.AnimateTo(func() float32 {
						if p.isFocused(id) {
							return 1.035
						}
						return 1
					}, ui.Animation{Duration: focusDuration})
					ui.Image(coverImg).Fit(ui.Cover).Key("card-photo").Style(
						s.Width(s.Fill), s.Height(s.Fill),
						s.Scale(zoom.Get),
					)
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: s.Transparent, At: 0.55}},
					}))
				})
				if item.Quality != "" {
					badgeBg, badgeFg := d.badgeFill, paint(colors.Playback.Foreground)
					if item.Ref.Kind == provider.Live {
						badgeBg, badgeFg = paint(colors.Accent.Primary), paint(colors.Accent.Foreground)
					}
					ui.Text(item.Quality).Style(s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(1), s.Padding(3, 7), s.FontSize(11), s.LetterSpacing(1), s.Radius(4), s.BorderWidth(1), s.BorderColor(d.badgeBorder), s.Background(badgeBg), s.TextColor(badgeFg))
				}
				if item.DurationSeconds != nil {
					ui.Text(catalogDuration(*item.DurationSeconds)).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(12), s.ZIndex(1), s.FontSize(14), s.LetterSpacing(0.7), s.TextColor(paint(colors.Playback.Foreground)))
				}
				ui.Box().Key("card-focus").Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1), s.Radius(13),
					s.BorderWidth(4),
					ui.Animate(&focusColorTransition),
					s.BorderColor(func() s.Color {
						th := p.currentTheme()
						if p.isFocused(id) {
							return paint(th.Colors.Focus.Ring)
						}
						return s.Transparent
					}),
				)
			})
			ui.Text(item.Title).Style(s.Width(s.Fill), s.Margin(16, 0, 9, 0), s.FontSize(size.title), s.FontWeight(500), s.LetterSpacing(0.3), s.SingleLine(true))
			if item.Creator != nil || item.Views != nil {
				p.catalogCardMetadata(item, size.width)
			} else if item.Subtitle != "" {
				ui.Text(item.Subtitle).Style(s.Width(s.Fill), s.SingleLine(true), s.FontSize(15), s.TextColor(paint(colors.Text.Secondary)))
			}
		})
	})
}

func (p *PageContext) searchCreatorCard(item provider.SearchCreatorItem, width float32, direction func(app.Direction) bool) {
	colors, d, text := p.Theme.Colors, p.uiColors(), p.Assets.Text
	id := searchCreatorFocus(item.Creator.ID)
	card := ui.Button("").Key(string(id)).Label(item.Creator.Name).
		Style(
			s.Width(width), s.Height(searchCreatorHeight), s.NoShrink(true), s.Padding(24, 24), s.Radius(20),
			s.BorderWidth(1), s.BorderColor(paint(colors.Border.Subtle)),
			s.Background(func() s.Color {
				if p.isFocused(id) {
					return d.subtleHoverFill
				}
				return d.subtleFill
			}),
		).
		OnClick(func() {
			p.dispatch(func() {
				if p.canOpenCreator(&item.Creator) {
					p.openCreator(item.Creator)
					return
				}
				p.host.setNotice(text.Search.DetailPending)
			})
		})
	p.bindDirection(card, id, searchResultsRegion, direction)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
			avatar := ui.Box().Style(
				s.Width(95), s.Height(95), s.Radius(47.5), s.Background(paint(colors.Surface.Raised)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					th := p.currentTheme()
					if p.isFocused(id) {
						return s.Shadow(s.BoxShadow{Spread: 3, Color: paint(th.Colors.Focus.Ring)})
					}
					return s.Attr{}
				}),
			)
			avatar.Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(47.5), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					avatarImg := p.coverImage(item.Creator.AvatarURL)
					ui.Show(func() bool { return avatarImg() != nil }, func() {
						ui.Image(avatarImg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					}, func() {
						initial := "?"
						if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(item.Creator.Name)); r != utf8.RuneError {
							initial = string(r)
						}
						ui.Text(initial).Style(s.FontSize(34), s.FontWeight(500), s.TextColor(paint(colors.Text.Primary)))
					})
				})
			})
			ui.Text(item.Creator.Name).Style(s.MaxWidth(width-48), s.SingleLine(true), s.FontSize(22), s.FontWeight(500), s.TextColor(paint(colors.Text.Primary)))
			meta := p.searchCreatorMeta(item)
			ui.Text(meta).Style(s.MaxWidth(width-48), s.SingleLine(true), s.FontSize(16), s.TextColor(paint(colors.Text.Secondary)))
		})
	})
}

func (p *PageContext) searchCreatorMeta(item provider.SearchCreatorItem) string {
	text := p.Assets.Text
	var parts []string
	if item.Followers != nil {
		parts = append(parts, catalogViews(*item.Followers, text.Home)+text.Search.Followers)
	}
	if item.Videos != nil {
		parts = append(parts, p.sourceSearchItemCount(*item.Videos))
	}
	if len(parts) != 0 {
		return strings.Join(parts, " \u00b7 ")
	}
	if item.Description != "" {
		return item.Description
	}
	return text.Search.CreatorVideos
}

func (p *PageContext) searchFocusedRowFor(focus app.FocusID, current app.SearchSnapshot, activeKind provider.SearchKind) int {
	if activeKind == provider.SearchCreator {
		for index, creator := range current.Page.Creators {
			if searchCreatorFocus(creator.Creator.ID) == focus {
				return index / 2
			}
		}
		return -1
	}
	for index, item := range current.Page.Items {
		if searchItemFocus(item.Ref) == focus {
			return index / 2
		}
	}
	return -1
}

func (p *PageContext) prepareSearchArtwork(current app.SearchSnapshot, activeKind provider.SearchKind, firstRow, endRow, focusedRow int) {
	if p.host.Catalog == nil {
		return
	}
	locations := make([]string, 0, 24)
	seen := make(map[string]struct{}, 24)
	add := func(location string) {
		if location == "" {
			return
		}
		if _, ok := seen[location]; !ok {
			seen[location] = struct{}{}
			locations = append(locations, location)
		}
	}
	addRow := func(row int, avatars bool) {
		start := row * 2
		if activeKind == provider.SearchCreator {
			if !avatars {
				for i := start; i < min(start+2, len(current.Page.Creators)); i++ {
					add(current.Page.Creators[i].Creator.AvatarURL)
				}
			}
			return
		}
		for i := start; i < min(start+2, len(current.Page.Items)); i++ {
			item := current.Page.Items[i]
			if !avatars {
				add(item.CoverURL)
			} else if item.Creator != nil {
				add(item.Creator.AvatarURL)
			}
		}
	}
	for row := firstRow; row < endRow; row++ {
		addRow(row, false)
	}
	if focusedRow >= 0 && (focusedRow < firstRow || focusedRow >= endRow) {
		addRow(focusedRow, false)
	}
	for row := firstRow; row < endRow; row++ {
		addRow(row, true)
	}
	if focusedRow >= 0 && (focusedRow < firstRow || focusedRow >= endRow) {
		addRow(focusedRow, true)
	}
	p.host.Catalog.PrepareArtwork(locations)
	p.pruneCatalogBitmaps()
}
