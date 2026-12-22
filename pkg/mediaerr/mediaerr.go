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

// Package mediaerr is the answer to a client whose media could not be stored
// or is not there.
package mediaerr

import (
	"strings"

	"github.com/teamgram/proto/mtproto"
	"google.golang.org/grpc/status"
)

// ForClient is what a client is answered for err of storing an upload: an
// error of its parts as dfs found it (FILE_PART_X_MISSING,
// FILE_PART_SIZE_CHANGED, FILE_PARTS_INVALID: core.telegram.org/api/files),
// which tells the client what to send again; anything else MEDIA_INVALID.
func ForClient(err error) error {
	if s, ok := status.FromError(err); ok && s.Code() == mtproto.ErrBadRequest && strings.HasPrefix(s.Message(), "FILE_PART") {
		return err
	}
	return mtproto.ErrMediaInvalid
}

// Document is what a client is answered for a document it named by its id,
// as media.getDocument gave it: nil for one that is there, unknown for an id
// there is none by. A read that failed is INTERNAL_SERVER_ERROR (500): the
// clients repeat such a request, where they give up a message refused with a
// 400.
//
// unknown is the error the method documents: MEDIA_EMPTY of
// messages.sendMedia, sendMultiMedia and editMessage, MEDIA_INVALID of
// messages.uploadMedia (core.telegram.org/method/…, "Possible errors"). The
// clients treat both as any other refusal and mark the message as not sent:
// what they try again with is FILE_REFERENCE_… alone (tdesktop
// api_sending.cpp:335-347, iOS PendingMessageManager.swift:1559, Android
// FileRefController.java:2348-2354).
func Document(d *mtproto.Document, err, unknown error) error {
	if err != nil {
		return mtproto.ErrInternalServerError
	}
	if d.GetPredicateName() != mtproto.Predicate_document {
		return unknown
	}
	return nil
}
