package tvui

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
)

type focusDestination struct {
	Focus   app.FocusID
	Region  string
	Resolve func() app.FocusID
}

func (d focusDestination) isZero() bool {
	return d.Focus == "" && d.Region == "" && d.Resolve == nil
}

type focusEdges map[app.Direction]focusDestination
type focusRegion struct {
	edges      focusEdges
	navigation bool
}
type focusItem struct {
	target    app.FocusTarget
	el        ui.Element
	elementID uint64
	group     string
	direction func(app.Direction) bool
}

func (i *focusItem) bounds() ui.Rect {
	if i == nil || !i.el.Valid() {
		return ui.Rect{}
	}
	return i.el.Bounds()
}

type focusScope struct {
	controls []*focusItem
	groups   map[string]focusRegion
}

func newFocusScope() *focusScope {
	return &focusScope{groups: make(map[string]focusRegion)}
}

func (s *focusScope) setRegion(id string, region focusRegion) {
	if s.groups == nil {
		s.groups = make(map[string]focusRegion)
	}
	s.groups[id] = region
}

func (s *focusScope) add(item *focusItem) {
	s.controls = append(s.controls, item)
}

func (s *focusScope) remove(item *focusItem) {
	s.controls = slices.DeleteFunc(s.controls, func(c *focusItem) bool { return c == item })
}

type focusController struct {
	active  *focusScope
	stack   []*focusScope
	syncing bool
	onScope func(*focusScope)
}

func (f *focusController) begin() {
	scope := newFocusScope()
	f.active = scope
	f.stack = []*focusScope{scope}
	if f.onScope != nil {
		f.onScope(scope)
	}
}

func (f *focusController) currentScope() *focusScope {
	if f.active == nil {
		f.begin()
	}
	return f.active
}

func (f *focusController) pushScope(scope *focusScope) {
	f.stack = append(f.stack, scope)
	f.active = scope
	if f.onScope != nil {
		f.onScope(scope)
	}
}

func (f *focusController) popScope(scope *focusScope) {
	f.stack = slices.DeleteFunc(f.stack, func(s *focusScope) bool { return s == scope })
	if len(f.stack) > 0 {
		f.active = f.stack[len(f.stack)-1]
	} else {
		f.active = nil
	}
	if f.onScope != nil {
		f.onScope(f.active)
	}
}

func (f *focusController) groups() map[string]focusRegion {
	if f.active == nil {
		return nil
	}
	return f.active.groups
}

func (f *focusController) controls() []*focusItem {
	if f.active == nil {
		return nil
	}
	return f.active.controls
}

func (f *focusController) area(id app.FocusID) app.FocusArea {
	groups := f.groups()
	for _, control := range f.controls() {
		if control.target.ID == id && groups[control.group].navigation {
			return app.NavigationArea
		}
	}
	return app.ContentArea
}

func (f *focusController) destination(destination focusDestination) app.FocusID {
	if destination.Focus == "" && destination.Resolve != nil {
		destination.Focus = ui.Untrack(destination.Resolve)
	}
	for _, control := range f.controls() {
		if destination.Focus != "" && control.target.ID == destination.Focus {
			return destination.Focus
		}
	}
	if destination.Region == "" {
		return ""
	}
	var fallback app.FocusID
	var best app.FocusID
	var bestRect ui.Rect
	for _, control := range f.controls() {
		if control.group != destination.Region {
			continue
		}
		if fallback == "" {
			fallback = control.target.ID
		}
		r := control.bounds()
		if r.W <= 0 && r.H <= 0 {
			continue
		}
		if best == "" || r.Y < bestRect.Y-1 || (r.Y <= bestRect.Y+1 && r.X < bestRect.X) {
			best = control.target.ID
			bestRect = r
		}
	}
	if best != "" {
		return best
	}
	return fallback
}

func (f *focusController) item(id app.FocusID) *focusItem {
	for _, control := range f.controls() {
		if control.target.ID == id {
			r := control.bounds()
			control.target.X, control.target.Y, control.target.W, control.target.H = r.X, r.Y, r.W, r.H
			return control
		}
	}
	return nil
}

func (f *focusController) neighbor(current *focusItem, direction app.Direction) app.FocusID {
	var targets []app.FocusTarget
	for _, control := range f.controls() {
		if control.group == current.group {
			r := control.bounds()
			targets = append(targets, app.FocusTarget{ID: control.target.ID, X: r.X, Y: r.Y, W: r.W, H: r.H})
		}
	}
	next := app.Neighbor(targets, current.target.ID, direction)
	if next == current.target.ID {
		if target := f.destination(f.groups()[current.group].edges[direction]); target != "" {
			next = target
		}
	}
	return next
}

func (v *View) move(direction app.Direction) {
	reg := v.Pages.components[v.State.Route]
	if v.commentLightbox == nil && reg.BeforeMove != nil {
		reg.BeforeMove(v)
	}
	current := v.focus.item(v.State.Focus)
	if current == nil || (current.direction != nil && current.direction(direction)) {
		return
	}
	next := v.focus.neighbor(current, direction)
	if next == v.State.Focus {
		return
	}
	v.moveFocus(next, direction, true)
	if current.group == "rail" && (direction == app.Up || direction == app.Down) {
		v.selectRailFocus(next)
		return
	}
	if reg.AfterMove != nil {
		reg.AfterMove(v, direction, current.group, next)
	}
}

func (v *View) selectRailFocus(next app.FocusID) {
	if next == railNowPlaying {
		return
	}
	raw, ok := strings.CutPrefix(string(next), "rail/")
	if !ok || raw == "" {
		return
	}
	page := app.Page(raw)
	if v.Pages.navigationOwner(v.State.Route) == page {
		return
	}
	if v.State.Navigate(app.Route{Page: page}) {
		v.State.Focus, v.State.Area, v.reveal = next, app.NavigationArea, true
		v.syncFocusSignals(true)
	}
}

func (v *View) moveFocus(next app.FocusID, direction app.Direction, reveal bool) {
	if v.State.Page == app.Home {
		v.home.featureStep = 1
		if direction == app.Left || direction == app.Up {
			v.home.featureStep = -1
		}
	}
	v.State.Focus, v.State.Area, v.reveal = next, v.focus.area(next), reveal
	v.syncFocusSignals(reveal)
}

type focusWatchKey struct {
	focused bool
	seq     uint64
}

func (v *View) bind(element ui.Element, id app.FocusID, group string, scope *focusScope, active bool, direction func(app.Direction) bool) {
	v.ensureSignals()
	element.FocusRing(false)
	if !active || scope == nil {
		return
	}
	element.Focusable()
	item := &focusItem{
		target:    app.FocusTarget{ID: id},
		el:        element,
		elementID: element.ID(),
		group:     group,
		direction: direction,
	}
	scope.add(item)
	ui.OnCleanup(func() {
		scope.remove(item)
		if v.revealPendingID == item.elementID && item.bounds().W == 0 && item.bounds().H == 0 && v.State != nil && v.State.Focus == id {
			v.reveal = true
			v.revealPendingID = 0
		}
	})
	if v.State != nil && v.focus.active == scope && v.State.Focus == id && v.focusSig.Peek() != id {
		v.syncFocusSignals(v.reveal)
	}

	element.OnFocus(func(in bool) {
		if !v.focus.syncing && in && v.focus.active == scope && v.State.Focus != id {
			v.State.Focus = id
			v.State.Area = v.focus.area(id)
			v.syncFocusSignals(false)
		}
	})

	element.OnKey(func(event ui.KeyEvent) bool {
		if v.focus.active != scope {
			return false
		}
		return v.handleFocusedKey(event, group)
	})

	ui.Watch(func() focusWatchKey {
		if v.activeScopeSig.Get() != scope {
			return focusWatchKey{}
		}
		if !v.isFocusSelected(id) {
			return focusWatchKey{}
		}
		return focusWatchKey{focused: true, seq: v.focusSeqSig.Get()}
	}, func(next, prev focusWatchKey) {
		if !next.focused || !element.Valid() || (v.State != nil && v.State.Focus != id) {
			return
		}
		prevSync := v.focus.syncing
		v.focus.syncing = true
		element.Focus(ui.FocusOptions{PreventScroll: true})
		v.focus.syncing = prevSync
		if !element.Focused() {
			element.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
		if v.reveal {
			v.reveal = false
			v.revealPendingID = item.elementID
			if v.State.Page == app.Home && v.activeScroll != nil && group == homeHeader {
				v.revealPendingID = 0
				v.activeScroll.ScrollTo(0, 0, focusScroll)
				return
			}
			element.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &focusScroll, BlockEndMargin: focusBottomMargin})
		}
	})
}

func (v *View) bindTextInput(element ui.Element, id app.FocusID, group string, scope *focusScope, active bool) {
	v.ensureSignals()
	element.FocusRing(false)
	if !active || scope == nil {
		return
	}
	item := &focusItem{
		target:    app.FocusTarget{ID: id},
		el:        element,
		elementID: element.ID(),
		group:     group,
	}
	scope.add(item)
	ui.OnCleanup(func() {
		scope.remove(item)
		if v.revealPendingID == item.elementID && item.bounds().W == 0 && item.bounds().H == 0 && v.State != nil && v.State.Focus == id {
			v.reveal = true
			v.revealPendingID = 0
		}
	})
	if v.State != nil && v.focus.active == scope && v.State.Focus == id && v.focusSig.Peek() != id {
		v.syncFocusSignals(v.reveal)
	}

	element.OnFocus(func(in bool) {
		if !v.focus.syncing && in && v.focus.active == scope && v.State.Focus != id {
			v.State.Focus = id
			v.State.Area = v.focus.area(id)
			v.syncFocusSignals(false)
		}
	})

	ui.Watch(func() focusWatchKey {
		if v.activeScopeSig.Get() != scope {
			return focusWatchKey{}
		}
		if !v.isFocusSelected(id) {
			return focusWatchKey{}
		}
		return focusWatchKey{focused: true, seq: v.focusSeqSig.Get()}
	}, func(next, prev focusWatchKey) {
		if !next.focused || !element.Valid() || (v.State != nil && v.State.Focus != id) {
			return
		}
		prevSync := v.focus.syncing
		v.focus.syncing = true
		element.Focus(ui.FocusOptions{PreventScroll: true})
		v.focus.syncing = prevSync
		if !element.Focused() {
			element.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
		if v.reveal {
			v.reveal = false
			v.revealPendingID = item.elementID
			element.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &focusScroll, BlockEndMargin: focusBottomMargin})
		}
	})
}

// FocusedID returns the currently focused MikuTV FocusID in the active focus scope.
func (v *View) FocusedID() app.FocusID {
	for _, control := range v.focus.controls() {
		if control.el.Valid() && control.el.Focused() {
			return control.target.ID
		}
	}
	return ""
}

func (v *View) handleFocusedKey(event ui.KeyEvent, group string) bool {
	if v.Trace {
		log.Printf("remote input: key=%v focus=%s repeat=%t", event.Key, v.State.Focus, event.Repeat)
	}
	if v.commentLightbox == nil {
		if handle := v.Pages.components[v.State.Route].HandleKey; handle != nil && handle(v, event, group) {
			return true
		}
		if event.Key == ui.KeySpace && !event.Repeat && v.HasBackgroundAudio() && v.backgroundAudioPlayPauseAllowed() {
			v.dispatch(func() {
				v.Playback.Toggle()
				v.syncNowPlaying(time.Now())
			})
			return true
		}
	}
	switch event.Key {
	case ui.KeyLeft:
		v.dispatchMove(app.Left)
	case ui.KeyRight:
		v.dispatchMove(app.Right)
	case ui.KeyUp:
		v.dispatchMove(app.Up)
	case ui.KeyDown:
		v.dispatchMove(app.Down)
	default:
		return false
	}
	return true
}
