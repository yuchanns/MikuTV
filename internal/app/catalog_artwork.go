package app

import (
	"context"
	"image"
	"slices"

	"github.com/yuchanns/MikuTV/internal/provider"
	xdraw "golang.org/x/image/draw"
)

const (
	maxCatalogArtwork       = 96
	catalogArtworkCache     = 128
	catalogImageWorkers     = 6
	maxCatalogBackdrops     = 4
	maxBackdropThumbnailDim = 512
)

type CatalogArtwork struct {
	Image image.Image
}

type artworkLoader func(context.Context, string) (image.Image, error)

type artworkResult struct {
	art  *CatalogArtwork
	used uint64
}

type catalogArtwork struct {
	ctx               context.Context
	cancel            context.CancelFunc
	load              artworkLoader
	backdropThumbLoad artworkLoader
	size, workers     int

	wanted            []string
	backdropLocations map[string]struct{}
	active            map[string]struct{}
	loaded            map[string]artworkResult
	clock             uint64
}

func (c *Catalog) Artwork(location string) *CatalogArtwork {
	return c.artwork.get(location)
}

func (c *Catalog) BackdropArtwork(location string) *CatalogArtwork {
	return c.backdrops.get(location)
}

func (a *catalogArtwork) get(location string) *CatalogArtwork {
	if a == nil {
		return nil
	}
	return a.loaded[location].art
}

func dedupeLocations(locations []string, limit int) []string {
	deduped := make([]string, 0, min(len(locations), limit))
	seen := make(map[string]struct{}, min(len(locations), limit))
	for _, location := range locations {
		if location == "" {
			continue
		}
		if _, ok := seen[location]; ok {
			continue
		}
		seen[location] = struct{}{}
		deduped = append(deduped, location)
		if len(deduped) >= limit {
			break
		}
	}
	return deduped
}

func downscaleThumbnail(src image.Image, maxSide int) image.Image {
	if src == nil || maxSide <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return src
	}
	dstW, dstH := maxSide, max(1, (h*maxSide+w/2)/w)
	if h > w {
		dstH, dstW = maxSide, max(1, (w*maxSide+h/2)/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

func (c *Catalog) ensureArtworkWork() bool {
	if c.artwork != nil {
		return true
	}
	loader, ok := c.session.(provider.CatalogArtworkLoader)
	var loadFn artworkLoader
	if ok {
		loadFn = loader.LoadCatalogArtwork
	}
	var backdropThumbFn artworkLoader
	if bl, bok := c.session.(provider.CatalogBackdropLoader); bok {
		backdropThumbFn = func(ctx context.Context, location string) (image.Image, error) {
			img, err := bl.LoadCatalogBackdrop(ctx, location)
			if err != nil || img == nil {
				return img, err
			}
			return downscaleThumbnail(img, maxBackdropThumbnailDim), nil
		}
	}
	if loadFn == nil && backdropThumbFn == nil {
		return false
	}
	c.artwork = newCatalogArtwork(loadFn, catalogArtworkCache, catalogImageWorkers)
	c.artwork.backdropThumbLoad = backdropThumbFn
	return true
}

func (c *Catalog) PrepareArtwork(locations []string) {
	c.PrepareArtworkWithBackdrops(locations, nil)
}

// PrepareArtworkWithBackdrops schedules bounded thumbnail artwork while loading
// backdropThumbs (such as URL-only comment images that may exceed the 1024px
// artwork cap) through LoadCatalogBackdrop, downscaled into the thumbnail cache.
func (c *Catalog) PrepareArtworkWithBackdrops(locations, backdropThumbs []string) {
	if len(locations) == 0 && len(backdropThumbs) == 0 {
		if c.artwork != nil {
			c.artwork.backdropLocations = nil
			c.prepareArtwork(c.artwork, nil)
		}
		return
	}
	if !c.ensureArtworkWork() {
		return
	}
	combined := locations
	if len(backdropThumbs) > 0 {
		combined = make([]string, 0, len(locations)+len(backdropThumbs))
		combined = append(combined, locations...)
		combined = append(combined, backdropThumbs...)
		if c.artwork.backdropLocations == nil {
			c.artwork.backdropLocations = make(map[string]struct{}, len(backdropThumbs))
		} else {
			clear(c.artwork.backdropLocations)
		}
		for _, loc := range backdropThumbs {
			if loc != "" {
				c.artwork.backdropLocations[loc] = struct{}{}
			}
		}
	} else if c.artwork.backdropLocations != nil {
		clear(c.artwork.backdropLocations)
	}
	c.prepareArtwork(c.artwork, dedupeLocations(combined, maxCatalogArtwork))
}

func (c *Catalog) PrepareBackdrops(locations []string) {
	if c.backdrops == nil {
		loader, ok := c.session.(provider.CatalogBackdropLoader)
		if !ok || len(locations) == 0 {
			return
		}
		c.backdrops = newCatalogArtwork(loader.LoadCatalogBackdrop, maxCatalogBackdrops, 1)
	}
	c.prepareArtwork(c.backdrops, dedupeLocations(locations, maxCatalogBackdrops))
}

func newCatalogArtwork(load artworkLoader, size, workers int) *catalogArtwork {
	ctx, cancel := context.WithCancel(context.Background())
	return &catalogArtwork{
		ctx: ctx, cancel: cancel, load: load, size: size, workers: workers,
		active: make(map[string]struct{}), loaded: make(map[string]artworkResult),
	}
}

// The viewport sets fetch priority. Recently drawn images stay available while
// the viewport moves, within a separate, bounded cache.
func (c *Catalog) prepareArtwork(work *catalogArtwork, locations []string) {
	if slices.Equal(work.wanted, locations) {
		return
	}
	work.wanted = append(work.wanted[:0], locations...)
	work.clock++
	for location, result := range work.loaded {
		if slices.Contains(work.wanted, location) {
			result.used = work.clock
			work.loaded[location] = result
		} else if result.art == nil {
			delete(work.loaded, location)
		}
	}
	c.loadArtwork(work)
}

func (c *Catalog) loadArtwork(work *catalogArtwork) {
	for _, location := range work.wanted {
		if len(work.active) >= work.workers {
			return
		}
		if _, ok := work.loaded[location]; ok || location == "" {
			continue
		}
		if _, ok := work.active[location]; ok {
			continue
		}
		work.active[location] = struct{}{}
		started := work.clock
		loadFn := work.load
		if _, useBackdrop := work.backdropLocations[location]; useBackdrop && work.backdropThumbLoad != nil {
			loadFn = work.backdropThumbLoad
		}
		if loadFn == nil {
			delete(work.active, location)
			continue
		}
		go func() {
			cover, err := loadFn(work.ctx, location)
			c.post(func() {
				if work.ctx.Err() != nil {
					return
				}
				delete(work.active, location)
				wanted := slices.Contains(work.wanted, location)
				ready := err == nil && cover != nil
				if ready {
					result := artworkResult{art: &CatalogArtwork{Image: cover}, used: started}
					if wanted {
						result.used = work.clock
					}
					work.loaded[location] = result
				} else if wanted {
					work.loaded[location] = artworkResult{}
				}
				work.trim()
				c.loadArtwork(work)
				if ready && wanted {
					if c.artworkChanged != nil {
						c.artworkChanged()
					} else if c.changed != nil {
						c.changed()
					}
				}
			})
		}()
	}
}

func (a *catalogArtwork) trim() {
	if len(a.loaded) <= a.size {
		return
	}
	var oldest string
	var lastUse uint64
	for location, result := range a.loaded {
		if !slices.Contains(a.wanted, location) && (oldest == "" || result.used < lastUse) {
			oldest, lastUse = location, result.used
		}
	}
	delete(a.loaded, oldest)
}

func (c *Catalog) clearArtwork() {
	for _, work := range []*catalogArtwork{c.artwork, c.backdrops} {
		if work != nil {
			work.cancel()
		}
	}
	c.artwork, c.backdrops = nil, nil
}
