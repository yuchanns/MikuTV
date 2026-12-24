package plugin

import (
	"bytes"
	"image"
	"net/http"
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

func TestOwnVideoSegmentCoverURLSanitization(t *testing.T) {
	sess := &Session{entryID: "entry-1", source: &Source{}}
	ref := provider.MediaRef{Kind: provider.Video, ID: "BV1demo"}
	detail := &provider.VideoDetails{
		SegmentKind: provider.VideoCollection,
		Segments: []provider.VideoSegment{
			{Title: "EP 1", CoverURL: "https://i0.hdslb.com/bfs/archive/ep1.jpg@672w_378h_1c.jpg", Ref: &ref},
			{Title: "EP 2", CoverURL: "http://insecure.example/ep2.jpg", PartID: "2"},
			{Title: "EP 3", CoverURL: "javascript:alert(1)", PartID: "3"},
		},
	}
	if err := sess.ownVideoSections(detail); err != nil {
		t.Fatalf("ownVideoSections: %v", err)
	}
	if detail.Segments[0].CoverURL != "https://i0.hdslb.com/bfs/archive/ep1.jpg@672w_378h_1c.jpg" {
		t.Fatalf("valid CoverURL = %q", detail.Segments[0].CoverURL)
	}
	if detail.Segments[0].Ref.EntryID != "entry-1" {
		t.Fatalf("Ref.EntryID = %q, want entry-1", detail.Segments[0].Ref.EntryID)
	}
	if detail.Segments[1].CoverURL != "" || detail.Segments[2].CoverURL != "" {
		t.Fatalf("disallowed segment CoverURLs not stripped: %q, %q", detail.Segments[1].CoverURL, detail.Segments[2].CoverURL)
	}

	plan := &provider.PlaybackPlan{
		Access: provider.VideoAccessRestricted,
		Episodes: []provider.VideoSegment{
			{Title: "P1", CoverURL: "https://i1.hdslb.com/bfs/archive/p1.jpg", PartID: "1"},
			{Title: "P2", CoverURL: "http://blocked.example/p2.jpg", PartID: "2"},
		},
	}
	if !sess.ownPlaybackPlan(plan, provider.PlaybackRequest{}, func(*http.Request) error { return nil }) {
		t.Fatal("ownPlaybackPlan rejected valid episodes")
	}
	if plan.Episodes[0].CoverURL != "https://i1.hdslb.com/bfs/archive/p1.jpg" || plan.Episodes[1].CoverURL != "" {
		t.Fatalf("plan.Episodes covers = %q, %q", plan.Episodes[0].CoverURL, plan.Episodes[1].CoverURL)
	}
}

func TestOwnVideoSectionsDefaultPartIDSanitization(t *testing.T) {
	sess := &Session{entryID: "entry-1", source: &Source{}}
	detail := &provider.VideoDetails{
		DefaultPartID: "  cid-206  ",
		SegmentKind:   provider.VideoParts,
		Segments:      []provider.VideoSegment{{Title: "Ep 206", PartID: "cid-206"}},
	}
	if err := sess.ownVideoSections(detail); err != nil {
		t.Fatalf("ownVideoSections: %v", err)
	}
	if detail.DefaultPartID != "cid-206" {
		t.Fatalf("DefaultPartID = %q, want cid-206", detail.DefaultPartID)
	}
	tooLong := &provider.VideoDetails{DefaultPartID: string(bytes.Repeat([]byte("a"), 513))}
	if err := sess.ownVideoSections(tooLong); err == nil {
		t.Fatal("expected overlong DefaultPartID to fail validation")
	}
}
