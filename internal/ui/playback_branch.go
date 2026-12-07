package tvui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

const (
	playerBranchControl app.FocusID = "player/branch"
	playerBranchGroup               = "player-branch"
)

func playerBranchOptionID(index int) app.FocusID {
	return app.FocusID(fmt.Sprintf("player/branch/%d", index))
}

func playbackHasBranchOverlay(state app.PlaybackState) bool {
	branch := state.Resolution.Plan.Branch
	return state.BranchPending && branch != nil && len(branch.Options) > 0 && !branch.AutoAdvance
}

func playbackHasBranchChoices(state app.PlaybackState) bool {
	branch := state.Resolution.Plan.Branch
	return branch != nil && len(branch.Options) > 0 && !branch.AutoAdvance
}

func playbackAutoAdvancingBranch(state app.PlaybackState) bool {
	branch := state.Resolution.Plan.Branch
	return branch != nil && branch.AutoAdvance && len(branch.Options) == 1
}

func defaultBranchOptionIndex(state app.PlaybackState) int {
	branch := state.Resolution.Plan.Branch
	if branch == nil {
		return 0
	}
	for i, opt := range branch.Options {
		if opt.Default {
			return i
		}
	}
	return 0
}

func isValidBranchFocus(focus app.FocusID, count int) bool {
	raw, ok := strings.CutPrefix(string(focus), "player/branch/")
	if !ok {
		return false
	}
	idx, err := strconv.Atoi(raw)
	return err == nil && idx >= 0 && idx < count
}

func (p *PageContext) drawPlaybackBranch(state app.PlaybackState) {
	v, s := p.host, &p.host.player
	branch := state.Resolution.Plan.Branch
	if branch == nil || len(branch.Options) == 0 {
		return
	}
	options := branch.Options
	if p.active && !isValidBranchFocus(v.State.Focus, len(options)) {
		v.State.Focus = playerBranchOptionID(defaultBranchOptionIndex(state))
		v.reveal = true
	}
	colors, d := p.Theme.Colors, p.uiColors()
	text := p.Assets.Text.Playback
	question := branch.Question
	if question == "" {
		question = text.BranchQuestion
	}
	p.region(playerBranchGroup, focusEdges{})

	const (
		padX     = float32(150)
		padTop   = float32(90)
		padBot   = float32(110)
		colGap   = float32(30)
		rowGap   = float32(24)
		cardMinH = float32(136)
	)
	contentWidth := max(400, p.Width-2*padX)
	cols := 2
	if len(options) == 1 {
		cols = 1
	}
	cardWidth := (contentWidth - colGap) / 2
	if cols == 1 {
		cardWidth = min(cardWidth, contentWidth)
	}

	ui.Box().Key("playback-branch").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(15), ui.GradientFill(ui.LinearGradient{
		Angle: 0,
		Stops: []ui.GradientStop{
			{Color: withAlpha(colors.Surface.Canvas, 0xfc)},
			{Color: withAlpha(colors.Surface.Canvas, 0xd4), At: 0.46},
			{Color: withAlpha(colors.Surface.Canvas, 0x54), At: 0.74},
			{Color: style.Transparent, At: 0.94},
		},
	})).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(padTop, padX, padBot, padX), style.Justify(style.End), style.Align(style.Center)).Children(func() {
			ui.Text(text.Interactive).Style(style.FontSize(18), style.LetterSpacing(4), style.TextAlign(style.Center), style.TextColor(paint(colors.Accent.Soft)))
			ui.Text(question).Style(style.Width(style.Fill), style.Margin(23, 0, 42, 0), style.FontSize(46), style.FontWeight(450), style.TextAlign(style.Center), style.MaxLines(2), style.TextColor(paint(colors.Playback.Foreground)))
			rows := (len(options) + cols - 1) / cols
			ui.Column().Key("playback-branch-options").Style(style.Width(style.Fill), style.Gap(rowGap), style.Align(style.Center)).Children(func() {
				for row := 0; row < rows; row++ {
					start := row * cols
					end := min(start+cols, len(options))
					ui.Row().Key(fmt.Sprintf("playback-branch-row-%d", row)).Style(style.Width(style.Fill), style.Gap(colGap), style.Justify(style.Center), style.Align(style.Stretch)).Children(func() {
						for idx := start; idx < end; idx++ {
							opt := options[idx]
							id := playerBranchOptionID(idx)
							ordinal := fmt.Sprintf("%02d", idx+1)
							optionID := opt.ID
							btn := ui.Button("").Key(string(id)).Label(ordinal+" "+opt.Title).
								Style(
									style.Width(cardWidth), style.MinHeight(cardMinH), style.Padding(28, 30), style.Radius(19),
									style.Dynamic(func() style.Attr {
										if p.isFocused(id) {
											return style.Of(
												style.Background(paint(colors.Focus.Background)),
												style.BorderWidth(3),
												style.BorderColor(paint(colors.Focus.Ring)),
												style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 36, Color: withAlpha(colors.Overlay.Shadow, 0x66)}),
											)
										}
										return style.Of(
											style.Background(withAlpha(colors.Surface.Raised, 0xc9)),
											style.BorderWidth(1),
											style.BorderColor(withAlpha(colors.Playback.Foreground, 0x28)),
										)
									}),
								).
								OnClick(func() {
									p.dispatch(func() {
										if v.Playback.SelectBranch(optionID) {
											s.panel = ""
											s.visible = false
											v.State.Focus, v.reveal = playerWake, true
										}
									})
								})
							p.bind(btn, id, playerBranchGroup)
							btn.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Gap(26), style.Align(style.Center)).Children(func() {
									ui.Text(ordinal).Style(style.FontSize(39), style.FontWeight(300), style.NoShrink(true), style.TextColor(func() style.Color {
										if p.isFocused(id) {
											return d.focusSubtext
										}
										return paint(colors.Accent.Soft)
									}))
									ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(10)).Children(func() {
										ui.Text(opt.Title).Style(style.Width(style.Fill), style.FontSize(29), style.FontWeight(450), style.MaxLines(2), style.TextColor(func() style.Color {
											if p.isFocused(id) {
												return paint(colors.Focus.Foreground)
											}
											return paint(colors.Playback.Foreground)
										}))
										if opt.Subtitle != "" {
											ui.Text(opt.Subtitle).Style(style.Width(style.Fill), style.FontSize(20), style.MaxLines(2), style.TextColor(func() style.Color {
												if p.isFocused(id) {
													return d.focusSubtext
												}
												return paint(colors.Playback.Secondary)
											}))
										}
									})
								})
							})
						}
					})
				}
			})
		})
	})
}
