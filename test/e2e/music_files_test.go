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

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

// musicDir is the music directory in the containers of music and dfs
// (docker-compose.music.yaml).
const musicDir = "/srv/pluma-music"

// getTrackFile is plumaMusic.getTrackFile.
func getTrackFile(ctx context.Context, u *user, id int64) (*mtproto.PlumaMusic_TrackFile, error) {
	o, err := u.c.Invoke(ctx, &mtproto.TLPlumaMusicGetTrackFile{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_getTrackFile),
		Id:          id,
		Quality:     mtproto.MakeTLPlumaMusicQualityHigh(nil).To_PlumaMusicQuality(),
	})
	if err != nil {
		return nil, err
	}
	f, ok := o.(interface {
		To_PlumaMusic_TrackFile() *mtproto.PlumaMusic_TrackFile
	})
	if !ok {
		return nil, fmt.Errorf("plumaMusic.getTrackFile returned %T", o)
	}
	return f.To_PlumaMusic_TrackFile(), nil
}

// musicListener logs in from a patched client with the Music section and
// the HTTPS CDN.
func musicListener(ctx context.Context, t *testing.T, phone, name string) *user {
	t.Helper()
	cfg := config(t, "e2e "+name)
	cfg.Params = mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: append(
		musicParams().GetValue_VECTORJSONOBJECTVALUE(), mtclient.PlumaCdnParams().GetValue_VECTORJSONOBJECTVALUE()...),
	}).To_JSONValue()
	return loginWith(ctx, t, phone, name, cfg)
}

// seedTrack puts a track into the registry as a search would. The key of
// its identity is that of package identity: "performer|title|".
func seedTrack(t *testing.T, performer, title string, duration int) int64 {
	t.Helper()
	key := strings.ToLower(performer) + "|" + strings.ToLower(title) + "|"
	id, err := strconv.ParseInt(stackSQL(t, fmt.Sprintf(
		"INSERT INTO music_tracks (title, performer, duration, identity_key, key_hash, search_key, created_at, updated_at)"+
			" VALUES ('%s', '%s', %d, '%s', UNHEX(SHA2('%s', 256)), '%s', 1, 1); SELECT LAST_INSERT_ID()",
		title, performer, duration, key, key, key)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// seedFile gives the track a file of size random bytes in the cache of the
// music service and returns its document and the SHA-256 of the bytes.
func seedFile(t *testing.T, track int64, size int) (document int64, sum string) {
	t.Helper()
	document = 1<<61 + randomID()&(1<<40-1)
	path := musicDir + "/" + musicfiles.Path(document)
	sum, _, _ = strings.Cut(strings.TrimSpace(stackOut(t, "exec", "-T", "music", "sh", "-c",
		`mkdir -p "$(dirname "$0")" && head -c "$1" /dev/urandom > "$0" && sha256sum < "$0"`, path, strconv.Itoa(size))), " ")
	stackSQL(t, fmt.Sprintf("INSERT INTO music_renditions (document_id, access_hash, track_id, kind, codec, bitrate, duration, path, size, state, ready_track_id, created_at, handed_at)"+
		" VALUES (%d, %d, %d, 'yt', 'aac', 128, 200, '%s', %d, 1, %d, %d, %d)",
		document, randomID(), track, musicfiles.Path(document), size, track, time.Now().UnixMilli(), time.Now().UnixMilli()))
	return document, sum
}

func removeMusicFile(t *testing.T, document int64) {
	t.Helper()
	stack(t, "exec", "-T", "music", "rm", musicDir+"/"+musicfiles.Path(document))
}

// TestMusicTrackFile: the file of a track is a document that
// upload.getFile gives by ranges to the user who asked for it and to nobody
// who only knows its id; heard by two people it goes through the CDN; gone
// from the cache it is FILE_REFERENCE_EXPIRED, not an empty file (task 135).
func TestMusicTrackFile(t *testing.T) {
	s := httpsCdnStand(t)
	isolateFakeCDN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	phones := testPhones(t, 3)
	alice := musicListener(ctx, t, phones[0], "Alice")
	bob := musicListener(ctx, t, phones[1], "Bob")
	carol := loginPatched(ctx, t, phones[2], "Carol") // a client without the section

	const size = 3<<20 + 77
	track := seedTrack(t, "E2E Band", fmt.Sprintf("Song %d", randomID()&0xffffff), 200)
	document, sum := seedFile(t, track, size)

	r, err := getTrackFile(ctx, alice, track)
	if err != nil {
		t.Fatalf("plumaMusic.getTrackFile: %v", err)
	}
	doc := r.GetDocument()
	if doc.GetId() != document || doc.GetSize2_INT64() != size || doc.GetMimeType() != musicfiles.MimeType || len(doc.GetFileReference()) == 0 || r.GetTrack().GetId() != track {
		t.Fatalf("the file of the track: %v", r)
	}
	loc := documentFileLocation(doc)
	hash := func(b []byte) string {
		h := sha256.Sum256(b)
		return hex.EncodeToString(h[:])
	}
	data := downloadFromHome(ctx, t, alice, loc, size)
	if hash(data) != sum {
		t.Fatal("not the bytes of the file")
	}
	if f, err := getFilePart(ctx, alice, loc, 2<<20+128<<10, 128<<10, false); err != nil || !bytes.Equal(f.GetBytes(), data[2<<20+128<<10:2<<20+256<<10]) {
		t.Errorf("a range in the middle: %v", err)
	}

	// Another user does not read it by its id, its hash, nor the reference
	// of the first; a client without the section is not told it is there.
	if _, err := getFilePart(ctx, bob, loc, 0, 4096, false); !mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
		t.Errorf("by another user's reference: %v", err)
	}
	bare := mtproto.MakeTLInputDocumentFileLocation(&mtproto.InputFileLocation{Id: doc.GetId(), AccessHash: doc.GetAccessHash(), FileReference: []byte{}}).To_InputFileLocation()
	if _, err := getFilePart(ctx, bob, bare, 0, 4096, false); !mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
		t.Errorf("by the id and the hash alone: %v", err)
	}
	if _, err := getFilePart(ctx, carol, loc, 0, 4096, false); !mtclient.IsRPCError(err, "FILE_ID_INVALID") {
		t.Errorf("a client without the section: %v", err)
	}

	// One listener: from home. Two: the file is prepared, then redirected.
	if f, err := getFilePart(ctx, alice, loc, 0, 1<<20, true); err != nil || f.GetPredicateName() != mtproto.Predicate_upload_file {
		t.Fatalf("heard by one with cdn_supported: %s, %v", f.GetPredicateName(), err)
	}
	rb, err := getTrackFile(ctx, bob, track)
	if err != nil || rb.GetDocument().GetId() != document {
		t.Fatalf("the second listener: %v, %v", rb, err)
	}
	redirect := httpsRedirect(ctx, t, s, bob, documentFileLocation(rb.GetDocument()), 0)
	got, err := mtclient.NewHttpsDownload(bob.c, cdnFetcher(t), redirect, size).All(ctx, 512<<10)
	if err != nil || hash(got) != sum {
		t.Fatalf("through the CDN: %d bytes, %v", len(got), err)
	}

	removeMusicFile(t, document)
	if _, err := getFilePart(ctx, alice, loc, 0, 4096, false); !mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
		t.Errorf("a file gone from the cache: %v", err)
	}
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		if _, err := getTrackFile(ctx, alice, track); !mtclient.IsRPCError(err, "MUSIC_UNAVAILABLE") {
			t.Errorf("fetched again without the engine: %v", err)
		}
		if state := stackSQL(t, fmt.Sprintf("SELECT state FROM music_renditions WHERE document_id = %d", document)); state != "2" {
			t.Errorf("the lost file has state %s, want evicted", state)
		}
	}
	if _, err := getTrackFile(ctx, alice, 1<<60); !mtclient.IsRPCError(err, "MUSIC_TRACK_INVALID") {
		t.Errorf("an unknown track: %v", err)
	}
}

// TestMusicTrackFromSource: a track the registry knows only by its names is
// found by the engine and fetched whole from the source, the client asking
// again while it is prepared; out of the cache it comes back as another
// document (task 135). It needs the engine and the internet.
func TestMusicTrackFromSource(t *testing.T) {
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		t.Skip("needs the music engine: E2E_MUSIC_ENGINE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := musicListener(ctx, t, phones[0], "Alice")
	track := seedTrack(t, "The Weeknd", "Blinding Lights", 200)
	fetch := func() *mtproto.Document {
		t.Helper()
		for {
			r, err := getTrackFile(ctx, alice, track)
			if err == nil {
				return r.GetDocument()
			}
			if !mtclient.IsRPCError(err, "MUSIC_TRACK_PREPARING") {
				t.Fatalf("plumaMusic.getTrackFile: %v", err)
			}
			sleepCtx(ctx, t, time.Second)
		}
	}
	doc := fetch()
	size := int(doc.GetSize2_INT64())
	data := downloadFromHome(ctx, t, alice, documentFileLocation(doc), size)
	if len(data) != size || size < 1<<20 || string(data[4:8]) != "ftyp" {
		t.Fatalf("%d bytes of %d, not an m4a", len(data), size)
	}
	if d := doc.GetAttributes()[0].GetDuration_INT32(); d < 195 || d > 205 {
		t.Errorf("a file of %d s, want about 200", d)
	}

	removeMusicFile(t, doc.GetId())
	if _, err := getFilePart(ctx, alice, documentFileLocation(doc), 0, 4096, false); !mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
		t.Errorf("a file gone from the cache: %v", err)
	}
	if again := fetch(); again.GetId() == doc.GetId() {
		t.Error("the file came back under the id of the lost one")
	}
}

// TestMusicHelperAway: a source that goes away right after it gave a track
// does not make the next one unavailable: the answer is that the music is not
// there now, and the track plays when the source is back (task 135). It needs
// the engine and the internet.
func TestMusicHelperAway(t *testing.T) {
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		t.Skip("needs the music engine: E2E_MUSIC_ENGINE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := musicListener(ctx, t, phones[0], "Alice")
	ask := func(track int64) error {
		t.Helper()
		for {
			_, err := getTrackFile(ctx, alice, track)
			if !mtclient.IsRPCError(err, "MUSIC_TRACK_PREPARING") {
				return err
			}
			sleepCtx(ctx, t, time.Second)
		}
	}
	played := seedTrack(t, "Queen", "Bohemian Rhapsody", 354)
	if err := ask(played); err != nil {
		t.Fatalf("plumaMusic.getTrackFile: %v", err)
	}
	t.Cleanup(func() { restore(t) })
	stack(t, "stop", "music-ytdlp")
	next := seedTrack(t, "Adele", "Hello", 295)
	if err := ask(next); !mtclient.IsRPCError(err, "MUSIC_UNAVAILABLE") {
		t.Errorf("without the helper: %v, want MUSIC_UNAVAILABLE", err)
	}
	if n := stackSQL(t, fmt.Sprintf("SELECT COUNT(*) FROM music_unavailable_tracks WHERE track_id = %d", next)); n != "0" {
		t.Error("the track is marked as one without a recording")
	}
	stack(t, "start", "music-ytdlp")
	for {
		err := ask(next)
		if err == nil {
			break
		}
		if !mtclient.IsRPCError(err, "MUSIC_UNAVAILABLE") {
			t.Fatalf("with the helper back: %v", err)
		}
		sleepCtx(ctx, t, 2*time.Second)
	}
}
