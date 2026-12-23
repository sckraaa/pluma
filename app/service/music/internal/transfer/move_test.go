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

package transfer

import (
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
)

func TestChoose(t *testing.T) {
	list := []*registry.Track{
		{ID: 1, Title: "Numb (Live)", Performer: "Linkin Park", Duration: 187},
		{ID: 2, Title: "Numb", Performer: "Usher", Duration: 187},
		{ID: 3, Title: "Numb", Performer: "Linkin Park", Duration: 240},
		{ID: 4, Title: "Numb", Performer: "Linkin Park", Duration: 187},
		{ID: 5, Title: "Группа крови", Performer: "Кино", Duration: 285},
		{ID: 6, Title: "The Boxer", Performer: "Simon & Garfunkel", Duration: 308},
		{ID: 7, Title: "Stay", Performer: "The Kid LAROI, Justin Bieber", Duration: 141},
	}
	for name, tt := range map[string]struct {
		ask  Track
		want int64
	}{
		"the length decides between recordings": {Track{Title: "Numb", Artist: "Linkin Park", Seconds: 185}, 4},
		"without a length the first":            {Track{Title: "Numb", Artist: "Linkin Park"}, 3},
		"a concert is another recording":        {Track{Title: "Numb - Live", Artist: "Linkin Park", Seconds: 187}, 1},
		"another artist's song is not it":       {Track{Title: "Numb", Artist: "Portishead", Seconds: 187}, 0},
		"another script":                        {Track{Title: "Gruppa krovi", Artist: "Kino"}, 5},
		"a duo of one name":                     {Track{Title: "The Boxer", Artist: "Simon & Garfunkel"}, 6},
		"one of the performers is enough":       {Track{Title: "Stay", Artist: "Justin Bieber"}, 7},
		"no artist named":                       {Track{Title: "The Boxer"}, 6},
		"another title":                         {Track{Title: "Numb/Encore", Artist: "Linkin Park"}, 0},
	} {
		if got := choose(tt.ask, list); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}
