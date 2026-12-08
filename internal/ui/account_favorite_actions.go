package tvui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	favoriteFolderDialog  app.Page    = "favorite-folder-dialog"
	favoriteManage        app.FocusID = "favorites/manage"
	favoriteSelectAll     app.FocusID = "favorites/select-all"
	favoriteRemove        app.FocusID = "favorites/remove"
	favoriteDialogEdit    app.FocusID = "favorites/dialog/edit"
	favoriteDialogDelete  app.FocusID = "favorites/dialog/delete"
	favoriteDialogName    app.FocusID = "favorites/dialog/name"
	favoriteDialogInput   app.FocusID = "favorites/dialog/input"
	favoriteDialogPrivacy app.FocusID = "favorites/dialog/privacy"
	favoriteDialogSave    app.FocusID = "favorites/dialog/save"
	favoriteDialogRegion              = "favorite-dialog"
	favoriteNameRegion                = "favorite-dialog-name"
	favoritePrivacyRegion             = "favorite-dialog-privacy"
	favoriteDialogActions             = "favorite-dialog-actions"
)

type favoriteDialogMode uint8

const (
	favoriteCreate favoriteDialogMode = iota
	favoriteSettings
	favoriteEdit
	favoriteDelete
	favoriteConfirmRemove
)

type favoritesUI struct {
	management favoriteManagement
	dialog     favoriteDialog
}

type favoriteManagement struct {
	query   provider.AccountQuery
	picked  map[string]bool
	all     bool
	pending bool
	err     provider.ErrorCode
}

func (m favoriteManagement) selected(resource string) bool {
	return resource != "" && (m.all || m.picked[resource])
}

func (m favoriteManagement) resources(rows []provider.AccountRow) []string {
	var resources []string
	for _, row := range rows {
		if m.selected(row.RemovalID) {
			resources = append(resources, row.RemovalID)
		}
	}
	return resources
}

type favoriteDialog struct {
	mode                      favoriteDialogMode
	title, input, errorText   string
	private, editing, pending bool
	resources                 []string
	saved                     func()
}

func favoriteDialogPresentation(v *View) modalPresentation {
	switch v.favorites.dialog.mode {
	case favoriteDelete, favoriteConfirmRemove:
		return modalFrameless
	default:
		return modalDrawer
	}
}

func (p *PageContext) favoriteAction(label, icon string, id app.FocusID, region string, action func()) ui.Element {
	d := p.uiColors()
	style := buttonAppearance{height: 56, padding: 23, radius: 12, fontSize: 20, fontWeight: 550, iconSize: 21,
		background: d.secondaryFill, foreground: d.secondaryText}
	if region == favoriteHeader {
		style.iconSize, style.iconGap = 28, 13
		style.border = d.secondaryBorder
	}
	if region == favoriteDialogActions {
		style.padding, style.fontSize, style.iconSize, style.iconGap = 20, 19, 24, 13
		style.border = d.secondaryBorder
	}
	return p.styledButton(label, icon, id, region, action, style)
}

func (p *PageContext) canManageLibrary(query provider.AccountQuery) bool {
	activity := p.host.Activity
	switch query.Section {
	case provider.AccountFavorites:
		return activity.CanEditFavoriteFolders()
	default:
		return activity.CanRemoveAccountItems(query.Section)
	}
}

func libraryManageID(inFolder bool) app.FocusID {
	if inFolder {
		return favoriteManage
	}
	return app.ContentAction
}

func hasRemovableLibraryRows(rows []provider.AccountRow, managing bool) bool {
	if managing {
		return true
	}
	for _, row := range rows {
		if row.RemovalID != "" {
			return true
		}
	}
	return false
}

func (p *PageContext) libraryHeaderActions(query provider.AccountQuery, rows []provider.AccountRow, managing bool) {
	text := p.Assets.Text.Activity
	if !p.canManageLibrary(query) {
		return
	}
	directory := query.Section == provider.AccountFavorites && query.Folder == ""
	if directory {
		p.favoriteAction(p.sourceFolderText(text.CreateFolder), "plus", app.ContentAction, favoriteHeader, func() {
			p.openFavoriteDialog(favoriteDialog{mode: favoriteCreate}, favoriteDialogName)
		})
		return
	}
	if hasRemovableLibraryRows(rows, managing) {
		label, icon := text.ManageFolder, "settings"
		if managing {
			label, icon = text.DoneManaging, "check"
		}
		p.favoriteAction(label, icon, libraryManageID(query.Folder != ""), favoriteHeader, func() {
			if p.host.favorites.management.pending {
				return
			}
			if managing {
				p.host.favorites.management = favoriteManagement{}
			} else {
				p.host.favorites.management = favoriteManagement{query: query, picked: make(map[string]bool)}
			}
		})
	}
	if query.Folder != "" {
		p.favoriteAction(p.sourceFolderText(text.FolderSettings), "folder", app.ContentAction, favoriteHeader, func() {
			p.openFavoriteDialog(favoriteDialog{mode: favoriteSettings}, favoriteDialogEdit)
		})
	}
}

func (p *PageContext) favoritePageStatus(query provider.AccountQuery, snapshot app.AccountSnapshot) {
	text := p.Assets.Text
	if snapshot.Phase == app.CatalogFailed || snapshot.Phase == app.CatalogCanceled {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 83, 0, 103), s.Gap(15)).Children(func() {
			if snapshot.Error != "" {
				ui.Text(p.requestError(snapshot.Error)).Style(s.FontSize(19), s.TextColor(paint(p.Theme.Colors.Text.Secondary)))
			}
			p.favoriteAction(text.Retry, "", "favorites/retry", favoriteStatus, func() {
				p.State.Focus = app.ContentAction
				p.host.Activity.Retry(query)
			})
		})
		return
	}
	if snapshot.Phase == app.CatalogLoading && len(snapshot.Page.Rows) != 0 {
		ui.Text(text.LoadingTitle).Style(s.Margin(0, 83, 0, 103), s.FontSize(19), s.TextColor(paint(p.Theme.Colors.Text.Secondary)))
	}
}

func (p *PageContext) favoriteManagementBar(snapshot app.AccountSnapshot, top float32) {
	text := p.Assets.Text.Activity
	m := &p.host.favorites.management
	resources := m.resources(snapshot.Page.Rows)
	canRemove := !m.pending && len(resources) != 0 && snapshot.Phase == app.CatalogReady && (!m.all || snapshot.Page.NextCursor == "")
	all := text.SelectAll
	if m.all {
		all = text.ClearSelection
	}
	label := text.RemoveSelected
	if m.pending {
		label = text.SavingFolder
	}
	ui.Row().Style(s.Position(s.Absolute), s.Top(top), s.Left(103), s.Right(83), s.Height(58), s.Gap(18), s.Align(s.Center)).Children(func() {
		ui.Textf(text.SelectedFavorites, len(resources)).Style(s.FontSize(21), s.TextColor(paint(p.Theme.Colors.Text.Secondary)))
		if m.err != "" {
			ui.Text(p.requestError(m.err)).Style(s.FontSize(19), s.TextColor(paint(p.Theme.Colors.Status.Error.Foreground)))
		}
		ui.Box().Style(s.Grow(1))
		p.libraryManagementButton(all, "", favoriteSelectAll, func() {
			if m.pending {
				return
			}
			m.all = !m.all
			clear(m.picked)
		})
		if canRemove {
			p.libraryManagementButton(label, "trash", favoriteRemove, func() {
				if m.query.Section == provider.AccountFavorites {
					p.openFavoriteDialog(favoriteDialog{mode: favoriteConfirmRemove, resources: resources}, app.CloseModal)
				} else {
					p.removeLibraryItems(m.query, snapshot.Page.Rows, resources)
				}
			})
		} else {
			p.libraryManagementButton(label, "trash", favoriteRemove, nil)
		}
	})
}

func (p *PageContext) libraryManagementButton(label, icon string, id app.FocusID, action func()) {
	d := p.uiColors()
	style := buttonAppearance{height: 49, padding: 25, radius: 25, fontSize: 19, iconSize: 19, iconGap: 10,
		background: d.subtleFill, foreground: paint(p.Theme.Colors.Text.Secondary), border: d.subtleBorder}
	if action != nil {
		p.styledButton(label, icon, id, favoriteTools, action, style).Style(s.AlignSelf(s.Center))
		return
	}
	ui.Button("").Key(string(id)).Label(label).Disabled(true).Style(s.Opacity(.35), s.Height(style.height), s.Padding(0, style.padding), s.Radius(style.radius), s.BorderWidth(1), s.BorderColor(style.border), s.Background(style.background), s.TextColor(style.foreground)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(p.Assets.Icon(icon)).Style(s.Width(style.iconSize), s.Height(style.iconSize))
			ui.Text(label).Style(s.FontSize(style.fontSize))
		})
	})
}

func (p *PageContext) removeLibraryItems(query provider.AccountQuery, rows []provider.AccountRow, resources []string) {
	activity, management := p.host.Activity, &p.host.favorites.management
	management.err = ""
	refsByRemoval := make(map[string]provider.MediaRef, len(resources))
	for _, row := range rows {
		if row.RemovalID != "" && row.Item != nil && row.Item.Ref.ID != "" {
			ref := row.Item.Ref
			if ref.EntryID == "" {
				ref.EntryID = p.State.CurrentEntry
			}
			if ref.Kind == "" {
				ref.Kind = provider.Series
			}
			refsByRemoval[row.RemovalID] = ref
		}
	}
	done := func(completed int, err error) {
		if management.query != query {
			return
		}
		management.pending = false
		if err != nil {
			management.err = provider.CodeOf(err)
		}
		management.all = false
		clear(management.picked)
		for _, id := range resources[completed:] {
			management.picked[id] = true
		}
		if query.Section == provider.AccountTracking && completed > 0 {
			for _, id := range resources[:completed] {
				ref, ok := refsByRemoval[id]
				if !ok {
					ref = provider.MediaRef{EntryID: p.State.CurrentEntry, Kind: provider.Series, ID: id}
				}
				p.host.syncSeriesTracked(provider.SeriesEntry{
					Item: provider.MediaItem{Ref: ref},
				}, false, false)
			}
		}
		if len(activity.Snapshot(query).Page.Rows) == 0 {
			*management = favoriteManagement{}
		}
		if p.State.Page == app.Library && libraryQuery(p.host) == query {
			p.dispatch(func() { p.State.Focus, p.host.reveal = app.ContentAction, true })
		} else {
			p.host.Notify()
		}
	}
	management.pending = activity.RemoveAccountItems(query, resources, done)
	if management.pending {
		p.State.Focus = app.ContentAction
	} else {
		management.err = provider.Denied
	}
}

func (p *PageContext) toggleFavoriteSelection(resource string) {
	if resource == "" {
		return
	}
	m := &p.host.favorites.management
	if m.pending {
		return
	}
	if m.all {
		snapshot := p.host.Activity.Snapshot(m.query)
		for _, resource := range m.resources(snapshot.Page.Rows) {
			m.picked[resource] = true
		}
		m.all = false
	}
	if m.picked[resource] {
		delete(m.picked, resource)
	} else {
		m.picked[resource] = true
	}
}

func (p *PageContext) favoriteSelectionMark(selected bool) {
	colors := p.Theme.Colors
	fill, border := withAlpha(colors.Overlay.PlayerBottom, 0xb3), withAlpha(colors.Playback.Foreground, 0xbb)
	if selected {
		fill, border = paint(colors.Accent.Primary), paint(colors.Accent.Primary)
	}
	ui.Box().Style(s.Position(s.Absolute), s.Right(16), s.Top(16), s.Radius(15), s.BorderWidth(2), s.BorderColor(border), s.Background(fill), s.Align(s.Center), s.Justify(s.Center), s.Width(29), s.Height(29)).Children(func() {
		if selected {
			ui.Icon(p.Assets.Icon("check")).Style(s.Width(19), s.Height(19), s.TextColor(paint(colors.Accent.Foreground)))
		}
	})
}

func (v *View) backFromLibraryManagement() bool {
	if v.favorites.management.query != libraryQuery(v) {
		return false
	}
	if v.favorites.management.pending {
		return true
	}
	v.favorites.management = favoriteManagement{}
	v.State.Focus, v.reveal = libraryManageID(v.State.Section == favoriteFolderSection), true
	return true
}

func (p *PageContext) openFavoriteDialog(dialog favoriteDialog, focus app.FocusID) {
	if p.State.Push(app.Route{Page: favoriteFolderDialog}) {
		if dialog.mode == favoriteCreate {
			dialog.private = true
		}
		p.host.favorites.dialog = dialog
		p.State.Focus = focus
	}
}

type favoriteDialogPage struct{}

func (favoriteDialogPage) Render(p *PageContext) {
	v := p.host
	dialog := &v.favorites.dialog

	modeSig := ui.NewMemo(func() favoriteDialogMode {
		v.activitySig.Get()
		return dialog.mode
	})
	editingSig := ui.NewMemo(func() bool {
		v.activitySig.Get()
		return dialog.editing
	})

	ui.DynamicOn(modeSig.Get, func(mode favoriteDialogMode) {
		p.region(favoriteDialogRegion, focusEdges{app.Down: {Focus: app.CloseModal}})
		p.region(favoriteNameRegion, focusEdges{app.Down: {Focus: favoriteDialogPrivacy}})
		p.region(favoritePrivacyRegion, focusEdges{app.Up: {Focus: favoriteDialogName}, app.Down: {Focus: favoriteDialogSave}})
		aboveActions := focusDestination{Region: favoriteDialogRegion}
		if mode == favoriteCreate || mode == favoriteEdit {
			aboveActions = focusDestination{Focus: favoriteDialogPrivacy}
		}
		p.region(favoriteDialogActions, focusEdges{app.Up: aboveActions})

		if mode == favoriteDelete || mode == favoriteConfirmRemove {
			ui.Dynamic(func() {
				v.activitySig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				cp := *p
				cp.Theme = p.currentTheme()
				text := cp.Assets.Text
				title := cp.sourceFolderText(text.Activity.DeleteFolderTitle)
				note := cp.sourceFolderText(text.Activity.DeleteFolderNote)
				if mode == favoriteConfirmRemove {
					title = text.Activity.RemoveSelected
					note = cp.sourceFolderText(fmt.Sprintf(text.Activity.RemoveFavoritesNote, len(dialog.resources)))
				}
				ui.Column().Style(s.Width(s.Fill), s.Font(cp.uiFont)).Lang(cp.langTag()).Children(func() {
					cp.framelessHeader("COLLECTION \u00b7 CONFIRM", "trash", title, note)
					if dialog.errorText != "" {
						ui.Text(dialog.errorText).Style(s.Width(s.Fill), s.Margin(18, 0, 0, 0), s.FontSize(18), s.LineHeight(1.6), s.TextColor(s.Palette.Warning))
					}
					ui.Box().Style(s.Height(38))
					cp.favoriteDialogButtons(dialog)
				})
			})
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(p.uiFont)).Lang(p.langTag()).Children(func() {
			ui.Dynamic(func() {
				v.activitySig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				cp := *p
				cp.Theme = p.currentTheme()
				text := cp.Assets.Text
				folder := v.Activity.Folder()
				title := folder.Title
				switch mode {
				case favoriteCreate:
					title = cp.sourceFolderText(text.Activity.CreateFolder)
				case favoriteEdit:
					title = cp.sourceFolderText(text.Activity.EditFolder)
				}
				cp.drawerHeader("COLLECTION", title, "", "")
			})

			switch mode {
			case favoriteSettings:
				ui.Dynamic(func() {
					v.activitySig.Get()
					v.themeSig.Get()
					v.localeSig.Get()
					cp := *p
					cp.Theme = p.currentTheme()
					text := cp.Assets.Text
					folder := v.Activity.Folder()
					ui.Column().Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.Gap(6)).Children(func() {
						cp.favoriteFolderOption(cp.sourceFolderText(text.Activity.EditFolder), "settings", favoriteDialogEdit, func() {
							*dialog = favoriteDialog{mode: favoriteEdit, title: folder.Title, private: folder.Private != nil && *folder.Private}
							p.State.Focus = favoriteDialogName
						})
						if folder.CanDelete {
							cp.favoriteFolderOption(cp.sourceFolderText(text.Activity.DeleteFolder), "trash", favoriteDialogDelete, func() {
								dialog.mode = favoriteDelete
								p.State.Focus = app.CloseModal
							})
						}
					})
				})
			case favoriteCreate, favoriteEdit:
				p.favoriteNameFields(dialog, editingSig)
			}

			ui.Dynamic(func() {
				v.activitySig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				cp := *p
				cp.Theme = p.currentTheme()
				errorHeight := float32(28)
				if dialog.errorText != "" {
					errorHeight = 32
				}
				if mode == favoriteCreate || mode == favoriteEdit || dialog.errorText != "" {
					ui.Text(dialog.errorText).Style(s.Width(s.Fill), s.Height(errorHeight), s.Margin(15, 0, 0, 0), s.FontSize(18), s.LineHeight(1.8), s.TextColor(s.Palette.Warning))
				}
				ui.Box().Style(s.Height(28))
				cp.favoriteDialogButtons(dialog)
			})
			ui.Spacer().Style(s.Grow(1))
			ui.Dynamic(func() {
				v.localeSig.Get()
				p.drawerFooter(p.Assets.Text.Modal.HintSelect, p.Assets.Text.Modal.HintSave)
			})
		})
	})
}

func (p *PageContext) favoriteFolderOption(label, icon string, id app.FocusID, action func()) {
	button := ui.Button("").Key(string(id)).Label(label).Style(
		s.Width(s.Fill), s.Height(62), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0),
		ui.Animate(&focusColorTransition),
		s.Dynamic(func() s.Attr {
			th := p.currentTheme()
			if p.isFocused(id) {
				return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Secondary)))
		}),
	).OnClick(func() { p.dispatch(action) })
	p.bind(button, id, favoriteDialogRegion)
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 18), s.Align(s.Center)).Children(func() {
			ui.Icon(p.Assets.Icon(icon)).Style(s.Width(23), s.Height(23))
			ui.Spacer().Style(s.Grow(1))
			ui.Text(label).Style(s.FontSize(23))
		})
	})
}

func (p *PageContext) favoriteDialogButtons(dialog *favoriteDialog) {
	text := p.Assets.Text
	ui.Row().Style(s.Gap(6)).Children(func() {
		if dialog.mode != favoriteSettings {
			label, icon := text.Activity.SaveFolder, ""
			switch dialog.mode {
			case favoriteDelete:
				label, icon = p.sourceFolderText(text.Activity.DeleteFolder), "trash"
			case favoriteConfirmRemove:
				label, icon = text.Activity.ConfirmRemove, "trash"
			}
			if dialog.pending {
				label = text.Activity.SavingFolder
			}
			p.favoriteAction(label, icon, favoriteDialogSave, favoriteDialogActions, p.saveFavoriteDialog).
				Disabled(dialog.pending || dialog.editing)
		}
		label := text.Activity.CancelFolder
		if dialog.mode == favoriteSettings {
			label = text.Close
		}
		p.favoriteAction(label, "", app.CloseModal, favoriteDialogActions, func() { p.State.Back() }).Disabled(dialog.pending)
	})
}

func (p *PageContext) favoriteNameFields(dialog *favoriteDialog, editingSig *ui.Memo[bool]) {
	v := p.host
	ui.Text(func() string {
		return p.text().Activity.FolderName
	}).Style(s.Height(28), s.Margin(28, 0, 15, 0), s.FontSize(20), s.LineHeight(1.4), s.TextColor(p.textSecondary))

	ui.Show(editingSig, func() {
		inputSig := ui.NewSignal(dialog.input)
		text, colors, d := p.Assets.Text.Activity, p.currentTheme().Colors, p.colors()
		field := ui.TextInput(inputSig).
			Placeholder(text.FolderNamePlaceholder).
			MaxLength(provider.FavoriteFolderTitleLimit).
			ReturnKey(ui.ReturnDone).
			OnChange(func() {
				dialog.input = inputSig.Peek()
			}).
			OnTextKey(func(key ui.TextKey) bool {
				switch key.Key {
				case ui.KeyEnter:
					v.dispatch(func() {
						dialog.title = key.Text()
						dialog.editing = false
						dialog.errorText = ""
						p.State.Focus = favoriteDialogName
					})
					return true
				case ui.KeyEscape:
					v.dispatch(func() {
						dialog.editing = false
						dialog.errorText = ""
						p.State.Focus = favoriteDialogName
					})
					return true
				default:
					return false
				}
			})
		attrs := []s.Attr{
			s.Width(s.Fill), s.Height(71), s.Radius(12), s.Padding(0, 22),
			s.Background(p.surfaceInput), s.BorderWidth(1), s.BorderColor(d.strongBorder),
			s.TextColor(s.Palette.Text), s.PlaceholderColor(s.Palette.TextMuted), s.FontSize(25),
		}
		if p.active {
			attrs = append(attrs, s.Shadow(s.BoxShadow{Spread: 2, Color: paint(colors.Focus.Ring)}))
		}
		el := field.Key("favorite-folder-name").Style(attrs...).Label(text.FolderName)
		p.bindTextInput(el, favoriteDialogInput, favoriteNameRegion)
		if p.active {
			el.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
	}, func() {
		ui.Dynamic(func() {
			v.activitySig.Get()
			v.themeSig.Get()
			v.localeSig.Get()
			cp := *p
			cp.Theme = p.currentTheme()
			text, colors, d := cp.Assets.Text.Activity, cp.Theme.Colors, cp.uiColors()
			name, ink := dialog.title, paint(colors.Text.Primary)
			if name == "" {
				name, ink = text.FolderNamePlaceholder, paint(colors.Text.Muted)
			}
			field := ui.Button("").Key(string(favoriteDialogName)).Label(name).Style(
				s.Width(s.Fill), s.Height(71), s.Radius(12), s.Padding(0),
				s.Background(paint(colors.Surface.Input)), s.BorderWidth(1), s.BorderColor(d.strongBorder), s.TextColor(ink),
				s.Dynamic(func() s.Attr {
					if p.isFocused(favoriteDialogName) {
						return s.Shadow(s.BoxShadow{Spread: 2, Color: paint(p.currentTheme().Colors.Focus.Ring)})
					}
					return s.Shadow(s.BoxShadow{})
				}),
			).Disabled(dialog.pending).OnClick(func() {
				p.dispatch(func() {
					dialog.input, dialog.editing = dialog.title, true
					p.State.Focus = favoriteDialogInput
				})
			})
			cp.bind(field, favoriteDialogName, favoriteNameRegion)
			field.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 22), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.SingleLine(true), s.FontSize(25), s.TextColor(ink))
				})
			})
		})
	})

	ui.Dynamic(func() {
		v.activitySig.Get()
		v.themeSig.Get()
		v.localeSig.Get()
		cp := *p
		cp.Theme = p.currentTheme()
		text := cp.Assets.Text.Activity
		status := text.FolderPublic
		if dialog.private {
			status = text.FolderPrivate
		}
		toggle := ui.Button("").Key(string(favoriteDialogPrivacy)).Label(text.PrivateFolder+" "+status).
			Role(ui.RoleSwitch).Checked(dialog.private).Style(
			s.Width(s.Fill), s.Margin(25, 0, 0, 0), s.Height(70), s.Radius(10), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0),
			ui.Animate(&focusColorTransition),
			s.Dynamic(func() s.Attr {
				th := p.currentTheme()
				if p.isFocused(favoriteDialogPrivacy) {
					return s.Of(s.Background(paint(th.Colors.Focus.Background)), s.TextColor(paint(th.Colors.Focus.Foreground)))
				}
				return s.Of(s.Background(s.Transparent), s.TextColor(paint(th.Colors.Text.Primary)))
			}),
		).Disabled(dialog.pending).
			OnClick(func() { p.dispatch(func() { dialog.private = !dialog.private }) })
		cp.bind(toggle, favoriteDialogPrivacy, favoritePrivacyRegion)
		toggle.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 15), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Icon(cp.Assets.Icon("lock")).Style(s.Width(22), s.Height(22))
				ui.Text(text.PrivateFolder).Style(s.FontSize(22))
				ui.Spacer().Style(s.Grow(1))
				cp.preferenceSwitch(dialog.private)
			})
		})
	})
}

func (p *PageContext) saveFavoriteDialog() {
	view, activity := p.host, p.host.Activity
	dialog := &view.favorites.dialog
	if dialog.pending || dialog.editing {
		return
	}
	folder := activity.Folder()
	edit := provider.FavoriteFolderEdit{Folder: folder.ID, Title: strings.TrimSpace(dialog.title), Private: dialog.private}
	switch dialog.mode {
	case favoriteCreate:
		edit.Action, edit.Folder = provider.FavoriteFolderCreate, ""
	case favoriteEdit:
		edit.Action = provider.FavoriteFolderUpdate
	case favoriteDelete:
		edit.Action = provider.FavoriteFolderDelete
	case favoriteConfirmRemove:
		edit.Action, edit.Resources = provider.FavoriteFolderRemove, dialog.resources
	}
	if dialog.mode == favoriteCreate || dialog.mode == favoriteEdit {
		if edit.Title == "" {
			dialog.errorText = p.Assets.Text.Activity.FolderNameRequired
			p.State.Focus = favoriteDialogName
			return
		}
		directory := activity.Snapshot(provider.AccountQuery{Section: provider.AccountFavorites})
		for _, existing := range directory.Page.Rows {
			if existing.ID != edit.Folder && strings.EqualFold(existing.Title, edit.Title) {
				dialog.errorText = p.Assets.Text.Activity.FolderDuplicate
				p.State.Focus = favoriteDialogName
				return
			}
		}
	}
	dialog.errorText = ""
	dialog.pending = activity.EditFavoriteFolder(edit, func(completed int, err error) {
		dialog.pending = false
		if err != nil {
			dialog.errorText = p.requestError(provider.CodeOf(err))
			dialog.resources = dialog.resources[completed:]
			view.Notify()
			return
		}
		view.dispatch(func() {
			p.State.Back()
			if dialog.saved != nil {
				dialog.saved()
			}
			if edit.Action == provider.FavoriteFolderDelete {
				p.State.Back()
				p.State.Focus = app.ContentAction
			}
			if edit.Action == provider.FavoriteFolderRemove {
				view.favorites.management = favoriteManagement{}
				p.State.Focus = app.ContentAction
				view.reveal = true
			}
		})
	})
	if !dialog.pending {
		dialog.errorText = p.Assets.Text.FailedTitle
	}
}
