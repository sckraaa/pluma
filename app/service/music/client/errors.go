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

package musicclient

import (
	"github.com/teamgram/proto/mtproto"

	"google.golang.org/grpc/status"
)

// ForClient is what a client is answered when a call of the music service
// failed with err: an error of the API as it is, and MUSIC_UNAVAILABLE for
// a service that is down, silent or overloaded or that failed in a way of
// its own. Never a 500, which the clients repeat.
func ForClient(err error) error {
	if err == nil {
		return nil
	}
	if st, ok := status.FromError(err); ok && st.Code() >= mtproto.ErrBadRequest && st.Code() < mtproto.ErrInternal {
		return err
	}
	return mtproto.ErrMusicUnavailable
}
