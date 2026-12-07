package tvui

import (
	"math"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	qrSide         = 244
	qrStatusHeight = 28
)

type qrSignIn struct{}

func (qrSignIn) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.authSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderQRSignIn()
	})
}

func (p *PageContext) renderQRSignIn() {
	snapshot, labels, colors := p.host.Auth.SignIn(), p.Assets.Text.Auth, p.Theme.Colors
	entry, _ := p.State.Current()
	title := entry.Auth.QRTitle
	if title == "" {
		title = labels.ScanLogin
	}
	image := p.host.qrImage
	if snapshot.Phase != app.SignInExpired {
		image = p.host.qrCode(snapshot.Challenge.URL)
	}
	if snapshot.Phase == app.SignInWaiting && image == nil {
		snapshot.Phase = app.SignInFailed
	}
	var description string
	switch snapshot.Phase {
	case app.SignInWaiting:
		description = entry.Auth.QRDescription
		if description == "" {
			description = labels.Body
		}
	case app.SignInExpired:
		description = labels.ExpiredBody
	default:
		description = labels.Secure
	}
	actionVisible := snapshot.Phase == app.SignInExpired || snapshot.Phase == app.SignInFailed
	// The modal stays open while its focus moves between the panel and the button.
	moveFocus := p.active && actionVisible != p.host.qrHasAction
	if p.active {
		p.host.qrHasAction = actionVisible
	}
	restart := func() { p.host.Auth.StartSignIn(p.host.dismissAfter(app.SignInQR)) }
	panel := ui.Column().Key("auth-qr").Style(s.Width(s.Fill), s.Align(s.Center))
	if !actionVisible {
		p.bind(panel.Focusable(), app.QRAction, "qr")
		if moveFocus {
			panel.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
	}
	panel.Children(func() {
		ui.Row().Style(s.Height(24), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(24), s.Height(2), s.Radius(1), s.Background(paint(colors.Accent.Soft)))
			ui.Text("SIGN IN").Style(s.FontSize(14), s.FontWeight(500), s.LetterSpacing(3.4), s.TextColor(paint(colors.Accent.Soft)))
			ui.Box().Style(s.Width(24), s.Height(2), s.Radius(1), s.Background(paint(colors.Accent.Soft)))
		})
		ui.Text(title).Style(s.Width(s.Fill), s.Margin(18, 0, 0, 0), s.TextAlign(s.Center), s.FontSize(50), s.FontWeight(600), s.LetterSpacing(1.2))
		ui.Text(description).Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.TextAlign(s.Center), s.FontSize(22), s.LineHeight(1.7), s.TextColor(paint(colors.Text.Secondary)))
		ui.Box().Style(s.Height(38))
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(310), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			switch snapshot.Phase {
			case app.SignInWaiting:
				ui.Box().Style(s.Width(qrSide+16), s.Height(qrSide+16), s.Radius(20), s.Padding(8), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 64, Spread: 0, Color: paint(colors.Overlay.Shadow)})).Children(func() {
					ui.Box().Style(s.Width(qrSide), s.Height(qrSide), s.Radius(12), s.Overflow(s.Clip)).Children(func() {
						ui.Image(image).Style(s.Width(qrSide), s.Height(qrSide)).Label(labels.QR)
					})
				})
				remaining := max(0, int(math.Ceil(time.Until(snapshot.Challenge.ExpiresAt).Seconds())))
				ui.Box().Style(s.Height(28))
				ui.Row().Style(s.Height(qrStatusHeight), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(paint(colors.Accent.Primary)))
					ui.Text(labels.Waiting).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
					ui.Textf("%02d:%02d", remaining/60, remaining%60).Style(s.FontSize(18), s.Margin(0, 0, 0, 6), s.TextColor(paint(colors.Text.Muted)))
				})
			case app.SignInScanned:
				p.authProgress("phone", labels.Scanned, labels.PhoneConfirm)
			case app.SignInSuccess:
				p.authProgress("check", labels.Success, labels.Continuing)
			case app.SignInExpired:
				button := p.expiredQRButton(image, restart)
				if moveFocus {
					button.AutoFocus(ui.FocusOptions{PreventScroll: true})
				}
				// Keep the refresh overlay at the same position as the code.
				ui.Box().Style(s.Height(28 + qrStatusHeight))
			case app.SignInFailed:
				ui.Text(p.authError(snapshot.Error)).Style(s.FontSize(24), s.TextColor(paint(colors.Text.Secondary)))
			default:
				ui.Text(labels.Loading).Style(s.FontSize(23), s.TextColor(paint(colors.Text.Muted)))
			}
		})
		if snapshot.Phase == app.SignInFailed {
			ui.Box().Style(s.Height(24))
			button := p.styledButton(p.Assets.Text.Retry, "refresh", app.QRAction, "qr", restart, p.framelessButtonAppearance()).
				Style(s.AlignSelf(s.Center))
			if moveFocus {
				button.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		}
	})
}

func (p *PageContext) expiredQRButton(image *ui.Bitmap, restart func()) ui.Element {
	labels := p.Assets.Text.Auth
	button := p.button("", app.QRAction, "qr", restart).Label(labels.Refresh).
		Style(s.Width(qrSide), s.Height(qrSide), s.Padding(0), s.Radius(15), s.Overflow(s.Clip), s.AlignSelf(s.Center))
	button.Children(func() {
		if image != nil {
			ui.Image(image).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Opacity(0.13), s.Width(qrSide), s.Height(qrSide)).Cache().Blur(3)
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(18), s.ZIndex(1)).Children(func() {
			ui.Icon(p.Assets.Icon("refresh")).Style(s.Width(42), s.Height(42))
			ui.Text(labels.Expired).Style(s.FontSize(21), s.FontWeight(500))
		})
	})
	return button
}

func (p *PageContext) authProgress(icon, title, note string) {
	colors := p.Theme.Colors
	fill := uint8(0x18)
	if icon == "phone" {
		fill = 0x12
	}
	ui.Box().Style(s.Width(155), s.Height(155), s.Radius(77.5), s.Align(s.Center), s.Justify(s.Center), s.Background(withAlpha(colors.Accent.Primary, fill)), s.BorderWidth(1), s.BorderColor(withAlpha(colors.Accent.Primary, 0x25))).Children(func() {
		ui.Icon(p.Assets.Icon(icon)).Style(s.Width(65), s.Height(65), s.TextColor(paint(colors.Accent.Soft)))
		if icon == "phone" {
			ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Bottom(5), s.Radius(22), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(5), s.BorderColor(paint(colors.Surface.Raised)), s.Background(paint(colors.Accent.Primary)), s.Width(44), s.Height(44)).
				Children(func() {
					ui.Icon(p.Assets.Icon("check")).Style(s.Width(23), s.Height(23), s.TextColor(paint(colors.Accent.Foreground)))
				})
		}
	})
	ui.Box().Style(s.Height(28))
	ui.Text(title).Style(s.FontSize(29), s.FontWeight(450), s.TextColor(paint(colors.Text.Primary)))
	ui.Box().Style(s.Height(12))
	ui.Text(note).Style(s.FontSize(20), s.TextColor(paint(colors.Text.Secondary)))
}

func (v *View) qrCode(payload string) *ui.Bitmap {
	if v.qrPayload == payload {
		return v.qrImage
	}
	v.qrPayload, v.qrImage = payload, nil
	if payload != "" {
		if code, err := qrcode.New(payload, qrcode.Medium); err == nil {
			v.qrImage = ui.NewBitmap(code.Image(qrSide))
		}
	}
	return v.qrImage
}

type accountPicker struct{}

func (accountPicker) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.authSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderAccountPicker()
	})
}

func (p *PageContext) renderAccountPicker() {
	snapshot, labels, modalText := p.host.Auth.Accounts(), p.Assets.Text.Auth, p.Assets.Text.Modal
	colors, d := p.Theme.Colors, p.uiColors()
	entryName := ""
	if entry, ok := p.State.Current(); ok {
		entryName = entry.Name
	}
	if p.host.Catalog != nil && len(snapshot.Accounts) != 0 {
		avatars := make([]string, 0, len(snapshot.Accounts))
		for _, account := range snapshot.Accounts {
			if account.AvatarURL != "" {
				avatars = append(avatars, account.AvatarURL)
			}
		}
		if len(avatars) != 0 {
			p.host.Catalog.PrepareArtwork(avatars)
		}
	}
	p.region("accounts", nil)
	status := ""
	statusColor := paint(colors.Text.Secondary)
	if snapshot.Busy {
		status, statusColor = p.Assets.Text.LoadingTitle, paint(colors.Text.Muted)
	} else if snapshot.Error != "" {
		status = p.authError(snapshot.Error)
	}
	rowCount := len(snapshot.Accounts)
	if status != "" {
		rowCount++
	}
	listHeight := min(float32(max(rowCount, 1))*96+8, 560)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.drawerHeader("PROFILE \u00b7 SWITCH", labels.Accounts, entryName, labels.AccountsNote)
		ui.ScrollView().TrackScroll(p.scroll()).Key("saved-accounts").Style(s.Width(s.Fill), s.Height(listHeight), s.Padding(0, 0, 8, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for _, acc := range snapshot.Accounts {
					account := acc
					selected := account.ID == snapshot.CurrentID
					id := app.AccountFocus(account.ID)
					row := ui.Button("").Key(string(id)).Label(account.Name).Style(
						s.Width(s.Fill), s.Height(84), s.Margin(0, 0, 10, 0), s.Padding(0, 22), s.Radius(16), s.BorderWidth(1),
						ui.Animate(&focusColorShadowTransition),
						p.videoFocusShadowStyle(id),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							col, dd := th.Colors, deriveColors(th)
							bg, fg := dd.subtleFill, paint(col.Text.Primary)
							border := s.Transparent
							if selected {
								bg = withAlpha(col.Accent.Primary, 0x16)
								border = withAlpha(col.Accent.Soft, 0x2b)
							}
							if p.isFocused(id) {
								bg, fg = paint(col.Focus.Background), paint(col.Focus.Foreground)
								border = s.Transparent
							}
							return s.Of(s.BorderColor(border), s.Background(bg), s.TextColor(fg))
						}),
					).OnClick(func() {
						p.dispatch(func() {
							p.host.Auth.SelectAccount(account.ID, p.host.dismissAfter(app.AccountPicker))
						})
					})
					p.bind(row, id, "accounts")
					row.Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(18)).Children(func() {
							portraitMemo := ui.NewMemo(func() ui.ImageSource {
								if selected && p.host.avatarSig != nil {
									if av := p.host.avatarSig.Get(); av != nil {
										return av
									}
								}
								if account.AvatarURL != "" {
									p.host.catalogSig.Get()
									if img := p.catalogCover(account.AvatarURL); img != nil {
										return img
									}
								}
								return nil
							})
							avStart, avEnd, avFg := d.avatarStart, d.avatarEnd, paint(colors.Text.Primary)
							if selected {
								avStart, avEnd, avFg = paint(colors.Accent.Soft), paint(colors.Accent.Strong), paint(colors.Accent.Foreground)
							}
							ui.Show(func() bool { return portraitMemo.Get() != nil }, func() {
								ui.Box().Style(
									s.Width(48), s.Height(48), s.Radius(24), s.NoShrink(true), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center),
									s.BorderWidth(1), s.BorderColor(d.avatarBorder),
								).Children(func() {
									ui.Image(portraitMemo).Fit(ui.Cover).Key("acct-avatar-"+account.ID).Style(s.Width(s.Fill), s.Height(s.Fill))
								})
							}, func() {
								ui.Box().Style(
									s.Width(48), s.Height(48), s.Radius(24), s.NoShrink(true), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center),
									ui.GradientFill(ui.LinearGradient{From: avStart, To: avEnd, Angle: 135}),
								).Children(func() {
									ui.Text(accountInitial(account.Name)).Style(s.FontSize(20), s.FontWeight(600), s.TextColor(avFg))
								})
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(account.Name).Style(s.MaxLines(1), s.FontSize(22), s.FontWeight(550))
								sub := modalText.SwitchNote
								if selected {
									sub = modalText.ActiveNote
								}
								ui.Text(sub).Style(s.MaxLines(1), s.FontSize(15), s.TextColor(func() s.Color {
									th := p.currentTheme()
									if p.isFocused(id) {
										return deriveColors(th).focusSubtext
									}
									return paint(th.Colors.Text.Muted)
								}))
							})
							if selected {
								ui.Show(func() bool { return !p.isFocused(id) }, func() {
									ui.Text(modalText.Current).Style(s.Padding(5, 12), s.Radius(999), s.FontSize(13), s.Background(withAlpha(colors.Accent.Primary, 0x28)), s.TextColor(paint(colors.Accent.Soft)))
								}, func() {
									ui.Icon(p.Assets.Icon("check")).Style(s.Width(22), s.Height(22))
								})
							}
						})
					})
				}
				if status != "" {
					ui.Text(status).Style(s.Margin(10, 0, 0, 0), s.FontSize(20), s.TextColor(statusColor))
				}
			})
		})
		ui.Row().Style(s.Margin(18, 0, 0, 0)).Children(func() {
			p.styledButton(labels.Add, "plus", app.AccountAdd, "accounts", p.host.openSignIn, p.drawerButtonAppearance())
		})
		ui.Spacer().Style(s.Grow(1))
		p.drawerFooter(modalText.HintSelect, modalText.HintConfirm)
	})
}

type signOutDialog struct{}

func (signOutDialog) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		labels := cp.Assets.Text.Auth
		cp.region("sign-out", nil)
		ui.Column().Style(s.Width(s.Fill), s.Font(cp.uiFont)).Lang(cp.langTag()).Children(func() {
			cp.framelessHeader("ACCOUNT \u00b7 SIGN OUT", "user", labels.SignOutTitle, labels.SignOutNote)
			ui.Row().Style(s.Margin(40, 0, 0, 0), s.Gap(16)).Children(func() {
				cp.styledButton(labels.SignOut, "", app.ConfirmExit, "sign-out", func() {
					id := signOutID(v.Auth.Accounts())
					p.State.Back()
					p.State.Focus = app.AccountAction
					v.Auth.SignOut(id)
				}, cp.framelessButtonAppearance())
				cp.styledButton(labels.SignOutCancel, "", app.CloseModal, "sign-out", func() { p.State.Back() }, cp.framelessButtonAppearance())
			})
		})
	})
}

func accountInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return string(unicode.ToUpper(r))
	}
	return "?"
}

func signOutID(snapshot app.AccountsSnapshot) string {
	if snapshot.CurrentID != "" {
		return snapshot.CurrentID
	}
	return snapshot.SelectedID
}

func isSignInPage(page app.Page) bool {
	return page == app.SignInQR || page == app.SignInCredentials
}

func (p *PageContext) signInActionLabel() string {
	if entry, ok := p.State.Current(); ok && entry.SupportsCredentials() && !entry.SupportsQRCode() {
		return p.Assets.Text.Auth.CredentialsLogin
	}
	return p.Assets.Text.Auth.ScanLogin
}

func (v *View) PromptSignIn() { v.dispatch(v.openSignIn) }

func (v *View) openSignIn() {
	if entry, ok := v.State.Current(); ok && entry.SupportsCredentials() && !entry.SupportsQRCode() {
		if !v.Auth.Accounts().Ready || v.Auth.Accounts().Busy {
			return
		}
		v.credDraft.clear()
		v.Auth.CancelSignIn()
		if v.State.Page == app.AccountPicker {
			v.State.Back()
		}
		v.State.Push(app.Route{Page: app.SignInCredentials})
		return
	}
	if v.Auth.StartSignIn(v.dismissAfter(app.SignInQR)) {
		if v.State.Page == app.AccountPicker {
			v.State.Back()
		}
		v.State.Push(app.Route{Page: app.SignInQR})
	}
}

func (v *View) dismissAfter(page app.Page) func() {
	return func() {
		if v.State.Page != page {
			return
		}
		var resume func()
		var resumeCreator func()
		var resumeSeries func()
		var resumePlayer func()
		if isSignInPage(page) {
			resume = v.videoDetail.signInAction
			if v.creator != nil {
				resumeCreator = v.creator.signInAction
			}
			resumeSeries = v.series.signInAction
			resumePlayer = v.player.content.afterLogin
		}
		v.dispatch(func() {
			v.State.Back()
			if v.State.Page == app.Account {
				v.State.Focus = app.AccountAction
			}
		})
		if resume != nil {
			v.resumeVideoAfterSignIn(resume)
		}
		if resumeCreator != nil {
			v.resumeCreatorAfterSignIn(resumeCreator)
		}
		if resumeSeries != nil {
			v.resumeSeriesAfterSignIn(resumeSeries)
		}
		if resumePlayer != nil && v.State.Page == app.Player {
			v.dispatch(resumePlayer)
		}
	}
}

func (p *PageContext) authError(code provider.ErrorCode) string {
	switch code {
	case provider.Network, provider.Timeout, provider.RateLimited:
		return p.Assets.Text.Auth.NetworkFailed
	case provider.NeedsSignIn, provider.Expired:
		return p.Assets.Text.Auth.AccountExpired
	default:
		return p.Assets.Text.Auth.Failed
	}
}

func (p *PageContext) requestError(code provider.ErrorCode) string {
	switch code {
	case provider.RateLimited:
		return p.Assets.Text.Home.RateLimited
	case provider.Network, provider.Timeout:
		return p.Assets.Text.Plugins.InstallErrNetwork
	case provider.NeedsSignIn, provider.Expired:
		return p.Assets.Text.Auth.AccountExpired
	default:
		return p.Assets.Text.Detail.UpdateFailed
	}
}
