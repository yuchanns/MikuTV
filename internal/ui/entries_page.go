package tvui

import (
	"log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

type entriesPage struct{}

func (entriesPage) Render(p *PageContext) {
	v := p.host
	type entriesPageKey struct {
		entriesRev uint64
		entryID    string
		theme      pageThemeKey
		localeRev  uint64
	}
	ui.DynamicOn(func() entriesPageKey {
		return entriesPageKey{
			entriesRev: v.entriesSig.Get(),
			entryID:    v.entrySig.Get(),
			theme:      p.pageTheme(),
			localeRev:  v.localeSig.Get().rev,
		}
	}, func(entriesPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderEntries()
	})
}

func (p *PageContext) renderEntries() {
	width := p.Width - 186
	p.region("entries", focusEdges{app.Left: p.left})
	text := p.Assets.Text
	note := text.EntriesNote
	if entry, ok := p.State.Current(); ok {
		note = text.CurrentEntry + " · " + entry.Name
	}
	p.heading(text.EntriesTitle, note)
	entries := p.State.Entries()
	if len(entries) == 0 {
		colors := p.Theme.Colors
		ui.Column().Style(s.Width(s.Fill), s.Height(530), s.Align(s.Center), s.Justify(s.Center), s.Gap(22)).Children(func() {
			ui.Icon(p.Assets.Icon("plug")).Style(s.Width(64), s.Height(64), s.TextColor(paint(colors.Accent.Soft)))
			ui.Text(text.EmptyEntries).Style(s.FontSize(36), s.FontWeight(550))
			ui.Text(text.EmptyEntryNote).Style(s.FontSize(22), s.TextColor(paint(colors.Text.Muted)))
			p.actionButton(text.Manage, "plug", app.ManagePlugins, "entries", func() {
				p.host.pluginsUI.view = pluginsViewInstalled
				p.host.pluginsUI.selectedInstalledID = ""
				p.host.pluginsUI.selectedCatalogRepo = ""
				p.State.Navigate(app.Route{Page: app.Settings, Section: "plugins"})
			}).Style(s.Margin(10, 0, 0, 0), s.AlignSelf(s.Center))
		})
		return
	}
	columns := max(1, min(3, int(width/430)))
	cardWidth := (width - float32(columns-1)*30) / float32(columns)
	rowCount := (len(entries) + columns - 1) / columns
	rows := make([]int, rowCount)
	for i := range rows {
		rows[i] = i
	}
	list := ui.List(rows, func(i int) int { return i }, func(rowIdx int, _ ui.ListRow) {
		first := rowIdx * columns
		ui.Row().Style(s.Width(s.Fill), s.Gap(30), s.Margin(0, 0, 30, 0)).Children(func() {
			for _, entry := range entries[first:min(len(entries), first+columns)] {
				p.entryCard(entry, cardWidth)
			}
		})
	}).Keep(func() []int {
		focus := p.host.focusSig.Get()
		for i, entry := range entries {
			if focus == app.EntryFocus(entry.ID) {
				return []int{i / columns}
			}
		}
		return nil
	}).Style(s.Width(s.Fill), s.MaxHeight(p.Height*0.65), s.Padding(0, 0, focusBottomMargin, 0))
	list.Key("entries")

	ui.Watch(func() app.FocusID {
		return p.host.focusSig.Get()
	}, func(focus, _ app.FocusID) {
		if !p.active || !p.host.reveal {
			return
		}
		for i, entry := range entries {
			if focus == app.EntryFocus(entry.ID) {
				list.ScrollTo(i/columns, 0, focusScroll)
				break
			}
		}
	})
}

func (p *PageContext) entryCard(entry app.Entry, width float32) {
	id := app.EntryFocus(entry.ID)
	colors := p.Theme.Colors
	e := ui.Column().Key(string(id)).Style(s.Width(width), s.NoShrink(true), s.Gap(14)).Role(ui.RoleButton).Label(entry.Name).
		OnClick(func() {
			p.dispatch(func() {
				if p.State.SelectEntry(entry.ID) {
					if err := p.Preferences.Save(app.Preferences{RecentEntry: entry.ID}); err != nil {
						log.Print(err)
						p.host.setNotice(p.Assets.Text.SaveFailed)
					}
				}
			})
		})
	e.Children(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(width/2), s.Radius(14), s.BorderWidth(4),
			s.BorderColor(func() s.Color {
				if p.isFocused(id) {
					return paint(p.currentTheme().Colors.Focus.Ring)
				}
				return s.Transparent
			}),
			s.Background(paint(colors.Decoration.CardStart)),
			s.Overflow(s.Clip),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: focusDuration, Ease: ui.EaseOut}, Colors: true}),
		).Children(func() {
			if image := p.Assets.Artwork(entry.Artwork); image != nil {
				ui.Image(func() ui.ImageSource { return image }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(p.Assets.Icon("tv")).Style(s.Width(96), s.Height(96), s.TextColor(paint(colors.Accent.Soft)))
				})
			}
			if entry.ID == p.State.CurrentEntry {
				ui.Row().Style(s.Position(s.Absolute), s.Right(16), s.Top(16), s.Gap(8), s.Padding(8, 12), s.Radius(8), s.Background(paint(colors.Selected.Background)), s.TextColor(paint(colors.Selected.Foreground))).Children(func() {
					ui.Icon(p.Assets.Icon("check")).Style(s.Width(18), s.Height(18))
					ui.Text(p.Assets.Text.CurrentEntry).Style(s.FontSize(16))
				})
			}
		})
		ui.Text(entry.Name).Style(s.FontSize(27), s.FontWeight(s.Bold))
		ui.Text(entry.Description).Style(s.FontSize(19), s.TextColor(paint(colors.Text.Secondary)))
	})
	p.bind(e, id, "entries")
}
