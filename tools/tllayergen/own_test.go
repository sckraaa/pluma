package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var schemaIDRe = regexp.MustCompile(`^[\w.]+#([0-9a-f]+)\s`)

func readSchema(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("schema", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// layerSchemas are the schemas of the layers, by layer.
func layerSchemas(t *testing.T) map[int][]item {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("schema", "api_*.tl"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no layer schemas: %v", err)
	}
	layers := map[int][]item{}
	for _, path := range paths {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "api_"), ".tl"))
		if err != nil {
			t.Fatal(err)
		}
		items, err := parseSchema(readSchema(t, filepath.Base(path)))
		if err != nil {
			t.Fatal(err)
		}
		layers[n] = items
	}
	return layers
}

// The id of an own line is computed the way Telegram's are: the rule gives
// back every id of every layer's schema, generic wrappers, bytes and vectors
// of bytes included, and then the ids pluma_own.tl carries.
func TestOwnIDsAreCRC32(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("schema", "api_*.tl"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no layer schemas: %v", err)
	}
	for _, path := range paths {
		checked := 0
		for _, l := range strings.Split(readSchema(t, filepath.Base(path)), "\n") {
			m := schemaIDRe.FindStringSubmatch(l)
			if m == nil || strings.HasPrefix(l, "vector#") {
				continue
			}
			want, err := strconv.ParseUint(m[1], 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			if got := constructorID(l); got != uint32(want) {
				t.Errorf("%s: %08x for %q", path, got, l)
			}
			checked++
		}
		if checked < 2000 {
			t.Errorf("%s: only %d lines with an id", path, checked)
		}
	}

	own, err := parseOwn(readSchema(t, "pluma_own.tl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(own) == 0 {
		t.Fatal("pluma_own.tl has no line")
	}
	for _, l := range strings.Split(readSchema(t, "pluma_own.tl"), "\n") {
		if m := schemaIDRe.FindStringSubmatch(l); m != nil && fmt.Sprintf("%08x", constructorID(l)) != m[1] {
			t.Errorf("%08x for %q", constructorID(l), l)
		}
	}
}

func TestCanonical(t *testing.T) {
	for line, want := range map[string]string{
		"boolFalse#bc799737 = Bool;": "boolFalse = Bool",
		"inputMediaPlumaTrack flags:# id:long start_ts:flags.0?int = InputMedia;":                                 "inputMediaPlumaTrack flags:# id:long start_ts:flags.0?int = InputMedia",
		"plumaMusic.lyrics#1 flags:# synced:flags.0?true lines:Vector<PlumaMusicLyricsLine> = plumaMusic.Lyrics;": "plumaMusic.lyrics flags:# lines:Vector PlumaMusicLyricsLine = plumaMusic.Lyrics",
		"x#1 bytes:bytes hash:flags.1?bytes parts:Vector<bytes> = X;":                                             "x bytes:string hash:flags.1?string parts:Vector bytes = X",
		"invokeAfterMsg#cb9f372d {X:Type} msg_id:long query:!X = X;":                                              "invokeAfterMsg X:Type msg_id:long query:!X = X",
	} {
		if got := canonical(line); got != want {
			t.Errorf("%q:\n got %q\nwant %q", line, got, want)
		}
	}
}

// withID gives a line the id TL computes for it, as pluma_own.tl carries it.
func withID(line string) string {
	name, rest, _ := strings.Cut(line, " ")
	return fmt.Sprintf("%s#%08x %s", name, constructorID(line), rest)
}

const musicHeader = "// capability: music 1\n"

func TestParseOwn(t *testing.T) {
	good := withID("plumaMusicFilterAll = PlumaMusicFilter;")
	own, err := parseOwn(musicHeader + good + "\n---functions---\n" + withID("plumaMusic.clearHistory = Bool;") + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 2 || own[0].cap != (capability{"music", 1}) || own[0].isMethod || !own[1].isMethod || own[1].line != 4 {
		t.Fatalf("%+v", own)
	}

	for name, c := range map[string]struct{ text, want string }{
		// The predicate left out of the table of capabilities: a line that
		// no header covers cannot be generated.
		"no capability":         {good + "\n", "has no capability"},
		"header after the line": {good + "\n" + musicHeader, "has no capability"},
		"unknown capability":    {"// capability: video 1\n" + good + "\n", `unknown capability "video"`},
		"version 0":             {"// capability: music 0\n" + good + "\n", "not a number from 1"},
		"no version":            {"// capability: music one\n" + good + "\n", "not a number from 1"},
		"no id":                 {musicHeader + "plumaMusicFilterAll = PlumaMusicFilter;\n", "must carry its id: plumaMusicFilterAll#"},
		"another id":            {musicHeader + "plumaMusicFilterAll#11111111 = PlumaMusicFilter;\n", "must carry its id: plumaMusicFilterAll#"},
		"generic":               {musicHeader + withID("plumaInvoke {X:Type} query:!X = X;") + "\n", "is generic"},
		"not a line":            {musicHeader + "plumaMusicFilterAll\n", "not a line of a schema"},
	} {
		_, err := parseOwn(c.text)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestCheckOwn(t *testing.T) {
	layer, err := parseSchema(`messageMediaEmpty#3ded6320 = MessageMedia;
messageMediaPhoto#695150d7 flags:# photo:flags.0?Photo = MessageMedia;
messageEntityBold#bd610bc9 offset:int length:int = MessageEntity;
`)
	if err != nil {
		t.Fatal(err)
	}
	// A layer that took the mark of Pluma's own names, in a method and in a
	// constructor.
	marked := map[string][]item{}
	for name, text := range map[string]string{
		"a method":      "---functions---\nmessages.getPlumaThing#11111111 = Bool;\n",
		"a constructor": "plumage#22222222 = Bird;\n",
		"a type":        "feather#33333333 = PlumaBird;\n",
	} {
		marked[name] = mustParseLoose(t, text)
	}
	codec := &generator{
		table:    map[string]map[int]uint32{"plumaOld": {233: 0x22222222}, "plumaMusicAlbum": {233: constructorID("plumaMusicAlbum id:long = PlumaMusicAlbum;")}},
		byID:     map[uint32]string{constructorID("plumaTaken = PlumaTaken;"): "somethingElse"},
		messages: map[string]*protoMessage{"PlumaMusic_Home": {}},
	}
	for name, c := range map[string]struct {
		lines []string
		want  string // "" for lines that pass
		layer []item // a second layer of the run
	}{
		"a constructor":        {lines: []string{"plumaMusicTrack id:long title:string cover:flags.0?Photo file:flags.1?Document users:Vector<User> = PlumaMusicTrack;"}},
		"a media":              {lines: []string{"plumaMusicTrack id:long = PlumaMusicTrack;", "messageMediaPlumaTrack track:PlumaMusicTrack = MessageMedia;"}},
		"the codec's own line": {lines: []string{"plumaMusicAlbum id:long = PlumaMusicAlbum;"}},
		"a method's url":       {lines: []string{"---functions---", "plumaMusic.importByUrl url:string = Bool;"}},

		"no pluma in the name":  {lines: []string{"musicTrack id:long = PlumaMusicTrack;"}, want: `has "pluma" in it`},
		"no pluma in the type":  {lines: []string{"plumaMusicTrack id:long = MusicTrack;"}, want: `no type of a layer`},
		"a name of a layer":     {lines: []string{"---functions---", "messages.getPlumaThing id:long = Bool;"}, want: "layer 234 has this name", layer: marked["a method"]},
		"an id of a layer":      {lines: []string{"plumaCopy#3ded6320 = PlumaCopy;"}, want: "is messageMediaEmpty of a layer"},
		"a name twice":          {lines: []string{"plumaTwice = PlumaTwice;", "plumaTwice#00000001 id:long = PlumaTwice;"}, want: "has this name"},
		"an id of the codec":    {lines: []string{"plumaTaken = PlumaTaken;"}, want: "the codec has its id"},
		"a line changed":        {lines: []string{"plumaOld id:long = PlumaOld;"}, want: "a changed line is a new constructor"},
		"one class, two names":  {lines: []string{"plumaMusicArtist id:long = PlumaMusicArtist;", "plumaMusic.artist artist:PlumaMusicArtist = plumaMusic.Artist;"}, want: "its class TLPlumaMusicArtist is the class of plumaMusicArtist"},
		"a class of the codec":  {lines: []string{"plumaMusic.album album:PlumaMusicAlbum = plumaMusic.Album;"}, want: "its class TLPlumaMusicAlbum is the class of plumaMusicAlbum"},
		"a type of the codec":   {lines: []string{"plumaMusic.home = plumaMusic_Home;"}, want: "in Go, as PlumaMusic_Home is"},
		"url":                   {lines: []string{"plumaMusicTrack id:long url:string = PlumaMusicTrack;"}, want: "the field url holds an address"},
		"cover_url":             {lines: []string{"plumaMusicTrack id:long cover_url:flags.0?string = PlumaMusicTrack;"}, want: "the field cover_url holds an address"},
		"links":                 {lines: []string{"plumaMusicArtist id:long links:Vector<string> = PlumaMusicArtist;"}, want: "the field links holds an address"},
		"a web document":        {lines: []string{"plumaMusicArtist id:long site:WebDocument = PlumaMusicArtist;"}, want: "the field site holds an address"},
		"a vector of web pages": {lines: []string{"plumaMusicArtist id:long pages:Vector<WebPage> = PlumaMusicArtist;"}, want: "the field pages holds an address"},
		"an entity":             {lines: []string{"plumaMusicLyricsLine text:string entities:Vector<MessageEntity> = PlumaMusicLyricsLine;"}, want: "the field entities is a MessageEntity"},
		"a type of nobody":      {lines: []string{"plumaMusicLyricsLine text:string page:Page = PlumaMusicLyricsLine;"}, want: "the field page is a Page"},
		"a method's entity":     {lines: []string{"---functions---", "plumaMusic.note entities:Vector<MessageEntity> = Bool;"}},

		"pluma in a method of a layer":      {lines: []string{"plumaMusicFilterAll = PlumaMusicFilter;"}, want: "layer 234 has messages.getPlumaThing = Bool with \"pluma\" in it", layer: marked["a method"]},
		"pluma in a constructor of a layer": {lines: []string{"plumaMusicFilterAll = PlumaMusicFilter;"}, want: "layer 234 has plumage = Bird with \"pluma\" in it", layer: marked["a constructor"]},
		"pluma in a type of a layer":        {lines: []string{"plumaMusicFilterAll = PlumaMusicFilter;"}, want: "layer 234 has feather = PlumaBird with \"pluma\" in it", layer: marked["a type"]},
		"PLUMA is not the mark":             {lines: []string{"PLUMAThing = PlumaThing;"}, want: `has "pluma" in it`},
	} {
		text := musicHeader
		for _, l := range c.lines {
			if strings.HasPrefix(l, "---") || schemaIDRe.MatchString(l) {
				text += l + "\n"
			} else {
				text += withID(l) + "\n"
			}
		}
		// A line with a made-up id is past parseOwn's check of ids: take
		// the items as checkOwn would get them.
		own, err := parseOwn(text)
		if err != nil {
			own = nil
			for i, it := range mustParseLoose(t, text) {
				own = append(own, ownItem{item: it, cap: capability{"music", 1}, line: i + 2})
			}
		}
		layers := map[int][]item{233: layer}
		if c.layer != nil {
			layers[234] = c.layer
		}
		err = checkOwn(own, layers, codec)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}

	own, err := parseOwn(musicHeader + withID("plumaMusicFilterAll = PlumaMusicFilter;") + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkOwn(own, map[int][]item{231: layer}, nil); err == nil || !strings.Contains(err.Error(), "layer 231 is below 232") {
		t.Errorf("a layer below the first: %v", err)
	}
}

func mustParseLoose(t *testing.T, text string) []item {
	t.Helper()
	items, err := parseSchema(text)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// Pluma's own lines fit every layer: no layer has one of their names or ids,
// none holds an address. A layer that takes a name fails here before the
// generator is run on it.
func TestOwnFitsEveryLayer(t *testing.T) {
	own, err := parseOwn(readSchema(t, "pluma_own.tl"))
	if err != nil {
		t.Fatal(err)
	}
	layers := layerSchemas(t)
	if err := checkOwn(own, layers, nil); err != nil {
		t.Fatal(err)
	}
	constructors, methods := 0, 0
	for i := range own {
		if own[i].isMethod {
			methods++
		} else {
			constructors++
		}
		if own[i].cap != (capability{"music", 1}) && own[i].cap != (capability{"music", 2}) {
			t.Errorf("%s: capability %+v", own[i].name, own[i].cap)
		}
	}
	if constructors != 50 || methods != 26 {
		t.Errorf("%d constructors and %d methods: a changed schema is a new version of the capability (see the head of pluma_own.tl)", constructors, methods)
	}
}

// The table of capabilities has every own constructor and no method.
func TestOwnCapabilities(t *testing.T) {
	own, err := parseOwn(musicHeader + withID("plumaMusicFilterTracks = PlumaMusicFilter;") + "\n" + withID("plumaMusic.home hash:long = plumaMusic.Home;") + "\n---functions---\n" + withID("plumaMusic.clearHistory = Bool;") + "\n")
	if err != nil {
		t.Fatal(err)
	}
	src, err := ownCapabilities(own)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mtproto.Predicate_plumaMusicFilterTracks: {capMusic, 1},", "mtproto.Predicate_plumaMusic_home:"} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("no %q in\n%s", want, src)
		}
	}
	if bytes.Contains(src, []byte("clearHistory")) {
		t.Errorf("a method is in the table:\n%s", src)
	}
}

// codecFiles are the files the generator rewrites.
var codecFiles = []string{
	"class_name_registers.go", "class_id_registers.tl.go", "schema.tl.crc32.proto", "schema.tl.crc32_helper.pb.go",
	"schema.tl.sync.proto", "schema.tl.sync_service.proto", "codec_schema.tl.pb.go",
}

// The codec in the repository is what the generator makes of the schemas in
// the repository: a run on a copy of it changes no byte, of the codec and of
// the table of capabilities, and neither does a second one. A schema changed
// without the generator being run, or a generator that adds something every
// time, fails here.
func TestOwnSecondRunChangesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("rewrites a copy of the codec")
	}
	codec := filepath.Join("..", "..", "third_party", "teamgram-proto", "mtproto")
	capabilities := filepath.Join("..", "..", "pkg", "layercompat", "own_predicates.go")
	dir := t.TempDir()
	want := map[string][]byte{}
	for _, name := range codecFiles {
		b, err := os.ReadFile(filepath.Join(codec, name))
		if err != nil {
			t.Fatal(err)
		}
		want[name] = b
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantCaps, err := os.ReadFile(capabilities)
	if err != nil {
		t.Fatal(err)
	}

	var schemas []string
	for layer := firstOwnLayer; ; layer++ {
		path := filepath.Join("schema", fmt.Sprintf("api_%d.tl", layer))
		if _, err := os.Stat(path); err != nil {
			break
		}
		schemas = append(schemas, fmt.Sprintf("%d=%s", layer, path))
	}
	if len(schemas) < 6 {
		t.Fatalf("the schemas of %d layers", len(schemas))
	}
	out := filepath.Join(dir, "own_predicates.go")
	for run := 1; run <= 2; run++ {
		g, err := runOnCopy(dir, schemas, out)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if g.stats.added != 0 || g.stats.changed != 0 || g.stats.flags != 0 || g.stats.entries != 0 {
			t.Errorf("run %d added %+v", run, g.stats)
		}
		for _, name := range codecFiles {
			got, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want[name]) {
				t.Errorf("run %d changed %s: %d bytes, were %d", run, name, len(got), len(want[name]))
			}
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, wantCaps) {
			t.Errorf("run %d: the table of capabilities is not the one in the repository:\n%s", run, got)
		}
	}
}

func runOnCopy(dir string, schemas []string, out string) (*generator, error) {
	return run(dir, schemas, filepath.Join("schema", "pluma.tl"), filepath.Join("schema", "pluma_own.tl"), out)
}
