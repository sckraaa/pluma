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

package rings

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"
)

func playlist(n int) []Track {
	out := make([]Track, n)
	for i := range out {
		a := float64(i) * 2.4
		out[i] = Track{ID: int64(i*7919 + 11), Seconds: int32(120 + i*37%200), Colors: []Color{
			{0.65, 0.14 * math.Cos(a), 0.14 * math.Sin(a)}, {0.45, 0.1 * math.Cos(a+2), 0.1 * math.Sin(a+2)},
		}}
	}
	return out
}

func draw(t *testing.T, tracks []Track) (image.Image, []byte) {
	t.Helper()
	b, err := Draw(tracks)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != Side || img.Bounds().Dy() != Side {
		t.Fatalf("a picture of %v: %v", img.Bounds(), err)
	}
	return img, b
}

// TestDraw: every track added is seen, however many there are, and the same
// tracks give the same picture.
func TestDraw(t *testing.T) {
	for _, n := range []int{1, 2, 7, 20, 100, 1000} {
		all := playlist(n + 1)
		a, one := draw(t, all[:n])
		if _, again := draw(t, all[:n]); !bytes.Equal(one, again) {
			t.Errorf("%d tracks: two pictures of one playlist", n)
		}
		b, _ := draw(t, all)
		changed := 0
		for y := 0; y < Side; y += 8 {
			for x := 0; x < Side; x += 8 {
				if far(ofRGB(a.At(x, y)), ofRGB(b.At(x, y))) > 0.1 {
					changed++
				}
			}
		}
		if share := float64(changed) / (Side / 8 * Side / 8); share < 0.015 {
			t.Errorf("track %d changed %.3f of the picture", n+1, share)
		}
	}
	// A track whose cover is not known has colours all the same.
	draw(t, []Track{{ID: 5}})
}

func TestPalette(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for i := range 1600 {
		c := color.RGBA{200, 30, 40, 255}
		if i%40 > 28 {
			c = color.RGBA{30, 60, 200, 255}
		}
		img.SetRGBA(i%40, i/40, c)
	}
	p := Palette(img)
	if len(p) != 2 || p[0].A < 0.1 || p[1].B > -0.1 {
		t.Errorf("the colours of red and blue: %+v", p)
	}
	if got := p[0].rgb(); got.R < 180 || got.G > 60 {
		t.Errorf("back to RGB: %v", got)
	}
}
