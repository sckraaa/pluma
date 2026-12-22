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

package musicfiles

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const (
	// ReferenceTTL is how long a file_reference works. It is well below
	// the time a file handed out is kept (renditions.Protected of the music
	// service), so a reference in force names a file that is still there
	// unless the disk ran out.
	ReferenceTTL = 6 * time.Hour

	// referenceMagic starts every reference of this package; no other
	// document of the server has a file_reference.
	referenceMagic = "PLM1"
	referenceMAC   = 16
	referenceSize  = len(referenceMagic) + 8 + referenceMAC

	minKey = 32
)

// ErrReference is a file_reference that does not let this user read this
// document now: made for another one, expired, or not ours.
var ErrReference = errors.New("musicfiles: the file reference is not valid")

// Key signs the references, MUSIC_FILE_KEY. bff both makes and checks them.
type Key struct{ key []byte }

// NewKey returns the key of a secret of at least 32 characters; nil for an
// empty one, with which no file of the Music section is handed out.
func NewKey(secret string) (*Key, error) {
	if secret == "" {
		return nil, nil
	}
	if len(secret) < minKey {
		return nil, fmt.Errorf("musicfiles: the key has %d characters, want at least %d (openssl rand -hex 32)", len(secret), minKey)
	}
	return &Key{key: []byte(secret)}, nil
}

// Reference makes the file_reference by which user reads document until
// ReferenceTTL from now.
func (k *Key) Reference(user, document int64, now time.Time) []byte {
	expires := now.Add(ReferenceTTL).Unix()
	b := make([]byte, 0, referenceSize)
	b = append(b, referenceMagic...)
	b = binary.BigEndian.AppendUint64(b, uint64(expires))
	return append(b, k.mac(user, document, expires)...)
}

// Check reports whether ref lets user read document at now, by ErrReference
// if not.
func (k *Key) Check(ref []byte, user, document int64, now time.Time) error {
	if len(ref) != referenceSize || !IsReference(ref) {
		return ErrReference
	}
	expires := int64(binary.BigEndian.Uint64(ref[len(referenceMagic):]))
	if !hmac.Equal(ref[len(ref)-referenceMAC:], k.mac(user, document, expires)) || now.Unix() >= expires {
		return ErrReference
	}
	return nil
}

func (k *Key) mac(user, document, expires int64) []byte {
	h := hmac.New(sha256.New, k.key)
	h.Write([]byte("pluma music file reference"))
	var b [24]byte
	binary.BigEndian.PutUint64(b[0:], uint64(user))
	binary.BigEndian.PutUint64(b[8:], uint64(document))
	binary.BigEndian.PutUint64(b[16:], uint64(expires))
	h.Write(b[:])
	return h.Sum(nil)[:referenceMAC]
}

// IsReference reports whether ref looks like one of this package, valid or
// not: a document that came with one was of the Music section.
func IsReference(ref []byte) bool {
	return bytes.HasPrefix(ref, []byte(referenceMagic))
}
