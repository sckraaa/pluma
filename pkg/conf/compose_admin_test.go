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
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// The panel runs on the host's network, where the names of the compose
// network do not resolve, while the etcd client moves to the address etcd
// advertises (go-zero syncs the endpoints every minute): that name must lead
// to the loopback port etcd is published on.
func TestAdminPanelResolvesEtcd(t *testing.T) {
	type service struct {
		NetworkMode string            `yaml:"network_mode"`
		ExtraHosts  []string          `yaml:"extra_hosts"`
		Environment map[string]string `yaml:"environment"`
		Ports       []string          `yaml:"ports"`
	}
	load := func(file, name string) service {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(repoRoot, file))
		if err != nil {
			t.Fatal(err)
		}
		var compose struct {
			Services map[string]yaml.Node `yaml:"services"`
		}
		if err := yaml.Unmarshal(data, &compose); err != nil {
			t.Fatal(err)
		}
		node, ok := compose.Services[name]
		if !ok {
			t.Fatalf("%s: no service %s", file, name)
		}
		var s service
		if err := node.Decode(&s); err != nil {
			t.Fatalf("%s: %s: %v", file, name, err)
		}
		return s
	}
	etcd := load("docker-compose-env.yaml", "etcd")
	u, err := url.Parse(etcd.Environment["ETCD_ADVERTISE_CLIENT_URLS"])
	if err != nil || u.Hostname() == "" {
		t.Fatalf("etcd advertises %q: %v", etcd.Environment["ETCD_ADVERTISE_CLIENT_URLS"], err)
	}
	if published := "127.0.0.1:" + u.Port() + ":" + u.Port(); !slices.Contains(etcd.Ports, published) {
		t.Fatalf("etcd publishes %v, not the advertised port on the loopback address (%s)", etcd.Ports, published)
	}
	panel := load("docker-compose.admin.yaml", "admin")
	if panel.NetworkMode != "host" {
		t.Fatalf("the panel's network is %q", panel.NetworkMode)
	}
	if want := u.Hostname() + ":127.0.0.1"; !slices.Contains(panel.ExtraHosts, want) {
		t.Errorf("the panel's extra_hosts %v lack %q", panel.ExtraHosts, want)
	}
}
