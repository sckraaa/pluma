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

//go:build integration

package musictest

import (
	"os"
	"regexp"
	"testing"

	"github.com/teamgram/teamgram-server/pkg/testinfra"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
)

// TestAlertRulesFire runs promtool on the alert rules.
func TestAlertRulesFire(t *testing.T) {
	out, err := testinfra.TestAlertRules(t.Context(), rulesFile, "testdata/music.test.yml")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("promtool: %s", out)
}

// TestVolume makes a volume of 1 GiB with host.sh in a container of the
// system of the home server and does to it what the music could
// (testdata/volume.sh): what is written there stops at its size, and with
// the volume away nothing can be written in its place.
func TestVolume(t *testing.T) {
	image := regexp.MustCompile(`ubuntu:\S+@sha256:[0-9a-f]{64}`).FindString(read(t, "../clips.Dockerfile"))
	if image == "" {
		t.Fatal("no image of Ubuntu in clips.Dockerfile")
	}
	var files []testcontainers.ContainerFile
	for from, to := range map[string]string{
		hostScript:                  "/repo/deploy/music/host.sh",
		"../../systemd/music.slice": "/repo/deploy/systemd/music.slice",
		"testdata/volume.sh":        "/volume.sh",
	} {
		f, err := os.Open(from)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		files = append(files, testcontainers.ContainerFile{Reader: f, ContainerFilePath: to, FileMode: 0o755})
	}
	out, err := testinfra.RunToEnd(t.Context(), image,
		testcontainers.WithFiles(files...),
		testcontainers.WithCmd("bash", "/volume.sh"),
		// Loop devices and mounts.
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) { h.Privileged = true }))
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out)
}
