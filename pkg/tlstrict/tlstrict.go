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

// Package tlstrict reads the bytes the server sends the way a client of one
// layer would: by the schema of that layer alone (tools/tllayergen/schema,
// api_<layer>.tl), with no table of the server's codec. The codec knows the
// constructors of every layer and Pluma's own (ADR 0077 §6), so a test that
// decodes with it cannot notice a constructor the client has never heard of.
// This reader can: whatever is not in the layer's schema is an error with the
// place it was found at.
//
// It checks the constructors, their types and the length of the body. It does
// not look at flag bits no field of the layer uses, so the true flags Pluma
// adds to Telegram's constructors (schema/pluma.tl, bits 30 and 31 of
// chatBannedRights) pass: an official client ignores those as well.
//
// The package is for conformance tests; the server does not decode with it.
package tlstrict

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/teamgram/teamgram-server/tools/tllayergen/schema"
)

const (
	idVector       = 0x1cb5c415
	idMsgContainer = 0x73f1f8dc
	idGzipPacked   = 0x3072cfa1
	idRPCResult    = 0xf35c6d01

	// maxUnpacked bounds what a gzip_packed may unpack to.
	maxUnpacked = 16 << 20
)

// transportSchema are the service messages a session sends beside API objects
// (core.telegram.org/schema/mtproto; the ids are those of the codec's
// schema.tl.crc32.proto). msg_container, gzip_packed and rpc_result are read
// by CheckMessage itself.
const transportSchema = `
rpc_error#2144ca19 error_code:int error_message:string = RpcError;
pong#347773c5 msg_id:long ping_id:long = Pong;
new_session_created#9ec20908 first_msg_id:long unique_id:long server_salt:long = NewSession;
msgs_ack#62d6b459 msg_ids:Vector<long> = MsgsAck;
bad_msg_notification#a7eff811 bad_msg_id:long bad_msg_seqno:int error_code:int = BadMsgNotification;
bad_server_salt#edab447b bad_msg_id:long bad_msg_seqno:int error_code:int new_server_salt:long = BadMsgNotification;
msgs_state_info#04deb57d req_msg_id:long info:string = MsgsStateInfo;
msg_detailed_info#276d3ec6 msg_id:long answer_msg_id:long bytes:int status:int = MsgDetailedInfo;
msg_new_detailed_info#809db6df answer_msg_id:long bytes:int status:int = MsgDetailedInfo;
msgs_all_info#8cc0d131 msg_ids:Vector<long> info:string = MsgsAllInfo;
future_salt#0949d9dc valid_since:int valid_until:int salt:long = FutureSalt;
future_salts#ae500895 req_msg_id:long now:int salts:vector<future_salt> = FutureSalts;
destroy_session_ok#e22045fc session_id:long = DestroySessionRes;
destroy_session_none#62d350c9 session_id:long = DestroySessionRes;
rpc_answer_unknown#5e2ad36e = RpcDropAnswer;
rpc_answer_dropped_running#cd78e586 = RpcDropAnswer;
rpc_answer_dropped#a43ad8b7 msg_id:long seq_no:int bytes:int = RpcDropAnswer;
`

var transport = mustParse(transportSchema)

type field struct {
	name     string
	flagWord string // "" for a field that is always there
	flagBit  uint
	vector   bool
	bare     bool   // a vector written without its id (vector<x>)
	typ      string // "#" for a word of flags
}

type constructor struct {
	name   string
	id     uint32
	fields []field
	result string
}

// Schema is what a client of one layer can read and call.
type Schema struct {
	// Layer is the layer of the schema, 0 for the transport messages.
	Layer   int32
	byID    map[uint32]*constructor
	byName  map[string]*constructor
	methods map[string]*constructor
}

// Load returns the schema of a layer the repository has a copy of.
func Load(layer int32) (*Schema, error) {
	name := fmt.Sprintf("api_%d.tl", layer)
	text, err := schema.Files.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("no schema of layer %d: %w", layer, err)
	}
	s, err := parse(string(text))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	s.Layer = layer
	return s, nil
}

// HasConstructor says whether the layer has a constructor with the id.
func (s *Schema) HasConstructor(id uint32) bool {
	return s.byID[id] != nil
}

var lineRe = regexp.MustCompile(`^([\w.]+)#([0-9a-f]+)\s+(.*?)=\s*(.+);\s*$`)

func mustParse(text string) *Schema {
	s, err := parse(text)
	if err != nil {
		panic(err)
	}
	return s
}

func parse(text string) (*Schema, error) {
	s := &Schema{byID: map[uint32]*constructor{}, byName: map[string]*constructor{}, methods: map[string]*constructor{}}
	methods := false
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		switch l {
		case "---functions---":
			methods = true
			continue
		case "---types---":
			methods = false
			continue
		}
		if l == "" || strings.HasPrefix(l, "//") || strings.HasPrefix(l, "vector#") {
			continue
		}
		m := lineRe.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf("not a line of a schema: %q", l)
		}
		id, err := strconv.ParseUint(m[2], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", l, err)
		}
		c := &constructor{name: m[1], id: uint32(id), result: strings.TrimSpace(m[4])}
		for _, tok := range strings.Fields(m[3]) {
			if strings.HasPrefix(tok, "{") {
				continue
			}
			f, err := parseField(tok)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", l, err)
			}
			c.fields = append(c.fields, f)
		}
		if methods {
			s.methods[c.name] = c
			continue
		}
		if other := s.byID[c.id]; other != nil {
			return nil, fmt.Errorf("%s and %s have one id %08x", other.name, c.name, c.id)
		}
		s.byID[c.id] = c
		s.byName[c.name] = c
	}
	return s, nil
}

func parseField(tok string) (field, error) {
	name, typ, ok := strings.Cut(tok, ":")
	if !ok || typ == "" {
		return field{}, fmt.Errorf("field %q", tok)
	}
	f := field{name: name}
	if typ == "#" {
		f.typ = "#"
		return f, nil
	}
	if cond, rest, ok := strings.Cut(typ, "?"); ok {
		word, bit, ok := strings.Cut(cond, ".")
		if !ok {
			return field{}, fmt.Errorf("condition %q", cond)
		}
		n, err := strconv.ParseUint(bit, 10, 5)
		if err != nil {
			return field{}, fmt.Errorf("condition %q: %w", cond, err)
		}
		f.flagWord, f.flagBit = word, uint(n)
		typ = rest
	}
	if strings.HasPrefix(typ, "Vector<") && strings.HasSuffix(typ, ">") {
		f.vector = true
		typ = typ[len("Vector<") : len(typ)-1]
	} else if strings.HasPrefix(typ, "vector<") && strings.HasSuffix(typ, ">") {
		f.vector, f.bare = true, true
		typ = typ[len("vector<") : len(typ)-1]
	}
	if typ == "" {
		return field{}, fmt.Errorf("field %q", tok)
	}
	f.typ = typ
	return f, nil
}

// UnknownConstructorError is a constructor the schema does not have: the
// client of the layer could not have read the body.
type UnknownConstructorError struct {
	ID     uint32
	Offset int    // of the id in the body it was read from
	Path   string // the fields that lead to it, "" for the body itself
}

func (e *UnknownConstructorError) Error() string {
	return fmt.Sprintf("constructor %08x at %d (%s) is not in the schema", e.ID, e.Offset, pathName(e.Path))
}

func pathName(path string) string {
	if path == "" {
		return "the body"
	}
	return path
}

type reader struct {
	b   []byte
	off int
}

func (r *reader) take(n int, path string) ([]byte, error) {
	if n < 0 || len(r.b)-r.off < n {
		return nil, fmt.Errorf("%s at %d: %d bytes wanted, %d left: %w", pathName(path), r.off, n, len(r.b)-r.off, io.ErrUnexpectedEOF)
	}
	b := r.b[r.off : r.off+n]
	r.off += n
	return b, nil
}

func (r *reader) uint32(path string) (uint32, error) {
	b, err := r.take(4, path)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

// bytes reads a TL string: its length in one byte or, after 254, in three,
// then the bytes, padded to a multiple of four.
func (r *reader) bytes(path string) ([]byte, error) {
	head, err := r.take(1, path)
	if err != nil {
		return nil, err
	}
	n, used := int(head[0]), 1
	switch head[0] {
	case 254:
		l, err := r.take(3, path)
		if err != nil {
			return nil, err
		}
		n, used = int(l[0])|int(l[1])<<8|int(l[2])<<16, 4
	case 255:
		return nil, fmt.Errorf("%s at %d: a string length of 255", pathName(path), r.off-1)
	}
	b, err := r.take(n, path)
	if err != nil {
		return nil, err
	}
	if pad := (4 - (used+n)%4) % 4; pad != 0 {
		if _, err := r.take(pad, path); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (r *reader) end(path string) error {
	if r.off != len(r.b) {
		return fmt.Errorf("%s: %d bytes after the end of the object at %d", pathName(path), len(r.b)-r.off, r.off)
	}
	return nil
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// object reads one boxed object. want is the type it must be of, "" for any.
func (s *Schema) object(r *reader, want, path string) error {
	at := r.off
	id, err := r.uint32(path)
	if err != nil {
		return err
	}
	c := s.byID[id]
	if c == nil {
		return &UnknownConstructorError{ID: id, Offset: at, Path: path}
	}
	if want != "" && c.result != want {
		return fmt.Errorf("%s at %d: %s is a %s, not a %s", pathName(path), at, c.name, c.result, want)
	}
	return s.fields(r, c, path)
}

// fields reads the fields of an object of the constructor c, whose id has been
// read or, for a bare object, is not written.
func (s *Schema) fields(r *reader, c *constructor, path string) error {
	here := join(path, c.name)
	flags := map[string]uint32{}
	for i := range c.fields {
		f := &c.fields[i]
		name := join(here, f.name)
		if f.typ == "#" {
			v, err := r.uint32(name)
			if err != nil {
				return err
			}
			flags[f.name] = v
			continue
		}
		if f.flagWord != "" {
			word, ok := flags[f.flagWord]
			if !ok {
				return fmt.Errorf("%s: its condition %s comes before the word", name, f.flagWord)
			}
			if word&(1<<f.flagBit) == 0 {
				continue
			}
		}
		var err error
		if f.vector {
			err = s.vector(r, f.typ, name, f.bare)
		} else {
			err = s.value(r, f.typ, name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// vector reads a vector of typ; a bare one has no id of its own.
func (s *Schema) vector(r *reader, typ, path string, bare bool) error {
	at := r.off
	if !bare {
		id, err := r.uint32(path)
		if err != nil {
			return err
		}
		if id != idVector {
			return fmt.Errorf("%s at %d: %08x where a vector begins", pathName(path), at, id)
		}
	}
	n, err := r.uint32(path)
	if err != nil {
		return err
	}
	if int64(n) > int64(len(r.b)-r.off) {
		return fmt.Errorf("%s at %d: a vector of %d in %d bytes: %w", pathName(path), at, n, len(r.b)-r.off, io.ErrUnexpectedEOF)
	}
	for i := uint32(0); i < n; i++ {
		if err := s.value(r, typ, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) value(r *reader, typ, path string) error {
	var err error
	switch typ {
	case "true":
	case "int":
		_, err = r.take(4, path)
	case "long", "double":
		_, err = r.take(8, path)
	case "int128":
		_, err = r.take(16, path)
	case "int256":
		_, err = r.take(32, path)
	case "string", "bytes":
		_, err = r.bytes(path)
	default:
		if strings.ContainsAny(typ, "!<%") || typ == "X" || typ == "Object" {
			return fmt.Errorf("%s: a field of type %s cannot be read by the schema", pathName(path), typ)
		}
		if c := s.byName[typ]; c != nil {
			// A bare object (future_salt in future_salts): the
			// constructor is the type, and its id is not written.
			return s.fields(r, c, path)
		}
		err = s.object(r, typ, path)
	}
	return err
}

// CheckObject reads b as one boxed object of the layer, whatever its type, and
// as nothing more: an unknown constructor anywhere in it, a constructor of
// another type than its field has, a body that ends early or goes on after the
// object are errors.
func (s *Schema) CheckObject(b []byte) error {
	r := &reader{b: b}
	if err := s.object(r, "", ""); err != nil {
		return err
	}
	return r.end("")
}

// CheckResult reads b as the answer of a method of the layer, by the type the
// schema gives it; an answer may be a bare vector ("Vector<long>"), which
// CheckObject cannot tell from anything else.
func (s *Schema) CheckResult(method string, b []byte) error {
	m := s.methods[method]
	if m == nil {
		return fmt.Errorf("the schema has no method %s", method)
	}
	r := &reader{b: b}
	var err error
	if strings.HasPrefix(m.result, "Vector<") && strings.HasSuffix(m.result, ">") {
		err = s.vector(r, m.result[len("Vector<"):len(m.result)-1], "", false)
	} else {
		err = s.value(r, m.result, "")
	}
	if err != nil {
		return err
	}
	return r.end("")
}

// CheckMessage reads b as the body of one message of a session: a container
// of messages, a gzip_packed, an rpc_result, a service message or an API
// object (an update). method names the request an rpc_result in it answers,
// so that its answer is read by its type; with "" the answer is read as an
// object, which a bare vector is not.
func (s *Schema) CheckMessage(b []byte, method string) error {
	if len(b) < 4 {
		return fmt.Errorf("a body of %d bytes: %w", len(b), io.ErrUnexpectedEOF)
	}
	r := &reader{b: b, off: 4}
	switch id := binary.LittleEndian.Uint32(b); id {
	case idMsgContainer:
		n, err := r.uint32("msg_container")
		if err != nil {
			return err
		}
		for i := uint32(0); i < n; i++ {
			path := fmt.Sprintf("msg_container[%d]", i)
			if _, err := r.take(12, path); err != nil { // msg_id:long seqno:int
				return err
			}
			size, err := r.uint32(path)
			if err != nil {
				return err
			}
			body, err := r.take(int(size), path)
			if err != nil {
				return err
			}
			if err := s.CheckMessage(body, method); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return r.end("msg_container")
	case idGzipPacked:
		body, err := unpack(r)
		if err != nil {
			return err
		}
		return s.CheckMessage(body, method)
	case idRPCResult:
		if _, err := r.take(8, "rpc_result"); err != nil { // req_msg_id:long
			return err
		}
		result := b[r.off:]
		if len(result) >= 4 && binary.LittleEndian.Uint32(result) == idGzipPacked {
			inner := &reader{b: result, off: 4}
			unpacked, err := unpack(inner)
			if err != nil {
				return err
			}
			result = unpacked
		}
		if len(result) >= 4 && transport.byID[binary.LittleEndian.Uint32(result)] != nil {
			// rpc_error, or the answer of rpc_drop_answer.
			return transport.CheckObject(result)
		}
		if method == "" {
			return s.CheckObject(result)
		}
		return s.CheckResult(method, result)
	default:
		if transport.byID[id] != nil {
			return transport.CheckObject(b)
		}
		return s.CheckObject(b)
	}
}

// unpack reads the packed_data of a gzip_packed whose id r has passed, to the
// end of r.
func unpack(r *reader) ([]byte, error) {
	packed, err := r.bytes("gzip_packed")
	if err != nil {
		return nil, err
	}
	if err := r.end("gzip_packed"); err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, fmt.Errorf("gzip_packed: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(z, maxUnpacked+1))
	if err != nil {
		return nil, fmt.Errorf("gzip_packed: %w", err)
	}
	if len(body) > maxUnpacked {
		return nil, fmt.Errorf("gzip_packed: more than %d bytes", maxUnpacked)
	}
	return body, nil
}
