package tvui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/theme"
)

func nativeTheme(palette theme.Theme) ui.Theme {
	c := palette.Colors
	return ui.Theme{
		Dark: palette.Dark, Background: paint(c.Surface.Canvas), Surface: paint(c.Surface.Raised),
		SurfaceHover: paint(c.Hover.Background), SurfacePressed: paint(c.Pressed.Background),
		Border: paint(c.Border.Subtle), Text: paint(c.Text.Primary), TextMuted: paint(c.Text.Muted),
		Accent: paint(c.Accent.Primary), AccentText: paint(c.Accent.Foreground),
		AccentHover: paint(c.Accent.Soft), AccentPressed: paint(c.Accent.Strong),
		Focus: paint(c.Focus.Ring), FocusRingWidth: 4, FocusRingOffset: 0,
		Danger: paint(c.Status.Error.Foreground), Warning: paint(c.Status.Warning.Foreground),
		Success: paint(c.Status.Success.Foreground), Selection: paint(c.Selected.Background),
		Radius: 12, Spacing: 4, FontSize: 24,
	}
}

func paint(color theme.Color) s.Color {
	c := color.NRGBA()
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func withAlpha(color theme.Color, alpha uint8) s.Color {
	c := color.NRGBA()
	return s.RGBA(c.R, c.G, c.B, float32(alpha)/255)
}

// uiColors derives deterministic component tints from the 46 canonical §7.1 theme tokens,
// preserving MikuTV Dark parity while adapting all surfaces cleanly to light or custom themes.
type uiColors struct {
	secondaryFill         s.Color
	secondaryText         s.Color
	secondaryBorder       s.Color
	subtleFill            s.Color
	subtleHoverFill       s.Color
	subtleBorder          s.Color
	strongBorder          s.Color
	focusSubtext          s.Color
	focusBorder           s.Color
	tabFocusFill          s.Color
	tabSubtleFocusFill    s.Color
	lightFocusShadow      s.Color
	dialogStart           s.Color
	dialogEnd             s.Color
	dialogBorder          s.Color
	drawerStart           s.Color
	drawerEnd             s.Color
	drawerBorder          s.Color
	drawerAccentRim       s.Color
	drawerHairlineStart   s.Color
	drawerHairlineEnd     s.Color
	drawerScrimLeft       s.Color
	drawerScrimMid        s.Color
	drawerScrimRight      s.Color
	framelessScrim        s.Color
	framelessGlow         s.Color
	framelessButtonFill   s.Color
	framelessButtonBorder s.Color
	toastFill             s.Color
	toastText             s.Color
	toastBorder           s.Color
	coverFill             s.Color
	coverShade            s.Color
	badgeFill             s.Color
	badgeBorder           s.Color
	switchOff             s.Color
	playbackMenu          s.Color
	sliderTrack           theme.Color
	sliderEdge            theme.Color
	sliderFillEdge        theme.Color
	spinnerTrack          s.Color
	avatarStart           s.Color
	avatarEnd             s.Color
	avatarBorder          s.Color
	accountCardFrom       s.Color
	accountCardTo         s.Color
	profileGlow           s.Color
	privateOwnBubble      s.Color
	privateOwnBorder      s.Color
	privateSelectedFill   s.Color
}

func deriveColors(t theme.Theme) uiColors {
	c := t.Colors
	secondaryText := theme.Blend(c.Text.Primary, c.Text.Secondary, 0.28)
	focusSubtext := theme.Blend(c.Focus.Foreground, c.Focus.Background, 0.25)
	if !t.Dark {
		focusSubtext = theme.Blend(c.Focus.Foreground, c.Focus.Background, 0.30)
	}
	sliderTrack := theme.Blend(c.Overlay.PlayerBottom.WithAlpha(0xff), c.Playback.Foreground, 0.22)
	sliderEdge := theme.Blend(c.Overlay.PlayerBottom.WithAlpha(0xff), c.Playback.Foreground, 0.36)
	sliderFillEdge := theme.Blend(c.Accent.Soft, c.Overlay.PlayerBottom.WithAlpha(0xff), 0.14)
	dialogStart := c.Surface.Raised.WithAlpha(0xf0)
	dialogEnd := c.Surface.Panel.WithAlpha(0xf5)
	drawerStart := c.Surface.Raised.WithAlpha(0xe6)
	drawerEnd := c.Surface.Canvas.WithAlpha(0xf6)
	drawerBorder := withAlpha(c.Text.Primary, 0x18)
	drawerAccentRim := withAlpha(c.Accent.Soft, 0x16)
	drawerScrimLeft := withAlpha(c.Surface.Canvas, 0x38)
	drawerScrimMid := withAlpha(c.Surface.Canvas, 0x8c)
	drawerScrimRight := withAlpha(c.Surface.Canvas, 0xe8)
	framelessScrim := withAlpha(c.Surface.Canvas, 0xd8)
	focusBorder := s.Transparent
	tabFocusFill := withAlpha(c.Focus.Background, 0x20)
	tabSubtleFocusFill := withAlpha(c.Focus.Background, 0x13)
	toastFill := withAlpha(c.Focus.Background, 0xee)
	toastText := paint(c.Focus.Foreground)
	toastBorder := withAlpha(c.Focus.Background, 0x88)
	if !t.Dark {
		dialogStart = c.Surface.Raised.WithAlpha(0xcc)
		dialogEnd = c.Surface.Canvas.WithAlpha(0xdc)
		drawerStart = c.Surface.Raised.WithAlpha(0xbf)
		drawerEnd = c.Surface.Canvas.WithAlpha(0xd4)
		drawerBorder = withAlpha(c.Text.Primary, 0x1a)
		drawerAccentRim = s.RGBA(255, 255, 255, float32(0xb8)/255)
		drawerScrimLeft = withAlpha(c.Surface.Canvas, 0x12)
		drawerScrimMid = withAlpha(c.Surface.Canvas, 0x32)
		drawerScrimRight = withAlpha(c.Surface.Canvas, 0x56)
		framelessScrim = withAlpha(c.Surface.Canvas, 0xc8)
		focusBorder = withAlpha(c.Text.Primary, 0x16)
		tabFocusFill = withAlpha(c.Text.Primary, 0x14)
		tabSubtleFocusFill = withAlpha(c.Text.Primary, 0x12)
		toastFill = withAlpha(c.Surface.Raised, 0xc2)
		toastText = paint(c.Text.Primary)
		toastBorder = withAlpha(c.Text.Primary, 0x18)
	}
	return uiColors{
		secondaryFill:         withAlpha(c.Text.Primary, 0x13),
		secondaryText:         paint(secondaryText),
		secondaryBorder:       paint(c.Border.Subtle),
		subtleFill:            withAlpha(c.Text.Primary, 0x06),
		subtleHoverFill:       withAlpha(c.Text.Primary, 0x0c),
		subtleBorder:          paint(c.Border.Subtle),
		strongBorder:          paint(theme.Blend(c.Border.Subtle, c.Border.Strong, 0.45)),
		focusSubtext:          paint(focusSubtext),
		focusBorder:           focusBorder,
		tabFocusFill:          tabFocusFill,
		tabSubtleFocusFill:    tabSubtleFocusFill,
		lightFocusShadow:      s.Transparent,
		dialogStart:           paint(dialogStart),
		dialogEnd:             paint(dialogEnd),
		dialogBorder:          paint(theme.Blend(c.Border.Subtle, c.Border.Strong, 0.25)),
		drawerStart:           paint(drawerStart),
		drawerEnd:             paint(drawerEnd),
		drawerBorder:          drawerBorder,
		drawerAccentRim:       drawerAccentRim,
		drawerHairlineStart:   withAlpha(c.Text.Primary, 0x1f),
		drawerHairlineEnd:     withAlpha(c.Text.Primary, 0x06),
		drawerScrimLeft:       drawerScrimLeft,
		drawerScrimMid:        drawerScrimMid,
		drawerScrimRight:      drawerScrimRight,
		framelessScrim:        framelessScrim,
		framelessGlow:         withAlpha(c.Accent.Primary, 0x18),
		framelessButtonFill:   withAlpha(c.Text.Primary, 0x14),
		framelessButtonBorder: withAlpha(c.Text.Primary, 0x24),
		toastFill:             toastFill,
		toastText:             toastText,
		toastBorder:           toastBorder,
		coverFill:             paint(theme.Blend(c.Surface.Panel, c.Surface.Raised, 0.35)),
		coverShade:            withAlpha(c.Overlay.PlayerBottom, 0xcc),
		badgeFill:             withAlpha(c.Overlay.PlayerBottom, 0xb8),
		badgeBorder:           withAlpha(c.Playback.Foreground, 0x26),
		switchOff:             paint(theme.Blend(c.Surface.Raised, c.Text.Muted, 0.45)),
		playbackMenu:          withAlpha(theme.Blend(c.Overlay.PlayerBottom.WithAlpha(0xff), c.Playback.Foreground, 0.08), 0xf6),
		sliderTrack:           sliderTrack,
		sliderEdge:            sliderEdge,
		sliderFillEdge:        sliderFillEdge,
		spinnerTrack:          withAlpha(c.Accent.Soft, 0x28),
		avatarStart:           paint(theme.Blend(c.Surface.Raised, c.Text.Secondary, 0.32)),
		avatarEnd:             paint(theme.Blend(c.Surface.Panel, c.Surface.Raised, 0.65)),
		avatarBorder:          withAlpha(c.Text.Secondary, 0x45),
		accountCardFrom:       paint(theme.Blend(c.Decoration.CardStart, c.Surface.Raised, 0.22)),
		accountCardTo:         paint(theme.Blend(c.Decoration.CardEnd, c.Surface.Panel, 0.35)),
		profileGlow:           withAlpha(c.Decoration.Ambient, 0x28),
		privateOwnBubble:      paint(theme.Blend(c.Surface.Panel, c.Accent.Primary, 0.22)),
		privateOwnBorder:      withAlpha(c.Accent.Primary, 0x38),
		privateSelectedFill:   withAlpha(c.Accent.Primary, 0x14),
	}
}

func (p *PageContext) uiColors() uiColors {
	return deriveColors(p.Theme)
}
