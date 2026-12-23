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

package layercompat

import (
	"bytes"
	"encoding/binary"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/tlstrict"
	"github.com/teamgram/teamgram-server/tools/tllayergen/schema"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// ownLayers are the layers Pluma's own constructors are on; oldLayer is one
// the server still speaks that has none of them.
var ownLayers = []int32{232, 233, 234, 235, 236, 237}

const oldLayer = 228

// unsupportedMediaID is messageMediaUnsupported#9f84f49e, the same on every
// layer (api_232.tl to api_237.tl).
const unsupportedMediaID = 0x9f84f49e

var music = Caps{Music: 3}

type ownConstructor struct {
	id     uint32
	result string
}

var ownLineRe = regexp.MustCompile(`^([\w.]+)#([0-9a-f]{8})\s.*=\s*([\w.]+);$`)

// ownSchema are the constructors of pluma_own.tl, by predicate as the codec
// names them, read from the file the generator reads.
func ownSchema(t *testing.T) map[string]ownConstructor {
	t.Helper()
	text, err := schema.Files.ReadFile(schema.Own)
	if err != nil {
		t.Fatal(err)
	}
	own := map[string]ownConstructor{}
	functions := false
	for _, l := range strings.Split(string(text), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "---") {
			// Each capability has its types and then its functions.
			functions = l == "---functions---"
			continue
		}
		if functions {
			continue
		}
		m := ownLineRe.FindStringSubmatch(l)
		if m == nil {
			if l != "" && !strings.HasPrefix(l, "//") {
				t.Fatalf("%s: line %q is not read", schema.Own, l)
			}
			continue
		}
		id, err := strconv.ParseUint(m[2], 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		own[strings.ReplaceAll(m[1], ".", "_")] = ownConstructor{id: uint32(id), result: m[3]}
	}
	if len(own) == 0 {
		t.Fatalf("%s has no constructor", schema.Own)
	}
	return own
}

// ownFixtures is one object of every constructor of Pluma's own, by predicate,
// with every field of it set.
func ownFixtures() map[string]mtproto.TLObject {
	photo := func() *mtproto.Photo { return mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: 5}).To_Photo() }
	track := func() *mtproto.PlumaMusicTrack {
		return mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{
			Explicit: true, HasClip: true, HasLyrics: true, Unavailable: true,
			Id: 11, Title: "Song", Performer: "Band", Duration: 215,
			AlbumId: wrapperspb.Int64(21), Album: wrapperspb.String("Record"), ArtistId: wrapperspb.Int64(31), Cover: photo(),
		}).To_PlumaMusicTrack()
	}
	album := func() *mtproto.PlumaMusicAlbum {
		return mtproto.MakeTLPlumaMusicAlbum(&mtproto.PlumaMusicAlbum{
			Id: 21, Title: "Record", Performer: "Band", ArtistId: wrapperspb.Int64(31), Year: wrapperspb.Int32(1999),
			Cover: photo(), TracksCount: 12, Duration: 2400,
		}).To_PlumaMusicAlbum()
	}
	artist := func() *mtproto.PlumaMusicArtist {
		return mtproto.MakeTLPlumaMusicArtist(&mtproto.PlumaMusicArtist{Id: 31, Name: "Band", Photo: photo()}).To_PlumaMusicArtist()
	}
	playlist := func() *mtproto.PlumaMusicPlaylist {
		return mtproto.MakeTLPlumaMusicPlaylist(&mtproto.PlumaMusicPlaylist{
			Creator: true, Id: 41, AccessHash: 42, OwnerId: 7, Title: "Mine", About: wrapperspb.String("for the road"),
			Cover: photo(), TracksCount: 3, Duration: 600, Date: 1700000000,
		}).To_PlumaMusicPlaylist()
	}
	inputPlaylist := func() *mtproto.InputPlumaMusicPlaylist {
		return mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: 41, AccessHash: 42}).To_InputPlumaMusicPlaylist()
	}
	listening := func() *mtproto.PlumaUserListening {
		return mtproto.MakeTLPlumaUserListening(&mtproto.PlumaUserListening{UserId: 7, Track: track(), Expires: 1700000300}).To_PlumaUserListening()
	}
	line := func() *mtproto.PlumaMusicLyricsLine {
		return mtproto.MakeTLPlumaMusicLyricsLine(&mtproto.PlumaMusicLyricsLine{TimeMs: wrapperspb.Int32(1500), Text: "la"}).To_PlumaMusicLyricsLine()
	}
	section := func() *mtproto.PlumaMusicSection {
		return mtproto.MakeTLPlumaMusicSection(&mtproto.PlumaMusicSection{
			Kind: "recent", Title: wrapperspb.String("Mine"),
			Tracks: []*mtproto.PlumaMusicTrack{track()}, Albums: []*mtproto.PlumaMusicAlbum{album()},
			Artists: []*mtproto.PlumaMusicArtist{artist()}, Playlists: []*mtproto.PlumaMusicPlaylist{playlist()},
		}).To_PlumaMusicSection()
	}
	return map[string]mtproto.TLObject{
		mtproto.Predicate_plumaMusicTrack:         track(),
		mtproto.Predicate_plumaMusicAlbum:         album(),
		mtproto.Predicate_plumaMusicArtist:        artist(),
		mtproto.Predicate_plumaMusicPlaylist:      playlist(),
		mtproto.Predicate_inputPlumaMusicPlaylist: inputPlaylist(),

		mtproto.Predicate_inputPlumaMusicTrack:        mtproto.MakeTLInputPlumaMusicTrack(&mtproto.InputPlumaMusicItem{Id: 11}).To_InputPlumaMusicItem(),
		mtproto.Predicate_inputPlumaMusicAlbum:        mtproto.MakeTLInputPlumaMusicAlbum(&mtproto.InputPlumaMusicItem{Id: 21}).To_InputPlumaMusicItem(),
		mtproto.Predicate_inputPlumaMusicArtist:       mtproto.MakeTLInputPlumaMusicArtist(&mtproto.InputPlumaMusicItem{Id: 31}).To_InputPlumaMusicItem(),
		mtproto.Predicate_inputPlumaMusicItemPlaylist: mtproto.MakeTLInputPlumaMusicItemPlaylist(&mtproto.InputPlumaMusicItem{Playlist: inputPlaylist()}).To_InputPlumaMusicItem(),

		mtproto.Predicate_plumaMusicFilterAll:       mtproto.MakeTLPlumaMusicFilterAll(nil).To_PlumaMusicFilter(),
		mtproto.Predicate_plumaMusicFilterTracks:    mtproto.MakeTLPlumaMusicFilterTracks(nil).To_PlumaMusicFilter(),
		mtproto.Predicate_plumaMusicFilterAlbums:    mtproto.MakeTLPlumaMusicFilterAlbums(nil).To_PlumaMusicFilter(),
		mtproto.Predicate_plumaMusicFilterArtists:   mtproto.MakeTLPlumaMusicFilterArtists(nil).To_PlumaMusicFilter(),
		mtproto.Predicate_plumaMusicFilterPlaylists: mtproto.MakeTLPlumaMusicFilterPlaylists(nil).To_PlumaMusicFilter(),

		mtproto.Predicate_plumaMusicChartCis:   mtproto.MakeTLPlumaMusicChartCis(nil).To_PlumaMusicChart(),
		mtproto.Predicate_plumaMusicChartWorld: mtproto.MakeTLPlumaMusicChartWorld(nil).To_PlumaMusicChart(),
		mtproto.Predicate_plumaMusicChartPluma: mtproto.MakeTLPlumaMusicChartPluma(nil).To_PlumaMusicChart(),

		mtproto.Predicate_plumaMusicQualityLow:      mtproto.MakeTLPlumaMusicQualityLow(nil).To_PlumaMusicQuality(),
		mtproto.Predicate_plumaMusicQualityHigh:     mtproto.MakeTLPlumaMusicQualityHigh(nil).To_PlumaMusicQuality(),
		mtproto.Predicate_plumaMusicQualityLossless: mtproto.MakeTLPlumaMusicQualityLossless(nil).To_PlumaMusicQuality(),

		mtproto.Predicate_plumaMusicPlaybackPlaying: mtproto.MakeTLPlumaMusicPlaybackPlaying(nil).To_PlumaMusicPlaybackState(),
		mtproto.Predicate_plumaMusicPlaybackPaused:  mtproto.MakeTLPlumaMusicPlaybackPaused(nil).To_PlumaMusicPlaybackState(),
		mtproto.Predicate_plumaMusicPlaybackStopped: mtproto.MakeTLPlumaMusicPlaybackStopped(nil).To_PlumaMusicPlaybackState(),

		mtproto.Predicate_plumaMusicSection:    section(),
		mtproto.Predicate_plumaMusicLyricsLine: line(),
		mtproto.Predicate_plumaUserListening:   listening(),
		mtproto.Predicate_plumaMusicSignIn: mtproto.MakeTLPlumaMusicSignIn(&mtproto.PlumaMusicSignIn{
			Done: true, Error: wrapperspb.String("PARTIAL"), Id: "id", Service: "youtube",
		}).To_PlumaMusicSignIn(),
		mtproto.Predicate_plumaMusicTransfer: mtproto.MakeTLPlumaMusicTransfer(&mtproto.PlumaMusicTransfer{
			Done: true, Id: 51, Title: "Mine", Listed: 5, Total: 4, Moved: 3, Missing: 1, Playlist: playlist(),
		}).To_PlumaMusicTransfer(),

		mtproto.Predicate_plumaMusic_home: mtproto.MakeTLPlumaMusicHome(&mtproto.PlumaMusic_Home{
			Hash: 1, Sections: []*mtproto.PlumaMusicSection{section()},
		}).To_PlumaMusic_Home(),
		mtproto.Predicate_plumaMusic_homeNotModified: mtproto.MakeTLPlumaMusicHomeNotModified(nil).To_PlumaMusic_Home(),
		mtproto.Predicate_plumaMusic_items: mtproto.MakeTLPlumaMusicItems(&mtproto.PlumaMusic_Items{
			Count: 4, Tracks: []*mtproto.PlumaMusicTrack{track()}, Albums: []*mtproto.PlumaMusicAlbum{album()},
			Artists: []*mtproto.PlumaMusicArtist{artist()}, Playlists: []*mtproto.PlumaMusicPlaylist{playlist()},
			NextOffset: wrapperspb.String("next"), Hash: 2,
		}).To_PlumaMusic_Items(),
		mtproto.Predicate_plumaMusic_itemsNotModified: mtproto.MakeTLPlumaMusicItemsNotModified(nil).To_PlumaMusic_Items(),
		mtproto.Predicate_plumaMusic_albumFull: mtproto.MakeTLPlumaMusicAlbumFull(&mtproto.PlumaMusic_AlbumFull{
			Album: album(), Tracks: []*mtproto.PlumaMusicTrack{track()},
		}).To_PlumaMusic_AlbumFull(),
		mtproto.Predicate_plumaMusic_artistFull: mtproto.MakeTLPlumaMusicArtistFull(&mtproto.PlumaMusic_ArtistFull{
			Artist: artist(), TopTracks: []*mtproto.PlumaMusicTrack{track()}, Albums: []*mtproto.PlumaMusicAlbum{album()},
		}).To_PlumaMusic_ArtistFull(),
		mtproto.Predicate_plumaMusic_playlistFull: mtproto.MakeTLPlumaMusicPlaylistFull(&mtproto.PlumaMusic_PlaylistFull{
			Playlist: playlist(), Count: 1, Tracks: []*mtproto.PlumaMusicTrack{track()},
			Users: []*mtproto.User{mtproto.MakeTLUserEmpty(&mtproto.User{Id: 7}).To_User()}, Hash: 3,
		}).To_PlumaMusic_PlaylistFull(),
		mtproto.Predicate_plumaMusic_playlistFullNotModified: mtproto.MakeTLPlumaMusicPlaylistFullNotModified(nil).To_PlumaMusic_PlaylistFull(),
		mtproto.Predicate_plumaMusic_libraryIds: mtproto.MakeTLPlumaMusicLibraryIds(&mtproto.PlumaMusic_LibraryIds{
			Hash: 4, Tracks: []int64{11, 12}, Albums: []int64{21}, Artists: []int64{31},
		}).To_PlumaMusic_LibraryIds(),
		mtproto.Predicate_plumaMusic_libraryIdsNotModified: mtproto.MakeTLPlumaMusicLibraryIdsNotModified(nil).To_PlumaMusic_LibraryIds(),
		mtproto.Predicate_plumaMusic_lyrics: mtproto.MakeTLPlumaMusicLyrics(&mtproto.PlumaMusic_Lyrics{
			Synced: true, Lines: []*mtproto.PlumaMusicLyricsLine{line()},
		}).To_PlumaMusic_Lyrics(),
		mtproto.Predicate_plumaMusic_player: mtproto.MakeTLPlumaMusicPlayer(&mtproto.PlumaMusic_Player{
			Index: 0, Position: 73, Date: 1700000000, Queue: []*mtproto.PlumaMusicTrack{track()},
		}).To_PlumaMusic_Player(),
		mtproto.Predicate_plumaMusic_trackFile: mtproto.MakeTLPlumaMusicTrackFile(&mtproto.PlumaMusic_TrackFile{
			BetterPending: true, Track: track(), Document: mtproto.MakeTLDocumentEmpty(&mtproto.Document{Id: 9}).To_Document(),
			Quality: mtproto.MakeTLPlumaMusicQualityHigh(nil).To_PlumaMusicQuality(),
		}).To_PlumaMusic_TrackFile(),

		mtproto.Predicate_inputMediaPlumaTrack:    mtproto.MakeTLInputMediaPlumaTrack(&mtproto.InputMedia{Id: 11, StartTs: wrapperspb.Int32(30)}).To_InputMedia(),
		mtproto.Predicate_inputMediaPlumaAlbum:    mtproto.MakeTLInputMediaPlumaAlbum(&mtproto.InputMedia{Id: 21}).To_InputMedia(),
		mtproto.Predicate_inputMediaPlumaPlaylist: mtproto.MakeTLInputMediaPlumaPlaylist(&mtproto.InputMedia{Playlist: inputPlaylist()}).To_InputMedia(),

		mtproto.Predicate_messageMediaPlumaTrack:    mtproto.MakeTLMessageMediaPlumaTrack(&mtproto.MessageMedia{Track: track(), StartTs: wrapperspb.Int32(30)}).To_MessageMedia(),
		mtproto.Predicate_messageMediaPlumaAlbum:    mtproto.MakeTLMessageMediaPlumaAlbum(&mtproto.MessageMedia{Album: album()}).To_MessageMedia(),
		mtproto.Predicate_messageMediaPlumaPlaylist: mtproto.MakeTLMessageMediaPlumaPlaylist(&mtproto.MessageMedia{Playlist: playlist()}).To_MessageMedia(),

		mtproto.Predicate_inputPrivacyKeyPlumaListening: mtproto.MakeTLInputPrivacyKeyPlumaListening(nil).To_InputPrivacyKey(),
		mtproto.Predicate_privacyKeyPlumaListening:      mtproto.MakeTLPrivacyKeyPlumaListening(nil).To_PrivacyKey(),

		mtproto.Predicate_updatePlumaMusicTrack:    mtproto.MakeTLUpdatePlumaMusicTrack(&mtproto.Update{TrackId: 11}).To_Update(),
		mtproto.Predicate_updatePlumaMusicLibrary:  mtproto.MakeTLUpdatePlumaMusicLibrary(nil).To_Update(),
		mtproto.Predicate_updatePlumaUserListening: mtproto.MakeTLUpdatePlumaUserListening(&mtproto.Update{Listening: listening()}).To_Update(),
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// missingOwnCapabilities are the constructors of the schema the table of
// capabilities does not have.
func missingOwnCapabilities(own map[string]ownConstructor) []string {
	var missing []string
	for _, predicate := range sortedKeys(own) {
		if _, ok := ownCapability[predicate]; !ok {
			missing = append(missing, predicate)
		}
	}
	return missing
}

// firstID is the constructor a body begins with.
func firstID(t *testing.T, b []byte) uint32 {
	t.Helper()
	if len(b) < 4 {
		t.Fatalf("a body of %d bytes", len(b))
	}
	return binary.LittleEndian.Uint32(b)
}

// ownIDIn returns a constructor of Pluma's own found in a body, word by word:
// TL bodies are made of 4-byte words and an id is one of them.
func ownIDIn(own map[string]ownConstructor, b []byte) (string, bool) {
	ids := map[uint32]string{}
	for predicate, c := range own {
		ids[c.id] = predicate
	}
	for i := 0; i+4 <= len(b); i += 4 {
		if predicate, ok := ids[binary.LittleEndian.Uint32(b[i:])]; ok {
			return predicate, true
		}
	}
	return "", false
}

func strict(t *testing.T, layer int32) *tlstrict.Schema {
	t.Helper()
	s, err := tlstrict.Load(layer)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func plainUpdate() *mtproto.Update {
	return mtproto.MakeTLUpdateChannel(&mtproto.Update{ChannelId: 5}).To_Update()
}

func updatesOf(list ...*mtproto.Update) *mtproto.Updates {
	return mtproto.MakeTLUpdates(&mtproto.Updates{Updates: list, Users: []*mtproto.User{}, Chats: []*mtproto.Chat{}, Date: 1700000000}).To_Updates()
}

func decodeUpdates(t *testing.T, b []byte) *mtproto.Updates {
	t.Helper()
	x := mtproto.NewDecodeBuf(b)
	u := &mtproto.Updates{}
	if err := u.Decode(x); err != nil || x.GetError() != nil || x.GetOffset() != len(b) {
		t.Fatalf("decode: %v, %v, read %d of %d", err, x.GetError(), x.GetOffset(), len(b))
	}
	return u
}

// The table the filter goes by has every constructor of the schema and nothing
// else, and the fixtures of the tests below have every one too: a constructor
// added to pluma_own.tl without the generator being run, or without a fixture,
// fails here.
func TestOwnCapabilityTableMatchesSchema(t *testing.T) {
	own := ownSchema(t)
	if missing := missingOwnCapabilities(own); len(missing) != 0 {
		t.Errorf("no capability for %v: run tools/tllayergen with -own", missing)
	}
	for _, predicate := range sortedKeys(ownCapability) {
		if _, ok := own[predicate]; !ok {
			t.Errorf("%s has a capability and is not in %s", predicate, schema.Own)
		}
		if !isOwn(predicate) {
			t.Errorf("%s has no \"pluma\" in its name", predicate)
		}
	}
	fixtures := ownFixtures()
	for _, predicate := range sortedKeys(own) {
		if fixtures[predicate] == nil {
			t.Errorf("no fixture of %s", predicate)
		}
	}
	for _, predicate := range sortedKeys(fixtures) {
		if _, ok := own[predicate]; !ok {
			t.Errorf("a fixture of %s, which is not in %s", predicate, schema.Own)
		}
	}
}

// Every constructor of Pluma's own on every layer, for a session that declared
// the capability and for one that did not.
//
// With the capability, on the layers that have them, the object goes out under
// its id and reads back whole, and the schema of the layer alone cannot read
// it, which is what an official client would make of it. Without, or on an
// older layer, no body has a constructor the layer's schema does not have: a
// media becomes messageMediaUnsupported, an update and an update about the new
// privacy key are left out of their list, and an object that is the whole
// answer is an error instead of a body.
func TestEveryOwnPredicateOnEveryLayer(t *testing.T) {
	own := ownSchema(t)
	for _, layer := range append([]int32{oldLayer}, ownLayers...) {
		var schemaOfLayer *tlstrict.Schema
		if layer != oldLayer {
			schemaOfLayer = strict(t, layer)
		}
		// clean: a body a client of the layer reads to its end.
		clean := func(name string, b []byte) {
			t.Helper()
			if predicate, found := ownIDIn(own, b); found {
				t.Errorf("%s: the body has the id of %s", name, predicate)
			}
			if schemaOfLayer != nil {
				if err := schemaOfLayer.CheckObject(b); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		}
		for _, caps := range []Caps{NoCaps, music} {
			has := caps == music && layer != oldLayer
			for _, predicate := range sortedKeys(own) {
				c := own[predicate]
				name := predicate + " at layer " + strconv.Itoa(int(layer))
				if caps == music {
					name += " with pluma_music"
				}
				object := ownFixtures()[predicate]
				if object == nil {
					continue // TestOwnCapabilityTableMatchesSchema names it
				}

				b, err := EncodeFor(object, layer, caps)
				switch {
				case has:
					if err != nil {
						t.Errorf("%s: %v", name, err)
						break
					}
					if id := firstID(t, b); id != c.id {
						t.Errorf("%s: goes out as %08x, the schema says %08x", name, id, c.id)
					}
					x := mtproto.NewDecodeBuf(b)
					back := x.Object()
					if back == nil || x.GetError() != nil || x.GetOffset() != len(b) {
						t.Errorf("%s: reads back as %v, %v, %d of %d bytes", name, back, x.GetError(), x.GetOffset(), len(b))
						break
					}
					again := mtproto.NewEncodeBuf(len(b))
					if err := back.Encode(again, layer); err != nil || !bytes.Equal(again.GetBuf(), b) {
						t.Errorf("%s: read back and written again it is another body (%v)", name, err)
					}
					var unknown *tlstrict.UnknownConstructorError
					if err := schemaOfLayer.CheckObject(b); !errors.As(err, &unknown) || unknown.ID != c.id || unknown.Offset != 0 {
						t.Errorf("%s: the schema of the layer reads it: %v", name, err)
					}
				case c.result == "MessageMedia":
					// A media has a form every client reads, alone as well.
					if err != nil || firstID(t, b) != unsupportedMediaID {
						t.Errorf("%s: %x, %v, want messageMediaUnsupported", name, b, err)
						break
					}
					clean(name, b)
				case err == nil:
					t.Errorf("%s: goes out as %08x", name, firstID(t, b))
				case caps == NoCaps && !errors.Is(err, ErrNoCapability):
					t.Errorf("%s: %v, want ErrNoCapability", name, err)
				case caps == music && !errors.Is(err, ErrNotRepresentable):
					t.Errorf("%s: %v, want ErrNotRepresentable", name, err)
				}

				switch c.result {
				case "MessageMedia":
					media := object.(*mtproto.MessageMedia)
					b, err := EncodeFor(message(nil, media), layer, caps)
					if err != nil {
						t.Errorf("%s in a message: %v", name, err)
						break
					}
					got := decodeMessage(t, b).GetMedia().GetPredicateName()
					if has {
						if got != predicate {
							t.Errorf("%s in a message: media %s", name, got)
						}
						break
					}
					if got != mtproto.Predicate_messageMediaUnsupported {
						t.Errorf("%s in a message: media %s", name, got)
					}
					clean(name+" in a message", b)
					if media.GetPredicateName() != predicate {
						t.Errorf("%s: the shared object was changed", name)
					}
				case "Update", "PrivacyKey":
					update, ok := object.(*mtproto.Update)
					if !ok {
						update = mtproto.MakeTLUpdatePrivacy(&mtproto.Update{Key: object.(*mtproto.PrivacyKey), Rules: []*mtproto.PrivacyRule{}}).To_Update()
					}
					sent := updatesOf(update, plainUpdate())
					b, err := EncodeFor(sent, layer, caps)
					if err != nil {
						t.Errorf("%s in updates: %v", name, err)
						break
					}
					got := decodeUpdates(t, b).GetUpdates()
					if has {
						if len(got) != 2 || got[0].GetPredicateName() != update.GetPredicateName() {
							t.Errorf("%s in updates: %v", name, got)
						}
						break
					}
					if len(got) != 1 || got[0].GetPredicateName() != mtproto.Predicate_updateChannel {
						t.Errorf("%s in updates: %v", name, got)
					}
					clean(name+" in updates", b)
					if len(sent.GetUpdates()) != 2 {
						t.Errorf("%s: the shared push was changed", name)
					}

					// Alone in its list, or the one update of an
					// updateShort, it is nothing to send at all.
					short := mtproto.MakeTLUpdateShort(&mtproto.Updates{Update: update, Date: 1700000000}).To_Updates()
					for form, o := range map[string]mtproto.TLObject{"updates": updatesOf(update), "updateShort": short} {
						_, err := EncodeFor(o, layer, caps)
						want := ErrNoCapability
						if caps == music {
							want = nil // the old layer: an empty list goes out, as for any update it lacks
							if form == "updateShort" {
								want = ErrNotRepresentable
							}
						}
						if !errors.Is(err, want) {
							t.Errorf("%s alone in %s: %v, want %v", name, form, err, want)
						}
					}
				}
			}
		}
	}
}

// A predicate left out of the table of capabilities reaches nobody: the
// filter is closed by default, so the mistake costs a missing feature and not
// a body an official client cannot read. The check of the table names it.
func TestOwnPredicateWithoutCapabilityEntry(t *testing.T) {
	const forgotten = mtproto.Predicate_messageMediaPlumaTrack
	saved, ok := ownCapability[forgotten]
	if !ok {
		t.Fatalf("%s is not in the table", forgotten)
	}
	delete(ownCapability, forgotten)
	defer func() { ownCapability[forgotten] = saved }()

	if got := missingOwnCapabilities(ownSchema(t)); len(got) != 1 || got[0] != forgotten {
		t.Errorf("the check of the table found %v", got)
	}
	for _, layer := range append([]int32{0, oldLayer}, ownLayers...) {
		if misfitOf(forgotten, layer, music) != noCapability {
			t.Errorf("layer %d: %s goes to a session with pluma_music", layer, forgotten)
		}
	}
	media := ownFixtures()[forgotten].(*mtproto.MessageMedia)
	b, err := EncodeFor(message(nil, media), 237, music)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeMessage(t, b).GetMedia().GetPredicateName(); got != mtproto.Predicate_messageMediaUnsupported {
		t.Errorf("media %s", got)
	}
	if err := strict(t, 237).CheckObject(b); err != nil {
		t.Error(err)
	}
	if b, err := EncodeFor(media, 237, music); err != nil || firstID(t, b) != unsupportedMediaID {
		t.Errorf("alone: %x, %v", b, err)
	}
	if _, err := For(ownFixtures()[mtproto.Predicate_plumaMusicTrack], 237, music); err != nil {
		t.Errorf("a constructor the table has: %v", err)
	}

	// A name with "pluma" the table has never had is as closed.
	if misfitOf("updatePlumaFromTheFuture", 237, music) != noCapability {
		t.Error("an own name outside the table goes out")
	}
}

// A session that has not sent its layer (0: no invokeWithLayer, no
// initConnection) is filtered like any other. The layer is not asked there,
// and that must not let an own constructor through: the capability is checked
// first. What then is written is the codec's business, which has no API
// constructor for layer 0 and refuses the body.
func TestLayerZeroNeverCarriesOwn(t *testing.T) {
	own := ownSchema(t)
	fixtures := ownFixtures()
	for _, predicate := range sortedKeys(fixtures) {
		for _, caps := range []Caps{NoCaps, music} {
			b, err := EncodeFor(fixtures[predicate], 0, caps)
			if err == nil {
				t.Errorf("%s: a body of %d bytes for layer 0", predicate, len(b))
			}
			_, media := fixtures[predicate].(*mtproto.MessageMedia)
			if caps == NoCaps && !media && !errors.Is(err, ErrNoCapability) {
				t.Errorf("%s: %v, want ErrNoCapability", predicate, err)
			}
		}
	}

	media := fixtures[mtproto.Predicate_messageMediaPlumaTrack].(*mtproto.MessageMedia)
	sent := message(nil, media)
	o, err := For(sent, 0, NoCaps)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.(*mtproto.Message).GetMedia().GetPredicateName(); got != mtproto.Predicate_messageMediaUnsupported {
		t.Errorf("layer 0 without the capability: media %s", got)
	}
	if sent.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack {
		t.Error("the shared message was changed")
	}

	listening := fixtures[mtproto.Predicate_updatePlumaUserListening].(*mtproto.Update)
	o, err = For(updatesOf(listening, plainUpdate()), 0, NoCaps)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.(*mtproto.Updates).GetUpdates(); len(got) != 1 || got[0].GetPredicateName() != mtproto.Predicate_updateChannel {
		t.Errorf("layer 0 without the capability: updates %v", got)
	}
	if _, err := For(updatesOf(listening), 0, NoCaps); !errors.Is(err, ErrNoCapability) {
		t.Errorf("an own update alone: %v", err)
	}

	// Whatever is written for layer 0 has no own id in it; the core objects,
	// which have a constructor there, go out as before.
	for _, o := range []mtproto.TLObject{sent, updatesOf(listening, plainUpdate()), &mtproto.TLRpcResult{ReqMsgId: 1, Result: sent}} {
		for _, caps := range []Caps{NoCaps, music} {
			b, err := EncodeFor(o, 0, caps)
			if err != nil {
				continue
			}
			if predicate, found := ownIDIn(own, b); found {
				t.Errorf("%T for layer 0: the body has the id of %s", o, predicate)
			}
		}
	}
	pong := mtproto.MakeTLPong(&mtproto.Pong{MsgId: 1, PingId: 2}).To_Pong()
	b, err := EncodeFor(pong, 0, NoCaps)
	if err != nil || firstID(t, b) != 0x347773c5 {
		t.Errorf("pong for layer 0: %x, %v", b, err)
	}
}

// A list of updates that was nothing but Pluma's own is not sent to a session
// without the capability, unless it has a seq: the session counts those, so
// the list goes out empty with its numbers.
func TestOwnUpdatesAloneKeepTheirSeq(t *testing.T) {
	listening := ownFixtures()[mtproto.Predicate_updatePlumaUserListening].(*mtproto.Update)
	for _, layer := range ownLayers {
		numbered := updatesOf(listening)
		numbered.Seq = 7
		b, err := EncodeFor(numbered, layer, NoCaps)
		if err != nil {
			t.Fatalf("layer %d, seq 7: %v", layer, err)
		}
		if err := strict(t, layer).CheckObject(b); err != nil {
			t.Errorf("layer %d, seq 7: %v", layer, err)
		}
		if got := decodeUpdates(t, b); len(got.GetUpdates()) != 0 || got.GetSeq() != 7 || got.GetDate() != numbered.GetDate() {
			t.Errorf("layer %d, seq 7: %d updates, seq %d, date %d", layer, len(got.GetUpdates()), got.GetSeq(), got.GetDate())
		}
		if len(numbered.GetUpdates()) != 1 {
			t.Error("the shared list was changed")
		}

		combined := mtproto.MakeTLUpdatesCombined(&mtproto.Updates{
			Updates: []*mtproto.Update{listening}, Users: []*mtproto.User{}, Chats: []*mtproto.Chat{}, Date: 1700000000, SeqStart: 8, Seq: 9,
		}).To_Updates()
		if b, err = EncodeFor(combined, layer, NoCaps); err != nil {
			t.Fatalf("layer %d, updatesCombined: %v", layer, err)
		}
		if got := decodeUpdates(t, b); len(got.GetUpdates()) != 0 || got.GetSeqStart() != 8 || got.GetSeq() != 9 {
			t.Errorf("layer %d, updatesCombined: %d updates, seq %d to %d", layer, len(got.GetUpdates()), got.GetSeqStart(), got.GetSeq())
		}

		if _, err := EncodeFor(updatesOf(listening), layer, NoCaps); !errors.Is(err, ErrNoCapability) {
			t.Errorf("layer %d, no seq: %v", layer, err)
		}
		if b, err = EncodeFor(numbered, layer, music); err != nil || len(decodeUpdates(t, b).GetUpdates()) != 1 {
			t.Errorf("layer %d, seq 7 with the capability: %v", layer, err)
		}
	}
}

// What a session without the capability receives is the object it would have
// received before there were own constructors: nothing else of it changes.
func TestNoCapabilityChangesNothingElse(t *testing.T) {
	plain := message(inlineMarkup(), mtproto.MakeTLMessageMediaEmpty(nil).To_MessageMedia())
	for _, layer := range append([]int32{oldLayer}, ownLayers...) {
		without, err := EncodeFor(plain, layer, NoCaps)
		if err != nil {
			t.Fatal(err)
		}
		with, err := EncodeFor(plain, layer, music)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(without, with) {
			t.Errorf("layer %d: a message with nothing of Pluma's own depends on the capability", layer)
		}
	}
	if !proto.Equal(plain, message(inlineMarkup(), mtproto.MakeTLMessageMediaEmpty(nil).To_MessageMedia())) {
		t.Error("the object was changed")
	}
	bare := message(nil, mtproto.MakeTLMessageMediaEmpty(nil).To_MessageMedia())
	for _, layer := range []int32{0, oldLayer, 237} {
		if o, err := For(bare, layer, NoCaps); err != nil || o != mtproto.TLObject(bare) {
			t.Errorf("layer %d: an object with nothing to change was copied: %v", layer, err)
		}
	}
}

// The answers that are bare vectors of Pluma's own objects
// (plumaMusic.getTracks, plumaMusic.getListening) have no constructor of
// their own to be refused by: without the capability every element is left
// out, and what goes out is an empty vector any client reads.
func TestOwnVectorAnswerWithoutCapability(t *testing.T) {
	own := ownSchema(t)
	fixtures := ownFixtures()
	track := fixtures[mtproto.Predicate_plumaMusicTrack].(*mtproto.PlumaMusicTrack)
	listening := fixtures[mtproto.Predicate_plumaUserListening].(*mtproto.PlumaUserListening)
	emptyVector := []byte{0x15, 0xc4, 0xb5, 0x1c, 0, 0, 0, 0}
	for name, answer := range map[string]mtproto.TLObject{
		"Vector<PlumaMusicTrack>":    &mtproto.Vector_PlumaMusicTrack{Datas: []*mtproto.PlumaMusicTrack{track, track}},
		"Vector<PlumaUserListening>": &mtproto.Vector_PlumaUserListening{Datas: []*mtproto.PlumaUserListening{listening}},
	} {
		for _, layer := range ownLayers {
			b, err := EncodeFor(answer, layer, NoCaps)
			if err != nil || !bytes.Equal(b, emptyVector) {
				t.Errorf("%s at layer %d without the capability: %x, %v", name, layer, b, err)
			}
			result, err := EncodeFor(&mtproto.TLRpcResult{ReqMsgId: 9, Result: answer}, layer, NoCaps)
			if err != nil {
				t.Errorf("%s at layer %d in an rpc_result: %v", name, layer, err)
			} else if predicate, found := ownIDIn(own, result); found {
				t.Errorf("%s at layer %d in an rpc_result: the body has the id of %s", name, layer, predicate)
			}

			b, err = EncodeFor(answer, layer, music)
			if err != nil {
				t.Errorf("%s at layer %d with pluma_music: %v", name, layer, err)
				continue
			}
			if _, found := ownIDIn(own, b); !found {
				t.Errorf("%s at layer %d with pluma_music: nothing of Pluma's own in %x", name, layer, b)
			}
		}
	}
}
