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

// Package transfer moves the lists a person has in another music service
// into their library (task 157): the names of a list are found one after
// another in the catalog of the section, and the tracks found make a playlist
// or join the liked ones. Only names are moved, no music.
package transfer

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

const (
	// MaxFile bounds a file with lists.
	MaxFile = 32 << 20
	// MaxTracks bounds the tracks of a list that makes a playlist,
	// MaxFavorites those of the liked ones, MaxLists the lists of a file.
	MaxTracks    = musiclibrary.MaxPlaylistTracks
	MaxFavorites = musiclibrary.MaxIDs
	MaxLists     = musiclibrary.MaxTransfers
	// maxSource bounds the name of a list in its service.
	maxSource = 150
	// maxUnpacked bounds a file of an archive.
	maxUnpacked = 64 << 20
)

// ErrFile is a file without a list in it.
var ErrFile = errors.New("transfer: no list in the file")

// ErrMany is a file with more than MaxLists lists.
var ErrMany = errors.New("transfer: too many lists in the file")

// List is a list of another service.
type List struct {
	Title string
	// Favorites are the tracks the person liked there: they join those they
	// like here instead of making a playlist.
	Favorites bool
	// Listed is how many tracks the list has there, when that is more than
	// were read of it.
	Listed int
	// Source tells the list in its service, empty when nothing does.
	Source string
	Tracks []Track
}

// Track is a track by its names.
type Track struct {
	Title, Artist string
	Seconds       int32
	// Video is the id of its video in YouTube, empty when it is of another
	// service.
	Video string
}

// ReadFile reads the lists of a file a person has: a table of TuneMyMusic,
// Soundiiz or Exportify, a playlist the Music app of a Mac saved, the songs of
// YouTube Music from Google Takeout, the archive Spotify gives of an account
// or a file of it, or lines "Artist - Title". name is what the file is called.
func ReadFile(name string, data []byte) ([]List, error) {
	if len(data) > MaxFile {
		return nil, ErrFile
	}
	var lists []List
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		lists = readArchive(data)
	} else {
		lists = readOne(name, data)
	}
	out := lists[:0]
	for _, l := range lists {
		if len(l.Tracks) == 0 {
			continue
		}
		if len(out) == MaxLists {
			return nil, ErrMany
		}
		most := MaxTracks
		if l.Favorites {
			most = MaxFavorites
		}
		if len(l.Tracks) > most {
			l.Listed, l.Tracks = len(l.Tracks), l.Tracks[:most]
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return nil, ErrFile
	}
	return out, nil
}

func readArchive(data []byte) []List {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	var out []List
	for _, f := range z.File {
		base := strings.ToLower(path.Base(f.Name))
		// The rest of an archive (what was listened to, searched for, paid)
		// is not opened.
		if base != "yourlibrary.json" && base != "music library songs.csv" && !isPlaylistFile(base) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, maxUnpacked+1))
		_ = r.Close()
		if err == nil && len(b) <= maxUnpacked {
			out = append(out, readOne(path.Base(f.Name), b)...)
		}
	}
	return out
}

// isPlaylistFile tells Playlist1.json, Playlist2.json of an archive of
// Spotify, and tables somebody packed.
func isPlaylistFile(base string) bool {
	return strings.HasPrefix(base, "playlist") && strings.HasSuffix(base, ".json") || strings.HasSuffix(base, ".csv")
}

func readOne(name string, data []byte) []List {
	s := decode(data)
	if t := strings.TrimLeftFunc(s, unicode.IsSpace); strings.HasPrefix(t, "{") {
		return readSpotify([]byte(t))
	}
	title := strings.TrimSpace(strings.TrimSuffix(path.Base(name), path.Ext(name)))
	if lists, ok := readTable(title, s); ok {
		return lists
	}
	return readLines(title, s)
}

// decode reads a text in UTF-8 or, as the Music app saves it, UTF-16.
func decode(b []byte) string {
	order := 0 // 1: little endian, 2: big endian
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		order = 1
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		order = 2
	default:
		return strings.ToValidUTF8(strings.TrimPrefix(string(b), "\ufeff"), "")
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		if order == 1 {
			units = append(units, uint16(b[i])|uint16(b[i+1])<<8)
		} else {
			units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
		}
	}
	return string(utf16.Decode(units))
}

// readSpotify reads YourLibrary.json (the liked tracks) and Playlist1.json of
// an archive of Spotify.
func readSpotify(b []byte) []List {
	var file struct {
		Tracks []struct {
			Artist string `json:"artist"`
			Track  string `json:"track"`
		} `json:"tracks"`
		Playlists []struct {
			Name  string `json:"name"`
			Items []struct {
				Track *struct {
					Title  string `json:"trackName"`
					Artist string `json:"artistName"`
				} `json:"track"`
			} `json:"items"`
		} `json:"playlists"`
	}
	if json.Unmarshal(b, &file) != nil {
		return nil
	}
	var out []List
	if len(file.Tracks) > 0 {
		l := List{Favorites: true}
		for _, t := range file.Tracks {
			l.Add(t.Track, t.Artist, 0)
		}
		out = append(out, l)
	}
	for _, p := range file.Playlists {
		l := List{Title: strings.TrimSpace(p.Name)}
		for _, i := range p.Items {
			if i.Track != nil { // else an episode or a file of the person's own
				l.Add(i.Track.Title, i.Track.Artist, 0)
			}
		}
		out = append(out, l)
	}
	return out
}

// columns are the names a table gives its columns, in the form of columnName.
var columns = map[string][]string{
	"title":    {"track name", "song title", "title", "name", "song", "track", "название", "имя", "трек", "песня"},
	"artist":   {"artist name s", "artist name", "artist name 1", "artist", "artists", "performer", "артист", "исполнитель"},
	"ms":       {"track duration ms", "duration ms"},
	"time":     {"duration", "time", "время", "длительность"},
	"playlist": {"playlist name", "playlist"},
	"source":   {"playlist id"},
	"kind":     {"type"},
}

func columnName(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// readTable reads a table whose first row names its columns; it is none
// without those of the title and the artist.
func readTable(title, s string) ([]List, bool) {
	head, _, _ := strings.Cut(s, "\n")
	comma := ','
	for _, c := range "\t;" {
		if strings.Count(head, string(c)) > strings.Count(head, string(comma)) {
			comma = c
		}
	}
	r := csv.NewReader(strings.NewReader(strings.ReplaceAll(s, "\r\n", "\n")))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes, r.ReuseRecord = comma, -1, true, true
	row, err := r.Read()
	if err != nil {
		return nil, false
	}
	at := map[string]int{}
	for what, names := range columns {
		best := len(names)
		for i, cell := range row {
			if n := slices.Index(names, columnName(cell)); n >= 0 && n < best {
				best, at[what] = n, i
			}
		}
	}
	if _, ok := at["title"]; !ok {
		return nil, false
	}
	if _, ok := at["artist"]; !ok {
		return nil, false
	}
	cell := func(what string) string {
		if i, ok := at[what]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	var out []List
	index, liked := map[string]int{}, map[string]bool{}
	for {
		if row, err = r.Read(); err != nil {
			break // the end, or a row nothing can be read after
		}
		kind := strings.ToLower(cell("kind"))
		if kind == "artist" || kind == "album" {
			continue // of TuneMyMusic: a row that is no track
		}
		name := cell("playlist")
		favorites := kind == "favorite" || isFavorites(name)
		if name == "" && !favorites {
			name = title
			favorites = isFavorites(name)
		}
		// Two lists may have one name; what a service calls them does not
		// repeat.
		source := cell("source")
		if len(source) > maxSource {
			source = ""
		}
		key := name + "\x00" + source
		if favorites {
			key = ""
		}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, List{Title: name, Favorites: favorites, Source: source})
		}
		seconds := 0
		if ms, err := strconv.Atoi(cell("ms")); err == nil {
			seconds = ms / 1000
		} else {
			seconds = length(cell("time"))
		}
		if favorites {
			// A library lists a track among its songs and in its list of
			// loved ones.
			track := strings.ToLower(cell("artist") + "\x00" + cell("title"))
			if liked[track] {
				continue
			}
			liked[track] = true
		}
		out[i].Add(cell("title"), cell("artist"), seconds)
	}
	return out, true
}

// favorites are the names services give the liked tracks when they are saved
// as a list.
var favorites = map[string]bool{
	"liked songs": true, "liked music": true, "loved tracks": true, "favorite songs": true, "favourite songs": true, "favorites": true,
	"your likes": true, "music library songs": true, "любимые треки": true, "любимые песни": true, "мне нравится": true, "понравившиеся": true,
}

func isFavorites(name string) bool { return favorites[columnName(name)] }

// length reads "3:42", or a number of seconds or, over a day of them, of
// milliseconds.
func length(s string) int {
	total := 0
	for _, p := range strings.Split(s, ":") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	if total > 24*3600 {
		total /= 1000
	}
	return total
}

// readLines reads lines "Artist - Title". A text most lines of which are not
// that is no list.
func readLines(title, s string) []List {
	l := List{Title: title, Favorites: isFavorites(title)}
	lines := 0
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lines++
		for _, dash := range []string{" - ", " – ", " — "} {
			if artist, name, ok := strings.Cut(line, dash); ok {
				l.Add(name, artist, 0)
				break
			}
		}
	}
	if len(l.Tracks)*2 < lines {
		return nil
	}
	return []List{l}
}

// maxName bounds a name, in characters.
const maxName = 250

func cut(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxName {
		s = string([]rune(s)[:maxName])
	}
	return s
}

// Add puts a track at the end; one without a title is none.
func (l *List) Add(title, artist string, seconds int) {
	if title = cut(title); title != "" {
		l.Tracks = append(l.Tracks, Track{Title: title, Artist: cut(artist), Seconds: int32(max(0, min(seconds, 24*3600)))})
	}
}
