package tvui

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/plugin"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	credServerField   app.FocusID = "auth/cred/server"
	credServerEdit    app.FocusID = "auth/cred/server-edit"
	credUsernameField app.FocusID = "auth/cred/username"
	credUsernameEdit  app.FocusID = "auth/cred/username-edit"
	credPasswordField app.FocusID = "auth/cred/password"
	credPasswordEdit  app.FocusID = "auth/cred/password-edit"
	credSubmitBtn     app.FocusID = "auth/cred/submit"

	credServerMaxLen   = 256
	credUsernameMaxLen = 128
	credPasswordMaxLen = 256
)

type credentialsField uint8

const (
	credFieldNone credentialsField = iota
	credFieldServer
	credFieldUsername
	credFieldPassword
)

type credentialsDraft struct {
	serverURL  string
	username   string
	password   string
	input      string
	editing    credentialsField
	localError string
}

func (d *credentialsDraft) clear() {
	d.serverURL = ""
	d.username = ""
	d.password = ""
	d.input = ""
	d.editing = credFieldNone
	d.localError = ""
}

func (d *credentialsDraft) fieldFocus() app.FocusID {
	switch d.editing {
	case credFieldServer:
		return credServerField
	case credFieldPassword:
		return credPasswordField
	default:
		return credUsernameField
	}
}

type credentialsSignIn struct{}

func (credentialsSignIn) Render(p *PageContext) {
	v := p.host
	draft := &v.credDraft
	entry, _ := p.State.Current()
	usesServer := entry.UsesServerURL()

	if usesServer {
		p.region("cred-server", focusEdges{app.Down: {Focus: credUsernameField}})
		p.region("cred-username", focusEdges{app.Up: {Focus: credServerField}, app.Down: {Focus: credPasswordField}})
	} else {
		p.region("cred-username", focusEdges{app.Down: {Focus: credPasswordField}})
	}
	p.region("cred-password", focusEdges{app.Up: {Focus: credUsernameField}, app.Down: {Focus: credSubmitBtn}})
	p.region("cred-actions", focusEdges{app.Up: {Focus: credPasswordField}})

	editingSig := ui.NewMemo(func() credentialsField {
		v.authSig.Get()
		return draft.editing
	})
	successSig := ui.NewMemo(func() bool {
		v.authSig.Get()
		return v.Auth.SignIn().Phase == app.SignInSuccess
	})

	ui.Show(successSig, func() {
		ui.Dynamic(func() {
			v.themeSig.Get()
			v.localeSig.Get()
			cp := *p
			cp.Theme = p.currentTheme()
			labels := cp.Assets.Text.Auth
			ui.Column().Key("auth-cred-success").Style(s.Width(s.Fill), s.MinHeight(360), s.Align(s.Center), s.Justify(s.Center), s.Font(cp.uiFont)).Lang(cp.langTag()).Children(func() {
				cp.authProgress("check", labels.Success, labels.Continuing)
			})
		})
	}, func() {
		ui.Column().Key("auth-credentials").Style(s.Width(s.Fill), s.Font(p.uiFont)).Lang(p.langTag()).Children(func() {
			ui.Dynamic(func() {
				v.localeSig.Get()
				cp := *p
				cp.Theme = p.currentTheme()
				labels := cp.Assets.Text.Auth
				title := entry.Auth.CredentialsTitle
				if title == "" {
					title = labels.CredentialsTitle
				}
				description := entry.Auth.CredentialsDescription
				if description == "" {
					description = labels.CredentialsBody
				}
				cp.framelessHeader("ACCOUNT \u00b7 SIGN IN", "user", title, description)
			})

			if usesServer {
				p.renderCredentialsField(credentialsFieldSpec{
					kind:       credFieldServer,
					region:     "cred-server",
					fieldFocus: credServerField,
					editFocus:  credServerEdit,
					nextFocus:  credUsernameField,
					label:      func() string { return p.text().Auth.ServerURLLabel },
					placeholder: func() string {
						if entry.Auth.ServerURLPlaceholder != "" {
							return entry.Auth.ServerURLPlaceholder
						}
						return p.text().Auth.ServerURLPlaceholder
					},
					value:     func() string { return draft.serverURL },
					maxLen:    credServerMaxLen,
					keyboard:  ui.KeyboardURL,
					returnKey: ui.ReturnNext,
					autofill:  ui.AutofillNone,
					onCommit: func(val string) {
						draft.serverURL = strings.TrimSpace(val)
					},
				}, editingSig)
			}

			p.renderCredentialsField(credentialsFieldSpec{
				kind:       credFieldUsername,
				region:     "cred-username",
				fieldFocus: credUsernameField,
				editFocus:  credUsernameEdit,
				nextFocus:  credPasswordField,
				label:      func() string { return p.text().Auth.UsernameLabel },
				placeholder: func() string {
					if entry.Auth.UsernamePlaceholder != "" {
						return entry.Auth.UsernamePlaceholder
					}
					return p.text().Auth.UsernamePlaceholder
				},
				value:     func() string { return draft.username },
				maxLen:    credUsernameMaxLen,
				keyboard:  ui.KeyboardDefault,
				returnKey: ui.ReturnNext,
				autofill:  ui.AutofillUsername,
				onCommit: func(val string) {
					draft.username = strings.TrimSpace(val)
				},
			}, editingSig)

			p.renderCredentialsField(credentialsFieldSpec{
				kind:        credFieldPassword,
				region:      "cred-password",
				fieldFocus:  credPasswordField,
				editFocus:   credPasswordEdit,
				nextFocus:   credSubmitBtn,
				label:       func() string { return p.text().Auth.PasswordLabel },
				placeholder: func() string { return p.text().Auth.PasswordPlaceholder },
				value:       func() string { return draft.password },
				maxLen:      credPasswordMaxLen,
				keyboard:    ui.KeyboardDefault,
				returnKey:   ui.ReturnDone,
				autofill:    ui.AutofillPassword,
				password:    true,
				onCommit: func(val string) {
					draft.password = val
				},
			}, editingSig)

			ui.Dynamic(func() {
				v.authSig.Get()
				v.themeSig.Get()
				v.localeSig.Get()
				cp := *p
				cp.Theme = p.currentTheme()
				snapshot := v.Auth.SignIn()
				labels := cp.Assets.Text.Auth
				busy := snapshot.Phase == app.SignInLoading
				errText := draft.localError
				if errText == "" && snapshot.Phase == app.SignInFailed {
					errText = cp.credentialsAuthError(snapshot.Error)
				}
				if errText != "" {
					ui.Text(errText).Key("auth-cred-error").Style(s.Width(s.Fill), s.Margin(18, 0, 0, 0), s.FontSize(18), s.LineHeight(1.5), s.TextColor(s.Palette.Danger))
				}
				submitLabel := labels.SubmitCredentials
				if busy {
					submitLabel = labels.SubmittingCredentials
				}
				ui.Row().Key("auth-cred-actions").Style(s.Margin(32, 0, 0, 0), s.Gap(16)).Children(func() {
					cp.styledButton(submitLabel, "", credSubmitBtn, "cred-actions", func() {
						v.submitCredentials()
					}, cp.framelessButtonAppearance())
					cp.styledButton(cp.Assets.Text.Cancel, "", app.CloseModal, "cred-actions", func() {
						v.Auth.CancelSignIn()
						p.State.Back()
					}, cp.framelessButtonAppearance())
				})
			})
		})
	})
}

type credentialsFieldSpec struct {
	kind        credentialsField
	region      string
	fieldFocus  app.FocusID
	editFocus   app.FocusID
	nextFocus   app.FocusID
	label       func() string
	placeholder func() string
	value       func() string
	maxLen      int
	keyboard    ui.KeyboardKind
	returnKey   ui.ReturnKeyKind
	autofill    ui.AutofillKind
	password    bool
	onCommit    func(string)
}

func (p *PageContext) renderCredentialsField(spec credentialsFieldSpec, editingSig *ui.Memo[credentialsField]) {
	v := p.host
	draft := &v.credDraft

	ui.Column().Key("cred-group-"+spec.region).Style(s.Width(s.Fill), s.Margin(20, 0, 0, 0), s.Gap(8)).Children(func() {
		ui.Text(spec.label).Style(s.FontSize(16), s.FontWeight(500), s.TextColor(p.textSecondary))

		ui.Show(func() bool { return editingSig.Get() == spec.kind }, func() {
			inputSig := ui.NewSignal(draft.input)
			ui.Row().Key(spec.region+"-edit-box").Style(
				s.Width(s.Fill), s.Height(60), s.Padding(0, 22), s.Align(s.Center), s.Radius(12),
				s.Background(p.surfaceInput),
				s.BorderWidth(1), s.BorderColor(s.Palette.Focus),
				s.Dynamic(func() s.Attr {
					return s.Shadow(s.BoxShadow{Spread: 3, Color: paint(p.currentTheme().Colors.Focus.Ring)})
				}),
			).Children(func() {
				field := ui.TextInput(inputSig).
					Placeholder(spec.placeholder()).
					MaxLength(spec.maxLen).
					Keyboard(spec.keyboard).
					ReturnKey(spec.returnKey).
					Capitalize(ui.CapitalizeNone).
					Autocorrect(false)
				if spec.autofill != ui.AutofillNone {
					field = field.Autofill(spec.autofill)
				}
				if spec.password {
					field = field.Password(true)
				}
				field = field.OnChange(func() {
					val := inputSig.Peek()
					draft.input = val
					spec.onCommit(val)
					if draft.localError != "" {
						draft.localError = ""
						v.NotifyAuth()
					}
				}).OnTextKey(func(key ui.TextKey) bool {
					switch key.Key {
					case ui.KeyEnter:
						v.dispatch(func() {
							spec.onCommit(key.Text())
							draft.input = ""
							draft.editing = credFieldNone
							draft.localError = ""
							v.State.Focus, v.reveal = spec.nextFocus, true
						})
						return true
					case ui.KeyEscape:
						v.dispatch(func() {
							draft.input = ""
							draft.editing = credFieldNone
							v.State.Focus, v.reveal = spec.fieldFocus, true
						})
						return true
					default:
						return false
					}
				})
				el := field.Key(spec.region+"-input").Style(
					s.Grow(1), s.MinWidth(0), s.Height(42), s.Padding(0, 0),
					s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent),
					s.FontSize(22), s.TextColor(s.Palette.Text), s.PlaceholderColor(s.Palette.TextMuted),
				).Label(spec.label())
				p.bindTextInput(el, spec.editFocus, spec.region)
				if p.active {
					el.AutoFocus(ui.FocusOptions{PreventScroll: true})
				}
			})
		}, func() {
			displayState := func() (display, accessible string, hasVal bool) {
				v.authSig.Get()
				val := spec.value()
				label := spec.label()
				display = val
				if spec.password && display != "" {
					display = strings.Repeat("\u2022", utf8.RuneCountInString(display))
				}
				if display == "" {
					display = spec.placeholder()
				} else {
					hasVal = true
				}
				accessible = label
				if !spec.password && val != "" {
					accessible = label + ": " + val
				}
				return display, accessible, hasVal
			}
			inkFn := func() s.Color {
				_, _, hasVal := displayState()
				if hasVal {
					return paint(p.currentTheme().Colors.Text.Primary)
				}
				return paint(p.currentTheme().Colors.Text.Muted)
			}
			btn := ui.Button("").Key(string(spec.fieldFocus)).Label(func() string {
				_, accessible, _ := displayState()
				return accessible
			}).Style(
				s.Width(s.Fill), s.Height(60), s.Padding(0, 22), s.Radius(12),
				s.Background(p.surfaceInput), s.BorderWidth(1), s.TextColor(inkFn),
				s.Dynamic(func() s.Attr {
					if p.isFocused(spec.fieldFocus) {
						ring := paint(p.currentTheme().Colors.Focus.Ring)
						return s.Of(s.BorderColor(ring), s.Shadow(s.BoxShadow{Spread: 3, Color: ring}))
					}
					return s.Of(s.BorderColor(p.colors().strongBorder), s.Shadow(s.BoxShadow{}))
				}),
			).OnClick(func() {
				p.dispatch(func() {
					if v.Auth.SignIn().Phase == app.SignInLoading {
						return
					}
					draft.input = spec.value()
					draft.editing = spec.kind
					draft.localError = ""
					p.State.Focus = spec.editFocus
				})
			})
			p.bind(btn, spec.fieldFocus, spec.region)
			btn.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						display, _, _ := displayState()
						return display
					}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(22), s.TextColor(inkFn))
				})
			})
		})
	})
}

func (v *View) submitCredentials() {
	if v.Auth == nil {
		return
	}
	if phase := v.Auth.SignIn().Phase; phase == app.SignInLoading || phase == app.SignInSuccess {
		return
	}
	entry, ok := v.State.Current()
	if !ok {
		return
	}
	draft := &v.credDraft
	labels := v.Assets.Text.Auth
	serverURL := strings.TrimSpace(draft.serverURL)
	username := strings.TrimSpace(draft.username)
	draft.serverURL = serverURL
	draft.username = username

	if entry.RequiresServerURL() || (entry.UsesServerURL() && serverURL != "") {
		_, normalized, err := plugin.NormalizeServerOrigin(serverURL)
		if err != nil {
			draft.localError = labels.ServerURLInvalid
			v.State.Focus, v.reveal = credServerField, true
			v.Notify()
			return
		}
		serverURL = normalized
		draft.serverURL = normalized
	}
	if username == "" {
		draft.localError = labels.UsernameRequired
		v.State.Focus, v.reveal = credUsernameField, true
		v.Notify()
		return
	}

	draft.localError = ""
	draft.editing = credFieldNone
	draft.input = ""
	v.Auth.StartCredentialsSignIn(provider.CredentialsRequest{
		ServerURL: serverURL,
		Username:  username,
		Password:  draft.password,
	}, v.dismissAfter(app.SignInCredentials))
	v.Notify()
}

func (v *View) backFromCredentialsSignIn() bool {
	if v.credDraft.editing != credFieldNone {
		target := v.credDraft.fieldFocus()
		v.credDraft.editing = credFieldNone
		v.credDraft.input = ""
		v.State.Focus, v.reveal = target, true
		return true
	}
	return v.Auth != nil && v.Auth.SignIn().Phase == app.SignInSuccess
}

func (p *PageContext) credentialsAuthError(code provider.ErrorCode) string {
	switch code {
	case provider.NeedsSignIn, provider.Denied:
		return p.Assets.Text.Auth.InvalidCredentials
	case provider.Network, provider.Timeout, provider.RateLimited:
		return p.Assets.Text.Auth.NetworkFailed
	default:
		return p.Assets.Text.Auth.Failed
	}
}
