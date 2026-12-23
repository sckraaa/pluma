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

package musictest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const accountScript = "teamgramd/deploy/music/account.sh"

// TestAccount: account.sh makes the profile yt-dlp reads of the cookies of
// YouTube alone, for the owner's eyes only, says nothing of them, and leaves
// what is there when nobody is signed in; the compose file gives the
// directory to the helper read-only.
func TestAccount(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	dir := filepath.Join(t.TempDir(), "youtube")
	run := func(cookies string) (string, error) {
		cmd := exec.Command("sh", filepath.Join(root, accountScript), dir)
		cmd.Stdin = strings.NewReader(cookies)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	head := "# Netscape HTTP Cookie File\n"
	out, err := run(head +
		"#HttpOnly_.youtube.com\tTRUE\t/\tTRUE\t1900000000\tLOGIN_INFO\tthe-sign-in\n" +
		".youtube.com\tTRUE\t/\tFALSE\t0\tPREF\tthe-pref\n" +
		".notyoutube.com\tTRUE\t/\tTRUE\t1900000000\tSID\tof-another\n")
	if err != nil || out != "2 cookies\n" {
		t.Fatalf("account.sh: %v: %q", err, out)
	}
	query := func() string {
		out, err := exec.Command("python3", "-c", `import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
print(db.execute("PRAGMA user_version").fetchone(), db.execute("SELECT host, name, value, path, expiry, isSecure FROM moz_cookies").fetchall())`,
			filepath.Join(dir, "cookies.sqlite")).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	want := "(15,) [('.youtube.com', 'LOGIN_INFO', 'the-sign-in', '/', 1900000000, 1), ('.youtube.com', 'PREF', 'the-pref', '/', None, 0)]"
	if got := query(); got != want {
		t.Errorf("the profile is %s, want %s", got, want)
	}
	for _, name := range []string{"", "cookies.sqlite", "config"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%q is open to others: %v", name, info.Mode())
		}
	}
	if out, err := run(head + ".youtube.com\tTRUE\t/\tFALSE\t0\tPREF\tthe-pref\n"); err == nil {
		t.Errorf("cookies without a sign-in are taken: %q", out)
	}
	if got := query(); got != want {
		t.Errorf("after a refusal the profile is %s", got)
	}
	mount := ""
	for _, v := range music(t).Services["music-ytdlp"].Volumes {
		if strings.Contains(v, "MUSIC_YTDLP_ACCOUNT") {
			mount = v
		}
	}
	if mount != "${MUSIC_YTDLP_ACCOUNT:-./teamgramd/deploy/music/no-account}:/etc/yt-dlp:ro" {
		t.Errorf("the helper gets the account as %q", mount)
	}
	if got := read(t, filepath.Join(dir, "config")); got != "--cookies-from-browser firefox:/etc/yt-dlp\n" {
		t.Errorf("the configuration is %q", got)
	}
}
