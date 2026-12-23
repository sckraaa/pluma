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

// Package musictest checks the home deployment of the music section (task
// 133, docs/ops/music.md): host.sh, the slice, the compose file and the
// alert rules here; the volume itself and promtool in
// host_integration_test.go.
package musictest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	root       = "../../../.."
	hostScript = "../host.sh"
	rulesFile  = "../../prometheus/server/rules/music.yml"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// install runs a dry run of host.sh install and returns its directory and
// the commands it would run.
func install(t *testing.T, dir string) (string, error) {
	t.Helper()
	out, err := exec.Command("bash", hostScript, "--dry-run", dir, "install").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, out)
	}
	return read(t, filepath.Join(dir, "commands")), nil
}

// TestInstall: what install writes and would run, by a dry run: the file of
// the volume takes its size at once and gets its name when it is whole, the
// directories under the mount point are closed before the volume is mounted,
// and Docker wants the volume without requiring it.
func TestInstall(t *testing.T) {
	dir := t.TempDir()
	commands, err := install(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for _, want := range []string{
		"fallocate -l 40G /var/lib/pluma-music/volume.img.new",
		"mkfs.ext4 -q -m 0 -E nodiscard -L pluma-music /var/lib/pluma-music/volume.img.new",
		"mv /var/lib/pluma-music/volume.img.new /var/lib/pluma-music/volume.img",
		"chattr +i /srv/pluma-music/files",
		"chattr +i /srv/pluma-music",
		"systemctl daemon-reload",
		`systemctl enable --now srv-pluma\\x2dmusic.mount`,
		"mkdir -p /srv/pluma-music/clips",
		"chown 65532:65532 /srv/pluma-music/clips",
		"systemctl restart pluma-music-rules.service pluma-music-stat.timer",
	} {
		i := strings.LastIndex(commands, want+"\n")
		if i < 0 {
			t.Fatalf("no %q in:\n%s", want, commands)
		}
		if i < at {
			t.Errorf("%q comes too early in:\n%s", want, commands)
		}
		at = i
	}
	units := filepath.Join(dir, "etc/systemd/system")
	mount := read(t, filepath.Join(units, `srv-pluma\x2dmusic.mount`))
	for _, want := range []string{"What=/var/lib/pluma-music/volume.img\n", "Where=/srv/pluma-music\n", "Options=loop,"} {
		if !strings.Contains(mount, want) {
			t.Errorf("the mount unit has no %q:\n%s", want, mount)
		}
	}
	dropin := read(t, filepath.Join(units, "docker.service.d/20-pluma-music.conf"))
	if !strings.Contains(dropin, `After=srv-pluma\x2dmusic.mount`) || strings.Contains(dropin, "Requires") {
		t.Errorf("Docker must start after the volume and without it as well:\n%s", dropin)
	}
	if got := read(t, filepath.Join(units, "music.slice")); got != read(t, "../../systemd/music.slice") {
		t.Error("the slice is not the one of the repository")
	}

	// The settings of the first install are kept by the next.
	env := filepath.Join(dir, "etc/pluma-music.env")
	if err := os.WriteFile(env, []byte("SIZE_GIB=50\nTUNNEL_MBIT=fast\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := install(t, dir); err == nil || !strings.Contains(err.Error(), "TUNNEL_MBIT=fast") {
		t.Errorf("a wrong setting is taken: %v", err)
	}
	if err := os.WriteFile(env, []byte("SIZE_GIB=50\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if commands, err = install(t, dir); err != nil || !strings.Contains(commands, "fallocate -l 50G") {
		t.Errorf("another size: %v\n%s", err, commands)
	}
	// A volume of another size is not touched.
	image := filepath.Join(dir, "var/lib/pluma-music/volume.img")
	if err := os.MkdirAll(filepath.Dir(image), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(image, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(image, 40<<30); err != nil {
		t.Fatal(err)
	}
	if _, err := install(t, dir); err == nil || !strings.Contains(err.Error(), "has 40 GiB, not 50") {
		t.Errorf("a volume of another size: %v", err)
	}
}

type composeFile struct {
	Services map[string]struct {
		Image    string   `yaml:"image"`
		MemLimit string   `yaml:"mem_limit"`
		Ports    []string `yaml:"ports"`
		Volumes  []string `yaml:"volumes"`
		Networks any      `yaml:"networks"`
	} `yaml:"services"`
	Networks map[string]struct {
		IPAM struct {
			Config []struct {
				Subnet string `yaml:"subnet"`
			} `yaml:"config"`
		} `yaml:"ipam"`
	} `yaml:"networks"`
}

func music(t *testing.T) composeFile {
	t.Helper()
	var c composeFile
	if err := yaml.Unmarshal([]byte(read(t, filepath.Join(root, "docker-compose.music.yaml"))), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestSliceHoldsTheContainers: the slice has room for the limits of all the
// containers in it, so that a container is stopped by its own limit and
// never by a neighbour's need, and for little more.
func TestSliceHoldsTheContainers(t *testing.T) {
	limit := regexp.MustCompile(`:-(\d+)m\}`)
	sum := 0
	for name, s := range music(t).Services {
		if s.Image == "" {
			continue // dfs, of another file
		}
		m := limit.FindStringSubmatch(s.MemLimit)
		if m == nil {
			t.Fatalf("%s: mem_limit %q", name, s.MemLimit)
		}
		n, _ := strconv.Atoi(m[1])
		sum += n
	}
	m := regexp.MustCompile(`(?m)^MemoryMax=(\d+)M$`).FindStringSubmatch(read(t, "../../systemd/music.slice"))
	if m == nil {
		t.Fatal("music.slice has no MemoryMax")
	}
	if size, _ := strconv.Atoi(m[1]); size < sum || size > sum+256 {
		t.Errorf("the slice has %d MiB for containers of %d MiB", size, sum)
	}
}

// TestSameNames: host.sh, the compose file and .env.example speak of the
// same directories and the same network, and everything the music writes is
// on the volume.
func TestSameNames(t *testing.T) {
	script, example := read(t, hostScript), read(t, filepath.Join(root, ".env.example"))
	c := music(t)
	subnet := regexp.MustCompile(`(?m)^SUBNET=(\S+)$`).FindStringSubmatch(script)
	if subnet == nil || len(c.Networks["music_net"].IPAM.Config) != 1 || c.Networks["music_net"].IPAM.Config[0].Subnet != "${MUSIC_SUBNET:-"+subnet[1]+"}" {
		t.Errorf("the network of host.sh %v, of the compose file %+v", subnet, c.Networks["music_net"])
	}
	if !strings.Contains(example, "#MUSIC_SUBNET="+subnet[1]+"\n") {
		t.Errorf(".env.example has another MUSIC_SUBNET than %s", subnet[1])
	}
	dirs := regexp.MustCompile(`(?m)^DIRS=\((.*)\)$`).FindStringSubmatch(script)
	if dirs == nil {
		t.Fatal("no DIRS in host.sh")
	}
	want := map[string]bool{}
	for _, d := range strings.Fields(dirs[1]) {
		want["/srv/pluma-music/"+d] = true
	}
	source := regexp.MustCompile(`^\$\{(MUSIC_[A-Z_]+):-[a-z_]+\}:/`)
	for name, s := range c.Services {
		for _, v := range s.Volumes {
			if strings.HasSuffix(v, ":/etc/yt-dlp:ro") {
				continue // TestAccount
			}
			m := source.FindStringSubmatch(v)
			if m == nil {
				t.Errorf("%s: the volume %q cannot be put on the volume of the music", name, v)
				continue
			}
			line := regexp.MustCompile(`(?m)^#` + m[1] + `=(\S+)$`).FindStringSubmatch(example)
			if line == nil || !want[line[1]] {
				t.Errorf("%s: %s in .env.example is %v, want one of %v", name, m[1], line, want)
			}
		}
	}
}

// TestNothingPublished: no container of the music has a port on the host,
// and only the music service is on the network of the messenger.
func TestNothingPublished(t *testing.T) {
	for name, s := range music(t).Services {
		if len(s.Ports) != 0 {
			t.Errorf("%s publishes %v", name, s.Ports)
		}
		if s.Image != "" && name != "music" && strings.Contains(fmt.Sprint(s.Networks), "teamgram_net") {
			t.Errorf("%s is on the network of the messenger", name)
		}
	}
}

// TestAlertRules: the rules are well formed, lead to the document, and name
// only metrics that host.sh writes or the music service has.
func TestAlertRules(t *testing.T) {
	var f struct {
		Groups []struct {
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Expr        string            `yaml:"expr"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	if err := yaml.Unmarshal([]byte(read(t, rulesFile)), &f); err != nil {
		t.Fatal(err)
	}
	script := read(t, hostScript)
	var code strings.Builder
	err := filepath.WalkDir(filepath.Join(root, "app/service/music/internal"), func(path string, _ os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			code.WriteString(read(t, path))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := read(t, filepath.Join(root, "docs/ops/music.md"))
	section := regexp.MustCompile(`docs/ops/music\.md, «([^»]+)»`)
	metric := regexp.MustCompile(`\b(pluma_)?(music|tunnel)_[a-z_]+`)
	seen := map[string]bool{}
	for _, g := range f.Groups {
		for _, r := range g.Rules {
			if r.Alert == "" || seen[r.Alert] {
				t.Errorf("an alert without a name or twice: %q", r.Alert)
			}
			seen[r.Alert] = true
			if r.Labels["severity"] != "warning" {
				t.Errorf("%s: severity %q; the messenger does not depend on the music", r.Alert, r.Labels["severity"])
			}
			m := section.FindStringSubmatch(r.Annotations["description"])
			if r.Annotations["summary"] == "" || m == nil || !regexp.MustCompile(`(?m)^##+ `+regexp.QuoteMeta(m[1])).MatchString(doc) {
				t.Errorf("%s: want a summary and a description that names a section of docs/ops/music.md, got %v", r.Alert, m)
			}
			if !strings.Contains(doc, "`"+r.Alert+"`") {
				t.Errorf("docs/ops/music.md does not say what to do at %s", r.Alert)
			}
			for _, name := range metric.FindAllString(r.Expr, -1) {
				if strings.HasPrefix(name, "pluma_") {
					if !strings.Contains(script, `echo "`+name) {
						t.Errorf("%s: host.sh does not write %s", r.Alert, name)
					}
					continue
				}
				// clip_ is a prefix of the metrics of one of the two caches
				// (renditions/metrics.go).
				short := strings.TrimPrefix(name, "music_")
				if !strings.Contains(code.String(), `"`+short+`"`) && !strings.Contains(code.String(), `"`+strings.TrimPrefix(short, "clip_")+`"`) {
					t.Errorf("%s: the music service has no %s", r.Alert, name)
				}
			}
		}
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	tests := read(t, "testdata/music.test.yml")
	for _, n := range names {
		if !strings.Contains(tests, "alertname: "+n+"\n") {
			t.Errorf("no test in testdata/music.test.yml has %s fire", n)
		}
	}
}

// TestCompose: Docker itself takes the files of the services as the home
// server gives them, with music and without it: without its variables
// nothing of the rest asks for them.
func TestCompose(t *testing.T) {
	if err := exec.Command("docker", "compose", "version").Run(); err != nil {
		t.Skipf("no docker compose: %v", err)
	}
	env := filepath.Join(t.TempDir(), "env")
	required := regexp.MustCompile(`\$\{([A-Z0-9_]+):\?`)
	infra := []string{"docker-compose-env.yaml", "docker-compose.public-ip.yaml"}
	services := []string{"docker-compose.yaml", "docker-compose.public-ip.yaml"}
	config := func(vars []string, files ...string) (string, error) {
		t.Helper()
		var b strings.Builder
		for _, f := range files {
			for _, m := range required.FindAllStringSubmatch(read(t, filepath.Join(root, f)), -1) {
				switch {
				case strings.HasPrefix(m[1], "MUSIC_"):
				case strings.HasSuffix(m[1], "IPV4"):
					fmt.Fprintf(&b, "%s=192.0.2.1\n", m[1])
				default:
					fmt.Fprintf(&b, "%s=x\n", m[1])
				}
			}
		}
		for _, v := range vars {
			b.WriteString(v + "\n")
		}
		if err := os.WriteFile(env, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		args := []string{"compose", "--project-name", "pluma", "--project-directory", root, "--env-file", env}
		for _, f := range files {
			args = append(args, "-f", filepath.Join(root, f))
		}
		cmd := exec.Command("docker", append(args, "config")...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("%w: %s", err, stderr.String())
		}
		return string(out), nil
	}

	for _, files := range [][]string{infra, services} {
		out, err := config(nil, files...)
		if err != nil {
			t.Errorf("without music: %v", err)
		}
		if strings.Contains(out, "music.slice") || strings.Contains(out, "music-engine:8080") {
			t.Errorf("%v has a part of the music without it", files)
		}
	}
	withMusic := append(services[:len(services):len(services)], "docker-compose.music.yaml")
	if _, err := config(nil, withMusic...); err == nil || !strings.Contains(err.Error(), "MUSIC_ENGINE_PASSWORD") {
		t.Errorf("music without its password: %v", err)
	}
	home := []string{
		"MUSIC_ENGINE_PASSWORD=0123456789abcdef", "MUSIC_CGROUP_PARENT=music.slice", "PLUMA_CGROUP_PARENT=pluma.slice",
		"MUSIC_FILES=/srv/pluma-music/files", "MUSIC_ENGINE_DATA=/srv/pluma-music/engine",
		"MUSIC_YTDLP_DATA=/srv/pluma-music/ytdlp", "MUSIC_CLIPS_WORK=/srv/pluma-music/clips",
	}
	out, err := config(home, withMusic...)
	if err != nil {
		t.Fatal(err)
	}
	var resolved struct {
		Services map[string]struct {
			CgroupParent string `yaml:"cgroup_parent"`
			Volumes      []struct {
				Type, Source, Target string
				ReadOnly             bool `yaml:"read_only"`
			} `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(out), &resolved); err != nil {
		t.Fatal(err)
	}
	for name, s := range resolved.Services {
		slice := "pluma.slice"
		if strings.HasPrefix(name, "music") {
			slice = "music.slice"
			for _, v := range s.Volumes {
				if v.ReadOnly {
					continue
				}
				if v.Type != "bind" || !strings.HasPrefix(v.Source, "/srv/pluma-music/") {
					t.Errorf("%s writes %s off the volume, to %s", name, v.Target, v.Source)
				}
			}
		}
		if s.CgroupParent != slice {
			t.Errorf("%s is in %q, want %s", name, s.CgroupParent, slice)
		}
	}
	found := false
	for _, v := range resolved.Services["dfs"].Volumes {
		found = found || v.Source == "/srv/pluma-music/files" && v.ReadOnly
	}
	if !found {
		t.Errorf("dfs does not read the audio files: %+v", resolved.Services["dfs"].Volumes)
	}
	out, err = config(home, infra...)
	if err != nil || !strings.Contains(out, "source: /srv/pluma-music/engine\n") {
		t.Errorf("the backups do not get the engine's data: %v", err)
	}
}
