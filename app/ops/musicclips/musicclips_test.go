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

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestParseSearch reads an answer of YouTube Music of 2026-12-22 (without
// its menus, pictures and tracking).
func TestParseSearch(t *testing.T) {
	b, err := os.ReadFile("testdata/search.json")
	if err != nil {
		t.Fatal(err)
	}
	list, err := parseSearch(b)
	if err != nil || len(list) != 6 {
		t.Fatalf("%d videos, %v", len(list), err)
	}
	i := slices.IndexFunc(list, func(v Video) bool { return v.ID == "6MagMrsw3O4" })
	if i < 0 {
		t.Fatalf("no video 6MagMrsw3O4 in %+v", list)
	}
	want := Video{ID: "6MagMrsw3O4", Title: "Звезда по имени Солнце", Artists: []string{"Kino"}, Seconds: 178, Official: true}
	if got := list[i]; got.ID != want.ID || got.Title != want.Title || !slices.Equal(got.Artists, want.Artists) || got.Seconds != want.Seconds || !got.Official {
		t.Errorf("%+v, want %+v", got, want)
	}
	if slices.IndexFunc(list, func(v Video) bool { return !v.Official }) < 0 {
		t.Error("every video is official; the uploads of users are not told apart")
	}

	if list, err := parseSearch([]byte(`{"contents":{"sectionListRenderer":{"contents":[{"messageRenderer":{"text":"No results"}}]}}}`)); err != nil || len(list) != 0 {
		t.Errorf("nothing found: %v, %v", list, err)
	}
	for _, bad := range []string{`{}`, `<html>`, `{"error":{"code":400}}`} {
		if _, err := parseSearch([]byte(bad)); err == nil {
			t.Errorf("%s is taken for an answer", bad)
		}
	}
}

func TestSeconds(t *testing.T) {
	for in, want := range map[string]int{"2:58": 178, "1:02:03": 3723, "25M views": 0, "": 0, "3:x": 0} {
		if got := seconds(in); got != want {
			t.Errorf("seconds(%q) = %d, want %d", in, got, want)
		}
	}
}

// stand is the service over a double of YouTube and of yt-dlp.
type stand struct {
	*service
	url    string
	status map[string]int
	asked  int
	agent  string
	now    time.Time
}

// newStand runs script, the body of a shell script, as yt-dlp; $OUT is the
// file it is asked for.
func newStand(t *testing.T, script string) *stand {
	t.Helper()
	s := &stand{status: map[string]int{}, now: time.Now()}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked++
		s.agent = r.UserAgent()
		if st := s.status[filepath.Base(r.URL.Path)]; st != 0 {
			w.WriteHeader(st)
			return
		}
		switch {
		case r.URL.Path == "/youtubei/v1/search":
			var in struct{ Query, Params string }
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Params != videosFilter || in.Query == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			b, _ := os.ReadFile("testdata/search.json")
			_, _ = w.Write(b)
		case strings.HasPrefix(r.URL.Path, "/vi/"):
			_, _ = io.WriteString(w, "picture "+filepath.Base(r.URL.Path))
		}
	}))
	t.Cleanup(remote.Close)
	work := t.TempDir()
	program := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nwhile [ $# -gt 0 ]; do case $1 in --output) OUT=$(dirname \"$2\")/clip.mp4;; esac; LAST=$1; shift; done\n" + script + "\n"
	if err := os.WriteFile(program, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	svc, err := newService(config{work: work, maxBytes: 1000, parallel: 1})
	if err != nil {
		t.Fatal(err)
	}
	svc.youtube.music, svc.youtube.pictures, svc.youtube.ytdlp = remote.URL, remote.URL, program
	svc.cooldown = newCooldown(func() time.Time { return s.now })
	s.service = svc
	front := httptest.NewServer(svc.handler())
	t.Cleanup(front.Close)
	s.url = front.URL
	return s
}

func (s *stand) get(t *testing.T, path string) (int, string, http.Header) {
	t.Helper()
	resp, err := http.Get(s.url + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b), resp.Header
}

const clipPath = "/videos/6MagMrsw3O4/clip.mp4"

// TestClip: the file comes whole with its length, and nothing of it stays.
func TestClip(t *testing.T) {
	s := newStand(t, `printf 'the video of %s' "$LAST" > "$OUT"; printf x > "$(dirname "$OUT")/clip.f136.mp4"`)
	status, body, h := s.get(t, clipPath)
	if status != 200 || body != "the video of https://www.youtube.com/watch?v=6MagMrsw3O4" || h.Get("Content-Type") != "video/mp4" || h.Get("Content-Length") != fmt.Sprint(len(body)) {
		t.Errorf("%d %q %v", status, body, h)
	}
	s.wait()
	if left, err := os.ReadDir(s.cfg.work); err != nil || len(left) != 0 {
		t.Errorf("left in the work directory: %v, %v", left, err)
	}
	for _, bad := range []string{"/videos/--exec=id/clip.mp4", "/videos/short/clip.mp4", "/videos/6MagMrsw3O4x/preview.jpg", "/videos?q="} {
		if status, _, _ := s.get(t, bad); status != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, status)
		}
	}
}

// TestRefusals: what yt-dlp says (the lines are its own, seen on the stand of
// 2026-12-21 and in its sources) is told apart.
func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		status       int
		want         string
	}{
		{"gone", `echo "ERROR: [youtube] x: This video is unavailable" >&2; exit 1`, 404, "gone"},
		{"by age", `echo "ERROR: [youtube] x: Sign in to confirm your age. This video may be inappropriate for some users." >&2; exit 1`, 404, "gone"},
		{"no format", `echo "ERROR: [youtube] x: Requested format is not available. Use --list-formats" >&2; exit 1`, 404, "gone"},
		{"filtered out", `exit 0`, 404, "gone"},
		{"too large", `head -c 2000 /dev/zero > "$OUT"`, 404, "gone"},
		{"a robot", `echo "ERROR: [youtube] x: Sign in to confirm you’re not a bot. Use --cookies" >&2; exit 1`, 503, "limited"},
		{"a limit", `echo "ERROR: [youtube] x: Video unavailable. This content isn't available, try again later." >&2; exit 1`, 503, "limited"},
		{"broken", `echo "ERROR: [youtube] x: Unable to extract player" >&2; exit 1`, 502, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStand(t, tc.script)
			status, body, h := s.get(t, clipPath)
			if status != tc.status || !strings.Contains(body, `"`+tc.want+`"`) {
				t.Errorf("%d %s, want %d %s", status, body, tc.status, tc.want)
			}
			if (h.Get("Retry-After") != "") != (tc.want == "limited") {
				t.Errorf("Retry-After %q", h.Get("Retry-After"))
			}
		})
	}
}

// TestRefusedAddress: an address that was refused is asked for anew, once.
func TestRefusedAddress(t *testing.T) {
	const refused = `echo "ERROR: unable to download video data: HTTP Error 403: Forbidden" >&2; exit 1`
	runs := filepath.Join(t.TempDir(), "runs")
	s := newStand(t, `echo run >> "`+runs+`"; if [ "$(wc -l < "`+runs+`")" -eq 1 ]; then `+refused+`; fi; echo ok > "$OUT"`)
	if status, body, _ := s.get(t, clipPath); status != 200 || body != "ok\n" {
		t.Errorf("%d %q", status, body)
	}
	s = newStand(t, `echo run >> "`+runs+`"; `+refused)
	if err := os.Remove(runs); err != nil {
		t.Fatal(err)
	}
	if status, body, _ := s.get(t, clipPath); status != 502 {
		t.Errorf("refused twice: %d %q", status, body)
	}
	if b, _ := os.ReadFile(runs); string(b) != "run\nrun\n" {
		t.Errorf("runs: %q", b)
	}
}

// TestSignedIn: while YouTube refuses the address, a person's search is
// answered through the account, and nothing else is.
func TestSignedIn(t *testing.T) {
	s := newStand(t, `exit 1`)
	asked := 0
	account := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Path != "/candidates" || r.URL.Query().Get("q") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"candidates":[{"channel":"Doomer","duration":265.0,"title":"Кино - Группа крови (slowed)","video_id":"9PyUVaNxKB8"},{"channel":"x","duration":null,"title":"bad","video_id":"--exec"}]}`)
	}))
	defer account.Close()
	s.catalogs.web = s.youtube.music
	s.status["search"] = http.StatusForbidden
	if status, _, _ := s.get(t, "/uploads?q=kino"); status != 503 {
		t.Errorf("without an account: %d", status)
	}
	s.catalogs.account = account.URL
	status, body, _ := s.get(t, "/uploads?q=kino")
	if status != 200 || !strings.Contains(body, `"9PyUVaNxKB8"`) || strings.Contains(body, "exec") || !strings.Contains(body, `"seconds":265`) {
		t.Errorf("%d %s", status, body)
	}
	if status, _, _ := s.get(t, "/videos?q=kino"); status != 503 || asked != 1 {
		t.Errorf("the clips asked the account: %d, asked %d times", status, asked)
	}
}

// TestCooldown: after a refusal YouTube is not asked again for a while,
// longer after each one, and a success ends it.
func TestCooldown(t *testing.T) {
	s := newStand(t, `echo ok > "$OUT"`)
	s.status["search"] = http.StatusTooManyRequests
	if status, _, h := s.get(t, "/videos?q=kino"); status != 503 || h.Get("Retry-After") != "60" {
		t.Fatalf("%d, Retry-After %s", status, h.Get("Retry-After"))
	}
	if status, _, _ := s.get(t, clipPath); status != 503 {
		t.Errorf("a video in the cooldown: %d", status)
	}
	if s.asked != 1 {
		t.Errorf("YouTube asked %d times", s.asked)
	}
	s.now = s.now.Add(61 * time.Second)
	if _, _, h := s.get(t, "/videos?q=kino"); h.Get("Retry-After") != "120" {
		t.Errorf("the second cooldown: %s", h.Get("Retry-After"))
	}
	s.now = s.now.Add(121 * time.Second)
	s.status["search"] = http.StatusForbidden
	if status, _, h := s.get(t, "/videos?q=kino"); status != 503 || h.Get("Retry-After") != "240" {
		t.Errorf("refused with 403: %d, Retry-After %s", status, h.Get("Retry-After"))
	}
	s.now = s.now.Add(241 * time.Second)
	s.status["search"] = 0
	status, body, _ := s.get(t, "/videos?q=kino")
	if status != 200 || !strings.Contains(body, `"official":true`) || s.agent != userAgent {
		t.Errorf("%d %s as %q", status, body, s.agent)
	}
	s.status["search"] = http.StatusTooManyRequests
	if _, _, h := s.get(t, "/videos?q=kino"); h.Get("Retry-After") != "60" {
		t.Errorf("after a success: %s", h.Get("Retry-After"))
	}
}

func TestPreview(t *testing.T) {
	s := newStand(t, "")
	s.status["maxresdefault.jpg"] = http.StatusNotFound
	if status, body, h := s.get(t, "/videos/6MagMrsw3O4/preview.jpg"); status != 200 || body != "picture sddefault.jpg" || h.Get("Content-Type") != "image/jpeg" {
		t.Errorf("%d %q", status, body)
	}
	s.status["sddefault.jpg"], s.status["hqdefault.jpg"] = http.StatusNotFound, http.StatusNotFound
	if status, _, _ := s.get(t, "/videos/6MagMrsw3O4/preview.jpg"); status != 404 {
		t.Errorf("without a picture: %d", status)
	}
}

// TestCallerGone: a download ends, its helpers too, with the request it is
// for, and gives its place to the next; past the places a request is refused.
func TestCallerGone(t *testing.T) {
	s := newStand(t, `sleep 60 & wait`)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.url+clipPath, nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()
	for deadline := time.Now().Add(5 * time.Second); len(s.slots) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the download never began")
		}
	}
	if status, body, _ := s.get(t, clipPath); status != 503 || !strings.Contains(body, "busy") {
		t.Errorf("past the places: %d %s", status, body)
	}
	start := time.Now()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	s.wait()
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("the download lived %v after its caller", d)
	}
	if left, _ := os.ReadDir(s.cfg.work); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

// TestKilled: what a killed process left goes at the next start, the cache of
// yt-dlp stays.
func TestKilled(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{workPrefix + "123", "cache"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := newService(config{work: dir, parallel: 1}); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 || left[0].Name() != "cache" {
		t.Errorf("%v, %v", left, err)
	}
	if _, err := newService(config{work: filepath.Join(dir, "none"), parallel: 1}); err == nil {
		t.Error("starts without its work directory")
	}
}

func TestConfig(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if c, err := configFromEnv(get); err != nil || c.listen != defaultListen || c.work != "/work" || c.parallel != 2 || c.maxBytes != 512<<20 {
		t.Errorf("%+v, %v", c, err)
	}
	for k, v := range map[string]string{"CLIPS_PARALLEL": "0", "CLIPS_MAX_BYTES": "many"} {
		env = map[string]string{k: v}
		if _, err := configFromEnv(get); err == nil {
			t.Errorf("%s=%s is taken", k, v)
		}
	}
}
