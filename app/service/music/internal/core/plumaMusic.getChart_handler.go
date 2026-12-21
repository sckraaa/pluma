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
	"strconv"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
)

// PlumaMusicGetChart answers a page of a chart, from MySQL alone; the offset
// is the number of places before it. A chart that was not made yet, or that
// of Pluma with too few listeners, has no tracks.
// plumaMusic.getChart chart:PlumaMusicChart offset:string limit:int hash:long = plumaMusic.Items;
func (c *MusicCore) PlumaMusicGetChart(in *mtproto.TLPlumaMusicGetChart) (*mtproto.PlumaMusic_Items, error) {
	var name string
	switch in.GetChart().GetPredicateName() {
	case mtproto.Predicate_plumaMusicChartCis:
		name = home.ChartCIS
	case mtproto.Predicate_plumaMusicChartWorld:
		name = home.ChartWorld
	case mtproto.Predicate_plumaMusicChartPluma:
		name = home.ChartPluma
	default:
		return nil, mtproto.ErrInputRequestInvalid
	}
	offset := 0
	if s := in.GetOffset(); s != "" {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil || n <= 0 {
			return nil, mtproto.ErrOffsetInvalid
		}
		offset = int(n)
	}
	limit := pageLimit(in.GetLimit())
	tracks, count, err := c.svcCtx.Home.Chart(c.ctx, name, offset, limit)
	if err != nil {
		return nil, c.fail("plumaMusic.getChart", err)
	}
	next := ""
	if offset+limit < count {
		next = strconv.Itoa(offset + limit)
	}
	out, err := c.trackItems(tracks, int32(count), next)
	if err != nil {
		return nil, c.fail("plumaMusic.getChart", err)
	}
	if in.GetHash() == out.Hash {
		return mtproto.MakeTLPlumaMusicItemsNotModified(nil).To_PlumaMusic_Items(), nil
	}
	return out, nil
}
