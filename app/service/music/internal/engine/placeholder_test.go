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

package engine_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"

	"github.com/disintegration/imaging"
)

// TestPlaceholders: a missing cover is told by either of the pictures the
// engine draws, in any size and encoding; a dark cover is a cover.
func TestPlaceholders(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, nil)
	ctx := context.Background()

	// resized is the picture of b at another size and in another encoding.
	resized := func(b []byte, side int, format imaging.Format) []byte {
		t.Helper()
		img, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := imaging.Encode(&out, imaging.Resize(img, side, side, imaging.Lanczos), format); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	marked, plain := enginetest.Drawn(600, true), enginetest.Drawn(600, false)
	// dark is a black cover with a thin line of grey text.
	dark := func() []byte {
		img := image.NewRGBA(image.Rect(0, 0, 600, 600))
		draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(200, 290, 400, 300), image.NewUniform(color.Gray{Y: 60}), image.Point{}, draw.Src)
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, nil); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}()

	// shifted has a mark like the engine's, off the middle.
	shifted := func() []byte {
		img := image.NewRGBA(image.Rect(0, 0, 600, 600))
		draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(150, 150, 330, 330), image.NewUniform(color.RGBA{R: 0x7a, G: 0x4d, B: 0xf5, A: 0xff}), image.Point{}, draw.Src)
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, nil); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}()

	for id, img := range map[string][]byte{
		"marked 64":   resized(marked, 64, imaging.JPEG),
		"marked 300":  resized(marked, 300, imaging.JPEG),
		"marked 1000": resized(marked, 1000, imaging.JPEG),
		"marked png":  resized(marked, 600, imaging.PNG),
		"plain 64":    resized(plain, 64, imaging.JPEG),
		"plain 1000":  resized(plain, 1000, imaging.JPEG),
	} {
		e.Covers[id] = img
	}
	for id := range e.Covers {
		if _, err := c.CoverArt(ctx, id, 1000); !errors.Is(err, engine.ErrNoCover) {
			t.Errorf("%s: %v, want ErrNoCover", id, err)
		}
	}
	for _, id := range []string{"a song of the catalog", enginetest.NoItem} {
		if _, err := c.CoverArt(ctx, id, 1000); !errors.Is(err, engine.ErrNoCover) {
			t.Errorf("%s: %v, want ErrNoCover", id, err)
		}
	}

	e.Lock()
	e.Covers["dark"] = dark
	e.Unlock()
	// The mark elsewhere is another picture.
	e.Lock()
	e.Covers["shifted"] = shifted
	e.Unlock()
	if _, err := c.CoverArt(ctx, "shifted", 1000); err != nil {
		t.Errorf("a cover with a like mark elsewhere: %v", err)
	}
	if img, err := c.CoverArt(ctx, "dark", 1000); err != nil || !bytes.Equal(img, dark) {
		t.Errorf("a dark cover: %d bytes, %v", len(img), err)
	}

	drawn, err := c.Placeholders(ctx)
	if err != nil || len(drawn) != 2 {
		t.Errorf("%d placeholders, %v, want 2", len(drawn), err)
	}
}
