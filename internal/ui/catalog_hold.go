package tvui

import (
	"log"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	catalogHoldSpeed = 1900.0 // DIPs per second in either direction.
)

type catalogHold struct {
	key   ui.Key
	frame time.Time
	loop  *ui.FrameLoop
}

func (v *View) stopCatalogHold() {
	if v.home.hold.loop != nil {
		v.home.hold.loop.Stop()
	}
	v.home.hold = catalogHold{}
	if v.holdKeySig != nil {
		v.holdKeySig.Set(ui.KeyUnknown)
	}
}

func (v *View) startCatalogHold(key ui.Key, group string) bool {
	scroll := v.activeScroll
	if (key != ui.KeyUp && key != ui.KeyDown) || v.State.Page != app.Home ||
		v.focus.groups()[group].navigation || scroll == nil || scroll.MaxY() == 0 {
		return false
	}
	entry, _ := v.State.Current()
	if !entry.Capabilities.Has(provider.BrowseCatalog) {
		return false
	}
	if v.home.hold.key != key {
		v.stopCatalogHold()
		v.home.hold = catalogHold{key: key}
		if scroll.Scrolling() {
			scroll.ScrollTo(scroll.X(), scroll.Y(), ui.Animation{Duration: time.Nanosecond})
		}
		v.home.rotateAt = time.Time{}
		v.ensureSignals()
		v.holdKeySig.Set(key)
	}
	return true
}

func (v *View) advanceCatalogHold(now time.Time) bool {
	c := ui.Current()
	layers := v.State.Layers()
	active := len(layers) == 1 && layers[0].Page == app.Home
	hold, scroll := &v.home.hold, v.activeScroll
	if hold.key == ui.KeyUnknown {
		return false
	}
	if !active || scroll == nil || !c.KeyDown(hold.key) {
		v.stopCatalogHold()
		if active && scroll != nil {
			v.reveal = true
			v.syncFocusSignals(true)
		}
		return false
	}
	if hold.frame.IsZero() {
		hold.frame = now
		return true
	}
	height := c.Size().Peek().Height
	distance := float32(now.Sub(hold.frame).Seconds() * catalogHoldSpeed)
	hold.frame = now
	direction := app.Down
	if hold.key == ui.KeyUp {
		direction, distance = app.Up, -distance
	}
	curY, maxY := scroll.Y(), scroll.MaxY()
	next := max(0, min(curY+distance, maxY))
	boundary := next == 0 || next == maxY
	movedFocus := v.followCatalogHold(direction, next-curY, height, boundary)
	if v.Trace && next != curY {
		log.Printf("catalog hold: y=%.2f delta=%.2f frame=%s", next, next-curY, now.Format("15:04:05.000000"))
	}
	scroll.ScrollTo(scroll.X(), next)
	if !boundary || movedFocus {
		return true
	}
	hold.frame = time.Time{}
	return false
}

func (v *View) followCatalogHold(direction app.Direction, delta, height float32, boundary bool) bool {
	current := v.focus.item(v.State.Focus)
	if current == nil {
		return false
	}
	center := current.target.Y + current.target.H/2 - delta
	const margin = 0.32
	if !boundary && ((direction == app.Down && center > height*margin) ||
		(direction == app.Up && center < height*(1-margin))) {
		return false
	}
	next := v.focus.neighbor(current, direction)
	if next == v.State.Focus {
		return false
	}
	item := v.focus.item(next)
	if item == nil {
		return false
	}
	y := item.target.Y + item.target.H/2 - delta
	if y <= 0 || y >= height {
		return false
	}
	v.moveFocus(next, direction, false)
	return true
}
