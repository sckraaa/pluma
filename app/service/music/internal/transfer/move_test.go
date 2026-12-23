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
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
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
		{ID: 8, Title: "I Gotta Feeling", Performer: "Black Eyed Peas", Duration: 289},
		{ID: 9, Title: "Seven (feat. Latto)", Performer: "Jungkook", Duration: 184},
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
		"an artist said longer":                 {Track{Title: "I Gotta Feeling", Artist: "The Black Eyed Peas", Seconds: 289}, 8},
		"an artist written apart":               {Track{Title: "Seven (feat. Latto)", Artist: "Jung Kook", Seconds: 184}, 9},
		"longer, and of another length":         {Track{Title: "I Gotta Feeling", Artist: "The Black Eyed Peas", Seconds: 200}, 0},
		"longer, and of no length":              {Track{Title: "I Gotta Feeling", Artist: "The Black Eyed Peas"}, 0},
		"another title":                         {Track{Title: "Numb/Encore", Artist: "Linkin Park"}, 0},
	} {
		if got := choose(tt.ask, list); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}

// A slowed down or sped up recording has the names of the original, and is
// kept for not being it.
func TestChooseAltered(t *testing.T) {
	list := []*registry.Track{
		{ID: 1, Title: "WASTE", Performer: "KXLLSWXTCH", Duration: 93},
		{ID: 2, Title: "WASTE (Slowed)", Performer: "KXLLSWXTCH", Duration: 134},
		{ID: 3, Title: "Slow Dancing in the Dark", Performer: "Joji", Duration: 209},
	}
	for name, tt := range map[string]struct {
		ask  Track
		want int64
	}{
		"the original":                   {Track{Title: "WASTE", Artist: "KXLLSWXTCH", Seconds: 93}, 1},
		"slowed":                         {Track{Title: "WASTE (ＳＬＯＷＥＤ + reverb)", Artist: "KXLLSWXTCH", Seconds: 134}, 2},
		"slowed, of the original length": {Track{Title: "WASTE [s l o w e d]", Artist: "KXLLSWXTCH", Seconds: 95}, 2},
		"sped up":                        {Track{Title: "WASTE (Sped Up/Nightcore)", Artist: "KXLLSWXTCH", Seconds: 90}, 0},
		"a word of the name":             {Track{Title: "Slow Dancing in the Dark", Artist: "Joji", Seconds: 209}, 3},
		"its video is of another length": {Track{Title: "WASTE", Artist: "KXLLSWXTCH", Seconds: 143, Video: "abcdefghijk"}, 0},
		"its video is of the length":     {Track{Title: "WASTE", Artist: "KXLLSWXTCH", Seconds: 100, Video: "abcdefghijk"}, 1},
		"another length without a video": {Track{Title: "WASTE", Artist: "KXLLSWXTCH", Seconds: 143}, 1},
	} {
		if got := choose(tt.ask, list); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}

func TestChooseSpelled(t *testing.T) {
	list := []*registry.Track{
		{ID: 1, Title: "Положение (Izzamuzzic Remix)", Performer: "Скриптонит", Duration: 282},
		{ID: 2, Title: "Положение", Performer: "Somebody", Duration: 282},
		{ID: 3, Title: "Положение", Performer: "Скриптонит", Duration: 283},
		{ID: 4, Title: "Lemon", Performer: "Kenshi Yonezu", Duration: 255},
	}
	for name, tt := range map[string]struct {
		ask  Track
		want int64
	}{
		"in Latin letters":    {Track{Title: "Положение", Artist: "Skryptonite", Seconds: 282}, 3},
		"with a guest":        {Track{Title: "Положение (feat. 104)", Artist: "Skryptonite & T-Fest", Seconds: 282}, 3},
		"the other way round": {Track{Title: "Lemon", Artist: "米津玄師", Seconds: 255}, 4},
		"of another length":   {Track{Title: "Положение", Artist: "Skryptonite", Seconds: 290}, 0},
		"of no length":        {Track{Title: "Положение", Artist: "Skryptonite"}, 0},
		"in Cyrillic letters": {Track{Title: "Положение", Artist: "Баста", Seconds: 282}, 2},
		"another title":       {Track{Title: "Притон", Artist: "Skryptonite", Seconds: 282}, 0},
		"no artist":           {Track{Title: "Положение", Seconds: 282}, 0},
	} {
		if got := chooseSpelled(tt.ask, list); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}

func TestUpload(t *testing.T) {
	got, ok := upload(Track{Title: "Coldplay - Sparks | Official Video", Artist: "Somber Sounds", Seconds: 227, Video: "abcdefghijk"})
	if want := (Track{Title: "Sparks", Artist: "Coldplay", Seconds: 227, Video: "abcdefghijk"}); !ok || got != want {
		t.Errorf("%+v %v", got, ok)
	}
	if got, ok := upload(Track{Title: "Sparks", Artist: "Coldplay"}); ok {
		t.Errorf("%+v", got)
	}
}

// nowhere is a catalog and a registry that know nothing but uploads.
type nowhere struct{ uploads []clips.Video }

func (n *nowhere) Known(context.Context, string) ([]int64, error)             { return nil, nil }
func (n *nowhere) Tracks(context.Context, []int64) ([]*registry.Track, error) { return nil, nil }

func (n *nowhere) RegisterListed(context.Context, clips.Track) (int64, error) {
	return 0, errors.New("nothing was found")
}

func (n *nowhere) RegisterUpload(_ context.Context, v clips.Video) (int64, error) {
	n.uploads = append(n.uploads, v)
	return 7, nil
}

type noCatalog struct{ err error }

func (c noCatalog) Tracks(context.Context, string) ([]clips.Track, error) { return nil, c.err }

// What the catalog does not have is taken by its video, unless the catalog
// did not answer: then it may have it.
func TestFindByVideo(t *testing.T) {
	away := errors.New("away")
	song := Track{Title: "XXX - Save Me (LXRY Remix)", Artist: "Saint Beatz", Seconds: 137, Video: "abcdefghijk"}
	bare := song
	bare.Video = ""
	for name, tt := range map[string]struct {
		ask  Track
		err  error
		want int64
	}{
		"by its video":     {ask: song, want: 7},
		"without a video":  {ask: bare},
		"the catalog away": {ask: song, err: away},
	} {
		reg := &nowhere{}
		id, err := New(nil, reg, noCatalog{tt.err}, reg, 0).find(context.Background(), tt.ask)
		if id != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("%s: %d, %v", name, id, err)
		}
		if tt.want == 0 && len(reg.uploads) > 0 {
			t.Errorf("%s: registered %+v", name, reg.uploads)
		}
		if want := []clips.Video{{ID: "abcdefghijk", Title: song.Title, Artists: []string{"Saint Beatz"}, Seconds: 137}}; tt.want != 0 && !reflect.DeepEqual(reg.uploads, want) {
			t.Errorf("%s: %+v", name, reg.uploads)
		}
	}
}
