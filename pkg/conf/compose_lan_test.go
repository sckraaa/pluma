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

package conf

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestComposeLANPort: the entry for the server's own network (task 173,
// docker-compose.lan.yaml) gives its clients the public address of that
// network, so it is published on the required local address alone.
func TestComposeLANPort(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot, "docker-compose.lan.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var overlay struct {
		Services map[string]struct {
			Ports []string `yaml:"ports"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &overlay); err != nil {
		t.Fatal(err)
	}
	local := regexp.MustCompile(`^\$\{PLUMA_LAN_IPV4:\?[^}]+\}:11446:11446$`)
	for name, s := range overlay.Services {
		if name != "lan" && len(s.Ports) > 0 {
			t.Errorf("%s publishes %v", name, s.Ports)
		}
	}
	if p := overlay.Services["lan"].Ports; len(p) != 1 || !local.MatchString(p[0]) {
		t.Errorf("lan publishes %v, want 11446 of the required PLUMA_LAN_IPV4 alone", p)
	}
}
