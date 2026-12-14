package tvui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noticeKey identifies one shown notice: a new notice gets a new revision,
// so it gets its full hold even when it replaces one with the same text.
type noticeKey struct {
	text string
	rev  uint64
}

// setNotice shows text in the transient bottom-right notice pill.
func (v *View) setNotice(text string) {
	v.notice = text
	v.noticeRev++
}

// renderNotice draws the notice pill and dismisses it once the toast hold
// has passed. The pill has no fade or slide, so Reduce Motion needs nothing
// more.
func (v *View) renderNotice(k noticeKey) {
	if k.text == "" {
		return
	}
	c := ui.Current()
	cancel := c.After(videoToastHold, func() { v.expireNotice(k.rev) })
	ui.OnCleanup(cancel)
	ui.Text(k.text).Style(
		style.Position(style.Absolute),
		style.Right(32),
		style.Bottom(28),
		style.Padding(18, 24),
		style.Radius(12),
		style.FontSize(20),
		style.Background(style.Palette.Surface),
	)
}

// expireNotice clears the notice of revision rev, unless a newer one
// replaced it or a move already cleared it.
func (v *View) expireNotice(rev uint64) {
	if v.noticeRev != rev || v.notice == "" {
		return
	}
	v.notice = ""
	if v.noticeSig != nil {
		v.noticeSig.Set("")
	}
}
