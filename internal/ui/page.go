package tvui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/theme"
)

type PageContext struct {
	State         *app.State
	Assets        *Assets
	Theme         theme.Theme
	Preferences   app.PreferencesStore
	Pages         *Pages
	Version       string
	Location      app.Location
	Node          app.Route
	Title         string
	Width, Height float32
	active        bool
	scope         *focusScope
	host          *View
	left          focusDestination
	outlet        func()
}

func (p *PageContext) Outlet() {
	if p.outlet != nil {
		p.outlet()
	}
}

func (p *PageContext) dispatch(action func()) { p.host.dispatch(action) }

func (p *PageContext) focusScope() *focusScope {
	if p.scope != nil {
		return p.scope
	}
	return p.host.focus.currentScope()
}

func (p *PageContext) region(id string, edges focusEdges) {
	if edges[app.Left].isZero() && !p.left.isZero() {
		if edges == nil {
			edges = make(focusEdges)
		}
		edges[app.Left] = p.left
	}
	scope := p.focusScope()
	if scope != nil {
		scope.setRegion(id, focusRegion{edges: edges})
	}
}

func (p *PageContext) bind(element ui.Element, id app.FocusID, group string) {
	p.host.bind(element, id, group, p.focusScope(), p.active, nil)
}

func (p *PageContext) bindDirection(element ui.Element, id app.FocusID, group string, direction func(app.Direction) bool) {
	p.host.bind(element, id, group, p.focusScope(), p.active, direction)
}

func (p *PageContext) bindTextInput(element ui.Element, id app.FocusID, group string) {
	p.host.bindTextInput(element, id, group, p.focusScope(), p.active)
}

// isFocused reports whether id should paint as focused in this page context,
// tracking reactive focus changes via the O(1) focus selector when active.
func (p *PageContext) isFocused(id app.FocusID) bool {
	if p.host == nil {
		return p.State != nil && p.State.Focus == id
	}
	if p.scope != nil && p.host.activeScopeSig != nil && p.host.activeScopeSig.Get() != p.scope {
		if p.Pages != nil && (p.Pages.components[p.Location.Route].PreserveFocusUnderlay || p.Pages.components[p.State.Route].PreserveFocusUnderlay) {
			return p.Location.Focus == id
		}
		return false
	}
	if !p.active {
		if p.Pages != nil && (p.Pages.components[p.Location.Route].PreserveFocusUnderlay || p.Pages.components[p.State.Route].PreserveFocusUnderlay) {
			return p.Location.Focus == id
		}
		return false
	}
	return p.host.isFocusSelected(id)
}

func (v *View) isFocusSelected(id app.FocusID) bool {
	if v.focusSel != nil {
		return v.focusSel.Is(id)
	}
	return v.focusSig.Get() == id
}

// pageThemeKey compares resolved theme values with Focus.Ring cleared so page and
// panel DynamicOn keys rebuild on any semantic token change while Focus.Ring-only
// updates stay reactive without tearing down subtrees.
type pageThemeKey = theme.Theme

// currentTheme returns the live resolved theme, subscribing reactive callers to theme updates.
func (p *PageContext) currentTheme() theme.Theme {
	if p.host != nil && p.host.themeSig != nil {
		return p.host.themeSig.Get()
	}
	return p.Theme
}

// pageTheme returns the live resolved theme with Focus.Ring cleared for DynamicOn keys.
func (p *PageContext) pageTheme() pageThemeKey {
	t := p.currentTheme()
	t.Colors.Focus.Ring = 0
	return t
}

// colors returns pre-derived component tints, subscribing reactive callers to theme updates.
func (p *PageContext) colors() uiColors {
	if p.host != nil && p.host.colorsSig != nil {
		return p.host.colorsSig.Get()
	}
	return deriveColors(p.Theme)
}

// text returns the active localized labels, subscribing reactive callers to locale updates.
func (p *PageContext) text() labels {
	if p.host != nil && p.host.localeSig != nil {
		return p.host.localeSig.Get().text
	}
	if p.Assets != nil {
		return p.Assets.Text
	}
	return labels{}
}

// Reactive color method values for zero-boilerplate style bindings.
func (p *PageContext) textPrimary() s.Color   { return paint(p.currentTheme().Colors.Text.Primary) }
func (p *PageContext) textSecondary() s.Color { return paint(p.currentTheme().Colors.Text.Secondary) }
func (p *PageContext) textMuted() s.Color     { return paint(p.currentTheme().Colors.Text.Muted) }
func (p *PageContext) surfacePanel() s.Color  { return paint(p.currentTheme().Colors.Surface.Panel) }
func (p *PageContext) surfaceInput() s.Color  { return paint(p.currentTheme().Colors.Surface.Input) }
func (p *PageContext) borderStrong() s.Color  { return p.colors().strongBorder }

// coverImage returns a memoized reactive image source bound to catalog artwork updates.
func (p *PageContext) coverImage(location string) func() ui.ImageSource {
	if location == "" {
		return func() ui.ImageSource { return nil }
	}
	memo := ui.NewMemo(func() ui.ImageSource {
		if p.host != nil && p.host.artworkSig != nil {
			p.host.artworkSig.Get()
		}
		if bmp := p.catalogCover(location); bmp != nil {
			return bmp
		}
		return nil
	})
	return memo.Get
}

func (p *PageContext) paintFocus() app.FocusID {
	if p.host != nil && p.scope != nil && p.host.activeScopeSig != nil && p.host.activeScopeSig.Get() != p.scope {
		if p.Pages != nil &&
			(p.Pages.components[p.Location.Route].PreserveFocusUnderlay || p.Pages.components[p.State.Route].PreserveFocusUnderlay) {
			return p.Location.Focus
		}
		return ""
	}
	if !p.active && p.Pages != nil &&
		(p.Pages.components[p.Location.Route].PreserveFocusUnderlay || p.Pages.components[p.State.Route].PreserveFocusUnderlay) {
		// Keep the recorded highlight under a detail transition or modal.
		return p.Location.Focus
	}
	if p.host != nil && p.host.focusSig != nil {
		return p.host.focusSig.Get()
	}
	return p.State.Focus
}

func (p *PageContext) scroll() *ui.ScrollState { return p.host.scrollFor(p.Location, p.active) }

func (p *PageContext) langTagPeek() string {
	if p != nil && p.host != nil && p.host.localeSig != nil {
		return p.host.localeSig.Peek().tag
	}
	if p != nil && p.Assets != nil {
		return p.Assets.LangTag()
	}
	return "zh-CN"
}

func (p *PageContext) uiFontPeek() string {
	if p != nil && p.host != nil && p.host.localeSig != nil {
		return p.host.localeSig.Peek().font
	}
	if p != nil && p.Assets != nil {
		return p.Assets.FontFamily()
	}
	return "system-ui, PingFang SC, Hiragino Sans"
}

func (p *PageContext) langTag() string {
	if p != nil && p.host != nil && p.host.localeSig != nil {
		return p.host.localeSig.Get().tag
	}
	if p != nil && p.Assets != nil {
		return p.Assets.LangTag()
	}
	return "zh-CN"
}

func (p *PageContext) uiFont() string {
	if p != nil && p.host != nil && p.host.localeSig != nil {
		return p.host.localeSig.Get().font
	}
	if p != nil && p.Assets != nil {
		return p.Assets.FontFamily()
	}
	return "system-ui, PingFang SC, Hiragino Sans"
}

type contentPage struct{}

func (contentPage) Render(p *PageContext) {
	p.region("content", nil)
	p.headingFunc(func() string {
		if p.host != nil && p.host.localeSig != nil {
			if title := p.host.localeSig.Get().text.Nav[p.Location.Page]; title != "" {
				return title
			}
		}
		return p.Title
	}, "")
	p.emptyFunc(
		func() string { return p.text().EmptyTitle },
		func() string { return p.text().EmptyNote },
		func() string { return p.text().SwitchEntry },
		app.ContentAction, "content", func() { p.State.OpenEntries("") },
	)
}

func (p *PageContext) renderUnavailableContent() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(148, 83, 0, 103), s.Gap(44)).Children(func() {
		contentPage{}.Render(p)
	})
}
