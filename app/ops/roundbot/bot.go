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

package main

import (
	"context"
	"crypto/md5" //nolint:gosec // inputFile.md5_checksum of the API
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/langpack"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
	"github.com/teamgram/teamgram-server/pkg/serverkey"
)

const (
	part = 512 << 10
	// bigFile is the size from which a file is uploaded with
	// upload.saveBigFilePart (core.telegram.org/api/files).
	bigFile = 10 << 20
	// maxFile is the largest video taken: what the server stores.
	maxFile = 4000 << 20
	// queueLimit is how many videos of one user wait at once.
	queueLimit = 20
	// pingEvery keeps the connection: the gateway closes one that is silent
	// for five minutes.
	pingEvery = time.Minute
	// jobAttempts is how many times a video is tried, each on a new
	// connection, when the connection breaks.
	jobAttempts = 3
	// tempPrefix starts the name of a directory with a video being done.
	tempPrefix = "video-"
)

// job is a video to convert.
type job struct {
	peer  *mtproto.InputPeer
	user  int64
	msgId int32
	doc   *mtproto.Document
	// random is the random_id of the answer: a repeated one after a broken
	// connection makes no second message.
	random int64
}

type bot struct {
	cfg    config
	client mtclient.Config
	token  string
	// lang is the language of a user, empty when it is not known.
	lang func(ctx context.Context, userId int64) string

	mu      sync.Mutex
	c       *mtclient.Client // the connection now, nil between two
	ready   chan struct{}    // closed when c is set
	jobs    []job            // the first is being done
	wake    chan struct{}
	waiting map[int64]int // the videos of each user not done yet
	pts     int32         // the updates taken
	saved   state         // as in the file
}

func newBot(cfg config, lang func(context.Context, int64) string) (*bot, error) {
	pem, err := os.ReadFile(cfg.keyFile)
	if err != nil {
		return nil, err
	}
	key, err := serverkey.ParsePublicKeyPEM(pem)
	if err != nil {
		return nil, err
	}
	token, err := os.ReadFile(cfg.tokenFile)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(cfg.dataDir, 0o700); err != nil {
		return nil, err
	}
	b := &bot{
		cfg:     cfg,
		client:  mtclient.Config{Addr: cfg.addr, PublicKey: key, DeviceModel: "roundbot"},
		lang:    lang,
		token:   strings.TrimSpace(string(token)),
		ready:   make(chan struct{}),
		wake:    make(chan struct{}, 1),
		waiting: map[int64]int{},
	}
	if err = b.load(); err != nil {
		return nil, err
	}
	b.pts = b.saved.Pts
	return b, nil
}

// run serves until ctx ends, connecting again whenever the connection breaks.
func (b *bot) run(ctx context.Context) error {
	go b.work(ctx)
	pause := time.Second
	for {
		started := time.Now()
		err := b.serve(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("roundbot: the connection: %v", err)
		if time.Since(started) > time.Minute {
			pause = time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		pause = min(pause*2, time.Minute)
	}
}

// serve signs in, takes what came while the bot was away and then the
// updates as they come, until the connection breaks.
func (b *bot) serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c, err := mtclient.Dial(ctx, b.client)
	if err != nil {
		return err
	}
	defer func() {
		b.setClient(nil)
		_ = c.Close()
	}()
	if _, err = c.Invoke(ctx, &mtproto.TLAuthImportBotAuthorization{
		Constructor: c.Constructor(mtproto.Predicate_auth_importBotAuthorization),
		ApiId:       1, ApiHash: "roundbot", BotAuthToken: b.token,
	}); err != nil {
		return fmt.Errorf("auth.importBotAuthorization: %w", err)
	}
	if err = b.catchUp(ctx, c); err != nil {
		return err
	}
	b.setClient(c)
	log.Print("roundbot: ready")
	go func() {
		t := time.NewTicker(pingEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pc, stop := context.WithTimeout(ctx, 30*time.Second)
				err := c.Ping(pc)
				stop()
				if err != nil {
					_ = c.Close() // serve ends, and connects again
					return
				}
			}
		}
	}()
	for {
		// Whatever came, the difference has it with its sender and nothing
		// missed: a bot of a hundred users can ask each time.
		if _, err := c.WaitUpdate(ctx, notable); err != nil {
			return err
		}
		if err = b.catchUp(ctx, c); err != nil {
			return err
		}
	}
}

// notable is whether an update may bring a message: not that someone is
// typing or online.
func notable(u *mtproto.Updates) bool {
	if u.GetPredicateName() != mtproto.Predicate_updateShort {
		return true
	}
	switch u.GetUpdate().GetPredicateName() {
	case mtproto.Predicate_updateUserTyping, mtproto.Predicate_updateUserStatus:
		return false
	}
	return true
}

// catchUp takes the messages since the pts the bot has seen; the first time
// ever, none.
func (b *bot) catchUp(ctx context.Context, c *mtclient.Client) error {
	b.mu.Lock()
	pts := b.pts
	b.mu.Unlock()
	if pts == 0 {
		o, err := c.Invoke(ctx, &mtproto.TLUpdatesGetState{Constructor: c.Constructor(mtproto.Predicate_updates_getState)})
		if err != nil {
			return fmt.Errorf("updates.getState: %w", err)
		}
		s, ok := o.(interface{ To_Updates_State() *mtproto.Updates_State })
		if !ok {
			return fmt.Errorf("updates.getState: %T", o)
		}
		b.seen(s.To_Updates_State().GetPts())
		return nil
	}
	for {
		o, err := c.Invoke(ctx, &mtproto.TLUpdatesGetDifference{
			Constructor: c.Constructor(mtproto.Predicate_updates_getDifference),
			Pts:         pts, Date: int32(time.Now().Unix()), //nolint:gosec // a unix time
		})
		if err != nil {
			return fmt.Errorf("updates.getDifference: %w", err)
		}
		v, ok := o.(interface {
			To_Updates_Difference() *mtproto.Updates_Difference
		})
		if !ok {
			return fmt.Errorf("updates.getDifference: %T", o)
		}
		d := v.To_Updates_Difference()
		b.take(ctx, c, d.GetNewMessages(), d.GetUsers())
		switch d.GetPredicateName() {
		case mtproto.Predicate_updates_differenceEmpty:
			return nil
		case mtproto.Predicate_updates_differenceTooLong:
			b.seen(d.GetPts())
			pts = d.GetPts()
		case mtproto.Predicate_updates_differenceSlice:
			b.seen(d.GetIntermediateState().GetPts())
			pts = d.GetIntermediateState().GetPts()
		default:
			b.seen(d.GetState().GetPts())
			return nil
		}
	}
}

// peerOf is the user who wrote m to the bot, nil when users does not have
// it.
func peerOf(m *mtproto.Message, users []*mtproto.User) *mtproto.InputPeer {
	id := m.GetFromId().GetUserId()
	if id == 0 {
		id = m.GetPeerId().GetUserId()
	}
	for _, u := range users {
		if u.GetId() == id {
			return mtproto.MakeTLInputPeerUser(&mtproto.InputPeer{UserId: id, AccessHash: u.GetAccessHash().GetValue()}).To_InputPeer()
		}
	}
	return nil
}

// videoOf is the video of a message: a video of any kind, or a file that
// looks like one. Whether it is is found when it is read.
func videoOf(m *mtproto.Message) *mtproto.Document {
	d := m.GetMedia().GetDocument()
	if d == nil {
		return nil
	}
	if strings.HasPrefix(d.GetMimeType(), "video/") {
		return d
	}
	for _, a := range d.GetAttributes() {
		switch a.GetPredicateName() {
		case mtproto.Predicate_documentAttributeVideo:
			return d
		case mtproto.Predicate_documentAttributeFilename:
			switch strings.ToLower(filepath.Ext(a.GetFileName())) {
			case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".3gp", ".ts", ".mts", ".wmv", ".flv", ".mpg", ".mpeg", ".gif":
				return d
			}
		}
	}
	return nil
}

// take queues the videos among the messages of private chats and answers the
// other ones.
func (b *bot) take(ctx context.Context, c *mtclient.Client, messages []*mtproto.Message, users []*mtproto.User) {
	b.mu.Lock()
	done := b.saved.Done
	b.mu.Unlock()
	for _, m := range messages {
		if m.GetId() <= done || m.GetOut() || m.GetPredicateName() != mtproto.Predicate_message || m.GetPeerId().GetUserId() == 0 {
			continue
		}
		peer := peerOf(m, users)
		if peer == nil {
			log.Print("roundbot: a message without its sender")
			continue
		}
		d := videoOf(m)
		switch {
		case d == nil:
			b.say(ctx, c, peer, 0, langpack.RoundBotHelp)
		case d.GetSize2_INT64() > maxFile:
			b.say(ctx, c, peer, m.GetId(), langpack.RoundBotFailed)
		case !b.push(job{peer: peer, user: peer.GetUserId(), msgId: m.GetId(), doc: d, random: randomId()}):
			b.say(ctx, c, peer, m.GetId(), langpack.RoundBotQueue)
		}
	}
}

func (b *bot) push(j job) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waiting[j.user] >= queueLimit {
		return false
	}
	b.waiting[j.user]++
	b.jobs = append(b.jobs, j)
	select {
	case b.wake <- struct{}{}:
	default:
	}
	return true
}

// work converts the videos one after another.
func (b *bot) work(ctx context.Context) {
	for {
		b.mu.Lock()
		var j *job
		if len(b.jobs) > 0 {
			j = &b.jobs[0]
		}
		b.mu.Unlock()
		if j == nil {
			select {
			case <-ctx.Done():
				return
			case <-b.wake:
			}
			continue
		}
		b.do(ctx, *j)
		if ctx.Err() != nil {
			return // it is not noted, and is taken again after the start
		}
		b.mu.Lock()
		b.jobs = b.jobs[1:]
		if b.waiting[j.user]--; b.waiting[j.user] <= 0 {
			delete(b.waiting, j.user)
		}
		b.saveLocked(j.msgId)
		b.mu.Unlock()
	}
}

func (b *bot) do(ctx context.Context, j job) {
	started := time.Now()
	dir, err := os.MkdirTemp(b.cfg.dataDir, tempPrefix)
	if err != nil {
		log.Printf("roundbot: %v", err)
		if c, cerr := b.connected(ctx); cerr == nil {
			b.say(ctx, c, j.peer, j.msgId, langpack.RoundBotFailed)
		}
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var (
		out string
		d   time.Duration
	)
	for attempt := 1; ; attempt++ {
		c, cerr := b.connected(ctx)
		if cerr != nil {
			return
		}
		stop := b.recording(ctx, c, j.peer)
		if out == "" {
			in := filepath.Join(dir, "in")
			if err = download(ctx, c, j.doc, in); err == nil {
				out, d, err = convert(ctx, in)
			}
			_ = os.Remove(in)
		}
		if err == nil {
			err = send(ctx, c, j, out, d)
		}
		stop()
		if err == nil {
			log.Printf("roundbot: a round video of %s in %s", d.Round(time.Second), time.Since(started).Round(time.Second))
			return
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("roundbot: attempt %d: %v", attempt, err)
		if c.Err() == nil || attempt == jobAttempts {
			if c, cerr = b.connected(ctx); cerr == nil {
				b.say(ctx, c, j.peer, j.msgId, langpack.RoundBotFailed)
			}
			return
		}
	}
}

// recording shows "recording a video message" until the returned function is
// called: the clients drop it after six seconds.
func (b *bot) recording(ctx context.Context, c *mtclient.Client, peer *mtproto.InputPeer) func() {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			if _, err := c.Invoke(ctx, &mtproto.TLMessagesSetTyping{
				Constructor: c.Constructor(mtproto.Predicate_messages_setTyping),
				Peer:        peer, Action: mtproto.MakeTLSendMessageRecordRoundAction(nil).To_SendMessageAction(),
			}); err != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return cancel
}

// say sends a text of roundbot.json in the language of the user.
func (b *bot) say(ctx context.Context, c *mtclient.Client, peer *mtproto.InputPeer, replyTo int32, key string) {
	text := langpack.RoundBotText(key, b.lang(ctx, peer.GetUserId()))
	if _, err := c.Invoke(ctx, &mtproto.TLMessagesSendMessage{
		Constructor: c.Constructor(mtproto.Predicate_messages_sendMessage),
		Peer:        peer, Message: text, RandomId: randomId(), ReplyTo: inputReply(replyTo),
	}); err != nil {
		log.Printf("roundbot: messages.sendMessage: %v", err)
	}
}

func inputReply(id int32) *mtproto.InputReplyTo {
	if id == 0 {
		return nil
	}
	return mtproto.MakeTLInputReplyToMessage(&mtproto.InputReplyTo{ReplyToMsgId: id}).To_InputReplyTo()
}

func download(ctx context.Context, c *mtclient.Client, d *mtproto.Document, file string) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // our own temporary file
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	loc := mtproto.MakeTLInputDocumentFileLocation(&mtproto.InputFileLocation{
		Id: d.GetId(), AccessHash: d.GetAccessHash(), FileReference: d.GetFileReference(),
	}).To_InputFileLocation()
	for off := int64(0); ; off += part {
		o, err := c.Invoke(ctx, &mtproto.TLUploadGetFile{
			Constructor: c.Constructor(mtproto.Predicate_upload_getFile), Location: loc, Offset_INT64: off, Limit: part,
		})
		if err != nil {
			return fmt.Errorf("upload.getFile at %d: %w", off, err)
		}
		v, ok := o.(interface{ To_Upload_File() *mtproto.Upload_File })
		if !ok || v.To_Upload_File().GetPredicateName() != mtproto.Predicate_upload_file {
			return fmt.Errorf("upload.getFile: %T", o)
		}
		p := v.To_Upload_File().GetBytes()
		if _, err = f.Write(p); err != nil {
			return err
		}
		if len(p) < part {
			return f.Close()
		}
	}
}

func upload(ctx context.Context, c *mtclient.Client, file string) (*mtproto.InputFile, error) {
	f, err := os.Open(file) //nolint:gosec // our own temporary file
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var (
		id    = randomId()
		parts = int32((info.Size() + part - 1) / part) //nolint:gosec // at most 8000
		big   = info.Size() > bigFile
		sum   = md5.New() //nolint:gosec // inputFile.md5_checksum of the API
		buf   = make([]byte, part)
	)
	for n := int32(0); n < parts; n++ {
		size, err := io.ReadFull(f, buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, err
		}
		_, _ = sum.Write(buf[:size])
		var req mtproto.TLObject = &mtproto.TLUploadSaveFilePart{
			Constructor: c.Constructor(mtproto.Predicate_upload_saveFilePart), FileId: id, FilePart: n, Bytes: buf[:size],
		}
		if big {
			req = &mtproto.TLUploadSaveBigFilePart{
				Constructor: c.Constructor(mtproto.Predicate_upload_saveBigFilePart), FileId: id, FilePart: n, FileTotalParts: parts, Bytes: buf[:size],
			}
		}
		if _, err = c.Invoke(ctx, req); err != nil {
			return nil, fmt.Errorf("upload of part %d: %w", n, err)
		}
	}
	if big {
		return mtproto.MakeTLInputFileBig(&mtproto.InputFile{Id_INT64: id, Parts: parts, Name: "round.mp4"}).To_InputFile(), nil
	}
	return mtproto.MakeTLInputFile(&mtproto.InputFile{Id_INT64: id, Parts: parts, Name: "round.mp4", Md5Checksum: hex.EncodeToString(sum.Sum(nil))}).To_InputFile(), nil
}

func send(ctx context.Context, c *mtclient.Client, j job, file string, d time.Duration) error {
	in, err := upload(ctx, c, file)
	if err != nil {
		return err
	}
	secs := d.Seconds()
	if _, err = c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
		Constructor: c.Constructor(mtproto.Predicate_messages_sendMedia),
		Peer:        j.peer, ReplyTo: inputReply(j.msgId), RandomId: j.random,
		Media: mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
			File: in, MimeType: "video/mp4",
			Attributes: []*mtproto.DocumentAttribute{
				mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{
					RoundMessage: true, SupportsStreaming: true, W: side, H: side,
					Duration: secs, Duration_FLOAT64: secs, Duration_INT32: int32(math.Ceil(secs)),
				}).To_DocumentAttribute(),
			},
		}).To_InputMedia(),
	}); err != nil && !strings.Contains(err.Error(), "RANDOM_ID_DUPLICATE") {
		return fmt.Errorf("messages.sendMedia: %w", err)
	}
	return nil
}

func randomId() int64 { return rand.Int64() } //nolint:gosec // an id, not a secret

func (b *bot) setClient(c *mtclient.Client) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case c != nil && b.c == nil:
		close(b.ready)
	case c == nil && b.c != nil:
		b.ready = make(chan struct{})
	}
	b.c = c
}

// connected waits for a connection that works.
func (b *bot) connected(ctx context.Context) (*mtclient.Client, error) {
	for {
		b.mu.Lock()
		c, ready := b.c, b.ready
		b.mu.Unlock()
		if c != nil && c.Err() == nil {
			return c, nil
		}
		if c != nil { // broken, and serve has not seen it yet
			ready = nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
		case <-time.After(time.Second):
		}
	}
}

// seen notes the updates taken.
func (b *bot) seen(pts int32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pts = max(b.pts, pts)
	b.saveLocked(0)
}

// state is what the bot keeps over a restart. The updates are noted once no
// video waits, so those that wait when it stops are asked for again; Done,
// the last message whose video is done, tells them from the ones before
// them (the ids of an account's private chats grow, and the videos are done
// in their order).
type state struct {
	Pts  int32 `json:"pts"`
	Done int32 `json:"done"`
}

func (b *bot) stateFile() string { return filepath.Join(b.cfg.dataDir, "state.json") }

// load reads the state and removes the files a killed run has left.
func (b *bot) load() error {
	left, err := filepath.Glob(filepath.Join(b.cfg.dataDir, tempPrefix+"*"))
	if err != nil {
		return err
	}
	for _, dir := range left {
		if err = os.RemoveAll(dir); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(b.stateFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &b.saved)
}

func (b *bot) saveLocked(done int32) {
	s := state{Pts: b.saved.Pts, Done: max(b.saved.Done, done)}
	if len(b.jobs) == 0 {
		s.Pts = b.pts
	}
	if s == b.saved {
		return
	}
	data, err := json.Marshal(s)
	if err == nil {
		tmp := b.stateFile() + ".new"
		if err = os.WriteFile(tmp, data, 0o600); err == nil {
			err = os.Rename(tmp, b.stateFile())
		}
	}
	if err != nil {
		log.Printf("roundbot: the state: %v", err)
	}
	b.saved = s
}
