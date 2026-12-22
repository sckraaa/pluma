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

package enginetest

import (
	"bytes"
	"encoding/binary"
)

// M4A is a whole fragmented MP4 file with AAC sound of seconds, as the
// source gives (ftyp, moov, sidx, then moof and mdat in turn; major brand
// dash), with size bytes of "sound" that nothing can play. The bytes depend
// on seed.
func M4A(seconds, size int, seed byte) []byte {
	const timescale = 44100
	u32 := func(v ...uint32) []byte {
		var b []byte
		for _, x := range v {
			b = binary.BigEndian.AppendUint32(b, x)
		}
		return b
	}
	box := func(typ string, payload ...[]byte) []byte {
		p := bytes.Join(payload, nil)
		return append(append(u32(uint32(len(p)+8)), typ...), p...)
	}
	mvhd := box("mvhd", u32(0, 0, 0, timescale, uint32(seconds*timescale)), make([]byte, 80))
	stsd := box("stsd", u32(0, 1), box("mp4a", make([]byte, 28)))
	trak := box("trak", box("mdia", box("minf", box("stbl", stsd))))
	half := uint32(seconds * timescale / 2)
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i) ^ seed
	}
	first, second := data[:size/2], data[size/2:]
	return bytes.Join([][]byte{
		box("ftyp", []byte("dash"), u32(0), []byte("iso6mp41")),
		box("moov", mvhd, trak),
		box("sidx", u32(0, 1, timescale, 0, 0, 2),
			u32(uint32(len(first)), half, 0), u32(uint32(len(second)), uint32(seconds*timescale)-half, 0)),
		box("moof"), box("mdat", first),
		box("moof"), box("mdat", second),
	}, nil)
}

// Clip is a whole MP4 file with H.264 pictures of width by height and AAC
// sound of seconds, its index first, as the service music-clips gives, with
// size bytes of data that nothing can play. The bytes depend on seed.
func Clip(seconds, width, height, size int, seed byte) []byte {
	const timescale = 1000
	u32 := func(v ...uint32) []byte {
		var b []byte
		for _, x := range v {
			b = binary.BigEndian.AppendUint32(b, x)
		}
		return b
	}
	box := func(typ string, payload ...[]byte) []byte {
		p := bytes.Join(payload, nil)
		return append(append(u32(uint32(len(p)+8)), typ...), p...)
	}
	trak := func(entry string, w, h int) []byte {
		return box("trak",
			box("tkhd", make([]byte, 76), u32(uint32(w)<<16, uint32(h)<<16)),
			box("mdia", box("minf", box("stbl", box("stsd", u32(0, 1), box(entry, make([]byte, 28)))))))
	}
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i) ^ seed
	}
	return bytes.Join([][]byte{
		box("ftyp", []byte("isom"), u32(512), []byte("isomiso2avc1mp41")),
		box("moov", box("mvhd", u32(0, 0, 0, timescale, uint32(seconds*timescale)), make([]byte, 80)),
			trak("avc1", width, height), trak("mp4a", 0, 0)),
		box("mdat", data),
	}, nil)
}
