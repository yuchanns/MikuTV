package tvui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	homeShelfLimit = 12
	homeGridRight  = 83
)

type catalogWindow struct {
	first, end int
	slots      int
	focused    int
}

type catalogCardSize struct {
	width, height, cover, title float32
}

var homeShelfCardSize = catalogCardSize{width: homeShelfCoverWidth, height: homeCardHeight, cover: homeCoverHeight, title: 21}

var cardZoomTransition = ui.Transition{
	Animation: ui.Animation{Duration: focusDuration},
	Pose:      true,
}

var relatedCardShadowTransition = ui.Transition{
	Animation: ui.Animation{Duration: 300 * time.Millisecond},
	Shadow:    true,
}

func (p *PageContext) catalogViewport(loadingTail bool, scrollY float32, focus app.FocusID) []catalogWindow {
	layout := &p.host.home.layout
	windows := make([]catalogWindow, len(layout.sections))
	focused, hasFocus := layout.byFocus[focus]
	for index, section := range layout.sections {
		grid := section.grid
		total := grid.slots(len(section.cards), loadingTail && index == len(layout.sections)-1)
		first, end := section.visibleRows(scrollY, p.Height, total, 1)
		window := catalogWindow{first: first, end: end, slots: total, focused: -1}
		if hasFocus && focused.section == index && focused.item >= grid.podium {
			window.focused = (focused.item - grid.podium) / grid.columns
		}
		windows[index] = window
	}
	return windows
}

type catalogGridWindowKey struct {
	first, end  int
	extraRow    int
	showHeading bool
}

func (p *PageContext) catalogGrid(section catalogSection, sectionIdx int, loadingTail, last, refresh bool, current app.CatalogSnapshot) {
	grid := section.grid
	total := grid.slots(len(section.cards), loadingTail && last)
	totalRows := section.grid.rows(total)
	scroll := p.scroll()

	windowMemo := ui.NewMemo(func() catalogGridWindowKey {
		y := scroll.Y()
		focus := p.host.focusSig.Get()
		first, end := section.visibleRows(y, p.Height, total, 1)
		extraRow := -1
		if pos, ok := p.host.home.layout.byFocus[focus]; ok && pos.section == sectionIdx && pos.item >= grid.podium {
			extraRow = (pos.item - grid.podium) / grid.columns
		}
		showHeading := p.host.home.tab == "" && ((first < end && first == 0) || (refresh && focus == homeRefresh))
		return catalogGridWindowKey{first: first, end: end, extraRow: extraRow, showHeading: showHeading}
	})

	ui.Box().Key("catalog-grid/"+section.group.ID).Style(s.Width(s.Fill), s.Height(section.height(total))).Children(func() {
		if section.grid.podium != 0 {
			p.catalogPodium(section)
		}
		ui.Show(func() bool { return windowMemo.Get().showHeading }, func() {
			p.catalogGridHeading(section.group.Title, refresh, current)
		})
		win := catalogWindow{slots: total}
		virtualFor(func() []int {
			w := windowMemo.Get()
			return virtualWindowIndices(w.first, w.end, w.extraRow, 1, totalRows)
		}, func(row int) {
			p.catalogGridRow(section, win, row, last, refresh, current)
		})
	})
}

func (p *PageContext) catalogGridRow(section catalogSection, window catalogWindow, row int, last, refresh bool, current app.CatalogSnapshot) {
	grid := section.grid
	start := grid.firstItem(row)
	top := grid.heading + float32(row)*grid.stride()
	atTail := last && row == grid.rows(len(section.cards))-1
	paging := current.CanLoadMore() || (current.Appending && current.Phase == app.CatalogLoading)
	failed := catalogAppendFailed(current)
	goDown := atTail && (paging || failed || p.catalogHasEndRefresh(current))
	size := catalogCardSize{width: grid.width(p.Width), height: grid.height, cover: grid.cover, title: 21}
	end := min(start+grid.columns, window.slots)
	scrollsAcross := grid.cardWidth != 0
	draw := func() {
		for index := start; index < end; index++ {
			if index >= len(section.cards) {
				p.catalogSkeleton(size)
				continue
			}
			var direction func(app.Direction) bool
			goUp := refresh && row == 0 && index == min(len(section.cards), grid.columns)-1
			if scrollsAcross || goUp || goDown {
				idx := index
				direction = func(key app.Direction) bool {
					if scrollsAcross {
						switch key {
						case app.Left:
							if idx > start {
								p.host.moveFocus(section.cards[idx-1], key, true)
								return true
							}
							if p.left.Focus != "" {
								p.host.moveFocus(p.left.Focus, key, true)
								return true
							}
						case app.Right:
							if idx+1 < min(end, len(section.cards)) {
								p.host.moveFocus(section.cards[idx+1], key, true)
							}
							return true
						}
					}
					if key == app.Up && goUp {
						p.host.moveFocus(homeRefresh, app.Up, true)
						return true
					}
					if key != app.Down || !goDown {
						return false
					}
					scroll := p.scroll()
					switch {
					case paging:
						p.host.Catalog.LoadMore()
						if (len(section.cards)-grid.podium)%grid.columns == 0 {
							loadingEnd := section.top + section.height(grid.slots(len(section.cards), true))
							scroll.ScrollTo(scroll.X(), max(scroll.Y(), loadingEnd-p.Height), focusScroll)
						}
					case failed:
						p.host.moveFocus(homeRetry, app.Down, true)
					default:
						p.host.moveFocus(homeEnd, app.Down, true)
					}
					return true
				}
			}
			if grid.podium != 0 {
				p.catalogRankingRow(section.cards[index], section.group.Items[index], section.group.Items, index, index+1, size.width, direction)
				continue
			}
			p.catalogCardInList(section.cards[index], homeCards, section.group.Items[index], section.group.Items, index, size, direction)
		}
	}
	key := "catalog-row/" + strconv.Itoa(row)
	if scrollsAcross {
		width := float32(end-start)*size.width + float32(max(0, end-start-1))*grid.gap
		scrollKey := section.group.ID + "/" + key
		home := &p.host.home
		if home.rowScrolls == nil {
			home.rowScrolls = make(map[string]*ui.ScrollState)
		}
		scroll := home.rowScrolls[scrollKey]
		if scroll == nil {
			scroll = ui.NewScrollState()
			home.rowScrolls[scrollKey] = scroll
		}
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Position(s.Absolute), s.Left(grid.left), s.Right(0), s.Top(top), s.Height(grid.height)).Key(key).
			TrackScroll(scroll).Children(func() {
			ui.Row().Style(s.Width(width), s.Height(grid.height), s.Gap(grid.gap)).Children(draw)
		})
		return
	}
	ui.Row().Key(key).Style(s.Position(s.Absolute), s.Left(grid.left), s.Right(homeGridRight), s.Top(top), s.Height(grid.height), s.Gap(grid.gap)).Children(draw)
}

func (p *PageContext) catalogShelfVisible(index int, y float32) bool {
	top := float32(homeHeaderHeight + homeHeroHeight + index*homeShelfHeight)
	return top+homeShelfHeight >= y-homeShelfHeight && top < y+p.Height+homeShelfHeight
}

func (p *PageContext) catalogShelf(shelf catalogShelf, idx int) {
	scroll := p.scroll()
	ui.Show(func() bool {
		return p.catalogShelfVisible(idx, scroll.Y())
	}, func() {
		colors, text := p.Theme.Colors, p.Assets.Text
		ui.Column().Key("home-shelf/"+shelf.id).Style(s.Width(s.Fill), s.Height(homeShelfHeight), s.Padding(homeShelfTop, 0, 0, 103)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 79, 0, 0), s.Height(40), s.Gap(18), s.Align(s.Center)).Children(func() {
					ui.Text(shelf.title).Style(s.FontSize(27), s.FontWeight(550), s.LetterSpacing(1.5))
					ui.Text(shelf.note).Style(s.FontSize(15), s.LetterSpacing(0.5), s.TextColor(paint(colors.Text.Secondary)), s.Y(5))
					ui.Spacer().Style(s.Grow(1))
					p.styledButton(text.Home.SeeAll, "", app.FocusID("home/shelf/"+shelf.id), shelf.id, func() {
						if shelf.id == "continue" && p.State.Allows(app.RouteSpec{RequiresEntry: true, Capability: provider.AccountHistory.Capability()}) {
							p.State.Push(libraryRoute(provider.AccountHistory))
							return
						}
						if shelf.id == "following" && p.State.Allows(app.RouteSpec{RequiresEntry: true, Capability: provider.BrowseFollowing}) {
							p.State.Navigate(app.Route{Page: app.Following})
							return
						}
						p.openCatalogAction(shelf.id, shelf.title, shelf.items)
					}, buttonAppearance{
						height: 40, radius: 8, fontSize: 17,
						background: s.Transparent, foreground: paint(colors.Text.Muted),
					}).Style(s.Width(92), s.Align(s.Center), s.Justify(s.Center))
				})
				ui.Box().Style(s.Height(homeShelfHeading - 40))
				if len(shelf.items) == 0 {
					ui.Text(text.EmptyTitle).Style(s.Margin(26, 0, 0, 4), s.FontSize(22), s.TextColor(paint(colors.Text.Secondary)))
					return
				}
				home := &p.host.home
				if home.shelfScrolls == nil {
					home.shelfScrolls = make(map[string]*ui.ScrollState)
				}
				shelfScroll := home.shelfScrolls[shelf.id]
				if shelfScroll == nil {
					shelfScroll = ui.NewScrollState()
					home.shelfScrolls[shelf.id] = shelfScroll
				}
				p.catalogStrip(shelf.id, shelf.items[:min(homeShelfLimit, len(shelf.items))], shelfScroll)
			})
	}, func() {
		ui.Box().Key("home-shelf/" + shelf.id).Style(s.Height(homeShelfHeight))
	})
}

func (p *PageContext) catalogContinueShelf(shelf catalogShelf, idx int, continueMemo *ui.Memo[[]provider.MediaItem]) {
	scroll := p.scroll()
	ui.Show(func() bool {
		return p.catalogShelfVisible(idx, scroll.Y())
	}, func() {
		colors, text := p.Theme.Colors, p.Assets.Text
		ui.Column().Key("home-shelf/"+shelf.id).Style(s.Width(s.Fill), s.Height(homeShelfHeight), s.Padding(homeShelfTop, 0, 0, 103)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 79, 0, 0), s.Height(40), s.Gap(18), s.Align(s.Center)).Children(func() {
					ui.Text(shelf.title).Style(s.FontSize(27), s.FontWeight(550), s.LetterSpacing(1.5))
					ui.Text(shelf.note).Style(s.FontSize(15), s.LetterSpacing(0.5), s.TextColor(paint(colors.Text.Secondary)), s.Y(5))
					ui.Spacer().Style(s.Grow(1))
					p.styledButton(text.Home.SeeAll, "", app.FocusID("home/shelf/"+shelf.id), shelf.id, func() {
						if p.State.Allows(app.RouteSpec{RequiresEntry: true, Capability: provider.AccountHistory.Capability()}) {
							p.State.Push(libraryRoute(provider.AccountHistory))
							return
						}
						p.openCatalogAction(shelf.id, shelf.title, continueMemo.Peek())
					}, buttonAppearance{
						height: 40, radius: 8, fontSize: 17,
						background: s.Transparent, foreground: paint(colors.Text.Muted),
					}).Style(s.Width(92), s.Align(s.Center), s.Justify(s.Center))
				})
				ui.Box().Style(s.Height(homeShelfHeading - 40))
				home := &p.host.home
				if home.shelfScrolls == nil {
					home.shelfScrolls = make(map[string]*ui.ScrollState)
				}
				shelfScroll := home.shelfScrolls[shelf.id]
				if shelfScroll == nil {
					shelfScroll = ui.NewScrollState()
					home.shelfScrolls[shelf.id] = shelfScroll
				}
				p.catalogContinueStrip(shelf.id, continueMemo, shelfScroll)
			})
	}, func() {
		ui.Box().Key("home-shelf/" + shelf.id).Style(s.Height(homeShelfHeight))
	})
}

func (p *PageContext) catalogContinueStrip(shelf string, continueMemo *ui.Memo[[]provider.MediaItem], scroll *ui.ScrollState) {
	cardWidth := homeShelfCardSize.width
	gap := float32(homeShelfGap)
	stride := cardWidth + gap
	refsMemo := ui.NewMemoFunc(func() []provider.MediaRef {
		items := continueMemo.Get()
		limit := min(homeShelfLimit, len(items))
		refs := make([]provider.MediaRef, 0, limit)
		for _, item := range items[:limit] {
			if !slices.Contains(refs, item.Ref) {
				refs = append(refs, item.Ref)
			}
		}
		return refs
	}, slices.Equal[[]provider.MediaRef])
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(homeCardHeight)).Key("catalog-strip/" + shelf).
		TrackScroll(scroll).Children(func() {
		ui.Box().Style(s.Width(func() float32 {
			n := len(refsMemo.Get())
			if n == 0 {
				return 0
			}
			return float32(n)*stride - gap + 20
		}), s.Height(homeCardHeight)).Children(func() {
			ui.For(refsMemo, func(ref provider.MediaRef) provider.MediaRef { return ref }, func(ref provider.MediaRef) {
				id := catalogCardFocus(shelf, ref)
				ui.Box().Key("strip-card/"+string(id)).
					Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Left(func() float32 {
							idx := slices.Index(refsMemo.Get(), ref)
							if idx < 0 {
								return 0
							}
							return float32(idx) * stride
						}),
						s.Width(cardWidth),
						s.Height(homeCardHeight),
					).Children(func() {
					p.catalogContinueCard(id, shelf, ref, continueMemo, homeShelfCardSize)
				})
			})
		})
	})
}

func findContinueItem(items []provider.MediaItem, ref provider.MediaRef) (provider.MediaItem, int, bool) {
	for i, item := range items {
		if item.Ref == ref {
			return item, i, true
		}
	}
	return provider.MediaItem{}, -1, false
}

func (p *PageContext) catalogContinueCard(id app.FocusID, region string, ref provider.MediaRef, continueMemo *ui.Memo[[]provider.MediaItem], size catalogCardSize) {
	d := p.uiColors()
	var lastItem provider.MediaItem
	itemMemo := ui.NewMemoFunc(func() provider.MediaItem {
		if item, _, ok := findContinueItem(continueMemo.Get(), ref); ok {
			lastItem = item
			return item
		}
		return lastItem
	}, continueMediaEqual)
	card := ui.Button("").Key(string(id)).Style(s.Width(size.width), s.Height(size.height), s.NoShrink(true), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).
		Label(func() string { return itemMemo.Get().Title })
	if p.canOpenVideoDetail(ref) {
		card.OnClick(func() {
			p.dispatch(func() {
				items := continueMemo.Peek()
				if item, idx, ok := findContinueItem(items, ref); ok {
					p.openMediaFromList(item, items[:min(homeShelfLimit, len(items))], idx)
				}
			})
		})
	}
	p.bind(card, id, region)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			cover := ui.Box().Key("card-cover").Style(
				s.Width(s.Fill), s.Height(size.cover), s.Radius(13), s.Overflow(s.Clip), s.Background(d.coverFill),
			)
			cover.Children(func() {
				coverImg := ui.NewMemo(func() ui.ImageSource {
					if p.host != nil && p.host.artworkSig != nil {
						p.host.artworkSig.Get()
					}
					loc := itemMemo.Get().CoverURL
					if loc == "" {
						return nil
					}
					if bmp := p.catalogCover(loc); bmp != nil {
						return bmp
					}
					return nil
				})
				ui.Show(func() bool { return coverImg.Get() != nil }, func() {
					ui.Image(coverImg).Fit(ui.Cover).Key("card-photo").Style(
						s.Width(s.Fill), s.Height(s.Fill),
						ui.Animate(&cardZoomTransition),
						s.Scale(func() float32 {
							if p.isFocused(id) {
								return 1.035
							}
							return 1
						}),
					)
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: s.Transparent, At: 0.55}},
					}))
				})
				ui.Show(func() bool { return itemMemo.Get().DurationSeconds != nil }, func() {
					ui.Text(func() string {
						if dur := itemMemo.Get().DurationSeconds; dur != nil {
							return catalogDuration(*dur)
						}
						return ""
					}).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(12), s.ZIndex(1), s.FontSize(14), s.LetterSpacing(0.7), s.TextColor(func() s.Color {
						return paint(p.currentTheme().Colors.Playback.Foreground)
					}))
				})
				ui.Show(func() bool { return itemMemo.Get().Quality != "" }, func() {
					ui.Text(func() string { return itemMemo.Get().Quality }).Style(
						s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(1),
						s.Padding(3, 7), s.FontSize(11), s.LetterSpacing(1), s.Radius(4),
						s.BorderWidth(1), s.BorderColor(d.badgeBorder),
						s.Background(d.badgeFill), s.TextColor(func() s.Color {
							return paint(p.currentTheme().Colors.Playback.Foreground)
						}),
					)
				})
				ui.Show(func() bool {
					it := itemMemo.Get()
					return it.ProgressSeconds != nil && it.DurationSeconds != nil && *it.DurationSeconds > 0
				}, func() {
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(3), s.ZIndex(1), s.Background(func() s.Color {
						return paint(p.currentTheme().Colors.Playback.Track)
					}))
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.ZIndex(1), s.Background(func() s.Color {
						return paint(p.currentTheme().Colors.Playback.Progress)
					}), s.Width(func() float32 {
						it := itemMemo.Get()
						if it.ProgressSeconds == nil || it.DurationSeconds == nil || *it.DurationSeconds <= 0 {
							return 0
						}
						return size.width * min(1, float32(*it.ProgressSeconds)/float32(*it.DurationSeconds))
					}), s.Height(3))
				})
				ui.Box().Key("card-focus").Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
					s.ZIndex(1), s.Radius(13), s.BorderWidth(4),
					ui.Animate(&focusColorTransition),
					s.BorderColor(func() s.Color {
						if p.isFocused(id) {
							return paint(p.currentTheme().Colors.Focus.Ring)
						}
						return s.Transparent
					}),
				)
			})
			ui.Text(func() string { return itemMemo.Get().Title }).Style(s.Width(s.Fill), s.Margin(16, 0, 9, 0), s.FontSize(size.title), s.FontWeight(500), s.LetterSpacing(0.3), s.SingleLine(true))
			p.catalogContinueMetadata(itemMemo, size.width)
		})
	})
}

func (p *PageContext) catalogContinueMetadata(itemMemo *ui.Memo[provider.MediaItem], width float32) {
	ink := func() s.Color { return paint(p.currentTheme().Colors.Text.Secondary) }
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool {
			it := itemMemo.Get()
			return it.Creator != nil && !it.Creator.HideName && strings.TrimSpace(it.Creator.Name) != ""
		}, func() {
			avatar := ui.NewMemo(func() ui.ImageSource {
				if p.host != nil && p.host.artworkSig != nil {
					p.host.artworkSig.Get()
				}
				it := itemMemo.Get()
				if it.Creator == nil || it.Creator.AvatarURL == "" {
					return nil
				}
				if bmp := p.catalogCover(it.Creator.AvatarURL); bmp != nil {
					return bmp
				}
				return nil
			})
			ui.Box().Style(s.Width(17), s.Height(17), s.NoShrink(true), s.Radius(8.5), s.Overflow(s.Clip), s.Background(func() s.Color {
				return withAlpha(p.currentTheme().Colors.Text.Secondary, 0x40)
			})).Children(func() {
				ui.Show(func() bool { return avatar.Get() != nil }, func() {
					ui.Image(avatar).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
			ui.Text(func() string {
				if c := itemMemo.Get().Creator; c != nil {
					return c.Name
				}
				return ""
			}).Style(s.Shrink(1), s.MaxWidth(0.62*width), s.FontSize(15), s.SingleLine(true), s.TextColor(ink))
		})
		ui.Show(func() bool { return itemMemo.Get().Views != nil }, func() {
			ui.Show(func() bool {
				it := itemMemo.Get()
				return it.Creator != nil && !it.Creator.HideName && strings.TrimSpace(it.Creator.Name) != ""
			}, func() {
				ui.Text("\u00b7").Style(s.FontSize(15), s.TextColor(ink))
			})
			ui.Text(func() string {
				if views := itemMemo.Get().Views; views != nil {
					return catalogViews(*views, p.text().Home) + p.text().Home.Plays
				}
				return ""
			}).Style(s.FontSize(15), s.SingleLine(true), s.TextColor(ink))
		})
	})
}

func (p *PageContext) catalogStrip(shelf string, items []provider.MediaItem, scroll *ui.ScrollState) {
	cardWidth := homeShelfCardSize.width
	region, viewport := shelf, p.Width-103
	top, left, gap := float32(0), float32(0), float32(homeShelfGap)
	if shelf == videoDetailRelatedShelf {
		region, viewport = videoDetailRelatedRegion, p.Width-2*videoDetailInset
		top, left, gap = 6, 4, 27
	}
	stride := cardWidth + gap
	width := left + float32(len(items))*stride - gap + 20
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(homeCardHeight+top), s.Margin(min(top, 2), 0, 0, 0)).Key("catalog-strip/" + shelf).
		TrackScroll(scroll).Children(func() {
		ui.Box().Style(s.Width(width), s.Height(homeCardHeight+top)).Children(func() {
			virtualFor(func() []int {
				first, end := visibleItemRange(scroll.X()-left, viewport, stride, len(items), 2)
				focus := p.host.focusSig.Get()
				extra := -1
				for i, item := range items {
					if focus == catalogCardFocus(shelf, item.Ref) {
						extra = i
						break
					}
				}
				return virtualWindowIndices(first, end, extra, 1, len(items))
			}, func(i int) {
				item := items[i]
				id := catalogCardFocus(shelf, item.Ref)
				ui.Box().Key("strip-card/"+string(id)).
					Style(s.Position(s.Absolute), s.Top(top), s.Left(left+float32(i)*stride), s.Width(cardWidth), s.Height(homeCardHeight)).Children(func() {
					if shelf != videoDetailRelatedShelf {
						p.catalogCardInList(id, region, item, items, i, homeShelfCardSize, nil)
					} else {
						p.catalogCard(id, region, item, homeShelfCardSize, nil)
					}
				})
			})
		})
	})
}

func (p *PageContext) catalogCard(id app.FocusID, region string, item provider.MediaItem, size catalogCardSize, direction func(app.Direction) bool) {
	p.catalogCardInList(id, region, item, nil, 0, size, direction)
}

func (p *PageContext) catalogCardInList(id app.FocusID, region string, item provider.MediaItem, list []provider.MediaItem, index int, size catalogCardSize, direction func(app.Direction) bool) {
	colors, d := p.Theme.Colors, p.uiColors()
	related := region == videoDetailRelatedRegion
	card := ui.Button("").Key(string(id)).Style(s.Width(size.width), s.Height(size.height), s.NoShrink(true), s.Padding(0, 0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).Label(item.Title)
	if p.canOpenVideoDetail(item.Ref) {
		card.OnClick(func() { p.dispatch(func() { p.openMediaFromList(item, list, index) }) })
	}
	p.bindDirection(card, id, region, direction)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			coverAttrs := []s.Attr{
				s.Width(s.Fill), s.Height(size.cover), s.Radius(13), s.Overflow(s.Clip), s.Background(d.coverFill),
			}
			if related {
				coverAttrs = append(coverAttrs,
					ui.Animate(&relatedCardShadowTransition),
					s.Dynamic(func() s.Attr {
						th := p.currentTheme()
						focused := p.isFocused(id)
						shadow := withAlpha(th.Colors.Overlay.Shadow, 0x22)
						offset, blur := float32(8), float32(24)
						stroke := s.Transparent
						if focused {
							shadow = withAlpha(th.Colors.Overlay.Shadow, 0x66)
							offset, blur = 14, 36
							stroke = paint(th.Colors.Focus.Ring)
						}
						return s.Shadow(
							s.BoxShadow{Y: offset, Blur: blur, Color: shadow},
							s.BoxShadow{Spread: 3, Color: stroke},
						)
					}),
				)
			}
			cover := ui.Box().Key("card-cover").Style(coverAttrs...)
			cover.Children(func() {
				coverImg := p.coverImage(item.CoverURL)
				ui.Show(func() bool { return coverImg() != nil }, func() {
					ui.Image(coverImg).Fit(ui.Cover).Key("card-photo").Style(
						s.Width(s.Fill), s.Height(s.Fill),
						ui.Animate(&cardZoomTransition),
						s.Scale(func() float32 {
							if p.isFocused(id) {
								return 1.035
							}
							return 1
						}),
					)
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(ui.LinearGradient{
						Angle: 0, Stops: []ui.GradientStop{{Color: d.coverShade}, {Color: s.Transparent, At: 0.55}},
					}))
				})
				if item.DurationSeconds != nil {
					bottom := float32(12)
					if related {
						bottom = 14
					}
					ui.Text(catalogDuration(*item.DurationSeconds)).Style(s.Position(s.Absolute), s.Right(13), s.Bottom(bottom), s.ZIndex(1), s.FontSize(14), s.LetterSpacing(0.7), s.TextColor(paint(colors.Playback.Foreground)))
				}
				if item.Quality != "" {
					tagAttrs := []s.Attr{
						s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(1),
						s.FontSize(11), s.LetterSpacing(1), s.Radius(4),
						s.BorderWidth(1), s.BorderColor(d.badgeBorder),
						s.Background(d.badgeFill), s.TextColor(paint(colors.Playback.Foreground)),
					}
					if related {
						tagAttrs = append(tagAttrs, s.Padding(4, 7), s.FontWeight(400))
					} else {
						tagAttrs = append(tagAttrs, s.Padding(3, 7))
					}
					ui.Text(item.Quality).Style(tagAttrs...)
				}
				if item.ProgressSeconds != nil && item.DurationSeconds != nil && *item.DurationSeconds > 0 {
					progress := min(1, float32(*item.ProgressSeconds)/float32(*item.DurationSeconds))
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(3), s.ZIndex(1), s.Background(paint(colors.Playback.Track)))
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.ZIndex(1), s.Background(paint(colors.Playback.Progress)), s.Width(size.width*progress), s.Height(3))
				}
				if !related {
					ui.Box().Key("card-focus").Style(
						s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
						s.ZIndex(1), s.Radius(13), s.BorderWidth(4),
						ui.Animate(&focusColorTransition),
						s.BorderColor(func() s.Color {
							if p.isFocused(id) {
								return paint(p.currentTheme().Colors.Focus.Ring)
							}
							return s.Transparent
						}),
					)
				}
			})
			ui.Text(item.Title).Style(s.Width(s.Fill), s.Margin(16, 0, 9, 0), s.FontSize(size.title), s.FontWeight(500), s.LetterSpacing(0.3), s.SingleLine(true))
			p.catalogCardMetadata(item, size.width)
		})
	})
}

func (p *PageContext) catalogCardMetadata(item provider.MediaItem, width float32) {
	colors, text := p.Theme.Colors, p.Assets.Text.Home
	related := p.Location.Page == app.VideoDetail
	ink := paint(colors.Text.Secondary)
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
		hasCreator := item.Creator != nil && !item.Creator.HideName && strings.TrimSpace(item.Creator.Name) != ""
		if hasCreator {
			if related {
				ui.Box().Style(s.Width(17), s.Height(17), s.NoShrink(true), s.Radius(8.5), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Background(paint(colors.Surface.Raised))).Children(func() {
					portrait := p.coverImage(item.Creator.AvatarURL)
					ui.Show(func() bool { return portrait() != nil }, func() {
						ui.Image(portrait).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					}, func() {
						ui.Icon(p.Assets.Icon("user")).Style(s.Width(10), s.Height(10), s.TextColor(ink))
					})
				})
			} else {
				p.catalogCreatorPortrait(item.Creator.AvatarURL)
			}
			ui.Text(item.Creator.Name).Style(s.Shrink(1), s.MaxWidth(0.62*width), s.FontSize(15), s.SingleLine(true), s.TextColor(ink))
		}
		if item.Views != nil {
			if hasCreator {
				ui.Text("\u00b7").Style(s.FontSize(15), s.TextColor(ink))
			}
			ui.Text(catalogViews(*item.Views, text)+text.Plays).Style(s.FontSize(15), s.SingleLine(true), s.TextColor(ink))
		}
	})
}

func (p *PageContext) catalogCreatorPortrait(location string) {
	ui.Box().Style(s.Width(17), s.Height(17), s.NoShrink(true), s.Radius(8.5), s.Overflow(s.Clip), s.Background(withAlpha(p.Theme.Colors.Text.Secondary, 0x40))).Children(func() {
		avatar := p.coverImage(location)
		ui.Show(func() bool { return avatar() != nil }, func() {
			ui.Image(avatar).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

func (p *PageContext) catalogSkeleton(size catalogCardSize) {
	colors := p.Theme.Colors
	ui.Column().Style(s.Width(size.width), s.Height(size.height), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(size.cover), s.Radius(13), ui.GradientFill(ui.LinearGradient{From: paint(colors.Surface.Panel), To: paint(colors.Surface.Raised), Angle: 120}))
		ui.Box().Style(s.Width(size.width*0.73), s.Height(12), s.Margin(18, 0, 10, 0), s.Radius(4), s.Background(paint(colors.Hover.Background)))
		ui.Box().Style(s.Width(size.width*0.43), s.Height(9), s.Radius(4), s.Background(paint(colors.Surface.Raised)))
	})
}
