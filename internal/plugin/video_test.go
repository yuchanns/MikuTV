package plugin

import (
	"bytes"
	"image"
	"testing"

	"github.com/yuchanns/MikuTV/internal/provider"
)

func TestOwnVideoActionsValidation(t *testing.T) {
	valid := []provider.ActionSpec{{
		ID: "boost", Slot: provider.ActionSlotHero, Label: "Boost", Icon: "like",
		Confirm: &provider.ActionConfirm{Title: "Boost?", Icon: "detail-primary/like"},
		Celebrate: true, CelebrateIcons: []string{"like", "detail/star"},
	}}
	if err := ownVideoActions(valid); err != nil {
		t.Fatalf("valid action rejected: %v", err)
	}
	invalidCases := [][]provider.ActionSpec{
		{{ID: "BAD_ID", Slot: provider.ActionSlotHero, Label: "Boost"}},
		{{ID: "dup", Slot: provider.ActionSlotHero, Label: "A"}, {ID: "dup", Slot: provider.ActionSlotOverview, Label: "B"}},
		{{ID: "ok", Slot: "unknown", Label: "A"}},
		{{ID: "ok", Slot: provider.ActionSlotHero, Label: "   "}},
		{{ID: "ok", Slot: provider.ActionSlotHero, Label: "A", Icon: "../evil"}},
		{{ID: "ok", Slot: provider.ActionSlotHero, Label: "A", Confirm: &provider.ActionConfirm{Title: " "}}},
		{{ID: "ok", Slot: provider.ActionSlotHero, Label: "A", CelebrateIcons: []string{"a", "b", "c", "d", "e", "f"}}},
	}
	for i, actions := range invalidCases {
		if err := ownVideoActions(actions); provider.CodeOf(err) != provider.PluginFailed {
			t.Fatalf("case %d: got %v, want PluginFailed", i, err)
		}
	}
}

func TestOwnVideoCommentImagesSanitizationAndPureImage(t *testing.T) {
	sess := &Session{source: &Source{}}

	// 1. Text + mixed valid/invalid images, negative dims, >9 cap, invalid avatar.
	many := make([]provider.CommentImage, 0, 12)
	many = append(many,
		provider.CommentImage{URL: "http://insecure.example/nope.jpg", Width: 100, Height: 100},
		provider.CommentImage{URL: "https://cdn.example/one.webp", FullURL: "javascript:alert(1)", Width: -50, Height: 400},
	)
	for i := 0; i < 10; i++ {
		many = append(many, provider.CommentImage{
			URL:     "https://cdn.example/img.webp",
			FullURL: "https://cdn.example/img_full.jpg",
			Width:   1200,
			Height:  900,
		})
	}
	c := provider.VideoComment{
		ID:        "c1",
		Body:      "Nice frames",
		AvatarURL: "http://insecure.example/avatar.jpg",
		Images:    many,
	}
	if err := sess.ownVideoComment(&c, false); err != nil {
		t.Fatalf("ownVideoComment rejected valid comment with images: %v", err)
	}
	if c.AvatarURL != "" {
		t.Fatalf("AvatarURL = %q, want empty for non-https URL", c.AvatarURL)
	}
	if len(c.Images) != maxCommentImages {
		t.Fatalf("len(Images) = %d, want %d", len(c.Images), maxCommentImages)
	}
	if c.Images[0].URL != "https://cdn.example/one.webp" || c.Images[0].FullURL != "" || c.Images[0].Width != 0 || c.Images[0].Height != 400 {
		t.Fatalf("Images[0] = %+v, want sanitized entry", c.Images[0])
	}

	// 2. Pure-image comment with whitespace-only body is allowed.
	pure := provider.VideoComment{
		ID:   "c2",
		Body: "   ",
		Images: []provider.CommentImage{
			{URL: "https://cdn.example/only.png", FullURL: "https://cdn.example/only_full.jpg", Width: 800, Height: 600},
		},
	}
	if err := sess.ownVideoComment(&pure, false); err != nil {
		t.Fatalf("pure-image comment rejected: %v", err)
	}
	if len(pure.Images) != 1 {
		t.Fatalf("pure-image count = %d, want 1", len(pure.Images))
	}

	// 3. Empty body + all-invalid images must fail with PluginFailed.
	empty := provider.VideoComment{
		ID:     "c3",
		Body:   "   ",
		Images: []provider.CommentImage{{URL: "http://blocked.example/x.jpg"}},
	}
	if err := sess.ownVideoComment(&empty, false); provider.CodeOf(err) != provider.PluginFailed {
		t.Fatalf("empty comment after image sanitization: got %v, want PluginFailed", err)
	}
}

func TestGIFDecoderRegisteredInPluginPackage(t *testing.T) {
	// Minimal 1x1 GIF89a bytes decoded without importing image/gif in tests so
	// the test verifies the production package registers the GIF decoder.
	raw := []byte{
		'G', 'I', 'F', '8', '9', 'a',
		1, 0, 1, 0, 0x80, 0, 0,
		0, 0, 0, 0xff, 0xff, 0xff,
		',', 0, 0, 0, 0, 1, 0, 1, 0, 0,
		2, 2, 0x44, 0x01, 0,
		';',
	}
	decoded, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("image.Decode(gif): %v", err)
	}
	if format != "gif" || decoded.Bounds().Dx() != 1 || decoded.Bounds().Dy() != 1 {
		t.Fatalf("decoded gif format=%q bounds=%v", format, decoded.Bounds())
	}
}
