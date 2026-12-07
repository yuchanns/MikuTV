package tvui

import (
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/plugin"
)

type pluginInstallPhase uint8

const (
	pluginInstallConfirm pluginInstallPhase = iota
	pluginInstallPending
	pluginInstallError
	pluginInstallSuccess
)

const (
	pluginRepoField  app.FocusID = "plugins/repo/field"
	pluginRepoEdit   app.FocusID = "plugins/repo/edit"
	pluginRepoSubmit app.FocusID = "plugins/repo/submit"

	pluginInstallConfirmBtn        app.FocusID = "plugins/install/confirm"
	pluginInstallRetryBtn          app.FocusID = "plugins/install/retry"
	pluginInstallOpenEntryBtn      app.FocusID = "plugins/install/open-entry"
	pluginInstallOpenAppearanceBtn app.FocusID = "plugins/install/open-appearance"
	pluginInstallOpenLanguageBtn   app.FocusID = "plugins/install/open-language"

	pluginRepoMaxLength = 120
)

type pluginRepoDraft struct {
	text    string
	input   string
	editing bool
	busy    bool
	failure string
}

type pluginInstallState struct {
	phase     pluginInstallPhase
	item      plugin.CatalogItem
	receipt   plugin.InstalledReceipt
	failure   string
	retryable bool
}

func (v *View) openPluginRepoInput() {
	v.pluginsUI.repo = pluginRepoDraft{}
	v.State.Push(app.Route{Page: app.PluginRepoInput, Section: "plugins"})
	v.State.Focus, v.reveal = pluginRepoField, true
}

func (v *View) openPluginInstallConfirm(item plugin.CatalogItem) {
	l := v.Assets.Text.Plugins
	if v.PluginCatalog != nil {
		if err := v.PluginCatalog.CheckInstallable(item); err != nil {
			switch {
			case errors.Is(err, app.ErrPluginAlreadyInstalled):
				v.showSettingsFeedback(l.InstallAlreadyInstalled)
			case errors.Is(err, plugin.ErrSourceConflict):
				v.showSettingsFeedback(l.InstallErrConflict)
			default:
				v.showSettingsFeedback(l.InstallErrIncompatible)
			}
			return
		}
	}
	v.pluginsUI.install = pluginInstallState{
		phase: pluginInstallConfirm,
		item:  item,
	}
	v.State.Push(app.Route{Page: app.PluginInstallDialog, Section: "plugins"})
	v.State.Focus, v.reveal = pluginInstallConfirmBtn, true
}

func (v *View) startPluginInstall() {
	st := &v.pluginsUI.install
	st.phase = pluginInstallPending
	st.failure = ""
	st.retryable = false
	v.State.Focus, v.reveal = app.CloseModal, true

	if v.PluginCatalog == nil {
		st.phase = pluginInstallError
		st.failure = v.Assets.Text.Plugins.InstallErrNetwork
		st.retryable = false
		return
	}
	item := st.item
	v.PluginCatalog.Install(item, func(out app.PluginInstallOutcome) {
		v.dispatch(func() {
			if out.Canceled {
				return
			}
			if out.Err != nil {
				st.phase = pluginInstallError
				st.failure = v.pluginTransferErrorMessage(out.Err)
				st.retryable = out.Retryable
				if out.Retryable {
					v.State.Focus, v.reveal = pluginInstallRetryBtn, true
				} else {
					v.State.Focus, v.reveal = app.CloseModal, true
				}
				return
			}
			st.phase = pluginInstallSuccess
			st.receipt = out.Receipt
			st.failure = ""
			st.retryable = false
			if out.Receipt.Kind == plugin.ThemeKind && v.pluginsUI.returnToThemePicker {
				v.State.Back()
				v.returnToAppearanceThemePicker(out.Receipt.ID)
				return
			}
			if out.Receipt.Kind == plugin.LocaleKind && v.pluginsUI.returnToLanguagePicker {
				v.State.Back()
				v.returnToAppearanceLanguagePicker(out.Receipt.ID)
				return
			}
			// Prepare the underlying settings page on Installed focused at the new plugin.
			v.pluginsUI.view = pluginsViewInstalled
			v.pluginsUI.selectedInstalledID = ""
			v.pluginsUI.selectedCatalogRepo = ""
			v.pluginsUI.returnFocus = pluginsInstalledFocus(out.Receipt.ID)
			switch out.Receipt.Kind {
			case plugin.ThemeKind:
				v.State.Focus, v.reveal = pluginInstallOpenAppearanceBtn, true
			case plugin.LocaleKind:
				v.State.Focus, v.reveal = pluginInstallOpenLanguageBtn, true
			default:
				v.State.Focus, v.reveal = pluginInstallOpenEntryBtn, true
			}
		})
	})
}

func (v *View) pluginTransferErrorMessage(err error) string {
	l := v.Assets.Text.Plugins
	switch {
	case errors.Is(err, plugin.ErrKindChanged):
		return l.UpdateErrKindChanged
	case errors.Is(err, plugin.ErrDigestMismatch):
		return l.InstallErrDigest
	case errors.Is(err, plugin.ErrSourceConflict):
		return l.InstallErrConflict
	case errors.Is(err, plugin.ErrVersionTagMismatch):
		return l.RepoVersionMismatchErr
	case errors.Is(err, plugin.ErrIncompatible):
		return l.InstallErrIncompatible
	default:
		return l.InstallErrNetwork
	}
}

func (p *PageContext) renderPluginPermissionList(domains []string, addedSet map[string]bool) {
	colors, d, l := p.Theme.Colors, p.uiColors(), p.Assets.Text.Plugins
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		limit := min(len(domains), 6)
		for _, domain := range domains[:limit] {
			isNew := addedSet != nil && addedSet[strings.ToLower(strings.TrimSpace(domain))]
			ui.Row().Style(s.Width(s.Fill), s.MinHeight(54), s.Padding(12, 18), s.Radius(10), s.Background(d.subtleFill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
				ui.Text(domain).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(19), s.TextColor(paint(colors.Text.Primary)))
				if isNew {
					ui.Text(l.UpdateAddedPermission).Style(s.NoShrink(true), s.FontSize(17), s.FontWeight(500), s.TextColor(paint(colors.Accent.Soft)))
				} else {
					ui.Icon(p.Assets.Icon("lock")).Style(s.Width(20), s.Height(20), s.TextColor(paint(colors.Text.Secondary)))
				}
			})
		}
	})
}

func (v *View) submitPluginRepository() {
	draft := &v.pluginsUI.repo
	l := v.Assets.Text.Plugins
	if draft.busy {
		return
	}
	raw := strings.TrimSpace(draft.text)
	if _, ok := plugin.ParseRepository(raw); !ok {
		draft.failure = l.RepoInvalidErr
		v.reveal = true
		return
	}
	if v.PluginCatalog == nil {
		draft.failure = l.RepoResolveFailedErr
		v.reveal = true
		return
	}
	draft.busy = true
	draft.failure = ""
	v.PluginCatalog.ResolveRepository(raw, func(item plugin.CatalogItem, err error) {
		v.dispatch(func() {
			draft.busy = false
			if err != nil {
				switch {
				case errors.Is(err, plugin.ErrInvalidRepository):
					draft.failure = l.RepoInvalidErr
				case errors.Is(err, plugin.ErrNoOfficialRelease):
					draft.failure = l.RepoNotFoundErr
				case errors.Is(err, plugin.ErrVersionTagMismatch):
					draft.failure = l.RepoVersionMismatchErr
				default:
					draft.failure = l.RepoResolveFailedErr
				}
				v.reveal = true
				return
			}
			if existing, ok := v.PluginCatalog.FindInstalled(item.Manifest.ID); ok {
				if existing.Bundled || !strings.EqualFold(existing.Repository, item.Repository) {
					draft.failure = l.RepoConflictErr
					v.reveal = true
					return
				}
				v.State.Back()
				v.pluginsUI.view = pluginsViewInstalled
				v.pluginsUI.selectedInstalledID = existing.ID
				v.pluginsUI.selectedCatalogRepo = ""
				v.pluginsUI.returnFocus = pluginsInstalledFocus(existing.ID)
				v.State.Focus, v.reveal = pluginsDetailToggle, true
				return
			}
			v.State.Back()
			v.pluginsUI.view = pluginsViewDiscover
			v.pluginsUI.filter = ""
			v.pluginsUI.query = ""
			v.pluginsUI.input = ""
			v.pluginsUI.selectedInstalledID = ""
			v.pluginsUI.selectedCatalogRepo = item.Repository
			v.pluginsUI.returnFocus = pluginsCatalogFocus(item.Repository)
			if item.Compatibility.Compatible {
				v.State.Focus, v.reveal = pluginsDetailInstall, true
			} else {
				v.State.Focus, v.reveal = pluginsBackBtn, true
			}
		})
	})
}

type pluginRepoInputPage struct{}

func (pluginRepoInputPage) Render(p *PageContext) {
	v := p.host
	draft := &v.pluginsUI.repo

	editingSig := ui.NewMemo(func() bool {
		v.pluginsSig.Get()
		return draft.editing
	})

	p.region("plugin-repo-field", focusEdges{
		app.Down: {Focus: pluginRepoSubmit},
	})
	p.region("plugin-repo-actions", focusEdges{
		app.Up: {Focus: pluginRepoField},
	})

	ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
		ui.Dynamic(func() {
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			l := p.Assets.Text.Plugins
			p.framelessHeader("PLUGINS \u00b7 REPOSITORY", "repository", l.RepoDialogTitle, l.RepoFieldLabel)
		})

		ui.Show(editingSig, func() {
			inputSig := ui.NewSignal(draft.input).OwnedWrite()
			l, colors := p.Assets.Text.Plugins, v.Theme.Colors
			ui.Row().Key("plugin-repo-edit-box").Style(
				s.Width(s.Fill), s.Height(64), s.Margin(28, 0, 0, 0), s.Padding(0, 22), s.Align(s.Center), s.Radius(12),
				s.Background(paint(colors.Surface.Input)), s.BorderWidth(1), s.BorderColor(paint(colors.Focus.Ring)),
				s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: paint(colors.Focus.Ring)}),
			).Children(func() {
				field := ui.TextInput(inputSig).
					Placeholder(l.RepoPlaceholder).
					MaxLength(pluginRepoMaxLength).ReturnKey(ui.ReturnDone).
					OnChange(func() {
						val := inputSig.Peek()
						draft.input = val
						draft.text = strings.TrimSpace(val)
						if draft.failure != "" {
							draft.failure = ""
							v.NotifyPlugins()
						}
					}).
					OnTextKey(func(key ui.TextKey) bool {
						switch key.Key {
						case ui.KeyEnter:
							v.dispatch(func() {
								draft.text = strings.TrimSpace(key.Text())
								draft.input = draft.text
								draft.editing = false
								draft.failure = ""
								v.State.Focus, v.reveal = pluginRepoSubmit, true
							})
							return true
						case ui.KeyEscape:
							v.dispatch(func() {
								draft.editing = false
								draft.input = draft.text
								v.State.Focus, v.reveal = pluginRepoField, true
							})
							return true
						default:
							return false
						}
					})
				el := field.Key("plugin-repo-input").Style(
					s.Grow(1), s.MinWidth(0), s.Height(44), s.Padding(0, 0),
					s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent),
					s.FontSize(22), s.TextColor(paint(colors.Text.Primary)), s.PlaceholderColor(paint(colors.Text.Muted)),
				).Label(l.RepoFieldLabel)
				p.bindTextInput(el, pluginRepoEdit, "plugin-repo-field")
				if p.active {
					el.AutoFocus(ui.FocusOptions{PreventScroll: true})
				}
			})
		}, func() {
			ui.Dynamic(func() {
				v.pluginsSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				p.Theme = v.Theme
				l, colors := p.Assets.Text.Plugins, p.Theme.Colors
				display := draft.text
				ink := paint(colors.Text.Primary)
				if display == "" {
					display = l.RepoPlaceholder
					ink = paint(colors.Text.Muted)
				}
				btn := ui.Button("").Key(string(pluginRepoField)).Label(display).
					Style(
						s.Width(s.Fill), s.Height(64), s.Margin(28, 0, 0, 0), s.Padding(0, 22), s.Radius(12),
						s.Background(paint(colors.Surface.Input)), s.BorderWidth(1), s.TextColor(ink),
						s.Dynamic(func() s.Attr {
							th := p.currentTheme()
							dd := deriveColors(th)
							if p.isFocused(pluginRepoField) {
								ring := paint(th.Colors.Focus.Ring)
								return s.Of(s.BorderColor(ring), s.Shadow(s.BoxShadow{Spread: 3, Color: ring}))
							}
							return s.Of(s.BorderColor(dd.strongBorder), s.Shadow(s.BoxShadow{}))
						}),
					).
					OnClick(func() {
						p.dispatch(func() {
							if draft.busy {
								return
							}
							draft.input = draft.text
							draft.editing = true
							p.State.Focus = pluginRepoEdit
						})
					})
				p.bind(btn, pluginRepoField, "plugin-repo-field")
				btn.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(display).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(22), s.TextColor(ink))
					})
				})
			})
		})

		ui.Dynamic(func() {
			v.pluginsSig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			p.Theme = v.Theme
			l, colors := p.Assets.Text.Plugins, p.Theme.Colors
			if draft.failure != "" {
				ui.Text(draft.failure).Key("plugin-repo-error").Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.FontSize(18), s.LineHeight(1.5), s.TextColor(paint(colors.Status.Error.Foreground)))
			}

			submitLabel := l.RepoInspectAction
			if draft.busy {
				submitLabel = l.RepoInspecting
			}
			ui.Row().Key("plugin-repo-actions").Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
				p.styledButton(submitLabel, "", pluginRepoSubmit, "plugin-repo-actions", func() {
					v.submitPluginRepository()
				}, p.framelessButtonAppearance())
				p.styledButton(p.Assets.Text.Cancel, "", app.CloseModal, "plugin-repo-actions", func() {
					if v.PluginCatalog != nil {
						v.PluginCatalog.CancelResolve()
					}
					p.State.Back()
				}, p.framelessButtonAppearance())
			})
		})
	})
}

type pluginInstallDialogPage struct{}

func (pluginInstallDialogPage) Render(p *PageContext) {
	v := p.host
	ui.Dynamic(func() {
		v.pluginsSig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		p.Theme = v.Theme
		st := &v.pluginsUI.install
		l, colors := p.Assets.Text.Plugins, p.Theme.Colors

		p.region("plugin-install-actions", nil)
		ctxLine := st.item.Manifest.Name
		if st.item.Manifest.Version != "" {
			ctxLine += " \u00b7 " + p.pluginKindLabel(st.item.Manifest.Kind) + " \u00b7 " + st.item.Manifest.Version
		}

		ui.Column().Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag).Children(func() {
			switch st.phase {
			case pluginInstallConfirm:
				body := ctxLine
				if st.item.Repository != "" {
					body += "\n" + l.SourceLabel + " \u00b7 " + st.item.Repository
					if st.item.Release.TagName != "" {
						body += " (" + st.item.Release.TagName + ")"
					}
				}
				if st.item.Manifest.Kind == plugin.ThemeKind {
					p.framelessHeader("PLUGINS \u00b7 INSTALL", "palette", l.InstallConfirmTitle, body)
					ui.Text(l.ThemeInstallConfirmBody).Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.FontSize(20), s.LineHeight(1.7), s.TextColor(paint(colors.Text.Secondary)))
				} else if st.item.Manifest.Kind == plugin.LocaleKind {
					p.framelessHeader("PLUGINS \u00b7 INSTALL", "globe", l.InstallConfirmTitle, body)
					ui.Text(l.LocaleInstallConfirmBody).Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.FontSize(20), s.LineHeight(1.7), s.TextColor(paint(colors.Text.Secondary)))
				} else {
					p.framelessHeader("PLUGINS \u00b7 INSTALL", "plus", l.InstallConfirmTitle, body)
					permIntro := l.InstallPermissionsIntro
					if len(st.item.Permissions) == 0 {
						if st.item.UserServerOrigin {
							permIntro = l.InstallUserServerPermissions
						} else {
							permIntro = l.InstallNoPermissions
						}
					}
					ui.Text(permIntro).Style(s.Width(s.Fill), s.Margin(24, 0, 14, 0), s.FontSize(19), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Secondary)))
					if len(st.item.Permissions) > 0 {
						p.renderPluginPermissionList(st.item.Permissions, nil)
					}
				}
				ui.Row().Key("plugin-install-actions").Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
					p.styledButton(l.InstallConfirmAction, "", pluginInstallConfirmBtn, "plugin-install-actions", func() {
						v.startPluginInstall()
					}, p.framelessButtonAppearance())
					p.styledButton(p.Assets.Text.Cancel, "", app.CloseModal, "plugin-install-actions", func() {
						p.State.Back()
					}, p.framelessButtonAppearance())
				})

			case pluginInstallPending:
				p.framelessHeader("PLUGINS \u00b7 INSTALLING", "refresh", l.InstallPendingTitle, ctxLine)
				ui.Row().Style(s.Width(s.Fill), s.Margin(28, 0, 0, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
					p.loadingSpinner(32)
					ui.Text(l.InstallPendingBody).Style(s.Grow(1), s.MinWidth(0), s.FontSize(19), s.LineHeight(1.6), s.TextColor(paint(colors.Text.Muted)))
				})
				ui.Row().Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
					p.styledButton(p.Assets.Text.Cancel, "", app.CloseModal, "plugin-install-actions", func() {
						if v.PluginCatalog != nil {
							v.PluginCatalog.CancelInstall()
						}
						p.State.Back()
					}, p.framelessButtonAppearance())
				})

			case pluginInstallError:
				body := st.failure
				if body == "" {
					body = l.InstallFailedDefault
				}
				body += "\n" + l.InstallFailedNotInstalled
				p.framelessHeader("PLUGINS \u00b7 ERROR", "wifi", l.InstallFailedTitle, body)
				ui.Row().Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
					if st.retryable {
						p.styledButton(l.InstallRetryAction, "refresh", pluginInstallRetryBtn, "plugin-install-actions", func() {
							v.startPluginInstall()
						}, p.framelessButtonAppearance())
					}
					p.styledButton(l.InstallRetryLater, "", app.CloseModal, "plugin-install-actions", func() {
						p.State.Back()
					}, p.framelessButtonAppearance())
				})

			case pluginInstallSuccess:
				name := st.receipt.Name
				if name == "" {
					name = st.item.Manifest.Name
				}
				isTheme := st.receipt.Kind == plugin.ThemeKind || st.item.Manifest.Kind == plugin.ThemeKind
				isLocale := st.receipt.Kind == plugin.LocaleKind || st.item.Manifest.Kind == plugin.LocaleKind
				body := name + "\n" + l.InstallSuccessBody
				if isTheme {
					body = name + "\n" + l.ThemeInstallSuccessBody
				} else if isLocale {
					body = name + "\n" + l.LocaleInstallSuccessBody
				}
				p.framelessHeader("PLUGINS \u00b7 READY", "check", l.InstallSuccessTitle, body)
				ui.Row().Key("plugin-install-actions").Style(s.Margin(36, 0, 0, 0), s.Gap(16)).Children(func() {
					if isTheme {
						p.styledButton(l.ThemeOpenAppearance, "palette", pluginInstallOpenAppearanceBtn, "plugin-install-actions", func() {
							newID := st.receipt.ID
							p.State.Back()
							v.returnToAppearanceThemePicker(newID)
						}, p.framelessButtonAppearance())
					} else if isLocale {
						p.styledButton(l.ThemeOpenAppearance, "globe", pluginInstallOpenLanguageBtn, "plugin-install-actions", func() {
							newID := st.receipt.ID
							p.State.Back()
							v.returnToAppearanceLanguagePicker(newID)
						}, p.framelessButtonAppearance())
					} else {
						p.styledButton(l.InstallOpenEntries, "switch", pluginInstallOpenEntryBtn, "plugin-install-actions", func() {
							newID := st.receipt.ID
							p.State.Back()
							if newID != "" {
								p.State.Focus = pluginsInstalledFocus(newID)
								p.State.OpenEntries(newID)
							} else {
								p.State.OpenEntries("")
							}
							v.reveal = true
						}, p.framelessButtonAppearance())
					}
					p.styledButton(l.InstallDone, "", app.CloseModal, "plugin-install-actions", func() {
						newID := st.receipt.ID
						p.State.Back()
						if newID != "" {
							p.State.Focus, v.reveal = pluginsInstalledFocus(newID), true
						}
					}, p.framelessButtonAppearance())
				})
			}
		})
	})
}
