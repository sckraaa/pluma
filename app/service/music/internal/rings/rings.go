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

// Package rings draws the cover of a playlist out of what is in it (task
// 158): like circles on water, a ring for each track, of the colours of its
// cover and as wide as the track is long. The last track added is the heart
// of the picture and pushes the others outwards; the last ones are wide and
// the old ones are pressed together towards the edges. So one more track
// always changes the picture at once, whether there was one before it or a
// thousand. What bends the rings comes from the first track: a playlist keeps
// its shape as it grows, and the same tracks always give the same picture.
package rings

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"slices"
)

const (
	// Side is the side of the picture.
	Side = 800
	// minRings is how many rings there are at least: a few tracks have
	// several each.
	minRings = 7
	// youth is how many of the last tracks have wide rings, and press how fast those
	// before them get thinner.
	youth = 11
	press = 1.35
	// heart is how much wider the last track is than its length makes it.
	heart = 1.9
	// leastHeart is the least share of the way it takes.
	leastHeart = 0.17
	// samples is how finely the way from the middle to the edge is painted
	// before the rings are bent.
	samples = 16384
)

// Track is a track of the playlist: ID and the length shape its ring,
// Colors paint it.
type Track struct {
	ID      int64
	Seconds int32
	Colors  []Color
}

// Color is a colour in Oklab, where the middle of two colours looks like
// their middle.
type Color struct{ L, A, B float64 }

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func fromLinear(v float64) uint8 {
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(min(max(v, 0), 1) * 255))
}

func ofRGB(c color.Color) Color {
	r16, g16, b16, _ := c.RGBA()
	r, g, b := toLinear(float64(r16)/65535), toLinear(float64(g16)/65535), toLinear(float64(b16)/65535)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return Color{0.2104542553*l + 0.7936177850*m - 0.0040720468*s, 1.9779984951*l - 2.4285922050*m + 0.4505937099*s, 0.0259040371*l + 0.7827717662*m - 0.8086757660*s}
}

func (c Color) rgb() color.RGBA {
	l, m, s := c.L+0.3963377774*c.A+0.2158037573*c.B, c.L-0.1055613458*c.A-0.0638541728*c.B, c.L-0.0894841775*c.A-1.2914855480*c.B
	l, m, s = l*l*l, m*m*m, s*s*s
	return color.RGBA{fromLinear(4.0767416621*l - 3.3077115913*m + 0.2309699292*s), fromLinear(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s), fromLinear(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s), 255}
}

func (c Color) chroma() float64 { return math.Hypot(c.A, c.B) }

func mix(a, b Color, t float64) Color {
	return Color{a.L + (b.L-a.L)*t, a.A + (b.A-a.A)*t, a.B + (b.B-a.B)*t}
}

func far(a, b Color) float64 {
	return math.Sqrt((a.L-b.L)*(a.L-b.L) + 4*((a.A-b.A)*(a.A-b.A)+(a.B-b.B)*(a.B-b.B)))
}

// Palette returns the two colours a picture is remembered by: the one it has
// most of, the vivid counting for more, and the one most unlike it.
func Palette(img image.Image) []Color {
	type bin struct {
		sum    Color
		weight float64
	}
	bins := map[[3]int]*bin{}
	b := img.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/48)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			c := ofRGB(img.At(x, y))
			w := 0.15 + 6*c.chroma()
			if c.L < 0.15 || c.L > 0.97 {
				w *= 0.2
			}
			key := [3]int{int(c.L * 5), int(math.Floor(c.A * 14)), int(math.Floor(c.B * 14))}
			n := bins[key]
			if n == nil {
				n = &bin{}
				bins[key] = n
			}
			n.weight += w
			n.sum.L, n.sum.A, n.sum.B = n.sum.L+c.L*w, n.sum.A+c.A*w, n.sum.B+c.B*w
		}
	}
	type found struct {
		c Color
		w float64
	}
	var all []found
	for _, n := range bins {
		all = append(all, found{Color{n.sum.L / n.weight, n.sum.A / n.weight, n.sum.B / n.weight}, n.weight})
	}
	if len(all) == 0 {
		return nil
	}
	slices.SortFunc(all, func(a, b found) int {
		switch {
		case a.w > b.w, a.w == b.w && a.c.L > b.c.L:
			return -1
		}
		return 1
	})
	main, other, best := all[0].c, all[0].c, 0.0
	for _, f := range all[1:] {
		if s := far(main, f.c) * math.Sqrt(f.w/all[0].w); s > best {
			other, best = f.c, s
		}
	}
	return []Color{main, other}
}

// ring is a drawn ring; it ends at to, 0 to 1 of the way.
type ring struct {
	to         float64
	main, edge Color
}

// lively keeps a colour out of the mud: neither black nor white, and with
// some of its hue.
func lively(c Color, seed uint64) Color {
	c.L = min(max(c.L, 0.36), 0.86)
	if h := c.chroma(); h < 0.035 {
		// A black and white cover is a cool or a warm grey.
		a := float64(seed%628) / 100
		c.A, c.B = c.A+0.028*math.Cos(a), c.B+0.028*math.Sin(a)
	} else if h < 0.11 {
		c.A, c.B = c.A*1.35, c.B*1.35
	}
	return c
}

func seedOf(id int64) uint64 {
	h := fnv.New64a()
	_ = binary.Write(h, binary.LittleEndian, id)
	return h.Sum64()
}

func ringsOf(tracks []Track) []ring {
	parts := max(1, (minRings+len(tracks)-1)/len(tracks))
	var out []ring
	var total float64
	for i := len(tracks) - 1; i >= 0; i-- { // the last is the middle
		t := tracks[i]
		length := float64(min(max(t.Seconds, 60), 600)) / 200
		length = 0.55 + 0.45*length
		if i == len(tracks)-1 {
			length *= heart
		}
		if age := float64(len(tracks)-1-i) - youth; age > 0 {
			length *= math.Pow(1+age/youth, -press)
		}
		seed := seedOf(t.ID)
		colors := t.Colors
		if len(colors) == 0 {
			a := float64(seed%628) / 100
			colors = []Color{{0.62, 0.12 * math.Cos(a), 0.12 * math.Sin(a)}}
		}
		main, edge := lively(colors[0], seed), lively(colors[len(colors)-1], seed)
		if far(main, edge) < 0.12 {
			edge.L += math.Copysign(0.14, 0.6-main.L)
		}
		for k := range parts - 1 {
			// Of uneven width, as years are.
			w := (0.7 + float64((seed>>(8*k))&255)/255*0.6) * length / float64(parts-k)
			total += w
			length -= w
			c := mix(main, edge, float64((k*2+1)%4)/3)
			c.L += 0.05 * float64(1-2*(k%2))
			out = append(out, ring{to: total, main: c, edge: mix(c, main, 0.5)})
		}
		// Two rings side by side must be told apart.
		if n := len(out); n > 0 && far(main, out[n-1].main) < 0.16 {
			main, edge = edge, main
			if far(main, out[n-1].main) < 0.16 {
				main.L += math.Copysign(0.17, 0.62-out[n-1].main.L)
			}
		}
		total += length
		out = append(out, ring{to: total, main: main, edge: edge})
	}
	// The heart is seen among a thousand too.
	if more := (total - out[0].to) * leastHeart / (1 - leastHeart); parts == 1 && len(out) > 1 && out[0].to < more {
		more -= out[0].to
		total += more
		for i := range out {
			out[i].to += more
		}
	}
	for i := range out {
		out[i].to /= total
	}
	return out
}

// painted is the way from the middle to the edge, painted: sums are the
// running sums of its samples, so that the colour of a stretch of any length
// is read at once, and thin rings blend as the eye blends them.
type painted struct{ sums []Color }

func paint(list []ring, scale float64) *painted {
	p := &painted{sums: make([]Color, samples+1)}
	i := 0
	for n := range samples {
		at := (float64(n) + 0.5) / samples
		for i < len(list)-1 && at > list[i].to {
			i++
		}
		from := 0.0
		if i > 0 {
			from = list[i-1].to
		}
		width := list[i].to - from
		t := min((at-from)/width, 1)
		c := mix(list[i].main, list[i].edge, t*t*0.85)
		// A ring lies over the one outside it, which is in its shadow; the
		// shadow is as deep as the ring is wide to the eye.
		deep := min(1, width*scale/26)
		if i > 0 {
			c.L -= 0.15 * deep * math.Exp(-(at-from)*scale/(3+11*deep))
		}
		// The grain of the wood.
		c.L += 0.006 * deep * math.Sin(at*scale*0.55+float64(i)*1.7)
		s := p.sums[n]
		p.sums[n+1] = Color{s.L + c.L, s.A + c.A, s.B + c.B}
	}
	return p
}

// over is the colour of the stretch of width around at.
func (p *painted) over(at, width float64) Color {
	from := min(max(int((at-width/2)*samples), 0), samples-1)
	to := min(max(int((at+width/2)*samples), from+1), samples)
	a, b, n := p.sums[from], p.sums[to], float64(to-from)
	return Color{(b.L - a.L) / n, (b.A - a.A) / n, (b.B - a.B) / n}
}

// Draw returns the cover of the playlist of tracks, a JPEG; there is at least
// one track.
func Draw(tracks []Track) ([]byte, error) {
	list := ringsOf(tracks)
	// The bends: waves around the middle and across.
	type wave struct{ k, amp, phase, twist float64 }
	var waves []wave
	seed := seedOf(tracks[0].ID)
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>40) / (1 << 24)
	}
	for k := 1; k <= 6; k++ {
		waves = append(waves, wave{k: float64(k), amp: (0.55 + next()) * 0.075 / math.Pow(float64(k), 0.85), phase: next() * 2 * math.Pi, twist: (next() - 0.5) * 5})
	}
	// The middle is off the centre: rings seen whole are a target.
	angle := next() * 2 * math.Pi
	cx, cy := 0.5+0.19*math.Cos(angle), 0.5+0.19*math.Sin(angle)
	const (
		reach  = 0.82
		lx, ly = -0.6, -0.8 // the light comes from above on the left
	)
	way := paint(list, reach*Side)
	at := func(x, y float64) float64 {
		dx, dy := x-cx, y-cy
		r, a := math.Hypot(dx, dy), math.Atan2(dy, dx)
		bend := 0.0
		for _, w := range waves {
			bend += w.amp * math.Sin(w.k*a+w.phase+w.twist*r)
		}
		return r * (1 + bend*min(1, r*5)) / reach
	}
	const pixel = 1.0 / Side
	row := make([]float64, Side+1)
	below := make([]float64, Side+1)
	fill := func(dst []float64, y int) {
		for x := range dst {
			dst[x] = at((float64(x)+0.5)*pixel, (float64(y)+0.5)*pixel)
		}
	}
	fill(row, 0)
	img := image.NewRGBA(image.Rect(0, 0, Side, Side))
	for py := range Side {
		fill(below, py+1)
		i := 0
		for px := range Side {
			p := row[px]
			nx, ny := row[px+1]-p, below[px]-p
			n := max(math.Hypot(nx, ny), 1e-6)
			c := way.over(p, n*1.3)
			// The outer edge of a wide ring is lit where it faces the light.
			for i > 0 && p <= list[i-1].to {
				i--
			}
			for i < len(list)-1 && p > list[i].to {
				i++
			}
			from := 0.0
			if i > 0 {
				from = list[i-1].to
			}
			if i < len(list)-1 {
				facing := (nx*lx + ny*ly) / n
				deep := min(1, (list[i].to-from)/n/26)
				c.L += 0.10 * deep * facing * math.Exp(-(list[i].to-p)/n/(1+4*deep))
			}
			// Light over the whole, and paper.
			c.L += 0.05 * (0.5 - (float64(px)*0.45+float64(py)*0.55)*pixel)
			h := uint32(px*374761393 + py*668265263)
			h = (h ^ h>>13) * 1274126177
			c.L += (float64((h^h>>16)&255)/255 - 0.5) * 0.018
			img.SetRGBA(px, py, c.rgb())
		}
		row, below = below, row
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
