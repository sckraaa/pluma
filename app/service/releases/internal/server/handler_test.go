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

package server

import (
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/teamgram/teamgram-server/pkg/appreleases"
)

// TestCanNotSkip: an upload is mandatory with can_not_skip=1 on Android
// and iOS only; a value other than 1, 0 or none is refused, not taken for
// optional.
func TestCanNotSkip(t *testing.T) {
	for _, c := range []struct {
		platform, value string
		want, ok        bool
	}{
		{appreleases.Android, "1", true, true},
		{appreleases.IOS, "1", true, true},
		{appreleases.Android, "", false, true},
		{appreleases.IOS, "0", false, true},
		{appreleases.MacOS, "0", false, true},
		{appreleases.Linux, "", false, true},
		{appreleases.MacOS, "1", false, false},
		{appreleases.Windows, "1", false, false},
		{appreleases.Android, "true", false, false},
		{appreleases.IOS, "yes", false, false},
		{appreleases.Android, "2", false, false},
	} {
		got, err := canNotSkip(c.platform, c.value)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("canNotSkip(%q, %q) = %v, %v", c.platform, c.value, got, err)
		}
	}
}

// TestFilesBase: the latest link asked on the site's own name sends the
// browser to the CDN in front of /dl/ (task 115); asked on any other name
// (the mirror, the CDN, the Russian node's cache) it stays on that name,
// and so does every link without a CDN.
func TestFilesBase(t *testing.T) {
	h := &Handler{PublicURL: "https://pluma.example", FilesURL: "https://cdn.example"}
	for host, want := range map[string]string{
		"pluma.example":        "https://cdn.example",
		"Pluma.Example:443":    "https://cdn.example",
		"www.pluma.example":    "",
		"pluma.mirror.example": "",
		"cdn.example":          "",
		"origin.example":       "",
		"":                     "",
	} {
		r := httptest.NewRequest("GET", "/dl/linux/latest", nil)
		r.Host = host
		if got := h.filesBase(r); got != want {
			t.Errorf("%q: %q, want %q", host, got, want)
		}
	}
	h.FilesURL = ""
	r := httptest.NewRequest("GET", "/dl/linux/latest", nil)
	r.Host = "pluma.example"
	if got := h.filesBase(r); got != "" {
		t.Errorf("no CDN: %q", got)
	}
}

func TestCheckFilesURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "",
		" https://Gk8.GcoreCDN.com/ ": "https://gk8.gcorecdn.com",
		"https://cdn.example:8443":    "https://cdn.example:8443",
	} {
		if got, err := checkFilesURL(in); err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"http://cdn.example", "https://cdn.example/dl", "https://cdn.example?x=1", "cdn.example", "https://"} {
		if got, err := checkFilesURL(in); err == nil {
			t.Errorf("%q taken as %q", in, got)
		}
	}
}

// macosAppcast is a Sparkle feed of one release of the macOS app as its CI
// makes it (task 122), before the signature trailer.
func macosAppcast(site, version string, build int32, archiveSize int) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">
  <channel>
    <title>Pluma</title>
    <item>
      <title>` + version + `</title>
      <sparkle:version>283641.` + strconv.Itoa(int(build)) + `</sparkle:version>
      <sparkle:shortVersionString>13.4.0</sparkle:shortVersionString>
      <sparkle:minimumSystemVersion>10.13</sparkle:minimumSystemVersion>
      <enclosure url="` + site + `/dl/macos/` + version + `/Pluma-` + version + `.zip" length="` + strconv.Itoa(archiveSize) + `" type="application/octet-stream" sparkle:edSignature="` + base64.StdEncoding.EncodeToString(make([]byte, 64)) + `"/>
    </item>
  </channel>
</rss>
`
}

// signFeed appends the trailer sign_update writes to a feed, with a
// signature of zeros: the service does not check it.
func signFeed(feed string) string {
	return feed + "<!-- sparkle-signatures:\nedSignature: " + base64.StdEncoding.EncodeToString(make([]byte, 64)) +
		"\nlength: " + strconv.Itoa(len(feed)) + "\n-->\n"
}

// TestCheckMacOSFiles: a release of the native macOS app is the DMG, the
// archive its feed links and the feed; its version ends with its build.
// Pluma Desktop's form, a package of tdesktop's updater, is refused.
func TestCheckMacOSFiles(t *testing.T) {
	const version = "13.4.0.00012"
	files := func(fs ...appreleases.File) *appreleases.Release {
		return &appreleases.Release{Platform: appreleases.MacOS, Version: version, Build: 12, Files: fs}
	}
	dmg := appreleases.File{Name: "Pluma-" + version + ".dmg", Kind: appreleases.KindInstaller}
	zip := appreleases.File{Name: "Pluma-" + version + ".zip", Kind: appreleases.KindUpdate}
	feed := appreleases.File{Name: "versions.xml", Kind: appreleases.KindFeed}
	if err := checkFiles(files(feed, dmg, zip)); err != nil {
		t.Fatalf("a release: %v", err)
	}
	universal := dmg
	universal.Arch = "universal"
	if err := checkFiles(files(universal, zip, feed)); err != nil {
		t.Errorf("a universal DMG: %v", err)
	}
	universalZip := zip
	universalZip.Arch = "universal"
	if err := checkFiles(files(universal, universalZip, feed)); err != nil {
		t.Errorf("a universal DMG and archive, as the app's CI uploads them: %v", err)
	}
	other := zip
	other.Name = "Pluma.zip"
	archArchive := zip
	archArchive.Arch = "arm64"
	notDMG := dmg
	notDMG.Name = "Pluma-" + version + ".zip"
	feedName := feed
	feedName.Name = "appcast.xml"
	for name, rel := range map[string]*appreleases.Release{
		"no feed":                    files(dmg, zip),
		"no archive":                 files(dmg, feed),
		"no installer":               files(zip, feed),
		"an archive of another name": files(dmg, other, feed),
		"an archive of a processor":  files(dmg, archArchive, feed),
		"an installer not a DMG":     files(notDMG, feed, zip),
		"a feed of another name":     files(dmg, zip, feedName),
		"Desktop's package":          files(dmg, zip, feed, appreleases.File{Name: "tmacupd12", Kind: appreleases.KindUpdate, Arch: "universal"}),
		"Desktop's release": {Platform: appreleases.MacOS, Version: "7.0.9.00012", Build: 12,
			Files: []appreleases.File{{Name: "Pluma.dmg", Kind: appreleases.KindInstaller, Arch: "universal"}, {Name: "tmacupd12", Kind: appreleases.KindUpdate, Arch: "universal"}}},
		"a version of another build": {Platform: appreleases.MacOS, Version: version, Build: 13, Files: []appreleases.File{dmg, zip, feed}},
	} {
		if err := checkFiles(rel); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if err := checkFiles(&appreleases.Release{Platform: appreleases.Linux, Version: "7.0.9.00012", Build: 12,
		Files: []appreleases.File{{Name: "Pluma.tar.xz", Kind: appreleases.KindInstaller}, feed}}); err == nil {
		t.Error("a feed of linux: taken")
	}
}

// TestCheckFeed: the feed of a macOS release must be signed in the form the
// app reads and offer the release's own archive: its address, size and
// build.
func TestCheckFeed(t *testing.T) {
	const version, build, size = "13.4.0.00012", int32(12), 1234
	good := macosAppcast("https://pluma.example", version, build, size)
	check := func(feed string) error {
		work := t.TempDir()
		if err := os.WriteFile(filepath.Join(work, "versions.xml"), []byte(feed), 0o600); err != nil {
			t.Fatal(err)
		}
		return checkFeed(&appreleases.Release{Platform: appreleases.MacOS, Version: version, Build: build, Files: []appreleases.File{
			{Name: "Pluma-" + version + ".dmg", Kind: appreleases.KindInstaller, Size: 99},
			{Name: "Pluma-" + version + ".zip", Kind: appreleases.KindUpdate, Size: size},
			{Name: "versions.xml", Kind: appreleases.KindFeed, Size: int64(len(feed))},
		}}, work)
	}
	if err := check(signFeed(good)); err != nil {
		t.Fatalf("a feed: %v", err)
	}
	// Sparkle's older form: the versions as attributes of the enclosure.
	attrs := strings.Replace(strings.Replace(good, "<sparkle:version>283641.12</sparkle:version>", "", 1),
		`<enclosure `, `<enclosure sparkle:version="283641.12" `, 1)
	if err := check(signFeed(attrs)); err != nil {
		t.Errorf("versions in the enclosure: %v", err)
	}
	replace := func(old, new string) string {
		if !strings.Contains(good, old) {
			t.Fatalf("the feed has no %q", old)
		}
		return signFeed(strings.Replace(good, old, new, 1))
	}
	for name, feed := range map[string]string{
		"not signed":                  good,
		"a trailer of another length": good + "<!-- sparkle-signatures:\nedSignature: AAAA\nlength: 5\n-->\n",
		"a trailer cut":               strings.TrimSuffix(signFeed(good), "-->\n"),
		"not XML":                     signFeed("Pluma"),
		"two items":                   replace("</item>", "</item><item><enclosure url=\"https://pluma.example/dl/macos/"+version+"/Pluma-"+version+".zip\" length=\"1234\"/></item>"),
		"no item":                     signFeed(strings.Replace(strings.Replace(good, "<item>", "<other>", 1), "</item>", "</other>", 1)),
		"another archive":             replace("/Pluma-"+version+".zip", "/Pluma.zip"),
		"another version's archive":   replace("/dl/macos/"+version+"/", "/dl/macos/13.4.0.00011/"),
		"over http":                   replace("https://pluma.example", "http://pluma.example"),
		"another size":                replace(`length="1234"`, `length="1235"`),
		"no signature":                replace("sparkle:edSignature=", "sparkle:other="),
		"another build":               replace("<sparkle:version>283641.12<", "<sparkle:version>283641.11<"),
		"no version":                  replace("<sparkle:version>283641.12</sparkle:version>", ""),
	} {
		if err := check(feed); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if err := check(signFeed(good + strings.Repeat(" ", maxFeed))); err == nil {
		t.Error("a feed over the limit: taken")
	}
}
