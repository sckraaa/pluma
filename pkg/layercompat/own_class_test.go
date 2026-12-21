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
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"google.golang.org/protobuf/proto"
)

// classOf returns the class form of a constructor (TLXxx, the object with
// Data2) from its union form: the codec writes a class by its own type, not
// by the predicate of what it holds.
func classOf(t *testing.T, predicate string, union mtproto.TLObject) mtproto.TLObject {
	t.Helper()
	name := ""
	for _, part := range strings.Split(predicate, "_") {
		name += strings.ToUpper(part[:1]) + part[1:]
	}
	method := reflect.ValueOf(union).MethodByName("To_" + name)
	if !method.IsValid() {
		t.Fatalf("%s: %T has no To_ method of it", predicate, union)
	}
	class, ok := method.Call(nil)[0].Interface().(mtproto.TLObject)
	if !ok {
		t.Fatalf("%s: its class is no TLObject", predicate)
	}
	return class
}

// encodeNoPanic is EncodeFor for a session without capabilities; a panic in it
// fails the test and reads as an error.
func encodeNoPanic(t *testing.T, name string, o mtproto.TLObject, layer int32) (b []byte, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: panic: %v", name, r)
			err = errors.New("panic")
		}
	}()
	return EncodeFor(o, layer, NoCaps)
}

// A class is not changed by the filter and, when nothing has to change, is
// what the filter returns.
func TestClassFormIsLeftAsItIs(t *testing.T) {
	bare := &mtproto.TLPlumaMusicHomeNotModified{}
	if _, err := For(bare, 237, NoCaps); !errors.Is(err, ErrNoCapability) {
		t.Errorf("a class of nothing without the capability: %v", err)
	}
	if bare.Data2 != nil {
		t.Errorf("the class was given %v", bare.Data2)
	}
	unnamed := &mtproto.TLPlumaMusicHomeNotModified{Data2: &mtproto.PlumaMusic_Home{}}
	if _, err := For(unnamed, 237, NoCaps); !errors.Is(err, ErrNoCapability) {
		t.Errorf("a class of an unnamed object without the capability: %v", err)
	}
	if unnamed.Data2.PredicateName != "" {
		t.Errorf("the object of the class was named %s", unnamed.Data2.PredicateName)
	}
	for name, class := range map[string]mtproto.TLObject{
		"a class of nothing":           bare,
		"a class of an unnamed object": unnamed,
		"a class":                      mtproto.MakeTLPlumaMusicHomeNotModified(nil),
		"a class of Telegram":          mtproto.MakeTLMessageMediaEmpty(nil),
	} {
		got, err := For(class, 237, music)
		if err != nil || got != class {
			t.Errorf("%s with the capability: %T, %v", name, got, err)
		}
	}

	// A class of a media has the form every media has for a session that
	// cannot read it.
	track := classOf(t, mtproto.Predicate_messageMediaPlumaTrack, ownFixtures()[mtproto.Predicate_messageMediaPlumaTrack])
	before := proto.Clone(track.(proto.Message))
	b, err := EncodeFor(track, 237, NoCaps)
	if err != nil || firstID(t, b) != unsupportedMediaID {
		t.Errorf("a class of a music media without the capability: %x, %v", b, err)
	}
	if !proto.Equal(before, track.(proto.Message)) {
		t.Error("the class of a music media was changed")
	}
}

// A constructor of Pluma's own in its class form (TLXxx) is filtered like the
// union form: alone, as the result of a request, and when what it holds does
// not name its constructor. Without the capability no body has an own id.
func TestOwnClassFormNeverGoesWithoutCapability(t *testing.T) {
	own := ownSchema(t)
	for _, predicate := range sortedKeys(own) {
		for _, layer := range ownLayers {
			forms := map[string]mtproto.TLObject{
				"class": classOf(t, predicate, ownFixtures()[predicate]),
			}
			// The same class around an object that carries neither the
			// name nor the number of its constructor.
			bare := classOf(t, predicate, ownFixtures()[predicate])
			data := reflect.ValueOf(bare).Elem().FieldByName("Data2")
			data.Set(reflect.New(data.Type().Elem()))
			forms["class of a bare object"] = bare

			for form, object := range forms {
				for wrapped, o := range map[string]mtproto.TLObject{
					"":               object,
					" in rpc_result": &mtproto.TLRpcResult{ReqMsgId: 1, Result: object},
				} {
					name := predicate + " as a " + form + wrapped + " at layer " + strconv.Itoa(int(layer)) + " without the capability"
					b, err := encodeNoPanic(t, name, o, layer)
					if err != nil {
						if !errors.Is(err, ErrNoCapability) {
							t.Errorf("%s: %v", name, err)
						}
						continue
					}
					if got, found := ownIDIn(own, b); found {
						t.Errorf("%s: the body has the id of %s", name, got)
					}
					if _, isMedia := ownFixtures()[predicate].(*mtproto.MessageMedia); !isMedia {
						t.Errorf("%s: goes out as %x", name, b)
					}
				}
			}
		}
	}
}
