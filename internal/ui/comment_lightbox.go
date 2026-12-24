package tvui

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

const (
	commentLightboxRegion             = "comment-lightbox"
	commentLightboxStage  app.FocusID = "comment-lightbox/stage"
)

type commentLightboxState struct {
	images      []provider.CommentImage
	index       int
	returnFocus app.FocusID
}

func (v *View) openCommentLightbox(images []provider.CommentImage, index int, returnFocus app.FocusID) {
	if len(images) == 0 {
		return
	}
	index = min(max(0, index), len(images)-1)
	v.ensureSignals()
	v.commentLightbox = &commentLightboxState{
		images:      slices.Clone(images),
		index:       index,
		returnFocus: returnFocus,
	}
	if v.State != nil {
		v.State.Focus = commentLightboxStage
		v.State.Area = app.ContentArea
		v.reveal = false
	}
	v.prepareLightboxArtwork()
	bumpSignal(v.lightboxSig)
	v.syncFocusSignals(false)
}

func (v *View) closeCommentLightbox() bool {
	if v.commentLightbox == nil {
		return false
	}
	ret := v.commentLightbox.returnFocus
	v.commentLightbox = nil
	v.pruneCatalogBitmaps()
	if v.State != nil && ret != "" {
		v.State.Focus = ret
		v.State.Area = app.ContentArea
		v.reveal = true
	}
	bumpSignal(v.lightboxSig)
	v.syncFocusSignals(true)
	return true
}

func (v *View) clearCommentLightbox() {
	if v.commentLightbox == nil {
		return
	}
	v.commentLightbox = nil
	v.pruneCatalogBitmaps()
	bumpSignal(v.lightboxSig)
}

func (v *View) stepCommentLightbox(delta int) bool {
	lb := v.commentLightbox
	if lb == nil || len(lb.images) == 0 {
		return false
	}
	next := min(max(0, lb.index+delta), len(lb.images)-1)
	if next == lb.index {
		return true
	}
	lb.index = next
	v.prepareLightboxArtwork()
	bumpSignal(v.lightboxSig)
	return true
}

func commentImageBackdropLocation(img provider.CommentImage) string {
	if img.FullURL != "" {
		return img.FullURL
	}
	return img.URL
}

func (v *View) lightboxBackdropURLs() []string {
	lb := v.commentLightbox
	if lb == nil || len(lb.images) == 0 {
		return nil
	}
	urls := make([]string, 0, 3)
	add := func(idx int) {
		if idx < 0 || idx >= len(lb.images) {
			return
		}
		if full := commentImageBackdropLocation(lb.images[idx]); full != "" {
			urls = append(urls, full)
		}
	}
	add(lb.index)
	add(lb.index + 1)
	add(lb.index - 1)
	return urls
}

func (v *View) prepareLightboxArtwork() {
	lb := v.commentLightbox
	if lb == nil || v.Catalog == nil || len(lb.images) == 0 {
		return
	}
	if backdrops := v.lightboxBackdropURLs(); len(backdrops) > 0 {
		v.Catalog.PrepareBackdrops(backdrops)
	}
	thumbs := make([]string, 0, len(lb.images))
	for _, img := range lb.images {
		if loc, backdrop := commentImageThumbSource(img); loc != "" && !backdrop {
			thumbs = append(thumbs, loc)
		}
	}
	if len(thumbs) > 0 {
		v.Catalog.PrepareArtwork(thumbs)
	}
}

func lightboxControlPalette(th theme.Theme) (fill, border, ink, shadow style.Color) {
	c := th.Colors
	if th.Dark {
		return withAlpha(c.Surface.Raised, 0xc8),
			withAlpha(c.Text.Primary, 0x2a),
			paint(c.Text.Primary),
			withAlpha(c.Overlay.Shadow, 0x66)
	}
	return withAlpha(c.Surface.Raised, 0xd8),
		withAlpha(c.Text.Primary, 0x20),
		paint(c.Text.Primary),
		withAlpha(c.Overlay.Shadow, 0x26)
}

func commentLightboxFrameSize(imgW, imgH int, maxW, maxH float32) (float32, float32) {
	maxW = max(float32(320), maxW)
	maxH = max(float32(240), maxH)
	if imgW <= 0 || imgH <= 0 {
		return maxW, maxH
	}
	scale := min(maxW/float32(imgW), maxH/float32(imgH))
	return max(float32(1), float32(imgW)*scale), max(float32(1), float32(imgH)*scale)
}

func (p *PageContext) lightboxActiveImageSize(lb *commentLightboxState) (int, int) {
	if lb == nil || lb.index < 0 || lb.index >= len(lb.images) {
		return 0, 0
	}
	cur := lb.images[lb.index]
	if full := commentImageBackdropLocation(cur); full != "" {
		if art := p.catalogArtwork(catalogImageKey{location: full, backdrop: true}); art != nil && art.Image != nil {
			b := art.Image.Bounds()
			if b.Dx() > 0 && b.Dy() > 0 {
				return b.Dx(), b.Dy()
			}
		}
	}
	if cur.URL != "" {
		if art := p.catalogArtwork(catalogImageKey{location: cur.URL}); art != nil && art.Image != nil {
			b := art.Image.Bounds()
			if b.Dx() > 0 && b.Dy() > 0 {
				return b.Dx(), b.Dy()
			}
		}
	}
	return cur.Width, cur.Height
}

func (v *View) renderCommentLightbox() {
	c := ui.Current()
	scope := newFocusScope()
	v.focus.pushScope(scope)
	ui.OnCleanup(func() { v.focus.popScope(scope) })

	sz := c.Size().Peek()
	loc := app.Location{}
	if v.State != nil {
		loc = v.State.Location
	}
	page := v.context(loc, scope, true, sz.Width, sz.Height)
	page.left = focusDestination{}
	page.region(commentLightboxRegion, focusEdges{})
	reduceMotion := v.reduceMotionEnabled()

	ui.Overlay(func() {
		// Theme-aware frosted backdrop scrim + subtle glow matching MikuTV frameless modals
		// (underlying root screen / player video frame is GPU-blurred via View.modalBlur).
		ui.Box().Key("comment-lightbox-scrim").Style(
			style.Position(style.Absolute),
			style.Left(0),
			style.Top(0),
			framelessTransition.fadeAttr(reduceMotion),
			style.Dynamic(func() style.Attr {
				d := page.colors()
				cur := c.Size().Get()
				return style.Of(style.Background(d.framelessScrim), style.Width(cur.Width), style.Height(cur.Height))
			}),
		)

		ui.Box().Key("comment-lightbox-glow").Style(
			style.Position(style.Absolute),
			style.Left(0),
			style.Top(0),
			style.Dynamic(func() style.Attr {
				d := page.colors()
				cur := c.Size().Get()
				return style.Of(
					ui.GradientFill(ui.LinearGradient{
						Angle: 155,
						Stops: []ui.GradientStop{
							{Color: d.framelessGlow, At: 0},
							{Color: style.Transparent, At: 0.55},
						},
					}),
					style.Width(cur.Width),
					style.Height(cur.Height),
				)
			}),
		)

		root := ui.Box().Key("comment-lightbox-root").Style(
			style.Position(style.Absolute),
			style.Left(0),
			style.Top(0),
			style.Align(style.Center),
			style.Justify(style.Center),
			framelessTransition.attr(reduceMotion),
			style.Dynamic(func() style.Attr {
				cur := c.Size().Get()
				return style.Of(style.Width(cur.Width), style.Height(cur.Height))
			}),
		).Modal()

		root.Children(func() {
			imgMemo := ui.NewMemo(func() ui.ImageSource {
				v.lightboxSig.Get()
				v.artworkSig.Get()
				lb := v.commentLightbox
				if lb == nil || lb.index < 0 || lb.index >= len(lb.images) {
					return nil
				}
				cur := lb.images[lb.index]
				if full := commentImageBackdropLocation(cur); full != "" {
					if bmp := page.catalogBitmap(catalogImageKey{location: full, backdrop: true}); bmp != nil {
						return bmp
					}
				}
				if cur.URL != "" {
					if bmp := page.catalogCover(cur.URL); bmp != nil {
						return bmp
					}
				}
				return nil
			})

			stage := ui.Button("").Key(string(commentLightboxStage)).Label("Image").Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.BorderWidth(0),
				style.BorderColor(style.Transparent),
				style.Background(style.Transparent),
				style.Align(style.Center),
				style.Justify(style.Center),
			)
			page.bindDirection(stage, commentLightboxStage, commentLightboxRegion, func(direction app.Direction) bool {
				switch direction {
				case app.Left:
					return v.stepCommentLightbox(-1)
				case app.Right:
					return v.stepCommentLightbox(1)
				default:
					return true
				}
			})
			stage.Children(func() {
				ui.Show(func() bool { return imgMemo.Get() != nil }, func() {
					ui.Box().Key("comment-lightbox-frame").Style(
						style.Radius(16),
						style.Overflow(style.Clip),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Dynamic(func() style.Attr {
							v.lightboxSig.Get()
							v.artworkSig.Get()
							th := page.currentTheme()
							cur := c.Size().Get()
							imgW, imgH := page.lightboxActiveImageSize(v.commentLightbox)
							w, h := commentLightboxFrameSize(imgW, imgH, cur.Width-220, cur.Height-190)
							shadowAlpha := uint8(0x66)
							if !th.Dark {
								shadowAlpha = 0x38
							}
							return style.Of(
								style.Width(w),
								style.Height(h),
								style.Shadow(style.BoxShadow{Y: 24, Blur: 68, Color: withAlpha(th.Colors.Overlay.Shadow, shadowAlpha)}),
							)
						}),
					).Children(func() {
						ui.Image(imgMemo).Fit(ui.Contain).Key("comment-lightbox-image").Style(
							style.Width(style.Fill),
							style.Height(style.Fill),
						)
					})
				}, func() {
					page.loadingSpinner(44)
				})
			})

			ui.DynamicOn(func() [2]int {
				v.lightboxSig.Get()
				lb := v.commentLightbox
				if lb == nil {
					return [2]int{}
				}
				return [2]int{lb.index, len(lb.images)}
			}, func(state [2]int) {
				idx, total := state[0], state[1]
				if total <= 1 {
					return
				}
				// MyGo Element.Material replaces Background on the same node, so keep
				// glass.Blur on the outer shell and paint the theme-aware translucent
				// tint + border on the inner container for crisp contrast in Dark & Light themes.
				pillShadowAttr := style.Dynamic(func() style.Attr {
					_, _, _, shadow := lightboxControlPalette(page.currentTheme())
					return style.Shadow(style.BoxShadow{Y: 10, Blur: 32, Color: shadow})
				})
				pillSurfaceAttr := style.Dynamic(func() style.Attr {
					fill, border, _, _ := lightboxControlPalette(page.currentTheme())
					return style.Of(
						style.Background(fill),
						style.BorderWidth(1),
						style.BorderColor(border),
					)
				})
				inkFn := func() style.Color {
					_, _, ink, _ := lightboxControlPalette(page.currentTheme())
					return ink
				}
				chevronTopAttr := style.Dynamic(func() style.Attr {
					return style.Top(max(float32(0), c.Size().Get().Height/2-28))
				})

				if idx > 0 {
					ui.Box().Key("comment-lightbox-prev").Style(
						style.Position(style.Absolute),
						style.Left(42),
						chevronTopAttr,
						style.Width(56),
						style.Height(56),
						style.Radius(28),
						style.Overflow(style.Clip),
						pillShadowAttr,
					).Material(glass.Blur{Radius: 25}).IgnoreInput(true).Children(func() {
						ui.Box().Style(
							style.Width(style.Fill),
							style.Height(style.Fill),
							style.Radius(28),
							style.Align(style.Center),
							style.Justify(style.Center),
							pillSurfaceAttr,
						).Children(func() {
							ui.Text("\u2039").Style(style.FontSize(34), style.FontWeight(500), style.Y(-2), style.TextColor(inkFn))
						})
					})
				}
				if idx+1 < total {
					ui.Box().Key("comment-lightbox-next").Style(
						style.Position(style.Absolute),
						style.Right(42),
						chevronTopAttr,
						style.Width(56),
						style.Height(56),
						style.Radius(28),
						style.Overflow(style.Clip),
						pillShadowAttr,
					).Material(glass.Blur{Radius: 25}).IgnoreInput(true).Children(func() {
						ui.Box().Style(
							style.Width(style.Fill),
							style.Height(style.Fill),
							style.Radius(28),
							style.Align(style.Center),
							style.Justify(style.Center),
							pillSurfaceAttr,
						).Children(func() {
							ui.Text("\u203a").Style(style.FontSize(34), style.FontWeight(500), style.Y(-2), style.TextColor(inkFn))
						})
					})
				}
				ui.Row().Key("comment-lightbox-counter-bar").Style(
					style.Position(style.Absolute),
					style.Left(0),
					style.Right(0),
					style.Bottom(36),
					style.Justify(style.Center),
					style.Align(style.Center),
				).IgnoreInput(true).Children(func() {
					ui.Box().Key("comment-lightbox-counter").Style(
						style.Radius(22),
						style.Overflow(style.Clip),
						pillShadowAttr,
					).Material(glass.Blur{Radius: 25}).IgnoreInput(true).Children(func() {
						ui.Row().Style(
							style.Padding(9, 24),
							style.Radius(22),
							style.Align(style.Center),
							style.Justify(style.Center),
							pillSurfaceAttr,
						).Children(func() {
							ui.Text(fmt.Sprintf("%d / %d", idx+1, total)).Style(
								style.FontSize(20),
								style.FontWeight(600),
								style.FontFeatures("tnum"),
								style.TextColor(inkFn),
							)
						})
					})
				})
			})
		})
	})
}
