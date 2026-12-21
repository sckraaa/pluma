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

package core

import (
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
)

// PlumaMusicGetHome answers the home screen of the caller, from MySQL alone:
// the charts and the mixes are made by the job of package home. A section
// names itself by its kind (home.Kinds), which the client has a title for;
// title stays empty, being for texts of users.
// plumaMusic.getHome hash:long = plumaMusic.Home;
func (c *MusicCore) PlumaMusicGetHome(in *mtproto.TLPlumaMusicGetHome) (*mtproto.PlumaMusic_Home, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	sections, err := c.svcCtx.Home.Sections(c.ctx, me)
	if err != nil {
		return nil, c.fail("plumaMusic.getHome", err)
	}
	var covers []*registry.Cover
	for _, s := range sections {
		covers = append(covers, trackCovers(s.Tracks)...)
		for _, a := range s.Albums {
			covers = append(covers, a.Cover)
		}
		for _, a := range s.Artists {
			covers = append(covers, a.Cover)
		}
	}
	c.ensureCovers(covers)
	out := &mtproto.PlumaMusic_Home{Sections: make([]*mtproto.PlumaMusicSection, 0, len(sections))}
	for _, s := range sections {
		m := &mtproto.PlumaMusicSection{Kind: s.Kind}
		if len(s.Tracks) > 0 {
			m.Tracks = c.tracks(s.Tracks)
		}
		for _, a := range s.Albums {
			m.Albums = append(m.Albums, c.album(a))
		}
		for _, a := range s.Artists {
			m.Artists = append(m.Artists, c.artist(a))
		}
		out.Sections = append(out.Sections, mtproto.MakeTLPlumaMusicSection(m).To_PlumaMusicSection())
	}
	if out.Hash, err = contentHash(out); err != nil {
		return nil, c.fail("plumaMusic.getHome", err)
	}
	if in.GetHash() == out.Hash {
		return mtproto.MakeTLPlumaMusicHomeNotModified(nil).To_PlumaMusic_Home(), nil
	}
	return mtproto.MakeTLPlumaMusicHome(out).To_PlumaMusic_Home(), nil
}
