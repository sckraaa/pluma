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

// errNotWhole is a file that is no whole MP4 of the format of its kind.
var errNotWhole = errors.New("renditions: not a whole MP4 file of the format")

// maxHeader bounds the boxes read into memory: moov and sidx are a few KB
// even for an hour of sound (music-prototype eval/youtube/summary.md).
const maxHeader = 8 << 20

// media is what an MP4 file says of itself, and what its document needs
// beside it.
type media struct {
	// seconds is the length, 0 when the file does not say.
	seconds float64
	// aac is a track of AAC sound, h264 one of H.264 pictures of width by
	// height as they are shown.
	aac, h264     bool
	width, height int32
	// other is a track of sound or pictures in another codec.
	other bool
	// indexed is a file whose index comes before its data, which a client
	// can play while it still comes.
	indexed bool

	// preview is the protobuf of the mtproto.Photo of a music video,
	// previewID its id.
	preview   []byte
	previewID int64
}

// inspectAudio checks a recording of the sound of a track.
func inspectAudio(r io.ReaderAt, size int64) (*media, error) {
	m, err := inspect(r, size)
	if err == nil && !m.aac {
		err = fmt.Errorf("%w: no AAC sound", errNotWhole)
	}
	return m, err
}

// inspectClip checks a music video: H.264 and AAC, the index first.
func inspectClip(r io.ReaderAt, size int64) (*media, error) {
	m, err := inspect(r, size)
	switch {
	case err != nil:
		return nil, err
	case !m.h264 || !m.aac || m.other:
		return nil, fmt.Errorf("%w: H.264 %t, AAC %t, another codec %t", errNotWhole, m.h264, m.aac, m.other)
	case !m.indexed:
		return nil, fmt.Errorf("%w: the index comes last", errNotWhole)
	case m.width <= 0 || m.height <= 0:
		return nil, fmt.Errorf("%w: a picture of %d x %d", errNotWhole, m.width, m.height)
	}
	return m, nil
}

// inspect walks the boxes of an MP4 file of size bytes (ISO/IEC 14496-12):
// they must fill it exactly, so a file cut short is found out even if its
// length was not known beforehand. The recordings of the source are
// fragmented: ftyp, moov, sidx, then moof and mdat in turn.
func inspect(r io.ReaderAt, size int64) (*media, error) {
	s := &media{}
	var hasMoov, hasData bool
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
			hasMoov, s.indexed = true, !hasData
			moov(b, s)
		case "mdat":
			hasData = true
		}
		at += length
	}
	if !hasMoov || !hasData {
		return nil, fmt.Errorf("%w: moov %t, mdat %t", errNotWhole, hasMoov, hasData)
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

// moov reads into m the length a moov names (mvhd, or mehd of a fragmented
// file), the codecs of its tracks and the size of its pictures.
func moov(b []byte, m *media) {
	var timescale, duration, fragments uint64
	var width, height int32 // of the track being read
	var walk func(typ string, p []byte)
	walk = func(typ string, p []byte) {
		switch typ {
		case "trak", "mdia", "minf", "stbl", "mvex":
			children(p, walk)
		case "tkhd":
			width, height = shownSize(p)
		case "mvhd":
			timescale, duration = timeAndLength(p, 8, 16)
		case "mehd":
			if len(p) >= 12 && p[0] == 1 {
				fragments = binary.BigEndian.Uint64(p[4:])
			} else if len(p) >= 8 && p[0] == 0 {
				fragments = uint64(binary.BigEndian.Uint32(p[4:]))
			}
		case "stsd":
			if len(p) < 8 {
				return
			}
			children(p[8:], func(entry string, _ []byte) {
				switch entry {
				case "mp4a":
					m.aac = true
				case "avc1", "avc3":
					m.h264, m.width, m.height = true, width, height
				default:
					m.other = true
				}
			})
		}
	}
	children(b, walk)
	if timescale == 0 {
		return
	}
	if duration == math.MaxUint32 || duration == math.MaxUint64 { // not known
		duration = 0
	}
	m.seconds = max(m.seconds, float64(max(duration, fragments))/float64(timescale))
}

// shownSize reads the size of the pictures of a track from its tkhd: its
// last two fields, 16.16 fixed point.
func shownSize(p []byte) (width, height int32) {
	if len(p) < 8 {
		return 0, 0
	}
	return int32(binary.BigEndian.Uint32(p[len(p)-8:]) >> 16), int32(binary.BigEndian.Uint32(p[len(p)-4:]) >> 16)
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
