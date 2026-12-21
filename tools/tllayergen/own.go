package main

import (
	"bytes"
	"fmt"
	"go/format"
	"hash/crc32"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Pluma's own constructors and methods (-own, schema/pluma_own.tl, ADR 0077
// §6) are whole lines Telegram's schema does not have. They are added to every
// layer of the run as if the layer had them, so the codec writes and reads
// them on each; which sessions may receive them is decided by the capability
// of their section, in pkg/layercompat, from the table written to -own-out.

// firstOwnLayer is the lowest layer the own lines are added to: the oldest one
// a client that can know them is built on.
const firstOwnLayer = 232

// capabilities are the names a section header may give. A new one needs its
// initConnection param and its field of layercompat.Caps.
var capabilities = map[string]bool{"music": true}

type capability struct {
	name    string
	version int
}

type ownItem struct {
	item
	cap  capability
	line int // in the file, from 1
}

var (
	capabilityRe = regexp.MustCompile(`^//\s*capability:\s*(\S+)\s+(\S+)\s*$`)
	ownLineRe    = regexp.MustCompile(`^([\w.]+)(#[0-9a-f]*)?(\s.*)?=\s*(.+);$`)
	idInLineRe   = regexp.MustCompile(`^([\w.]+)#[0-9a-f]*`)
	trueFlagRe   = regexp.MustCompile(` \w+:\w+\.\d+\?true`)
	bytesRe      = regexp.MustCompile(`([:?])bytes( |$)`)
	spacesRe     = regexp.MustCompile(`\s+`)
)

// canonical is the text a constructor's id is the CRC32 of: the line without
// its id and its ";", "bytes" of a field written "string", the angle brackets
// as spaces, the braces dropped, and no "flags.N?true" field, which is why a
// new true flag keeps the id of its line.
func canonical(line string) string {
	l := strings.TrimSpace(line)
	l = strings.TrimSpace(strings.TrimSuffix(l, ";"))
	l = idInLineRe.ReplaceAllString(l, "$1")
	l = bytesRe.ReplaceAllString(l, "${1}string$2")
	l = strings.NewReplacer("<", " ", ">", " ", "{", "", "}", "").Replace(l)
	l = trueFlagRe.ReplaceAllString(l, "")
	return strings.TrimSpace(spacesRe.ReplaceAllString(l, " "))
}

// constructorID is the id TL gives a line.
func constructorID(line string) uint32 {
	return crc32.ChecksumIEEE([]byte(canonical(line)))
}

// parseOwn reads the file of Pluma's own lines. Each line is under the header
// of its capability and carries the id TL gives it.
func parseOwn(text string) ([]ownItem, error) {
	var (
		own     []ownItem
		current *capability
		section = "---types---"
	)
	for n, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		at := func(format string, args ...any) error {
			return fmt.Errorf("line %d: %s", n+1, fmt.Sprintf(format, args...))
		}
		if m := capabilityRe.FindStringSubmatch(l); m != nil {
			version, err := strconv.Atoi(m[2])
			if err != nil || version < 1 {
				return nil, at("capability %s: the version %q is not a number from 1", m[1], m[2])
			}
			if !capabilities[m[1]] {
				return nil, at("unknown capability %q", m[1])
			}
			current = &capability{name: m[1], version: version}
			continue
		}
		switch {
		case l == "---functions---" || l == "---types---":
			section = l
			continue
		case l == "" || strings.HasPrefix(l, "//"):
			continue
		}
		m := ownLineRe.FindStringSubmatch(l)
		if m == nil {
			return nil, at("not a line of a schema: %q", l)
		}
		name := m[1]
		if current == nil {
			return nil, at("%s has no capability: it is above the first \"// capability: <name> <version>\"", name)
		}
		if strings.ContainsAny(l, "!{") {
			return nil, at("%s is generic", name)
		}
		want := constructorID(l)
		if m[2] != fmt.Sprintf("#%08x", want) {
			return nil, at("%s must carry its id: %s#%08x", name, name, want)
		}
		items, err := parseSchema(section + "\n" + l + "\n")
		if err != nil {
			return nil, at("%v", err)
		}
		if len(items) != 1 {
			return nil, at("not a line of a schema: %q", l)
		}
		own = append(own, ownItem{item: items[0], cap: *current, line: n + 1})
	}
	return own, nil
}

// addressNames are the words of a field name that say it holds an address,
// addressTypes the types that carry one.
var (
	addressNames = map[string]bool{
		"url": true, "urls": true, "uri": true, "link": true, "links": true,
		"href": true, "host": true, "domain": true, "endpoint": true,
	}
	addressTypes = map[string]bool{
		"WebDocument": true, "WebPage": true, "InputWebDocument": true, "InputWebFileLocation": true,
	}
)

// addressField says whether a field would give a client an address to go to.
func addressField(f *field) bool {
	if addressTypes[f.typ] {
		return true
	}
	for _, word := range strings.Split(strings.ToLower(f.name), "_") {
		if addressNames[word] {
			return true
		}
	}
	return false
}

// plainTypes are the types of a field that hold no object, foreignTypes the
// types of Telegram a field of an own constructor may have: the ones that are
// known to send a client nowhere but to Pluma. Another one is added here after
// its constructors were read for addresses (MessageEntity, KeyboardButton,
// Page and BotApp carry them).
var (
	plainTypes = map[string]bool{
		"#": true, "true": true, "Bool": true, "int": true, "long": true, "double": true, "string": true, "bytes": true,
	}
	foreignTypes = map[string]bool{"Photo": true, "Document": true, "User": true}
)

// hasPluma is the mark of a name of Pluma's own, in the two spellings
// layercompat.isOwn looks for.
func hasPluma(name string) bool {
	return strings.Contains(name, "pluma") || strings.Contains(name, "Pluma")
}

func keyOfName(name string) string { return strings.ReplaceAll(name, ".", "_") }

// checkOwn checks Pluma's own lines against the schemas of the layers of the
// run and against the codec (g; nil: the schemas alone). It refuses
//
//   - a layer below firstOwnLayer;
//   - a name without "pluma", and a new type without it: the mark by which
//     layercompat keeps an own constructor it has no capability for from
//     every session;
//   - a name or an id a layer has, or the codec has for something else. A
//     line changed after clients learnt it gets here too: its old id is in
//     the codec under its name;
//   - two names that give one name in Go, where "plumaMusicAlbum" and
//     "plumaMusic.album" are the same class;
//   - a field of a constructor that holds an address (ADR 0077 §12), by its
//     name or its type, and a field of a type of Telegram that is not in
//     foreignTypes. Methods are not checked: their arguments come from the
//     client;
//   - a layer that has "pluma" in a name or a type of its own: layercompat
//     would keep that constructor from every session.
func checkOwn(own []ownItem, layers map[int][]item, g *generator) error {
	layerNames := map[string]int{}
	layerIDs := map[uint32]string{}
	layerTypes := map[string]bool{}
	ownTypes := map[string]bool{}
	for i := range own {
		if !own[i].isMethod {
			ownTypes[own[i].result] = true
		}
	}
	for n, items := range layers {
		if n < firstOwnLayer {
			return fmt.Errorf("layer %d is below %d, the first with Pluma's own constructors", n, firstOwnLayer)
		}
		for i := range items {
			layerNames[items[i].name] = n
			layerIDs[items[i].id] = items[i].name
			if !items[i].isMethod {
				layerTypes[items[i].result] = true
			}
		}
	}
	goNames := map[string]string{} // the Go name of a class or of a type -> its TL name
	if g != nil {
		for key := range g.table {
			goNames[tlName(key)] = key
		}
		for msg := range g.messages {
			if !strings.HasPrefix(msg, "TL_") {
				goNames[goCamel(msg)] = msg
			}
		}
	}
	names := map[string]int{}
	ids := map[uint32]string{}
	for i := range own {
		o := &own[i]
		at := func(format string, args ...any) error {
			return fmt.Errorf("line %d: %s: %s", o.line, o.name, fmt.Sprintf(format, args...))
		}
		key := keyOfName(o.name)
		if !hasPluma(o.name) {
			return at("a name of Pluma's own has \"pluma\" in it")
		}
		if n, ok := layerNames[o.name]; ok {
			return at("layer %d has this name", n)
		}
		if name, ok := layerIDs[o.id]; ok {
			return at("its id %08x is %s of a layer", o.id, name)
		}
		if line, ok := names[o.name]; ok {
			return at("line %d has this name", line)
		}
		if name, ok := ids[o.id]; ok {
			return at("its id %08x is the id of %s", o.id, name)
		}
		names[o.name] = o.line
		ids[o.id] = o.name
		if g != nil {
			if other, ok := g.byID[o.id]; ok && other != key {
				return at("the codec has its id %08x as %s", o.id, other)
			}
			for _, id := range g.table[key] {
				if id != o.id {
					return at("the codec has it with the id %08x: a changed line is a new constructor, under a new name and the next version of its capability", id)
				}
			}
		}
		class := tlName(key)
		if other, ok := goNames[class]; ok && other != key {
			return at("its class %s is the class of %s", class, strings.ReplaceAll(other, "_", "."))
		}
		goNames[class] = key
		if o.isMethod {
			continue
		}
		if !layerTypes[o.result] {
			if !hasPluma(o.result) {
				return at("its type %s is no type of a layer and has no \"pluma\" in it", o.result)
			}
			typ := protoTypeName(o.result)
			if other, ok := goNames[goCamel(typ)]; ok && other != typ {
				return at("its type %s is %s in Go, as %s is", o.result, goCamel(typ), other)
			}
			goNames[goCamel(typ)] = typ
		}
		for j := range o.fields {
			f := &o.fields[j]
			if addressField(f) {
				return at("the field %s holds an address: a client talks only to Pluma, a cover is a Photo and a file a Document", f.name)
			}
			if !plainTypes[f.typ] && !ownTypes[f.typ] && !foreignTypes[f.typ] {
				return at("the field %s is a %s, which is neither a type of Pluma's own nor one of Telegram known to hold no address", f.name, f.typ)
			}
		}
	}
	for _, n := range sortedLayers(layers) {
		for _, it := range layers[n] {
			if hasPluma(it.name) || (!it.isMethod && hasPluma(it.result)) {
				return fmt.Errorf("layer %d has %s = %s with \"pluma\" in it: the mark of Pluma's own constructors is taken", n, it.name, it.result)
			}
		}
	}
	return nil
}

func sortedLayers(layers map[int][]item) []int {
	ns := make([]int, 0, len(layers))
	for n := range layers {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	return ns
}

// ownItems are the lines as a layer's schema would have them.
func ownItems(own []ownItem) []item {
	items := make([]item, len(own))
	for i := range own {
		items[i] = own[i].item
	}
	return items
}

// ownCapabilities is the Go source of the table layercompat filters by: the
// capability of every own constructor. Methods are not in it: a client sends
// them, it never receives one.
func ownCapabilities(own []ownItem) ([]byte, error) {
	sorted := make([]*ownItem, 0, len(own))
	for i := range own {
		if !own[i].isMethod {
			sorted = append(sorted, &own[i])
		}
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })
	var b bytes.Buffer
	b.WriteString(`// Code generated by tools/tllayergen from schema/pluma_own.tl. DO NOT EDIT.

package layercompat

import "github.com/teamgram/proto/mtproto"

// ownCapability is the capability a session must have declared to receive a
// constructor of Pluma's own, for every one of them.
var ownCapability = map[string]capability{
`)
	for _, o := range sorted {
		fmt.Fprintf(&b, "\tmtproto.Predicate_%s: {cap%s, %d},\n", keyOfName(o.name), upperFirst(o.cap.name), o.cap.version)
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}

func writeOwnCapabilities(path string, own []ownItem) error {
	src, err := ownCapabilities(own)
	if err != nil {
		return err
	}
	return os.WriteFile(path, src, 0o644) //nolint:gosec // G306: a generated source of the repository
}
