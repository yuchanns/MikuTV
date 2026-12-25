package tvui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	seriesCalendarBackFocus    app.FocusID = "series-calendar/back"
	seriesCalendarRetryFocus   app.FocusID = "series-calendar/retry"
	seriesCalendarToIndexFocus app.FocusID = "series-calendar/to-index"

	seriesCalendarHeaderRegion = "series-calendar/header"
	seriesCalendarDaysRegion   = "series-calendar/days"
	seriesCalendarListRegion   = "series-calendar/list"
	seriesCalendarStatusRegion = "series-calendar/status"
)

func seriesCalendarDayFocus(index int) app.FocusID {
	return app.FocusID("series-calendar/day/" + strconv.Itoa(index))
}

func seriesCalendarShowFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("series-calendar/show/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func seriesCalendarTrackFocus(ref provider.MediaRef) app.FocusID {
	return app.FocusID("series-calendar/track/" + string(ref.Kind) + "/" + url.PathEscape(ref.ID))
}

func syncSeriesCalendar(v *View) {
	if v.Series != nil {
		v.Series.EnsureCalendar()
	}
}

func (v *View) backFromSeriesCalendar() bool {
	scroll := v.activeScroll
	if v.State.Area != app.ContentArea || scroll == nil {
		return false
	}
	if scroll.Y() > 0 {
		scroll.ScrollTo(0, 0, homeReturnScroll)
		selected := 0
		if v.Series != nil {
			selected = v.Series.Calendar().Selected
		}
		v.moveFocus(seriesCalendarDayFocus(selected), app.Up, false)
		return true
	}
	return false
}

type seriesCalendarPage struct{}

func (seriesCalendarPage) Render(p *PageContext) {
	v := p.host
	type seriesCalKey struct {
		seriesRev uint64
		theme     pageThemeKey
		localeRev uint64
	}
	ui.DynamicOn(func() seriesCalKey {
		return seriesCalKey{
			seriesRev: v.seriesSig.Get(),
			theme:     p.pageTheme(),
			localeRev: v.localeSig.Get().rev,
		}
	}, func(seriesCalKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderSeriesCalendar()
	})
}

func (p *PageContext) renderSeriesCalendar() {
	catalog := p.host.Series
	if catalog == nil {
		return
	}
	snap := catalog.Calendar()
	p.restoreSeriesCalendarFocus(snap)
	p.prepareSeriesCalendarArtwork(snap)
	p.seriesCalendarRegions(snap)

	text, colors := p.Assets.Text, p.Theme.Colors
	ui.Column().Key("series-calendar-page").Style(s.Width(s.Fill), s.Padding(seriesHeaderHeight, 0, screenBottomInset, 0), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		p.seriesSubpageHeading(seriesCalendarBackFocus, seriesCalendarHeaderRegion, text.Series.Calendar, text.Series.CalendarNote)
		switch {
		case snap.Phase == app.CatalogIdle || (snap.Phase == app.CatalogLoading && !snap.Loaded):
			p.seriesStateBlock("history", text.Series.Loading, "", "", "", "", seriesCalendarStatusRegion, nil)
			return
		case snap.Phase == app.CatalogFailed && !snap.Loaded:
			p.seriesStateBlock("history", text.Series.LoadFailed, p.requestError(snap.Error), text.Retry, "refresh", seriesCalendarRetryFocus, seriesCalendarStatusRegion, func() {
				catalog.RetryCalendar()
			})
			return
		case snap.Phase == app.CatalogCanceled && !snap.Loaded:
			p.seriesStateBlock("history", text.CanceledTitle, "", text.Retry, "refresh", seriesCalendarRetryFocus, seriesCalendarStatusRegion, func() {
				catalog.RetryCalendar()
			})
			return
		case len(snap.Days) == 0:
			p.seriesStateBlock("history", text.Series.NoUpdates, text.Series.NoUpdatesNote,
				text.Series.Index, "search", seriesCalendarToIndexFocus, seriesCalendarStatusRegion, func() {
					p.State.Navigate(app.Route{Page: app.SeriesIndex})
				})
			return
		}

		p.seriesCalendarDayStrip(snap)
		day := snap.Days[min(max(snap.Selected, 0), len(snap.Days)-1)]
		ui.Row().Style(s.Width(s.Fill), s.Padding(54, 110, 20, 140), s.Gap(20), s.Align(s.Center)).Children(func() {
			ui.Textf("%d.%02d", day.Month, day.Day).Style(s.FontSize(24), s.TextColor(paint(colors.Accent.Soft)))
			ui.Text(text.Series.Scheduled).Style(s.FontSize(27), s.FontWeight(450))
			ui.Spacer().Style(s.Grow(1))
			ui.Textf(text.Series.WorksCount, len(day.Entries)).Style(s.FontSize(17), s.TextColor(paint(colors.Text.Muted)))
		})
		if len(day.Entries) == 0 {
			p.seriesStateBlock("history", text.Series.NoUpdates, text.Series.NoUpdatesNote,
				text.Series.Index, "search", seriesCalendarToIndexFocus, seriesCalendarStatusRegion, func() {
					p.State.Navigate(app.Route{Page: app.SeriesIndex})
				})
			return
		}
		ui.Column().Key("series-calendar-schedule").Style(s.Width(s.Fill), s.Padding(0, 115, 40, 140)).Children(func() {
			for _, item := range day.Entries {
				p.seriesScheduleRow(item)
			}
		})
	})
}

func (p *PageContext) restoreSeriesCalendarFocus(snap app.SeriesCalendarSnapshot) {
	if !p.active {
		return
	}
	focus := p.State.Focus
	dayFocus := seriesCalendarDayFocus(min(max(snap.Selected, 0), max(0, len(snap.Days)-1)))
	if focus == seriesCalendarRetryFocus && snap.Phase != app.CatalogFailed && snap.Phase != app.CatalogCanceled {
		if len(snap.Days) != 0 {
			p.State.Focus = dayFocus
		} else {
			p.State.Focus = seriesCalendarBackFocus
		}
		p.host.reveal = true
		return
	}
	if len(snap.Days) == 0 {
		return
	}
	day := snap.Days[min(max(snap.Selected, 0), len(snap.Days)-1)]
	if strings.HasPrefix(string(focus), "series-calendar/show/") || strings.HasPrefix(string(focus), "series-calendar/track/") {
		for _, item := range day.Entries {
			if seriesCalendarShowFocus(item.Entry.Item.Ref) == focus || seriesCalendarTrackFocus(item.Entry.Item.Ref) == focus {
				return
			}
		}
		p.State.Focus = dayFocus
		p.host.reveal = true
	}
}

func (p *PageContext) seriesCalendarRegions(snap app.SeriesCalendarSnapshot) {
	if len(snap.Days) == 0 {
		p.region(seriesCalendarHeaderRegion, focusEdges{app.Down: {Region: seriesCalendarStatusRegion}})
		p.region(seriesCalendarStatusRegion, focusEdges{app.Up: {Focus: seriesCalendarBackFocus, Region: seriesCalendarHeaderRegion}})
		return
	}
	sel := min(max(snap.Selected, 0), len(snap.Days)-1)
	day := snap.Days[sel]
	p.region(seriesCalendarHeaderRegion, focusEdges{app.Down: {Focus: seriesCalendarDayFocus(sel), Region: seriesCalendarDaysRegion}})
	belowDays := focusDestination{Region: seriesCalendarStatusRegion}
	if len(day.Entries) != 0 {
		belowDays = focusDestination{Focus: seriesCalendarShowFocus(day.Entries[0].Entry.Item.Ref), Region: seriesCalendarListRegion}
	}
	p.region(seriesCalendarDaysRegion, focusEdges{
		app.Up:   {Focus: seriesCalendarBackFocus, Region: seriesCalendarHeaderRegion},
		app.Down: belowDays,
	})
	if len(day.Entries) != 0 {
		p.region(seriesCalendarListRegion, focusEdges{
			app.Up: {Focus: seriesCalendarDayFocus(sel), Region: seriesCalendarDaysRegion},
		})
	} else {
		p.region(seriesCalendarStatusRegion, focusEdges{
			app.Up: {Focus: seriesCalendarDayFocus(sel), Region: seriesCalendarDaysRegion},
		})
	}
}

func (p *PageContext) prepareSeriesCalendarArtwork(snap app.SeriesCalendarSnapshot) {
	if p.host.Catalog == nil || len(snap.Days) == 0 {
		return
	}
	day := snap.Days[min(max(snap.Selected, 0), len(snap.Days)-1)]
	urls := make([]string, 0, len(day.Entries))
	for _, entry := range day.Entries {
		if u := entry.Entry.Item.CoverURL; u != "" {
			urls = append(urls, u)
		}
	}
	p.host.Catalog.PrepareArtwork(urls)
}

func (p *PageContext) seriesCalendarDayStrip(snap app.SeriesCalendarSnapshot) {
	colors, text := p.Theme.Colors, p.Assets.Text.Series
	dayCount := len(snap.Days)
	tileWidth := (p.Width - 140 - 110 - float32(max(0, dayCount-1))*16) / float32(max(1, dayCount))
	ui.Row().Key("series-calendar-days").Style(s.Width(s.Fill), s.Padding(32, 110, 0, 140), s.Gap(16)).Children(func() {
		for i, day := range snap.Days {
			id := seriesCalendarDayFocus(i)
			selected := i == snap.Selected
			baseBg := withAlpha(colors.Text.Primary, 0x05)
			baseBorder := paint(colors.Border.Subtle)
			baseFg := paint(colors.Text.Muted)
			if selected {
				baseBg = withAlpha(colors.Accent.Primary, 0x10)
				baseBorder = withAlpha(colors.Accent.Primary, 0x70)
				baseFg = paint(colors.Accent.Soft)
			}
			weekdayLabel := ""
			if day.IsToday {
				weekdayLabel = text.Today
			} else if day.Weekday >= 0 && day.Weekday < len(text.Weekdays) {
				weekdayLabel = text.Weekdays[day.Weekday]
			}
			dayIdx := i
			btn := ui.Button("").Key(string(id)).Label(fmt.Sprintf("%s %d.%02d", weekdayLabel, day.Month, day.Day)).
				Style(
					s.Width(tileWidth), s.Height(137), s.Radius(17), s.BorderWidth(1),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						c := p.currentTheme().Colors
						if p.isFocused(id) {
							return s.Of(s.Background(paint(c.Focus.Background)), s.BorderColor(paint(c.Focus.Ring)), s.TextColor(paint(c.Focus.Foreground)))
						}
						return s.Of(s.Background(baseBg), s.BorderColor(baseBorder), s.TextColor(baseFg))
					}),
					ui.Animate(&focusColorTransition),
				).Role(ui.RoleTab).AccessSelected(selected).
				OnClick(func() { p.dispatch(func() { p.host.Series.SelectCalendarDay(dayIdx) }) })
			p.bind(btn, id, seriesCalendarDaysRegion)
			btn.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(weekdayLabel).Style(s.FontSize(18))
					ui.Textf("%02d", day.Day).Style(s.FontSize(34), s.FontWeight(450))
					ui.Textf("%d%s", day.Month, text.MonthSuffix).Style(s.FontSize(14))
				})
			})
		}
	})
}

func (p *PageContext) seriesScheduleRow(item provider.SeriesScheduleEntry) {
	colors, d := p.Theme.Colors, p.uiColors()
	showID := seriesCalendarShowFocus(item.Entry.Item.Ref)
	trackID := seriesCalendarTrackFocus(item.Entry.Item.Ref)
	ui.Row().Key("schedule-row/"+item.Entry.Item.Ref.ID).Style(s.Width(s.Fill), s.Margin(0, 0, 14, 0), s.Gap(35), s.Align(s.Center)).Children(func() {
		ui.Text(item.Time).Style(s.Width(90), s.NoShrink(true), s.FontSize(23), s.TextColor(paint(colors.Accent.Soft)))
		btn := ui.Button("").Key(string(showID)).Label(item.Entry.Item.Title).Style(
			s.Grow(1), s.MinWidth(0), s.Height(116), s.Padding(10, 15), s.Radius(15),
			s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Dynamic(func() s.Attr {
				if p.isFocused(showID) {
					return s.Of(s.Background(paint(colors.Focus.Background)), s.TextColor(paint(colors.Focus.Foreground)))
				}
				return s.Of(s.Background(withAlpha(colors.Text.Primary, 0x05)), s.TextColor(paint(colors.Text.Primary)))
			}),
			ui.Animate(&focusColorTransition),
		).
			OnClick(func() {
				seed := item.Entry.Item
				if seed.Ref.Kind == provider.Series && item.EpisodeID != "" {
					seed.Ref.Kind, seed.Ref.ID = provider.Episode, item.EpisodeID
				}
				p.dispatch(func() { p.openVideoDetail(seed) })
			})
		p.bind(btn, showID, seriesCalendarListRegion)
		btn.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(26), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(164), s.Height(92), s.NoShrink(true), s.Radius(9), s.Overflow(s.Clip), s.Background(d.coverFill)).Children(func() {
					cover := p.coverImage(item.Entry.Item.CoverURL)
					ui.Show(func() bool { return cover() != nil }, func() {
						ui.Image(cover).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					if item.Entry.Item.Category != "" {
						ui.Text(item.Entry.Item.Category).Style(s.FontSize(16), s.SingleLine(true), s.TextColor(func() s.Color {
							if p.isFocused(showID) {
								return d.focusSubtext
							}
							return paint(colors.Text.Muted)
						}))
					}
					ui.Text(item.Entry.Item.Title).Style(s.FontSize(25), s.FontWeight(450), s.SingleLine(true))
					if item.EpisodeLabel != "" {
						ui.Text(item.EpisodeLabel).Style(s.FontSize(18), s.SingleLine(true), s.TextColor(func() s.Color {
							if p.isFocused(showID) {
								return d.focusSubtext
							}
							return paint(colors.Accent.Soft)
						}))
					}
				})
			})
		})
		trackIcon := "plus"
		if item.Entry.Tracked {
			trackIcon = "check"
		}
		p.styledButton(p.sourceSeriesTrackLabel(item.Entry.Tracked), trackIcon, trackID, seriesCalendarListRegion, func() {
			p.toggleSeriesTrack(item.Entry)
		}, buttonAppearance{
			height: 50, minWidth: 125, padding: 20, radius: 12, fontSize: 19, iconSize: 19, iconGap: 10,
			background: d.secondaryFill, foreground: d.secondaryText, border: d.secondaryBorder,
		})
	})
}
