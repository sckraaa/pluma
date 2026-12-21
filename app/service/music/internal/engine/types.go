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

import "strings"

// What the service reads of the engine's answers: the OpenSubsonic
// "Child", "AlbumID3" and "ArtistID3" (opensubsonic.netlify.app/docs/
// responses), with the fields the engine fills for outside music, as the
// stand answered on 2026-12-21 (docs/ops/music.md). Fields that carry an
// address (artistImageUrl) are never read: the client talks to Pluma only
// (ADR 0077 §1.7).

// Song is a song of the catalog.
type Song struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Album    string `json:"album"`
	AlbumID  string `json:"albumId"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	// Artists are the performers one by one; the first is the main one.
	Artists []Ref `json:"artists"`
	// AlbumArtists are the performers of the album.
	AlbumArtists []Ref `json:"albumArtists"`
	// Duration is in seconds; the engine gives the length of the sound
	// that plays when it knows it.
	Duration int32 `json:"duration"`
	Year     int32 `json:"year"`
	Track    int32 `json:"track"`
	Disc     int32 `json:"discNumber"`
	// ISRC is a list in OpenSubsonic; the engine gives it for the songs of
	// an album and leaves it empty in search.
	ISRC []string `json:"isrc"`
	// ExplicitStatus is "explicit", "clean" or empty.
	ExplicitStatus string `json:"explicitStatus"`
	CoverArt       string `json:"coverArt"`
}

// Ref is an artist named in a song or an album.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MainArtist is the main performer of the song: the first of its artists,
// else the artist the engine names it by.
func (s *Song) MainArtist() Ref {
	if len(s.Artists) > 0 && strings.TrimSpace(s.Artists[0].Name) != "" {
		return s.Artists[0]
	}
	return Ref{ID: s.ArtistID, Name: s.Artist}
}

// AlbumArtist is the performer of the song's album.
func (s *Song) AlbumArtist() Ref {
	if len(s.AlbumArtists) > 0 && strings.TrimSpace(s.AlbumArtists[0].Name) != "" {
		return s.AlbumArtists[0]
	}
	return s.MainArtist()
}

// Explicit reports whether the song is marked explicit.
func (s *Song) Explicit() bool {
	return strings.EqualFold(s.ExplicitStatus, "explicit")
}

// Album is an album with its songs when the engine lists them.
type Album struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Artist    string `json:"artist"`
	ArtistID  string `json:"artistId"`
	Artists   []Ref  `json:"artists"`
	SongCount int32  `json:"songCount"`
	Duration  int32  `json:"duration"`
	Year      int32  `json:"year"`
	CoverArt  string `json:"coverArt"`
	// Genre is the catalog's name of it ("Rap/Hip Hop"); the engine gives
	// it with the songs of an album and nowhere else.
	Genre string `json:"genre"`
	Songs []Song `json:"song"`
}

// MainArtist is the main performer of the album.
func (a *Album) MainArtist() Ref {
	if len(a.Artists) > 0 && strings.TrimSpace(a.Artists[0].Name) != "" {
		return a.Artists[0]
	}
	return Ref{ID: a.ArtistID, Name: a.Artist}
}

// Artist is an artist with its albums.
type Artist struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	CoverArt string  `json:"coverArt"`
	Albums   []Album `json:"album"`
}

// SearchResult is the answer of search3.
type SearchResult struct {
	Artists []Artist `json:"artist"`
	Albums  []Album  `json:"album"`
	Songs   []Song   `json:"song"`
}
