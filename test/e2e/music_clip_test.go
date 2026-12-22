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
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// getTrackClip is plumaMusic.getTrackClip.
func getTrackClip(ctx context.Context, u *user, id int64) (*mtproto.Document, error) {
	o, err := u.c.Invoke(ctx, &mtproto.TLPlumaMusicGetTrackClip{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_getTrackClip),
		Id:          id,
	})
	if err != nil {
		return nil, err
	}
	d, ok := o.(interface{ To_Document() *mtproto.Document })
	if !ok {
		return nil, fmt.Errorf("plumaMusic.getTrackClip returned %T", o)
	}
	return d.To_Document(), nil
}

func trackOf(ctx context.Context, t *testing.T, u *user, id int64) *mtproto.PlumaMusicTrack {
	t.Helper()
	raw, err := u.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetTracks{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_getTracks),
		Id:          []int64{id},
	})
	if err != nil {
		t.Fatalf("plumaMusic.getTracks: %v", err)
	}
	list, err := mtclient.DecodeVector(raw)
	if err != nil || len(list) != 1 {
		t.Fatalf("plumaMusic.getTracks: %v %v", list, err)
	}
	track, ok := list[0].(interface {
		To_PlumaMusicTrack() *mtproto.PlumaMusicTrack
	})
	if !ok {
		t.Fatalf("plumaMusic.getTracks returned %T", list[0])
	}
	return track.To_PlumaMusicTrack()
}

// videoOf is the video attribute of a document, which must be an ordinary
// video.
func videoOf(t *testing.T, d *mtproto.Document) *mtproto.DocumentAttribute {
	t.Helper()
	if d.GetMimeType() != musicfiles.ClipMimeType || len(d.GetFileReference()) == 0 {
		t.Errorf("the document: %v", d)
	}
	for _, a := range d.GetAttributes() {
		if a.GetPredicateName() == mtproto.Predicate_documentAttributeVideo {
			return a
		}
	}
	t.Fatalf("no video in %v", d.GetAttributes())
	return nil
}

// TestMusicClip: the music video of a track in the cache is a video document
// that only the user who asked for it reads, has_clip says that there is
// one, and a track the operator removed gives neither its sound nor its
// video any more (tasks 155, 133).
func TestMusicClip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	alice := musicListener(ctx, t, phones[0], "Alice")
	bob := musicListener(ctx, t, phones[1], "Bob")

	const size = 2<<20 + 33
	title := fmt.Sprintf("Clip %d", randomID()&0xffffff)
	track := seedTrack(t, "E2E Band", title, 200)
	stackSQL(t, fmt.Sprintf("UPDATE music_tracks SET search_key = '%s' WHERE id = %d", musicquery.SearchKey("E2E Band "+title), track))
	if trackOf(ctx, t, alice, track).GetHasClip() {
		t.Error("a track nobody looked for has a clip")
	}
	sound, _ := seedFile(t, track, 1<<20)
	document := 1<<61 + randomID()&(1<<40-1)
	path := musicfiles.ClipPath(document)
	sum, _, _ := strings.Cut(strings.TrimSpace(stackOut(t, "exec", "-T", "music", "sh", "-c",
		`mkdir -p "$(dirname "$0")" && head -c "$1" /dev/urandom > "$0" && sha256sum < "$0"`, musicDir+"/"+path, strconv.Itoa(size))), " ")
	now := time.Now().UnixMilli()
	stackSQL(t, fmt.Sprintf("INSERT INTO music_renditions (document_id, access_hash, track_id, kind, codec, duration, path, size, state, ready_track_id, created_at, handed_at, width, height)"+
		" VALUES (%d, %d, %d, 'clip', 'h264', 210, '%s', %d, 1, %d, %d, %d, 1280, 720);"+
		" INSERT INTO music_clips (track_id, state, video_id, checked_at) VALUES (%d, 1, 'e2e-video-1', %d)",
		document, randomID(), track, path, size, track, now, now, track, now))

	if !trackOf(ctx, t, alice, track).GetHasClip() {
		t.Error("has_clip is not set")
	}
	d, err := getTrackClip(ctx, alice, track)
	if err != nil {
		t.Fatalf("plumaMusic.getTrackClip: %v", err)
	}
	if v := videoOf(t, d); d.GetId() != document || d.GetSize2_INT64() != size || v.GetW() != 1280 || v.GetH() != 720 || v.GetDuration_FLOAT64() != 210 || !v.GetSupportsStreaming() {
		t.Errorf("the document: %v", d)
	}
	loc := documentFileLocation(d)
	h := sha256.Sum256(downloadFromHome(ctx, t, alice, loc, size))
	if hex.EncodeToString(h[:]) != sum {
		t.Error("not the bytes of the file")
	}
	if f, err := getFilePart(ctx, alice, loc, 0, 4096, false); err != nil || f.GetType().GetPredicateName() != mtproto.Predicate_storage_fileMp4 {
		t.Errorf("the type of the file: %v, %v", f.GetType(), err)
	}
	if _, err := getFilePart(ctx, bob, loc, 0, 4096, false); !mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
		t.Errorf("by another user's reference: %v", err)
	}

	// The operator removes the track.
	admin := func(args ...string) string {
		t.Helper()
		return stackOut(t, append([]string{"exec", "-T", "bff", "./pluma-admin", "-f", "../etc2/bff.yaml", "music"}, args...)...)
	}
	id := strconv.FormatInt(track, 10)
	if out := admin("find", "e2e", title); !strings.Contains(out, id) {
		t.Errorf("music find: %s", out)
	}
	if out := admin("remove-track", id); !strings.Contains(out, path) || !strings.Contains(out, musicfiles.Path(sound)) {
		t.Errorf("music remove-track: %s", out)
	}
	if _, err := getTrackClip(ctx, alice, track); !mtclient.IsRPCError(err, "MUSIC_TRACK_UNAVAILABLE") {
		t.Errorf("the clip of a removed track: %v", err)
	}
	if _, err := getTrackFile(ctx, alice, track); !mtclient.IsRPCError(err, "MUSIC_TRACK_UNAVAILABLE") {
		t.Errorf("the sound of a removed track: %v", err)
	}
	if tr := trackOf(ctx, t, alice, track); !tr.GetUnavailable() || tr.GetHasClip() {
		t.Errorf("the removed track: %v", tr)
	}
	// bff remembers a file for 10 seconds.
	for deadline := time.Now().Add(20 * time.Second); ; {
		_, err := getFilePart(ctx, alice, loc, 0, 4096, false)
		if mtclient.IsRPCError(err, "FILE_REFERENCE_EXPIRED") {
			break
		}
		if err != nil || time.Now().After(deadline) {
			t.Fatalf("the file of a removed track is served: %v", err)
		}
		sleepCtx(ctx, t, time.Second)
	}
	admin("restore-track", id)
	if trackOf(ctx, t, alice, track).GetUnavailable() {
		t.Error("a restored track is unavailable")
	}
}

// TestMusicClipFromSource: a track that is played is found to have a music
// video, which then comes from YouTube whole, H.264 and AAC in one MP4 of at
// most 720 lines, with its picture; a track without one is told so (task
// 155). It needs the engine and the internet.
func TestMusicClipFromSource(t *testing.T) {
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		t.Skip("needs the music engine: E2E_MUSIC_ENGINE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := musicListener(ctx, t, phones[0], "Alice")
	track := seedTrack(t, "Zivert", "Life", 188)
	for {
		_, err := getTrackFile(ctx, alice, track)
		if err == nil {
			break
		}
		if !mtclient.IsRPCError(err, "MUSIC_TRACK_PREPARING") {
			t.Fatalf("plumaMusic.getTrackFile: %v", err)
		}
		sleepCtx(ctx, t, time.Second)
	}
	for !trackOf(ctx, t, alice, track).GetHasClip() {
		sleepCtx(ctx, t, time.Second) // until ctx ends
	}

	start := time.Now()
	ask := func(track int64) (*mtproto.Document, error) {
		t.Helper()
		for {
			d, err := getTrackClip(ctx, alice, track)
			if !mtclient.IsRPCError(err, "MUSIC_TRACK_PREPARING") {
				return d, err
			}
			sleepCtx(ctx, t, 6*time.Second) // the limit of the method
		}
	}
	d, err := ask(track)
	if err != nil {
		t.Fatalf("plumaMusic.getTrackClip: %v", err)
	}
	size := int(d.GetSize2_INT64())
	v := videoOf(t, d)
	t.Logf("a video of %d x %d, %.0f s, %d bytes after %v", v.GetW(), v.GetH(), v.GetDuration_FLOAT64(), size, time.Since(start))
	if v.GetH() < 360 || v.GetH() > 720 || v.GetDuration_FLOAT64() < 180 || v.GetDuration_FLOAT64() > 260 || size < 5<<20 {
		t.Errorf("the video: %v, %d bytes", v, size)
	}
	probe := stackOut(t, "exec", "-T", "music", "ffprobe", "-v", "error", "-show_entries", "stream=codec_name,width,height", "-of", "csv=p=0", musicDir+"/"+musicfiles.ClipPath(d.GetId()))
	if want := fmt.Sprintf("h264,%d,%d\naac\n", v.GetW(), v.GetH()); probe != want {
		t.Errorf("ffprobe: %q, want %q", probe, want)
	}
	first, err := getFilePart(ctx, alice, documentFileLocation(d), 0, 128<<10, false)
	if err != nil || string(first.GetBytes()[4:8]) != "ftyp" || !strings.Contains(string(first.GetBytes()[:64]), "moov") {
		t.Errorf("the file does not begin with its index: %v", err)
	}
	var thumb string
	for _, s := range d.GetThumbs() {
		if s.GetPredicateName() == mtproto.Predicate_photoSize {
			thumb = s.GetType()
		}
	}
	if thumb == "" {
		t.Fatalf("no picture: %v", d.GetThumbs())
	}
	at := documentFileLocation(d)
	at.ThumbSize = thumb
	if f, err := getFilePart(ctx, alice, at, 0, 1<<20, false); err != nil || len(f.GetBytes()) < 1000 || string(f.GetBytes()[:2]) != "\xff\xd8" {
		t.Errorf("the picture %q: %d bytes, %v", thumb, len(f.GetBytes()), err)
	}

	none := seedTrack(t, "E2E Nobody", fmt.Sprintf("Nothing Of The Kind %d", randomID()&0xffffff), 200)
	if _, err := ask(none); !mtclient.IsRPCError(err, "MUSIC_TRACK_UNAVAILABLE") {
		t.Errorf("a track without a video: %v", err)
	}
}

// TestMusicEngineBackup: the data of the engine are in the backup, its live
// databases are not (they are copied by the engine itself), and they are
// restored as docs/ops/music.md says. It needs the engine.
func TestMusicEngineBackup(t *testing.T) {
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		t.Skip("needs the music engine: E2E_MUSIC_ENGINE=1")
	}
	stack(t, "run", "--rm", "backup", "now")
	out := stackOut(t, "run", "--rm", "--entrypoint", "bash", "backup", "-c",
		"backup.sh restore-music /tmp/m >/dev/null 2>&1 && cd /tmp/m && ls && ls backups/*/")
	files := strings.Fields(out)
	has := func(name string) bool {
		for _, f := range files {
			if f == name {
				return true
			}
		}
		return false
	}
	if !has("backups") || !has("accounts.db") || !has("userdata.db") || !has("manifest.json") {
		t.Errorf("the restored data: %q", out)
	}
	if has("library.db") || has("accounts.db-wal") || has("server.log") || has("preview-copies") {
		t.Errorf("the backup has what it must not: %q", out)
	}
}
