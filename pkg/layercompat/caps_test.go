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

package layercompat

import (
	"math"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/zeromicro/go-zero/core/jsonx"
)

func jsonNumber(v float64) *mtproto.JSONValue {
	return mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: v}).To_JSONValue()
}

func jsonField(key string, value *mtproto.JSONValue) *mtproto.JSONObjectValue {
	return mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{Key: key, Value: value}).To_JSONObjectValue()
}

func jsonObject(fields ...*mtproto.JSONObjectValue) *mtproto.JSONValue {
	return mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: fields}).To_JSONValue()
}

// The capabilities are read the same from the params a client sent and from
// the params the session stored for its key (the JSONValue marshalled with
// jsonx): a jsonNumber from 1 counts by its whole part, anything else is no
// capability.
func TestCapsFromParams(t *testing.T) {
	str := mtproto.MakeTLJsonString(&mtproto.JSONValue{Value_STRING: "1"}).To_JSONValue()
	null := mtproto.MakeTLJsonNull(nil).To_JSONValue()
	boolean := mtproto.MakeTLJsonBool(&mtproto.JSONValue{Value_BOOL: mtproto.BoolTrue}).To_JSONValue()
	for name, c := range map[string]struct {
		params *mtproto.JSONValue
		want   Caps
	}{
		"1":                {jsonObject(jsonField("tz_offset", jsonNumber(10800)), jsonField("pluma_music", jsonNumber(1))), Caps{Music: 1}},
		"2":                {jsonObject(jsonField("pluma_music", jsonNumber(2))), Caps{Music: 2}},
		"1.9":              {jsonObject(jsonField("pluma_music", jsonNumber(1.9))), Caps{Music: 1}},
		"beside pluma_cdn": {jsonObject(jsonField("pluma_cdn", jsonNumber(1)), jsonField("pluma_music", jsonNumber(1))), Caps{Music: 1}},
		"the first counts": {jsonObject(jsonField("pluma_music", jsonNumber(0)), jsonField("pluma_music", jsonNumber(1))), NoCaps},
		"only pluma_cdn":   {jsonObject(jsonField("pluma_cdn", jsonNumber(1))), NoCaps},
		"another key":      {jsonObject(jsonField("pluma_music2", jsonNumber(1))), NoCaps},
		"a string":         {jsonObject(jsonField("pluma_music", str)), NoCaps},
		"a bool":           {jsonObject(jsonField("pluma_music", boolean)), NoCaps},
		"null value":       {jsonObject(jsonField("pluma_music", null)), NoCaps},
		"an object":        {jsonObject(jsonField("pluma_music", jsonObject(jsonField("v", jsonNumber(1))))), NoCaps},
		"0":                {jsonObject(jsonField("pluma_music", jsonNumber(0))), NoCaps},
		"0.5":              {jsonObject(jsonField("pluma_music", jsonNumber(0.5))), NoCaps},
		"negative":         {jsonObject(jsonField("pluma_music", jsonNumber(-1))), NoCaps},
		"huge":             {jsonObject(jsonField("pluma_music", jsonNumber(1e300))), NoCaps},
		"infinite":         {jsonObject(jsonField("pluma_music", jsonNumber(math.Inf(1)))), NoCaps},
		"empty object":     {jsonObject(), NoCaps},
		"not an object":    {jsonNumber(1), NoCaps},
		"no params":        {nil, NoCaps},
		"only a constructor": {&mtproto.JSONValue{Constructor: mtproto.CRC32_jsonObject, Value_VECTORJSONOBJECTVALUE: []*mtproto.JSONObjectValue{
			{Key: "pluma_music", Value: &mtproto.JSONValue{Constructor: mtproto.CRC32_jsonNumber, Value_FLOAT64: 1}},
		}}, Caps{Music: 1}},
	} {
		if got := CapsFromJSON(c.params); got != c.want {
			t.Errorf("%s: sent %+v, want %+v", name, got, c.want)
		}
		if name == "infinite" || name == "no params" {
			continue // not something JSON holds
		}
		stored, err := jsonx.MarshalToString(c.params)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := CapsFromParams(stored); got != c.want {
			t.Errorf("%s: stored %+v, want %+v (%s)", name, got, c.want, stored)
		}
	}

	if got := CapsFromJSON(jsonObject(jsonField("pluma_music", jsonNumber(math.NaN())))); got != NoCaps {
		t.Errorf("NaN: %+v", got)
	}
	for _, stored := range []string{"", "null", "{", "[]", `"pluma_music"`, `{"pluma_music":1}`} {
		if got := CapsFromParams(stored); got != NoCaps {
			t.Errorf("stored %q: %+v", stored, got)
		}
	}
}

func TestCapsAllow(t *testing.T) {
	for _, c := range []struct {
		caps Caps
		need capability
		want bool
	}{
		{NoCaps, capability{capMusic, 1}, false},
		{Caps{Music: 1}, capability{capMusic, 1}, true},
		{Caps{Music: 2}, capability{capMusic, 1}, true},
		{Caps{Music: 1}, capability{capMusic, 2}, false},
		{Caps{Music: 9}, capability{capabilityName(99), 1}, false}, // a capability this build does not know
		{Caps{Music: 9}, capability{}, false},
	} {
		if got := c.caps.allows(c.need); got != c.want {
			t.Errorf("%+v allows %+v: %v", c.caps, c.need, got)
		}
	}
}
