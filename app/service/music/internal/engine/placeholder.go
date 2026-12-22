// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // the formats a cover comes in
	_ "image/jpeg"
	_ "image/png"
	"time"

	"github.com/disintegration/imaging"
)

// The engine never says that it has no cover: it answers with a picture of
// its own (controllers/subsonic/media.rs serve_placeholder of the engine),
// and with one of two. An item of the catalog gets the engine's logo on
// black, anything else plain black; the logo was once stored as the cover of
// tracks, because only the other picture was known here. Both are asked for
// by ids that can have no cover, one of each kind, so that a new engine that
// draws them otherwise is recognized too.
var placeholderIDs = [...]string{
	"0000000000000000000000",
	"ext-album-0000000000000000",
}

const (
	// placeholderTTL is how long the pictures are compared against before
	// they are asked for again.
	placeholderTTL = time.Hour
	// A picture is compared as a grid of gridSide cells a side, whatever its
	// size and encoding. The same picture without a drawing, the plain
	// one, differs in no cell by more than maxPlainDiff of 255: the faintest
	// text on a black cover differs by more. One with a drawing differs at
	// its edges once resized (by up to 39 in a cell and 0.95 on average for
	// the logo at 64 to 1000 pixels), and nothing else is near it.
	gridSide     = 32
	maxPlainDiff = 8
	maxEdgeDiff  = 56
	maxMeanDiff  = 1.5
)

// placeholder is a picture the engine draws for a missing cover.
type placeholder struct {
	img  []byte
	sum  [sha256.Size]byte
	grid []uint8 // nil for a picture that cannot be read
}

// Placeholders are the pictures the engine draws for a missing cover, as it
// sends them; none for an engine that answers a missing cover with an error.
func (c *Client) Placeholders(ctx context.Context) ([][]byte, error) {
	var out [][]byte
	err := c.slot(ctx, "getCoverArt", func(ctx context.Context) error {
		return c.withAccount(ctx, func(ctx context.Context) error {
			drawn, err := c.drawnPlaceholders(ctx)
			if err != nil {
				return err
			}
			out = out[:0]
			for _, p := range drawn {
				out = append(out, p.img)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// drawnPlaceholders are the placeholders of placeholderIDs, in the slot of
// the caller.
func (c *Client) drawnPlaceholders(ctx context.Context) ([]placeholder, error) {
	c.coverMu.Lock()
	defer c.coverMu.Unlock()
	if !c.placeholdersAt.IsZero() && c.now().Sub(c.placeholdersAt) < placeholderTTL {
		return c.placeholders, nil
	}
	drawn := make([]placeholder, 0, len(placeholderIDs))
	for _, id := range placeholderIDs {
		img, err := c.cover(ctx, id, 0)
		if errors.Is(err, ErrNoCover) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the picture of a missing cover: %w", err)
		}
		drawn = append(drawn, placeholder{img: img, sum: sha256.Sum256(img), grid: gridOf(img)})
	}
	c.placeholders, c.placeholdersAt = drawn, c.now()
	return drawn, nil
}

// isPlaceholder reports whether img is one of the pictures drawn.
func isPlaceholder(img []byte, drawn []placeholder) bool {
	sum := sha256.Sum256(img)
	for _, p := range drawn {
		if p.sum == sum {
			return true
		}
	}
	grid := gridOf(img)
	for _, p := range drawn {
		if sameGrid(grid, p.grid) {
			return true
		}
	}
	return false
}

// maxGridPixels bounds a picture that is decoded to be compared; the
// placeholders are far smaller.
const maxGridPixels = 25_000_000

// gridOf is the picture averaged to gridSide × gridSide cells of three
// colors; nil for one that cannot be read or is not square, which the
// placeholders are.
func gridOf(img []byte) []uint8 {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Width != cfg.Height || cfg.Width < gridSide || cfg.Width*cfg.Height > maxGridPixels {
		return nil
	}
	pic, _, err := image.Decode(bytes.NewReader(img))
	if err != nil {
		return nil
	}
	small := imaging.Resize(pic, gridSide, gridSide, imaging.Box)
	grid := make([]uint8, 0, gridSide*gridSide*3)
	for i := 0; i+3 < len(small.Pix); i += 4 {
		grid = append(grid, small.Pix[i], small.Pix[i+1], small.Pix[i+2])
	}
	return grid
}

// sameGrid reports whether a is the picture of the grid drawn.
func sameGrid(a, drawn []uint8) bool {
	if a == nil || len(a) != len(drawn) {
		return false
	}
	plain := true
	total, most := 0, 0
	for i := range a {
		d := int(a[i]) - int(drawn[i])
		if d < 0 {
			d = -d
		}
		total += d
		most = max(most, d)
		plain = plain && drawn[i] <= maxPlainDiff
	}
	if plain {
		return most <= maxPlainDiff
	}
	return most <= maxEdgeDiff && float64(total) <= maxMeanDiff*float64(len(a))
}
