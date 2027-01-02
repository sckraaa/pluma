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

// Package homenet tells the clients in the network of the server itself, which
// reach it on its local address (task 173, docs/ops/lan-path.md), by the
// public address the provider gives that network: theirs is the same one. The
// address changes when the provider likes, so the service home-address of
// docker-compose.lan.yaml keeps it in a file.
package homenet

import (
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// maxAge is how old the file may be: home-address writes it every five
	// minutes, and after a change of the address the old one is somebody
	// else's.
	maxAge = 30 * time.Minute
	// readEvery is how often the file is read at most.
	readEvery = 30 * time.Second
)

// Network is the server's own network. A nil one has nobody in it. It is
// safe for concurrent use.
type Network struct {
	file string
	now  func() time.Time

	mu   sync.Mutex
	read time.Time
	addr netip.Addr // not valid: not known
}

// New is the network whose public address file holds; nil without a file.
func New(file string) *Network {
	if file == "" {
		return nil
	}
	return &Network{file: file, now: time.Now}
}

// Has is whether a client of addr, an IP address, is in the network.
func (n *Network) Has(addr string) bool {
	if n == nil {
		return false
	}
	a, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	home := n.address()
	return home.IsValid() && a.Unmap() == home
}

// address is the address of the file, not valid when there is none, or none
// that is new enough.
func (n *Network) address() netip.Addr {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := n.now()
	if !n.read.IsZero() && now.Sub(n.read) < readEvery {
		return n.addr
	}
	n.read, n.addr = now, netip.Addr{}
	info, err := os.Stat(n.file)
	if err != nil || now.Sub(info.ModTime()) > maxAge {
		return n.addr
	}
	data, err := os.ReadFile(n.file)
	if err != nil {
		return n.addr
	}
	// A private address is no address of a provider: all of a network behind
	// another one would share it.
	if a, err := netip.ParseAddr(strings.TrimSpace(string(data))); err == nil && a.IsGlobalUnicast() && !a.IsPrivate() {
		n.addr = a.Unmap()
	}
	return n.addr
}
