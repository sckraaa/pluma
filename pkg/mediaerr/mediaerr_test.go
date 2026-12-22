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

package mediaerr

import (
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
)

func TestForClient(t *testing.T) {
	for _, err := range []error{mtproto.NewFilePartXMissing(3), mtproto.ErrFilePartSizeChanged, mtproto.ErrFilePartsInvalid} {
		if got := ForClient(err); got != err {
			t.Errorf("%v became %v", err, got)
		}
	}
	for _, err := range []error{errors.New("timeout"), mtproto.ErrInternalServerError, mtproto.ErrPhotoInvalidDimensions} {
		if got := ForClient(err); got != mtproto.ErrMediaInvalid {
			t.Errorf("%v became %v", err, got)
		}
	}
}

func TestDocument(t *testing.T) {
	there := mtproto.MakeTLDocument(&mtproto.Document{Id: 1}).To_Document()
	empty := mtproto.MakeTLDocumentEmpty(&mtproto.Document{Id: 1}).To_Document()
	for _, c := range []struct {
		name string
		doc  *mtproto.Document
		err  error
		want error
	}{
		{"there", there, nil, nil},
		{"an unknown id", empty, nil, mtproto.ErrMediaEmpty},
		{"no answer", nil, nil, mtproto.ErrMediaEmpty},
		{"media is down", nil, errors.New("timeout"), mtproto.ErrInternalServerError},
	} {
		if got := Document(c.doc, c.err, mtproto.ErrMediaEmpty); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
