package tvui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	searchFilterApply        app.FocusID = "search-filters/apply"
	searchFilterSortRegion               = "search-filters/sort"
	searchFilterDurRegion                = "search-filters/duration"
	searchFilterActionRegion             = "search-filters/actions"
)

var (
	searchSortOptions = [...]provider.SearchSort{
		provider.SearchSortDefault,
		provider.SearchSortNewest,
		provider.SearchSortViews,
	}
	searchDurationOptions = [...]provider.SearchDuration{
		provider.SearchDurationAll,
		provider.SearchDurationShort,
		provider.SearchDurationMedium,
		provider.SearchDurationLong,
	}
)

type searchFilterDraft struct {
	sort     provider.SearchSort
	duration provider.SearchDuration
}

type searchFiltersPage struct{}

func searchFilterSortFocus(sort provider.SearchSort) app.FocusID {
	if sort == "" {
		sort = provider.SearchSortDefault
	}
	return app.FocusID("search-filters/sort/" + string(sort))
}

func searchFilterDurationFocus(duration provider.SearchDuration) app.FocusID {
	if duration == "" {
		duration = provider.SearchDurationAll
	}
	return app.FocusID("search-filters/duration/" + string(duration))
}

func (p *PageContext) searchSortLabel(sort provider.SearchSort) string {
	text := p.Assets.Text.Search
	switch sort {
	case provider.SearchSortNewest:
		return text.SortNewest
	case provider.SearchSortViews:
		return text.SortViews
	default:
		return text.SortDefault
	}
}

func (p *PageContext) searchDurationLabel(duration provider.SearchDuration) string {
	text := p.Assets.Text.Search
	switch duration {
	case provider.SearchDurationShort:
		return text.DurationShort
	case provider.SearchDurationMedium:
		return text.DurationMedium
	case provider.SearchDurationLong:
		return text.DurationLong
	default:
		return text.DurationAll
	}
}

func (p *PageContext) openSearchFilters() {
	current := p.host.Search.Snapshot().Request
	sort, duration := current.Sort, current.Duration
	if sort == "" {
		sort = provider.SearchSortDefault
	}
	if duration == "" {
		duration = provider.SearchDurationAll
	}
	p.host.search.filterDraft = searchFilterDraft{sort: sort, duration: duration}
	if p.State.Push(app.Route{Page: app.SearchFilters}) {
		p.State.Focus = searchFilterSortFocus(sort)
	}
}

func (searchFiltersPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.searchSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderSearchFilters()
	})
}

func (p *PageContext) renderSearchFilters() {
	text, colors := p.Assets.Text.Search, p.Theme.Colors
	draft := &p.host.search.filterDraft
	if draft.sort == "" {
		draft.sort = provider.SearchSortDefault
	}
	if draft.duration == "" {
		draft.duration = provider.SearchDurationAll
	}
	p.region(searchFilterSortRegion, focusEdges{
		app.Down: {Focus: searchFilterDurationFocus(draft.duration), Region: searchFilterDurRegion},
	})
	p.region(searchFilterDurRegion, focusEdges{
		app.Up:   {Focus: searchFilterSortFocus(draft.sort), Region: searchFilterSortRegion},
		app.Down: {Focus: searchFilterApply, Region: searchFilterActionRegion},
	})
	p.region(searchFilterActionRegion, focusEdges{
		app.Up: {Focus: searchFilterDurationFocus(draft.duration), Region: searchFilterDurRegion},
	})

	modalText := p.Assets.Text.Modal
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.drawerHeader("SEARCH \u00b7 REFINE", text.FiltersTitle, "", "")
		ui.Row().Style(s.Width(s.Fill), s.Margin(0, 0, 16, 0), s.Align(s.Center)).Children(func() {
			ui.Text(text.SortLabel).Style(s.FontSize(16), s.LetterSpacing(1.5), s.TextColor(paint(colors.Text.Muted)))
			ui.Spacer().Style(s.Grow(1))
			ui.Text("SORT").Style(s.FontSize(13), s.LetterSpacing(2.2), s.TextColor(paint(colors.Text.Muted)))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for _, sort := range searchSortOptions {
				sort := sort
				p.searchFilterChip(p.searchSortLabel(sort), searchFilterSortFocus(sort), searchFilterSortRegion, draft.sort == sort, func() {
					draft.sort = sort
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Margin(34, 0, 16, 0), s.Align(s.Center)).Children(func() {
			ui.Text(text.DurationLabel).Style(s.FontSize(16), s.LetterSpacing(1.5), s.TextColor(paint(colors.Text.Muted)))
			ui.Spacer().Style(s.Grow(1))
			ui.Text("DURATION").Style(s.FontSize(13), s.LetterSpacing(2.2), s.TextColor(paint(colors.Text.Muted)))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for _, duration := range searchDurationOptions {
				duration := duration
				p.searchFilterChip(p.searchDurationLabel(duration), searchFilterDurationFocus(duration), searchFilterDurRegion, draft.duration == duration, func() {
					draft.duration = duration
				})
			}
		})
		ui.Row().Style(s.Margin(40, 0, 0, 0), s.Gap(14)).Children(func() {
			p.styledButton(text.ApplyFilters, "", searchFilterApply, searchFilterActionRegion, func() {
				applied := *draft
				p.State.Back()
				p.host.Search.ApplyFilters(applied.sort, applied.duration)
			}, p.drawerButtonAppearance())
		})
		ui.Spacer().Style(s.Grow(1))
		p.drawerFooter(modalText.HintSwitch, modalText.HintApply)
	})
}

func (p *PageContext) searchFilterChip(label string, id app.FocusID, region string, selected bool, action func()) {
	colors, d := p.Theme.Colors, p.uiColors()
	baseBg, baseInk, baseBorder := d.subtleFill, paint(colors.Text.Secondary), paint(colors.Border.Subtle)
	if selected {
		baseBg = withAlpha(colors.Accent.Primary, 0x20)
		baseInk = paint(colors.Accent.Soft)
		baseBorder = withAlpha(colors.Accent.Soft, 0x58)
	}
	button := ui.Button(label).Key(string(id)).Label(label).Role(ui.RoleRadio).AccessSelected(selected).
		Style(
			s.Height(50), s.Padding(0, 17), s.Radius(13), s.FontSize(18),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				if p.isFocused(id) {
					return s.Of(
						s.Background(paint(colors.Focus.Background)),
						s.TextColor(paint(colors.Focus.Foreground)),
						s.BorderColor(s.Transparent),
					)
				}
				return s.Of(s.Background(baseBg), s.TextColor(baseInk), s.BorderColor(baseBorder))
			}),
			p.videoFocusShadowStyle(id),
			ui.Animate(&focusColorShadowTransition),
		).
		OnClick(func() { p.dispatch(action) })
	p.bind(button, id, region)
}
