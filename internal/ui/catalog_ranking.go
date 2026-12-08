package tvui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

func (p *PageContext) catalogPodium(section catalogSection) {
	const gap, numberWidth, numberGap = 36, 60, 14
	const widthCount = 3
	// Balance the different side bearings of the three visible labels.
	numberShifts := [...]float32{4, -1, 0}
	colors, labels := p.Theme.Colors, p.Assets.Text.Home
	width := (p.Width - section.grid.left - homeGridRight - (widthCount-1)*gap) / widthCount
	size := catalogCardSize{width: max(1, width-numberWidth), height: 287, cover: 205, title: 23}
	ui.Row().Key("ranking-podium").Style(s.Position(s.Absolute), s.Left(section.grid.left), s.Right(homeGridRight), s.Top(5), s.Gap(gap)).Children(func() {
		for index, item := range section.group.Items[:min(len(section.cards), section.grid.podium)] {
			ui.Box().Key("podium/"+string(section.cards[index])).Style(s.Width(width), s.Height(335), s.NoShrink(true)).Children(func() {
				ui.Textf("%02d", index+1).Style(s.Position(s.Absolute), s.Left(-numberGap+numberShifts[index]), s.Top(0), s.Width(numberWidth), s.SingleLine(true), s.TextAlign(s.End), s.FontFeatures("pnum"), s.FontSize(56), s.FontWeight(350), s.LetterSpacing(-4), s.TextColor(paint(colors.Accent.Soft)))
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(numberWidth)).Children(func() {
					p.catalogCardInList(section.cards[index], homeCards, item, section.group.Items, index, size, nil)
				})
				if item.RankScore != nil {
					ui.Textf("%s %s", labels.RankingHeat, catalogViews(*item.RankScore, labels)).
						Style(s.Position(s.Absolute), s.Left(numberWidth), s.Top(300), s.FontSize(16), s.TextColor(paint(colors.Text.Secondary)))
				}
			})
		}
	})
}

func (p *PageContext) catalogRankingRow(id app.FocusID, item provider.MediaItem, list []provider.MediaItem, index, rank int, width float32, direction func(app.Direction) bool) {
	colors, d, labels := p.Theme.Colors, p.uiColors(), p.Assets.Text.Home
	secondaryColor := func() s.Color {
		th := p.currentTheme()
		if p.isFocused(id) {
			return deriveColors(th).focusSubtext
		}
		return paint(th.Colors.Text.Secondary)
	}
	row := ui.Button("").Key(string(id)).Label(item.Title).
		Style(
			s.Width(width), s.Height(rankingGridMetrics.height), s.Radius(8),
			s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0, 0), s.NoShrink(true),
			ui.Animate(&focusColorTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				if p.isFocused(id) {
					return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
				}
				return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Primary)))
			}),
		)
	if p.canOpenVideoDetail(item.Ref) {
		row.OnClick(func() { p.dispatch(func() { p.openMediaFromList(item, list, index) }) })
	}
	p.bindDirection(row, id, homeCards, direction)
	row.Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(1), s.Background(paint(colors.Border.Subtle)))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 12), s.Gap(18), s.Align(s.Center)).Children(func() {
			ui.Textf("%02d", rank).Style(s.Width(45), s.NoShrink(true), s.FontSize(28), s.TextColor(secondaryColor))
			ui.Box().Style(s.Width(120), s.Height(rankingGridMetrics.cover), s.NoShrink(true), s.Overflow(s.Clip), s.Radius(7), s.Background(d.coverFill)).Children(func() {
				cover := p.coverImage(item.CoverURL)
				ui.Show(func() bool { return cover() != nil }, func() {
					ui.Image(cover).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(7)).Children(func() {
				ui.Text(item.Title).Style(s.Width(s.Fill), s.SingleLine(true), s.FontSize(21), s.FontWeight(450))
				metadata := item.Category
				hasCreator := item.Creator != nil && !item.Creator.HideName && strings.TrimSpace(item.Creator.Name) != ""
				if hasCreator {
					metadata = strings.TrimSuffix(item.Creator.Name+" \u00b7 "+metadata, " \u00b7 ")
				}
				if metadata != "" {
					ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
						if hasCreator {
							p.catalogCreatorPortrait(item.Creator.AvatarURL)
						}
						ui.Text(metadata).Style(s.Shrink(1), s.SingleLine(true), s.FontSize(15), s.TextColor(secondaryColor))
					})
				}
			})
			if item.Views != nil {
				ui.Text(catalogViews(*item.Views, labels)+labels.Plays).Style(s.SingleLine(true), s.NoShrink(true), s.FontSize(16), s.TextColor(secondaryColor))
			}
		})
	})
}
