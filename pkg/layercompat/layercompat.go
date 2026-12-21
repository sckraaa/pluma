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

// Package layercompat turns an object the server built into what one client
// session can read (ADR 0045). The codec chooses the constructor of a layer by
// itself, so only two things are left: a constructor the layer does not have,
// and the keyboards of layer 229, which changed shape rather than gained fields.
//
// Pluma's own constructors (ADR 0077 §6) are on every layer the codec serves
// and in no schema of Telegram, so the layer says nothing about who can read
// them: a session receives one only if it declared the capability the
// constructor belongs to (Caps, own_predicates.go).
//
// Replies and pushes are built once and shared, so For never changes its
// argument: what must change is changed on a copy.
package layercompat

import (
	"errors"
	"fmt"
	"strings"

	"github.com/teamgram/proto/mtproto"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// layerInlineButtons is the first layer whose inline keyboards are
// keyboardInlineButton rows and whose buttons carry a ButtonType.
const layerInlineButtons = 229

// layerRichQuote is the first layer that reads quote_rich of a reply header.
const layerRichQuote = 232

// ErrNotRepresentable says that an object has no form in the layer and nothing
// to fall back to. It does not leave this package's caller as a partial body.
var ErrNotRepresentable = errors.New("object cannot be represented in this layer")

// ErrNoCapability says that an object is, or cannot do without, a constructor
// of Pluma's own whose capability the session has not declared, and has
// nothing to fall back to. Every build older than the constructor gets it, so
// it is no fault of the server; the object must not be sent.
var ErrNoCapability = errors.New("object needs a capability the session has not declared")

// For returns object as a session of the layer and with the capabilities can
// read it: object itself when nothing has to change, otherwise a converted
// copy. It drops or replaces the parts the session has no constructor for:
// media, actions and entities have an "unsupported" form of their own, an
// element of a vector is left out, an optional field is cleared. Whatever
// still does not encode is an error.
//
// The capability is asked before the layer and whatever the layer is: a
// session that has not sent its layer yet (layer 0) is checked too, and a
// constructor of Pluma's own never depends on what the layer tables say.
func For(object mtproto.TLObject, layer int32, caps Caps) (mtproto.TLObject, error) {
	if r, ok := object.(*mtproto.TLRpcResult); ok {
		result, err := For(r.Result, layer, caps)
		if err != nil {
			return nil, err
		}
		return &mtproto.TLRpcResult{ReqMsgId: r.ReqMsgId, Result: result}, nil
	}
	m, ok := object.(proto.Message)
	if !ok {
		return object, nil
	}
	// A class (TLXxx) is judged and converted as the union object it stands
	// for; own says that the union is already a copy.
	own := false
	if union, copied, ok := unionOfClass(m); ok {
		m, own = union, copied
	}
	f := fitter{layer: layer, caps: caps}
	if !f.needsChange(m.ProtoReflect()) {
		return object, nil
	}
	clone := m
	if !own {
		clone = proto.Clone(m)
	}
	if why := f.fixChild(clone.ProtoReflect()); why != fits {
		return nil, fmt.Errorf("%T: %w", object, why.err())
	}
	converted, ok := clone.(mtproto.TLObject)
	if !ok {
		return nil, fmt.Errorf("%T: %w", object, ErrNotRepresentable)
	}
	if u, ok := converted.(*mtproto.Updates); ok && f.capDropped && len(u.GetUpdates()) == 0 && carriesUpdates(u) && u.GetSeq() == 0 {
		// Every update of it was one of Pluma's own: for this session it
		// is nothing, not an empty list to send. One that has a seq still
		// goes, empty: the session counts it, and a number it never saw
		// is a gap it would fill with getDifference.
		return nil, fmt.Errorf("%T: %w", object, ErrNoCapability)
	}
	return converted, nil
}

// carriesUpdates says whether u is one of the forms that are a list of updates.
func carriesUpdates(u *mtproto.Updates) bool {
	switch u.GetPredicateName() {
	case mtproto.Predicate_updates, mtproto.Predicate_updatesCombined:
		return true
	}
	return false
}

// EncodeFor is For followed by Encode into a pooled buffer. It returns the body
// or an error, never a part of a body.
func EncodeFor(object mtproto.TLObject, layer int32, caps Caps) ([]byte, error) {
	o, err := For(object, layer, caps)
	if err != nil {
		return nil, err
	}
	x := mtproto.GetEncodeBuf()
	defer mtproto.PutEncodeBuf(x)
	if err := o.Encode(x, layer); err != nil {
		return nil, err
	}
	return append([]byte(nil), x.GetBuf()...), nil
}

// unionOfClass returns the union object of a class: the generated TLXxx, which
// holds it in Data2 and is written by its own type, whatever the object in it
// says. So the class has no predicate to judge it by and no other form to
// become; its union object, named as the class names it, has both and encodes
// to the same bytes. The object of the class is returned itself when it
// already carries that name, and as a named copy (copied) when it does not or
// is not there. ok is false when m is no class.
func unionOfClass(m proto.Message) (union proto.Message, copied, ok bool) {
	named, isNamed := m.(interface{ GetPredicateName() string })
	if !isNamed {
		return nil, false, false
	}
	r := m.ProtoReflect()
	fields := r.Descriptor().Fields()
	data := fields.ByName("data2")
	if data == nil || data.Message() == nil || data.IsList() || fields.ByName("predicate_name") != nil {
		return nil, false, false
	}
	name := data.Message().Fields().ByName("predicate_name")
	if name == nil || name.Kind() != protoreflect.StringKind {
		return nil, false, false
	}
	predicate := named.GetPredicateName()
	held := r.Get(data).Message()
	if r.Has(data) && held.Get(name).String() == predicate {
		return held.Interface(), false, true
	}
	var c protoreflect.Message
	if r.Has(data) {
		c = proto.Clone(held.Interface()).ProtoReflect()
	} else {
		c = r.NewField(data).Message()
	}
	c.Set(name, protoreflect.ValueOfString(predicate))
	return c.Interface(), true, true
}

// constructorOf returns the predicate of a TL union object; ok is false when m
// is not one (wrappers, method arguments, vectors).
func constructorOf(m protoreflect.Message) (predicate string, ok bool) {
	fd := m.Descriptor().Fields().ByName("predicate_name")
	if fd == nil {
		return "", false
	}
	predicate = m.Get(fd).String()
	if predicate != "" {
		return predicate, true
	}
	if cfd := m.Descriptor().Fields().ByName("constructor"); cfd != nil && cfd.Kind() == protoreflect.EnumKind {
		if name := mtproto.GetClazzNameById(int32(m.Get(cfd).Enum())); name != "" {
			return name, true
		}
	}
	// Neither name nor number: nothing to judge by here (the core objects
	// are built like that); Encode says whether it can be written.
	return "", false
}

// misfit is why a constructor cannot go to a session.
type misfit int

const (
	fits misfit = iota
	noLayer
	noCapability
)

func (w misfit) err() error {
	if w == noCapability {
		return ErrNoCapability
	}
	return ErrNotRepresentable
}

// fitter makes objects fit one session.
type fitter struct {
	layer int32
	caps  Caps
	// capDropped: an element or a field was taken out because the session
	// has not declared the capability of a constructor in it.
	capDropped bool
}

// misfitOf says whether a session of the layer and with the capabilities has
// the constructor. The capability comes first and does not look at the layer:
// a constructor of Pluma's own goes only to a session that declared its
// capability, and one that is missing from the table of capabilities goes to
// nobody. Only then the layer is asked; a session that has not sent its layer
// (0) is left to the codec, which has no API constructor for it.
func misfitOf(predicate string, layer int32, caps Caps) misfit {
	if predicate == "" {
		return noLayer
	}
	if need, ok := ownCapability[predicate]; ok {
		if !caps.allows(need) {
			return noCapability
		}
	} else if isOwn(predicate) {
		return noCapability
	}
	if layer > 0 && !mtproto.IsInLayer(predicate, int(layer)) {
		return noLayer
	}
	return fits
}

// isOwn says whether a predicate is one of Pluma's own by its name: the
// generator gives every one of them "pluma" in the name and Telegram's schema
// has none (tools/tllayergen, checkOwn).
func isOwn(predicate string) bool {
	// The two spellings the generator lets through; every object of every
	// body is asked, so the name is not copied to be lowered.
	return strings.Contains(predicate, "pluma") || strings.Contains(predicate, "Pluma")
}

func (f *fitter) needsChange(m protoreflect.Message) bool {
	if predicate, ok := constructorOf(m); ok && misfitOf(predicate, f.layer, f.caps) != fits {
		return true
	}
	if f.layer > 0 {
		switch v := m.Interface().(type) {
		case *mtproto.ReplyMarkup:
			if markupNeedsChange(v, f.layer) {
				return true
			}
		case *mtproto.MessageReplyHeader:
			if f.layer < layerRichQuote && len(v.GetQuoteRich()) != 0 && v.GetQuoteText() == nil {
				return true
			}
		}
	}
	found := false
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Message() == nil || fd.IsMap() {
			return true
		}
		if fd.IsList() {
			l := v.List()
			for i := 0; i < l.Len(); i++ {
				if f.needsChange(l.Get(i).Message()) {
					found = true
					return false
				}
			}
			return true
		}
		if f.needsChange(v.Message()) {
			found = true
			return false
		}
		return true
	})
	return found
}

// fixChild makes one object fit the session and reports whether it does, and
// if not, why.
func (f *fitter) fixChild(m protoreflect.Message) misfit {
	if predicate, ok := constructorOf(m); ok {
		if why := misfitOf(predicate, f.layer, f.caps); why != fits && !f.convert(m) {
			return why
		}
	}
	if f.layer > 0 {
		switch v := m.Interface().(type) {
		case *mtproto.ReplyMarkup:
			convertMarkup(v, f.layer)
		case *mtproto.MessageReplyHeader:
			if f.layer < layerRichQuote && len(v.GetQuoteRich()) != 0 && v.GetQuoteText() == nil {
				v.QuoteText = wrapperspb.String(FlatRichText(v.GetQuoteRich()))
			}
		}
	}

	type slot struct {
		fd protoreflect.FieldDescriptor
		v  protoreflect.Value
	}
	var slots []slot
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Message() != nil && !fd.IsMap() {
			slots = append(slots, slot{fd, v})
		}
		return true
	})
	cleared := fits
	for _, s := range slots {
		if s.fd.IsList() {
			l := m.Mutable(s.fd).List()
			n := 0
			for i := 0; i < l.Len(); i++ {
				switch f.fixChild(l.Get(i).Message()) {
				case fits:
					l.Set(n, l.Get(i))
					n++
				case noCapability:
					f.capDropped = true
				}
			}
			l.Truncate(n)
			continue
		}
		if why := f.fixChild(m.Mutable(s.fd).Message()); why != fits {
			m.Clear(s.fd)
			if why == noCapability {
				f.capDropped = true
			}
			if cleared == fits {
				cleared = why
			}
		}
	}
	if cleared != fits {
		// The field cleared may have been required: then this object has
		// no form either, and its parent decides what becomes of it.
		o, ok := m.Interface().(mtproto.TLObject)
		if !ok {
			return cleared
		}
		x := mtproto.GetEncodeBuf()
		defer mtproto.PutEncodeBuf(x)
		if o.Encode(x, f.layer) != nil {
			return cleared
		}
	}
	return fits
}

// convert replaces an object the session has no constructor for with what it
// has for it, in place. false: nothing to replace it with.
func (f *fitter) convert(m protoreflect.Message) bool {
	has := func(predicate string) bool { return misfitOf(predicate, f.layer, f.caps) == fits }
	switch v := m.Interface().(type) {
	case *mtproto.MessageMedia:
		proto.Reset(v)
		mtproto.MakeTLMessageMediaUnsupported(v)
		return has(mtproto.Predicate_messageMediaUnsupported)
	case *mtproto.MessageAction:
		proto.Reset(v)
		mtproto.MakeTLMessageActionEmpty(v)
		return has(mtproto.Predicate_messageActionEmpty)
	case *mtproto.KeyboardButton:
		// A button outside a markup, the answer of
		// bots.getRequestedWebViewButton: the stored keyboardButton* has no
		// constructor from layer 229 on, where it is keyboardButton with a
		// ButtonType (Android BotWebViewContainer.java:3029-3030 and tdesktop
		// bot_attach_web_view.cpp:2160-2164 read the type).
		if f.layer < layerInlineButtons {
			return false
		}
		typed := canonicalToTypedButton(v)
		proto.Reset(v)
		proto.Merge(v, typed)
		return has(v.GetPredicateName())
	case *mtproto.MessageEntity:
		offset, length := v.GetOffset(), v.GetLength()
		proto.Reset(v)
		v.Offset, v.Length = offset, length
		mtproto.MakeTLMessageEntityUnknown(v)
		return has(mtproto.Predicate_messageEntityUnknown)
	}
	return false
}

// FlatRichText renders the fragments of quote_rich as the plain text older
// clients show, the way a newer client flattens them itself: fragments joined
// by a line break, a formula as its source, a custom emoji as its alt, nothing
// for an image, the old text of a diff with no new one (Android 13.2.1
// RichQuote.flatText and appendFlat, RichQuote.java:143-190).
func FlatRichText(rich []*mtproto.RichText) string {
	var out strings.Builder
	var walk func(*mtproto.RichText)
	walk = func(t *mtproto.RichText) {
		switch t.GetPredicateName() {
		case "", mtproto.Predicate_textEmpty, mtproto.Predicate_textImage:
		case mtproto.Predicate_textPlain:
			out.WriteString(t.GetText_STRING())
		case mtproto.Predicate_textMath:
			out.WriteString(t.GetSource())
		case mtproto.Predicate_textCustomEmoji:
			if alt := t.GetAlt(); alt != "" {
				out.WriteString(alt)
			} else {
				out.WriteString("😀")
			}
		case mtproto.Predicate_textConcat:
			for _, c := range t.GetTexts() {
				walk(c)
			}
		case mtproto.Predicate_textDiff:
			if n := t.GetText_RICHTEXT(); n == nil || n.GetPredicateName() == mtproto.Predicate_textEmpty {
				walk(t.GetOldText())
			} else {
				walk(n)
			}
		default:
			walk(t.GetText_RICHTEXT())
		}
	}
	for i, t := range rich {
		if i > 0 {
			out.WriteByte('\n')
		}
		walk(t)
	}
	return out.String()
}
