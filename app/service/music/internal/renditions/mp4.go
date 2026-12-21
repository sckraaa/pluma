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

package renditions

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// errNotWhole is a file that is no whole MP4 with AAC sound.
var errNotWhole = errors.New("renditions: not a whole AAC file in MP4")

// maxHeader bounds the boxes read into memory: moov and sidx are a few KB
// even for an hour of sound (music-prototype eval/youtube/summary.md).
const maxHeader = 8 << 20

// sound is what an MP4 file says of itself.
type sound struct {
	// seconds is the length of the sound, 0 when the file does not say.
	seconds float64
}

// inspect walks the boxes of an MP4 file of size bytes (ISO/IEC 14496-12):
// they must fill it exactly, so a file cut short is found out even if its
// length was not known beforehand, and its sound must be AAC. The recordings
// of the source are fragmented: ftyp, moov, sidx, then moof and mdat in
// turn.
func inspect(r io.ReaderAt, size int64) (*sound, error) {
	s := &sound{}
	var hasMoov, hasData, hasAAC bool
	for at := int64(0); at < size; {
		typ, header, length, err := boxAt(r, at, size)
		if err != nil {
			return nil, err
		}
		if at == 0 && typ != "ftyp" {
			return nil, fmt.Errorf("%w: it starts with %q", errNotWhole, typ)
		}
		switch typ {
		case "moov", "sidx":
			if length > maxHeader {
				return nil, fmt.Errorf("%w: %s of %d bytes", errNotWhole, typ, length)
			}
			b := make([]byte, length-header)
			if _, err := r.ReadAt(b, at+header); err != nil {
				return nil, fmt.Errorf("renditions: reading %s: %w", typ, err)
			}
			if typ == "sidx" {
				s.seconds = max(s.seconds, sidxSeconds(b))
				break
			}
			hasMoov = true
			seconds, aac := moov(b)
			s.seconds = max(s.seconds, seconds)
			hasAAC = hasAAC || aac
		case "mdat":
			hasData = true
		}
		at += length
	}
	switch {
	case !hasMoov || !hasData:
		return nil, fmt.Errorf("%w: moov %t, mdat %t", errNotWhole, hasMoov, hasData)
	case !hasAAC:
		return nil, fmt.Errorf("%w: no AAC sound", errNotWhole)
	}
	return s, nil
}

// boxAt reads the header of the box at at: its type, the length of the
// header and of the whole box.
func boxAt(r io.ReaderAt, at, size int64) (string, int64, int64, error) {
	var h [16]byte
	if size-at < 8 {
		return "", 0, 0, fmt.Errorf("%w: %d bytes left at %d", errNotWhole, size-at, at)
	}
	if _, err := r.ReadAt(h[:8], at); err != nil {
		return "", 0, 0, fmt.Errorf("renditions: reading a box: %w", err)
	}
	typ, header, length := string(h[4:8]), int64(8), int64(binary.BigEndian.Uint32(h[:4]))
	switch length {
	case 0: // to the end of the file
		length = size - at
	case 1:
		if size-at < 16 {
			return "", 0, 0, fmt.Errorf("%w: %d bytes left at %d", errNotWhole, size-at, at)
		}
		if _, err := r.ReadAt(h[8:], at+8); err != nil {
			return "", 0, 0, fmt.Errorf("renditions: reading a box: %w", err)
		}
		large := binary.BigEndian.Uint64(h[8:])
		if large > math.MaxInt64 {
			return "", 0, 0, fmt.Errorf("%w: a box of %d bytes", errNotWhole, large)
		}
		header, length = 16, int64(large)
	}
	if length < header || length > size-at {
		return "", 0, 0, fmt.Errorf("%w: a box of %d bytes at %d of %d", errNotWhole, length, at, size)
	}
	return typ, header, length, nil
}

// children calls fn with the type and the payload of each box in b; a box
// that does not fit ends the walk.
func children(b []byte, fn func(typ string, payload []byte)) {
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			return
		}
		fn(string(b[4:8]), b[8:n])
		b = b[n:]
	}
}

// moov reads the length a moov names (mvhd, or mehd of a fragmented file)
// and whether a track of it is AAC (mp4a).
func moov(b []byte) (seconds float64, aac bool) {
	var timescale, duration, fragments uint64
	var walk func(typ string, p []byte)
	walk = func(typ string, p []byte) {
		switch typ {
		case "trak", "mdia", "minf", "stbl", "mvex":
			children(p, walk)
		case "mvhd":
			timescale, duration = timeAndLength(p, 8, 16)
		case "mehd":
			if len(p) >= 12 && p[0] == 1 {
				fragments = binary.BigEndian.Uint64(p[4:])
			} else if len(p) >= 8 && p[0] == 0 {
				fragments = uint64(binary.BigEndian.Uint32(p[4:]))
			}
		case "stsd":
			if len(p) >= 8 {
				children(p[8:], func(entry string, _ []byte) { aac = aac || entry == "mp4a" })
			}
		}
	}
	children(b, walk)
	if timescale == 0 {
		return 0, aac
	}
	if duration == math.MaxUint32 || duration == math.MaxUint64 { // not known
		duration = 0
	}
	return float64(max(duration, fragments)) / float64(timescale), aac
}

// timeAndLength reads the timescale and the duration of a mvhd, which
// follow skip0 bytes of times in version 0 and skip1 in version 1.
func timeAndLength(p []byte, skip0, skip1 int) (timescale, duration uint64) {
	switch {
	case len(p) >= 4+skip1+12 && p[0] == 1:
		return uint64(binary.BigEndian.Uint32(p[4+skip1:])), binary.BigEndian.Uint64(p[4+skip1+4:])
	case len(p) >= 4+skip0+8 && p[0] == 0:
		return uint64(binary.BigEndian.Uint32(p[4+skip0:])), uint64(binary.BigEndian.Uint32(p[4+skip0+4:]))
	}
	return 0, 0
}

// sidxSeconds is the length of the segments a sidx lists.
func sidxSeconds(p []byte) float64 {
	if len(p) < 12 {
		return 0
	}
	timescale := binary.BigEndian.Uint32(p[8:])
	at := 12 + 8 // earliest_presentation_time and first_offset
	if p[0] != 0 {
		at = 12 + 16
	}
	if timescale == 0 || len(p) < at+4 {
		return 0
	}
	count := int(binary.BigEndian.Uint16(p[at+2:]))
	at += 4
	var total uint64
	for range count {
		if len(p) < at+12 {
			return 0
		}
		total += uint64(binary.BigEndian.Uint32(p[at+4:]))
		at += 12
	}
	return float64(total) / float64(timescale)
}
