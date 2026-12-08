package tvui

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	videoToastHold           = 2600 * time.Millisecond
	videoToastSlide          = 350 * time.Millisecond
	videoToastFade           = 250 * time.Millisecond
	videoToastDuration       = videoToastHold + videoToastSlide
	videoCelebrationDuration = 2 * time.Second
)

type videoDetailFeedback struct {
	text        string
	start       time.Time
	celebration bool
	icons       []string
}

func (v *View) renderVideoDetailFeedback() {
	v.renderFeedbackToast(&v.videoDetail.feedback)
}

func (v *View) renderFeedbackToast(f *videoDetailFeedback) {
	c := ui.Current()
	if f == nil || f.text == "" {
		return
	}
	now := c.Now()
	if f.start.IsZero() {
		f.start = now
	}
	duration := videoToastDuration
	if f.celebration {
		duration = videoCelebrationDuration
	} else if v.reduceMotionEnabled() {
		duration = videoToastHold
	}
	if remaining := f.start.Add(duration).Sub(now); remaining > 0 {
		cancel := c.After(remaining, func() {
			*f = videoDetailFeedback{}
			v.NotifyFeedback()
		})
		ui.OnCleanup(cancel)
	} else {
		*f = videoDetailFeedback{}
		return
	}
	if f.celebration {
		v.videoCelebration(*f)
		return
	}
	d := deriveColors(v.Theme)
	ui.Column().Key("video-toast").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(60), s.Align(s.Center), s.ZIndex(200)).PassThrough(true).Children(func() {
		toastAttrs := []s.Attr{s.Radius(18)}
		if v.Theme.Dark {
			toastAttrs = append(toastAttrs, s.Shadow(s.BoxShadow{
				Y: 12, Blur: 40, Color: withAlpha(v.Theme.Colors.Overlay.Shadow, 0x44),
			}))
		}
		if !v.reduceMotionEnabled() {
			fade := ui.Keyframes([]ui.Keyframe{
				{Value: 0}, {At: videoToastFade, Value: 1},
				{At: videoToastHold, Value: 1}, {At: videoToastHold + videoToastFade, Value: 0},
			}, ui.KeyframeOptions{NonMotion: true})
			pos := ui.Keyframes([]ui.Keyframe{
				{Value: 30}, {At: videoToastSlide, Value: 0, Ease: ui.EaseOut},
				{At: videoToastHold, Value: 0}, {At: videoToastDuration, Value: 30, Ease: ui.EaseOut},
			})
			toastAttrs = append(toastAttrs, ui.LiveOpacity(fade), ui.LivePose(ui.AnimatedPose{Y: pos}))
		}
		toast := ui.Box().Key(f.start).Style(toastAttrs...).Material(glass.Blur{Radius: 25}).PassThrough(true)
		toast.Children(func() {
			ui.Text(f.text).Style(s.FontSize(22), s.TextColor(d.toastText), s.TextAlign(s.Center), s.MaxWidth(func() float32 { return c.Size().Get().Width - 220 }), s.Padding(20, 32), s.Radius(18), s.BorderWidth(1), s.BorderColor(d.toastBorder), s.Background(d.toastFill)).Role(ui.RoleStatus).PassThrough(true)
		})
	})
}

func (v *View) videoCelebration(f videoDetailFeedback) {
	colors := v.Theme.Colors.Accent
	ink := paint(colors.Soft)
	layerAttrs := []s.Attr{
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.Center), s.ZIndex(100),
		ui.GradientFill(ui.RadialGradient{Stops: []ui.GradientStop{
			{Color: withAlpha(colors.Primary, 0x13)}, {Color: s.Transparent, At: 0.60},
		}}),
	}
	if !v.reduceMotionEnabled() {
		fade := ui.Keyframes([]ui.Keyframe{
			{Value: 0}, {At: 450 * time.Millisecond, Value: 1},
			{At: 1260 * time.Millisecond, Value: 1}, {At: 1800 * time.Millisecond, Value: 0},
		}, ui.KeyframeOptions{NonMotion: true})
		scale := ui.Keyframes([]ui.Keyframe{
			{Value: 0.6}, {At: 450 * time.Millisecond, Value: 1.08},
			{At: 1260 * time.Millisecond, Value: 1}, {At: 1800 * time.Millisecond, Value: 1.12},
		})
		layerAttrs = append(layerAttrs, ui.LiveOpacity(fade), ui.LivePose(ui.AnimatedPose{Scale: scale}))
	}
	layer := ui.Box().Key(f.start).Style(layerAttrs...).PassThrough(true)
	icons := f.icons
	if len(icons) == 0 {
		icons = []string{"check"}
	}
	layer.Children(func() {
		ui.Column().Style(s.Gap(26), s.Align(s.Center)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Gap(35)).PassThrough(true).Children(func() {
				for _, icon := range icons {
					ui.Box().Style(s.Width(90), s.Height(90)).PassThrough(true).Children(func() {
						ui.Icon(v.Assets.Icon(icon)).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), s.TextColor(withAlpha(colors.Primary, 0x80))).Blur(15).
							PassThrough(true)
						ui.Icon(v.Assets.Icon(icon)).Style(s.Width(s.Fill), s.Height(s.Fill), s.TextColor(ink)).PassThrough(true)
					})
				}
			})
			ui.Text(f.text).Style(s.FontSize(26), s.LetterSpacing(4), s.TextColor(ink)).Role(ui.RoleStatus).PassThrough(true)
		})
	})
}
