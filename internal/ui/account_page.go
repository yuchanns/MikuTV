package tvui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

type accountPage struct{}

const (
	accountTextStroke = 0.018
	accountHeader     = "account-header"
	accountProfile    = "account-profile"
	accountBenefits   = "account-benefits"
	accountShortcuts  = "account-shortcuts"
	accountSync       = "account-sync"
	accountFooter     = "account-footer"
)

func accountText(text string, size float32, color s.Color) ui.Element {
	// Match the browser's stroke coverage at TV pixel density.
	return ui.Text(text).Style(s.FontSize(size), s.TextColor(color), ui.TextStroke(size*accountTextStroke, color))
}

func (p *PageContext) accountButton(label, icon string, id app.FocusID, region string, action func(), style buttonAppearance) ui.Element {
	style.textStroke = style.fontSize * accountTextStroke
	return p.styledButton(label, icon, id, region, action, style)
}

func (accountPage) Render(p *PageContext) {
	v := p.host
	type accountPageKey struct {
		authRev       uint64
		activityRev   uint64
		privateMsgRev uint64
		entryID       string
		entriesRev    uint64
		colors        uiColors
		localeRev     uint64
	}
	ui.DynamicOn(func() accountPageKey {
		return accountPageKey{
			authRev:       v.authSig.Get(),
			activityRev:   v.activitySig.Get(),
			privateMsgRev: v.privateMsgSig.Get(),
			entryID:       v.entrySig.Get(),
			entriesRev:    v.entriesSig.Get(),
			colors:        p.colors(),
			localeRev:     v.localeSig.Get().rev,
		}
	}, func(accountPageKey) {
		cp := *p
		cp.Theme = v.Theme
		cp.renderAccount()
	})
}

func (p *PageContext) renderAccount() {
	if p.active && p.State.Focus == "" {
		p.State.Focus, p.State.Area = app.AccountAction, app.ContentArea
		p.host.reveal = true
	}
	labels, colors := p.Assets.Text.Auth, p.Theme.Colors
	entry, _ := p.State.Current()
	subtitle := entry.Auth.AccountSubtitle
	if subtitle == "" {
		subtitle = entry.Name
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(139), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		ui.Column().Style(s.Padding(1, 0, 0, 0), s.Gap(20)).Children(func() {
			accountText(labels.AccountTitle, 54, paint(colors.Text.Primary)).Style(s.Height(75), s.FontWeight(550), s.LetterSpacing(2))
			accountText(subtitle, 22, paint(colors.Text.Muted)).Style(s.LineHeight(1.7))
		})
		p.accountInbox()
	})
	p.region(accountHeader, focusEdges{app.Down: {Focus: app.AccountAction}})
	p.region(accountProfile, focusEdges{app.Up: {Focus: app.AccountInbox}})
	snapshot := p.host.Auth.Accounts()
	if account, ok := currentAccount(snapshot); ok {
		p.connectedAccount(account, snapshot)
	} else {
		p.guestAccount(entry, snapshot)
	}
}

func (p *PageContext) guestAccount(entry app.Entry, snapshot app.AccountsSnapshot) {
	const cardHeight = 500
	labels, colors := p.Assets.Text.Auth, p.Theme.Colors
	base := paint(colors.Surface.Panel)
	title := entry.Auth.GuestTitle
	if title == "" {
		title = p.Assets.Text.Nav[app.Account]
	}
	ui.Box().Key("account-guest").Style(s.Width(s.Fill), s.Height(cardHeight), s.Font(p.uiFont()), s.Radius(24), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(paint(colors.Border.Subtle)), s.Background(base)).Lang(p.langTag()).
		Children(func() {
			if artwork := p.Assets.AccountArtwork(entry.ID); artwork != nil {
				artworkWidth := (p.Width - 186) * 0.63
				ui.Image(func() ui.ImageSource { return artwork }).
					Fit(ui.Cover).ObjectPosition(0.5, 0.42).Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(artworkWidth), s.Height(cardHeight), s.Opacity(0.84))
				ui.Box().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(artworkWidth), s.Height(cardHeight), s.ZIndex(1), ui.GradientFill(ui.LinearGradient{
					Angle: 90, Stops: []ui.GradientStop{
						{Color: base},
						{Color: withAlpha(colors.Surface.Panel, 0x7d), At: 0.4},
						{Color: withAlpha(colors.Surface.Panel, 0), At: 1},
					},
				}))
			}
			ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.ZIndex(2), s.Padding(50, 58)).Children(func() {
				ui.Box().Style(s.Width(70), s.Height(70), s.Align(s.Center), s.Justify(s.Center), s.Radius(35), s.Background(withAlpha(colors.Text.Primary, 0x0b))).Children(func() {
					ui.Icon(p.Assets.Icon("user")).Style(s.Width(35), s.Height(35), s.TextColor(paint(colors.Text.Secondary)))
				})
				ui.Box().Style(s.Height(28))
				ui.Text(title).Style(s.MinHeight(63), s.FontSize(45), s.FontWeight(600))
				if note := entry.Auth.GuestDescription; note != "" {
					ui.Box().Style(s.Height(22))
					ui.Text(note).Style(s.FontSize(23), s.LineHeight(1.8), s.TextColor(paint(colors.Text.Secondary)))
				}
				ui.Box().Style(s.Height(30))
				ui.Row().Style(s.Gap(16)).Children(func() {
					label, action := p.signInActionLabel(), p.host.openSignIn
					if !snapshot.Ready && !snapshot.Busy {
						label, action = p.Assets.Text.Retry, p.host.Auth.Load
					}
					p.actionButton(label, "user", app.AccountAction, accountProfile, action)
					if len(snapshot.Accounts) != 0 {
						p.actionButton(labels.Accounts, "user", app.AccountSwitch, accountProfile, p.openAccountPicker)
					}
				})
				if snapshot.Error != "" {
					ui.Text(p.authError(snapshot.Error)).Style(s.FontSize(19), s.TextColor(paint(colors.Text.Secondary)))
				}
			})
		})
}

func (p *PageContext) connectedAccount(account provider.Account, snapshot app.AccountsSnapshot) {
	p.accountFocusRegions()
	ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		ui.Row().Key("connected-account").Style(s.Width(s.Fill), s.Gap(35)).Children(func() {
			p.accountProfile(account)
			if account.Card.Title != "" {
				p.accountInfoCard(account.Card)
			}
		})
		p.accountSync()
		p.accountFooter(snapshot)
	})
}

func (p *PageContext) accountFocusRegions() {
	profile := focusDestination{Focus: app.AccountAction}
	inbox := focusDestination{Focus: app.AccountInbox}
	exit := focusDestination{Focus: app.AccountExit}
	lower, aboveExit := exit, profile
	if activity := p.host.Activity; activity != nil && activity.Available(provider.AccountHistory) {
		lower = focusDestination{Focus: app.AccountSync}
		aboveExit = lower
	}
	shortcuts := profile
	for _, section := range librarySections {
		if p.host.Activity != nil && p.host.Activity.Available(section) {
			shortcuts = focusDestination{Region: accountShortcuts}
			break
		}
	}
	next := lower
	if shortcuts.Region != "" {
		next = shortcuts
		if aboveExit.Focus == profile.Focus && aboveExit.Region == profile.Region {
			aboveExit = shortcuts
		}
	}
	p.region(accountProfile, focusEdges{app.Up: inbox, app.Right: {Focus: app.AccountInfo}, app.Down: next})
	p.region(accountBenefits, focusEdges{app.Left: profile, app.Up: inbox, app.Down: next})
	p.region(accountShortcuts, focusEdges{app.Up: profile, app.Down: lower})
	p.region(accountSync, focusEdges{app.Up: shortcuts, app.Down: exit})
	p.region(accountFooter, focusEdges{app.Up: aboveExit})
}

func (p *PageContext) accountProfile(account provider.Account) {
	labels, colors, d := p.Assets.Text.Auth, p.Theme.Colors, p.uiColors()
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(345), s.Radius(22), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(d.subtleBorder), s.Background(d.subtleFill)).Children(func() {
		ui.Image(p.host.profileGlow).Fit(ui.FillBox).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.ZIndex(1), s.Padding(43, 184, 30, 35), s.Gap(25), s.Align(s.Center)).Children(func() {
			p.accountAvatar(account, 102, 46)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				accountText(labels.Connected, 17, paint(colors.Text.Muted)).Style(s.Height(20))
				ui.Box().Style(s.Height(10))
				accountText(account.Name, 43, paint(colors.Text.Primary)).Style(s.Height(51), s.FontWeight(500), s.LetterSpacing(0.2), s.MaxLines(1))
				if badge := account.Badge; badge.Text != "" {
					ui.Box().Style(s.Height(20))
					ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
						if badge.Icon != "" {
							ui.Icon(p.Assets.Icon(badge.Icon)).Style(s.Width(16), s.Height(16), s.TextColor(paint(colors.Text.Secondary)))
						}
						accountText(badge.Text, 15, paint(colors.Text.Secondary)).Style(s.MaxLines(1))
					})
				}
			})
		})
		p.accountButton(labels.Accounts, "user", app.AccountAction, accountProfile, p.openAccountPicker, buttonAppearance{
			height: 50, padding: 16, radius: 25, fontSize: 17, fontWeight: 400, iconSize: 19, iconGap: 9,
			foreground: paint(colors.Text.Secondary), border: d.subtleBorder,
		}).Style(s.Position(s.Absolute), s.Right(33), s.Top(67), s.ZIndex(1))
		p.accountShortcuts()
	})
}

func (p *PageContext) accountInbox() {
	activity := p.host.Activity
	hasNotifications := activity != nil && activity.Available(provider.AccountNotifications)
	hasPrivate := p.host.PrivateMessages != nil && p.host.PrivateMessages.Available()
	if !hasNotifications && !hasPrivate {
		return
	}
	labels, d := p.Assets.Text.Activity, p.uiColors()
	label, accessible := labels.Messages, labels.Messages
	totalUnread := 0
	if hasNotifications {
		snapshot := activity.Snapshot(provider.AccountQuery{Section: provider.AccountNotifications, Summary: true})
		if unread := snapshot.Page.Unread; unread != nil && *unread > 0 {
			totalUnread += *unread
		}
	}
	if hasPrivate {
		totalUnread += p.host.PrivateMessages.UnreadCount()
	}
	if totalUnread > 0 {
		label += " \u00b7 " + strconv.Itoa(totalUnread)
		accessible = fmt.Sprintf(labels.MessagesUnread, totalUnread)
	}
	p.accountButton(label, "comment", app.AccountInbox, accountHeader, func() {
		if hasNotifications {
			p.host.messagesTab = messagesTabNotifications
			activity.SetFilter(provider.NoticeAll)
		} else {
			p.host.messagesTab = messagesTabPrivate
		}
		p.State.Push(app.Route{Page: app.AccountMessages})
	}, buttonAppearance{
		height: 53, padding: 23, radius: 12, fontSize: 20, fontWeight: 550, iconSize: 28, iconGap: 13,
		background: d.secondaryFill, foreground: d.secondaryText,
		border: d.secondaryBorder,
	}).Label(accessible).Style(s.Position(s.Absolute), s.Right(0), s.Top(25))
}

func (p *PageContext) accountShortcuts() {
	activity := p.host.Activity
	sections := make([]provider.AccountSection, 0, len(librarySections))
	for _, section := range librarySections {
		if activity.Available(section) {
			sections = append(sections, section)
		}
	}
	if len(sections) == 0 {
		return
	}
	l, colors, d := p.Assets.Text.Activity, p.Theme.Colors, p.uiColors()
	ui.Column().Style(s.Position(s.Absolute), s.Left(35), s.Right(35), s.Top(205), s.ZIndex(1), s.Gap(25)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.subtleBorder))
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(len(sections), s.Fr(1))), s.Gap(12)).Children(func() {
			for _, section := range sections {
				_, icon := l.section(section)
				label := p.librarySectionLabel(section)
				query := provider.AccountQuery{Section: section}
				snapshot := activity.Snapshot(query)
				value := l.Unavailable
				if snapshot.Phase == app.CatalogReady {
					value = strconv.Itoa(len(snapshot.Page.Rows))
					if snapshot.Page.Total != nil {
						value = strconv.Itoa(*snapshot.Page.Total)
					} else if snapshot.Page.NextCursor != "" {
						value += "+"
					}
				}
				id := app.FocusID("account/shortcut/" + section)
				button := p.styledButton("", "", id, accountShortcuts, func() {
					p.State.Push(libraryRoute(section))
				}, buttonAppearance{height: 77, padding: 14, radius: 12, fontSize: 25,
					foreground: paint(colors.Text.Primary)}).Style(s.Width(s.Fill)).Label(label + " " + value)
				button.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
						ui.Box().Style(s.Width(25), s.Height(23), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(p.Assets.Icon(icon)).Style(s.Width(23), s.Height(23), s.TextColor(func() s.Color {
								th := p.currentTheme()
								if p.isFocused(id) {
									return deriveColors(th).focusSubtext
								}
								return paint(th.Colors.Text.Secondary)
							}))
						})
						ui.Column().Style(s.Align(s.Start)).Children(func() {
							ui.Text(value).Style(s.FontSize(25), s.FontWeight(450), s.Dynamic(func() s.Attr {
								th := p.currentTheme()
								col := paint(th.Colors.Text.Primary)
								if p.isFocused(id) {
									col = paint(th.Colors.Focus.Foreground)
								}
								return s.Of(s.TextColor(col), ui.TextStroke(25*accountTextStroke, col))
							}))
							ui.Text(label).Style(s.FontSize(15), s.Dynamic(func() s.Attr {
								th := p.currentTheme()
								col := paint(th.Colors.Text.Muted)
								if p.isFocused(id) {
									col = deriveColors(th).focusSubtext
								}
								return s.Of(s.TextColor(col), ui.TextStroke(15*accountTextStroke, col))
							}))
						})
					})
				})
			}
		})
	})
}

func (p *PageContext) accountSync() {
	activity := p.host.Activity
	if !activity.Available(provider.AccountHistory) {
		ui.Box().Style(s.Height(198))
		return
	}
	labels, colors, d := p.Assets.Text.Activity, p.Theme.Colors, p.uiColors()
	status := labels.SyncOff
	paused := activity.Snapshot(provider.AccountQuery{Section: provider.AccountHistory}).Page.Paused
	if activity.HistorySync() && (paused == nil || !*paused) {
		status = labels.SyncOn
	}
	ui.Box().Style(s.Height(34))
	ui.Row().Style(s.Width(s.Fill), s.Height(130), s.Padding(31, 34), s.Align(s.Center), s.Radius(19), s.BorderWidth(1), s.BorderColor(d.subtleBorder), s.Background(d.subtleFill)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Gap(23), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(49), s.Height(49), s.Radius(24.5), s.Align(s.Center), s.Justify(s.Center), s.Background(withAlpha(colors.Text.Secondary, 0x12))).Children(func() {
				ui.Icon(p.Assets.Icon("history")).Style(s.Width(25), s.Height(25), s.TextColor(paint(colors.Text.Secondary)))
			})
			ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
				foreground := paint(colors.Text.Primary)
				ui.Text(status).Style(s.FontSize(23), s.MinHeight(32), s.FontWeight(450), s.TextColor(foreground), ui.TextStroke(0.25, foreground))
				accountText(labels.SyncNote, 17, paint(colors.Text.Muted)).Style(s.MinHeight(24))
			})
		})
		p.accountButton(labels.SyncAction, "settings", app.AccountSync, accountSync, func() {
			if p.State.Push(app.Route{Page: app.Settings, Section: "privacy"}) {
				p.State.Focus = app.HistorySync
			}
		}, buttonAppearance{
			height: 50, padding: 20, radius: 12, fontSize: 18, fontWeight: 550, iconSize: 28, iconGap: 13,
			background: d.secondaryFill, foreground: d.secondaryText,
			border: d.secondaryBorder,
		}).Style(s.AlignSelf(s.Center))
	})
	ui.Box().Style(s.Height(34))
}

func (p *PageContext) accountFooter(snapshot app.AccountsSnapshot) {
	labels, colors := p.Assets.Text.Auth, p.Theme.Colors
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Gap(9), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(paint(colors.Status.Success.Foreground)))
			accountText(labels.AccountStatus+" · "+labels.AccountNormal, 17, paint(colors.Text.Muted))
		})
		p.accountButton(labels.SignOut, "logout", app.AccountExit, accountFooter, func() {
			if !p.host.Auth.Accounts().Busy {
				p.State.Push(app.Route{Page: app.SignOut})
			}
		}, buttonAppearance{
			height: 45, padding: 14, radius: 8, fontSize: 17, fontWeight: 400, iconSize: 19, foreground: paint(colors.Text.Muted),
		})
	})
	if snapshot.Error != "" {
		ui.Text(p.authError(snapshot.Error)).Style(s.FontSize(19), s.TextColor(paint(colors.Text.Secondary)))
	}
}

func (p *PageContext) accountInfoCard(card provider.AccountCard) {
	colors, d := p.Theme.Colors, p.uiColors()
	ui.Box().Style(s.Width(min(550, (p.Width-186)*0.40)), s.Height(345), s.NoShrink(true), s.Radius(22), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(withAlpha(colors.Accent.Primary, 0x35)), ui.GradientFill(ui.LinearGradient{From: d.accountCardFrom, To: d.accountCardTo, Angle: 135})).Children(func() {
		ui.Image(p.host.cardGlow).Fit(ui.FillBox).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill))
		ui.Column().Style(s.Width(s.Fill), s.ZIndex(1), s.Padding(33, 35, 30, 35)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Gap(10), s.Align(s.Center)).Children(func() {
				if card.Icon != "" {
					ui.Icon(p.Assets.Icon(card.Icon)).Style(s.Width(26), s.Height(26), s.TextColor(paint(colors.Accent.Soft)))
				}
				accountText(card.Title, 20, paint(colors.Accent.Soft)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.LetterSpacing(2))
				if card.Status != "" && card.Status != card.ActionLabel {
					accountText(card.Status, 18, p.accountCardStatusColor(card)).Style(s.MaxLines(1))
				}
			})
			if card.Description != "" {
				ui.Box().Style(s.Height(29))
				accountText(card.Description, 31, paint(colors.Text.Primary)).Style(s.MinHeight(46.5), s.MaxLines(2), s.FontWeight(500), s.LetterSpacing(1), s.LineHeight(1.5))
			}
			if len(card.Benefits) != 0 {
				ui.Box().Style(s.Height(17))
				p.accountBenefits(card)
			}
			if card.ActionLabel != "" {
				ui.Box().Style(s.Height(27))
				p.accountButton(card.ActionLabel, "", app.AccountInfo, accountBenefits, func() {
					p.State.Push(app.Route{Page: app.AccountDetails})
				}, buttonAppearance{
					height: 49, padding: 10, radius: 6, fontSize: 18, fontWeight: 400, foreground: paint(colors.Accent.Soft),
				})
			}
		})
	})
}

func accountGlow(tint s.Color, center, stop float64) *ui.Bitmap {
	// A normalized texture keeps the prototype's elliptical falloff when the card changes width.
	const side = 128
	texture := image.NewNRGBA(image.Rect(0, 0, side, side))
	radiusX, radiusY := max(center, 1-center)*math.Sqrt2, math.Sqrt2
	for y := range side {
		for x := range side {
			dx := (float64(x)/(side-1) - center) / radiusX
			dy := float64(y) / (side - 1) / radiusY
			alpha := math.Round(float64(tint.A) * max(0, 1-math.Hypot(dx, dy)/stop))
			texture.SetNRGBA(x, y, color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: uint8(alpha)})
		}
	}
	return ui.NewBitmap(texture)
}

func (p *PageContext) accountBenefits(card provider.AccountCard) {
	color := paint(p.Theme.Colors.Text.Secondary)
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(21), s.Gap(20), s.Wrap(true)).Children(func() {
		for _, benefit := range card.Benefits {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				if card.Highlight {
					ui.Icon(p.Assets.Icon("check")).Style(s.Width(14), s.Height(14), s.TextColor(color))
				}
				accountText(benefit, 15, color)
			})
		}
	})
}

func (p *PageContext) accountCardStatusColor(card provider.AccountCard) s.Color {
	if card.Highlight {
		return paint(p.Theme.Colors.Accent.Soft)
	}
	return paint(p.Theme.Colors.Text.Secondary)
}

type accountDetails struct{}

const (
	rightsPhone   app.FocusID = "account/rights-phone"
	rightsRefresh app.FocusID = "account/rights-refresh"
	rightsActions             = "account-rights"
)

func (accountDetails) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.authSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		cp.renderAccountDetails()
	})
}

func (p *PageContext) renderAccountDetails() {
	auth := p.host.Auth
	snapshot := auth.Accounts()
	account, _ := currentAccount(snapshot)
	card, colors := account.Card, p.Theme.Colors
	details := card.Details
	if details == nil {
		if p.active && p.State.Focus == rightsPhone {
			p.State.Focus = app.CloseModal
			p.host.reveal = true
		}
		ui.Column().Key("account-rights-basic").Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
			p.framelessHeader("ACCOUNT \u00b7 BENEFITS", "sparkles", card.Title, card.Status)
			ui.Box().Style(s.Height(18))
			p.accountBenefits(card)
			ui.Row().Style(s.Margin(36, 0, 0, 0)).Children(func() {
				p.styledButton(p.Assets.Text.Close, "", app.CloseModal, rightsActions,
					func() { p.State.Back() }, p.framelessButtonAppearance())
			})
		})
		return
	}

	p.region(rightsActions, nil)
	ui.Column().Key("account-rights-body").Style(s.Width(s.Fill), s.Font(p.uiFont())).Lang(p.langTag()).Children(func() {
		p.framelessHeader(details.Kicker, "sparkles", details.Title, details.Body)
		if p.host.accountDetailsPhone {
			ui.Box().Style(s.Height(24))
			ui.Column().Style(s.Width(s.Fill), s.Padding(18, 22), s.Gap(16), s.Radius(14), s.BorderWidth(1), s.BorderColor(paint(colors.Border.Subtle)), s.Background(p.uiColors().subtleFill)).Children(func() {
				ui.Text(details.PhoneBody).Style(s.FontSize(18), s.LineHeight(1.75), s.TextColor(paint(colors.Text.Secondary)))
				ui.Column().Style(s.AlignSelf(s.Start), s.Gap(5)).Children(func() {
					ui.Text(details.OfficialLabel).Style(s.FontSize(18), s.TextColor(paint(colors.Accent.Soft)))
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(paint(colors.Accent.Soft)))
				})
			})
		}

		ui.Row().Style(s.Width(s.Fill), s.Margin(40, 0, 0, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
			p.styledButton(details.PhoneAction, "", rightsPhone, rightsActions, func() {
				p.host.accountDetailsPhone = true
			}, p.framelessButtonAppearance())
			label := details.RefreshAction
			if snapshot.Busy {
				label = p.Assets.Text.Activity.RefreshingRights
			}
			p.styledButton(label, "", rightsRefresh, rightsActions, func() {
				auth.RefreshCurrent(func() {
					p.dispatch(func() {
						if p.State.Page == app.AccountDetails {
							p.State.Back()
							p.host.setNotice(p.Assets.Text.Activity.RefreshedRights)
						}
					})
				})
			}, p.framelessButtonAppearance()).AccessDisabled(snapshot.Busy)
			if snapshot.Error != "" {
				ui.Text(p.authError(snapshot.Error)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(17), s.TextColor(paint(colors.Status.Error.Foreground)))
			}
		})
		ui.Box().Style(s.Height(22))
		closeFg := func() s.Color {
			th := p.currentTheme()
			if p.isFocused(app.CloseModal) {
				return paint(th.Colors.Text.Primary)
			}
			return paint(th.Colors.Text.Secondary)
		}
		close := ui.Button("").Key(string(app.CloseModal)).Label(details.DismissAction).Style(
			s.Height(48), s.Padding(0, 4), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.AlignSelf(s.Start),
			ui.Animate(&focusColorTransition),
			s.TextColor(closeFg),
		).OnClick(func() { p.dispatch(func() { p.State.Back() }) })
		p.bind(close, app.CloseModal, rightsActions)
		close.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(p.Assets.Icon("back")).Style(s.Width(18), s.Height(18), s.TextColor(closeFg))
				ui.Text(details.DismissAction).Style(s.FontSize(19), s.Dynamic(func() s.Attr {
					col := closeFg()
					if p.isFocused(app.CloseModal) {
						return s.Of(s.TextColor(col), s.Underline(true), s.UnderlineOffset(5))
					}
					return s.Of(s.TextColor(col), s.Underline(false))
				}))
			})
		})
	})
}

func (p *PageContext) openAccountPicker() {
	snapshot := p.host.Auth.Accounts()
	if !snapshot.Busy && p.State.Push(app.Route{Page: app.AccountPicker}) {
		switch {
		case snapshot.CurrentID != "":
			p.State.Focus = app.AccountFocus(snapshot.CurrentID)
		case len(snapshot.Accounts) != 0:
			p.State.Focus = app.AccountFocus(snapshot.Accounts[0].ID)
		}
	}
}

func accountLabel(p *PageContext) string {
	if account, ok := currentAccount(p.host.Auth.Accounts()); ok {
		return account.Name
	}
	return p.Assets.Text.Nav[app.Account]
}

func accountSymbol(p *PageContext) {
	if account, ok := currentAccount(p.host.Auth.Accounts()); ok {
		p.accountAvatar(account, 32, 17)
		return
	}
	ui.Icon(p.Assets.Icon("user")).Style(s.Width(26), s.Height(26))
}

func (p *PageContext) accountAvatar(account provider.Account, size, font float32) {
	colors, d := p.Theme.Colors, p.uiColors()
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(size/2), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(d.avatarBorder), ui.GradientFill(ui.LinearGradient{From: d.avatarStart, To: d.avatarEnd, Angle: 140})).
		Children(func() {
			avatar := p.host.avatarSig
			ui.Show(func() bool { return avatar != nil && avatar.Get() != nil }, func() {
				ui.Image(avatar).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			}, func() {
				initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(account.Name))
				ui.Text(strings.ToUpper(string(initial))).Style(s.FontSize(font), s.TextColor(paint(colors.Text.Primary)))
			})
		})
}

func currentAccount(snapshot app.AccountsSnapshot) (provider.Account, bool) {
	for _, account := range snapshot.Accounts {
		if account.ID == snapshot.CurrentID {
			return account, true
		}
	}
	return provider.Account{}, false
}
