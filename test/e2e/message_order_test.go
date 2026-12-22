//go:build e2e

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

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// orderedChat is a supergroup of u to write in, and what it holds.
type orderedChat struct {
	t    *testing.T
	u    *user
	peer *mtproto.InputPeer
	base int32 // the last message before the test's
}

func newOrderedChat(ctx context.Context, t *testing.T, u *user, title string) *orderedChat {
	t.Helper()
	_, ch := createChannel(ctx, t, u, title, true)
	c := &orderedChat{t: t, u: u, peer: &mtproto.InputPeer{
		Constructor: u.c.Constructor(mtproto.Predicate_inputPeerChannel), ChannelId: ch.GetId(), AccessHash: ch.GetAccessHash_FLAGINT64().GetValue(),
	}}
	c.base = sendMessageID(ctx, t, u, c.peer, "start", randomID())
	return c
}

func (c *orderedChat) send(text string) mtproto.TLObject {
	return &mtproto.TLMessagesSendMessage{
		Constructor: c.u.c.Constructor(mtproto.Predicate_messages_sendMessage), Peer: c.peer, Message: text, RandomId: randomID(),
	}
}

func (c *orderedChat) after(req mtproto.TLObject, ids ...int64) mtproto.TLObject {
	o, err := c.u.c.After(req, ids...)
	if err != nil {
		c.t.Error(err)
	}
	return o
}

func plain(req mtproto.TLObject) func([]int64) mtproto.TLObject {
	return func([]int64) mtproto.TLObject { return req }
}

// texts are the messages after base, the oldest first.
func (c *orderedChat) texts(ctx context.Context) (texts []string) {
	c.t.Helper()
	for offset := int32(0); ; {
		o, err := c.u.c.Invoke(ctx, &mtproto.TLMessagesGetHistory{
			Constructor: c.u.c.Constructor(mtproto.Predicate_messages_getHistory), Peer: c.peer, OffsetId: offset, MinId: c.base, Limit: 100,
		})
		if err != nil {
			c.t.Fatalf("messages.getHistory: %v", err)
		}
		page := messagesOf(c.t, o).GetMessages()
		for _, m := range page {
			if m.GetId() > c.base {
				texts = append(texts, m.GetMessage())
				offset = m.GetId()
			}
		}
		if len(page) == 0 || page[len(page)-1].GetId() <= c.base+1 {
			slices.Reverse(texts)
			return texts
		}
	}
}

func (c *orderedChat) wait(ctx context.Context, pending []*mtclient.Pending) {
	c.t.Helper()
	for i, p := range pending {
		if _, err := p.Wait(ctx); err != nil {
			c.t.Fatalf("message %d: %v", i, err)
		}
	}
}

func numbered(n int) (texts []string) {
	for i := range n {
		texts = append(texts, fmt.Sprintf("message %03d", i))
	}
	return texts
}

// Messages sent without waiting for one another are stored in the order they
// were sent (task 163): bare, in containers, and in chains of invokeAfterMsg
// and invokeAfterMsgs, over one connection of the session or several.
func TestMessageOrder(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	alice := login(ctx, t, testPhones(t, 1)[0], "Alice")
	var conns []int
	for range 2 {
		conn, err := alice.c.Join(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
	}
	conns = append(conns, 0)
	const n = 80
	want := numbered(n)

	for _, tc := range []struct {
		name string
		send func(c *orderedChat) ([]*mtclient.Pending, error)
	}{
		{"one connection", func(c *orderedChat) (all []*mtclient.Pending, err error) {
			for _, text := range want {
				p, err := alice.c.Start(plain(c.send(text)))
				if err != nil {
					return nil, err
				}
				all = append(all, p...)
			}
			return all, nil
		}},
		{"containers", func(c *orderedChat) (all []*mtclient.Pending, err error) {
			for part := range slices.Chunk(want, 5) {
				var build []func([]int64) mtproto.TLObject
				for _, text := range part {
					build = append(build, plain(c.send(text)))
				}
				p, err := alice.c.Start(build...)
				if err != nil {
					return nil, err
				}
				all = append(all, p...)
			}
			return all, nil
		}},
		{"invokeAfterMsg over connections", func(c *orderedChat) (all []*mtclient.Pending, err error) {
			for i, text := range want {
				req := c.send(text)
				if i > 0 {
					req = c.after(req, all[i-1].MsgID())
				}
				p, err := alice.c.StartOn(conns[i%len(conns)], plain(req))
				if err != nil {
					return nil, err
				}
				all = append(all, p...)
			}
			return all, nil
		}},
		{"invokeAfterMsgs in containers over connections", func(c *orderedChat) (all []*mtclient.Pending, err error) {
			var ids []int64
			i := 0
			for part := range slices.Chunk(want, 4) {
				var build []func([]int64) mtproto.TLObject
				for _, text := range part {
					build = append(build, func(before []int64) mtproto.TLObject {
						earlier := append(slices.Clone(ids), before...)
						if len(earlier) == 0 {
							return c.send(text)
						}
						return c.after(c.send(text), earlier[max(len(earlier)-3, 0):]...)
					})
				}
				p, err := alice.c.StartOn(conns[i%len(conns)], build...)
				if err != nil {
					return nil, err
				}
				i++
				for _, x := range p {
					ids = append(ids, x.MsgID())
				}
				all = append(all, p...)
			}
			return all, nil
		}},
	} {
		c := newOrderedChat(ctx, t, alice, tc.name)
		pending, err := tc.send(c)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		c.wait(ctx, pending)
		if got := c.texts(ctx); !slices.Equal(got, want) {
			t.Errorf("%s: stored as %q", tc.name, got)
		}
	}
}

// A request behind one that failed or never came is refused in bounded time,
// with the codes the clients take, and nothing else waits for it.
func TestInvokeAfterFailed(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	alice := login(ctx, t, testPhones(t, 1)[0], "Alice")
	c := newOrderedChat(ctx, t, alice, "refused")

	chain, err := alice.c.Start(
		plain(c.send("")), // MESSAGE_EMPTY
		func(before []int64) mtproto.TLObject { return c.after(c.send("second"), before[0]) },
		func(before []int64) mtproto.TLObject { return c.after(c.send("third"), before[1]) },
		func(before []int64) mtproto.TLObject { return c.after(c.send("fourth"), before...) },
		plain(c.send("free")),
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = chain[0].Wait(ctx); !mtclient.IsRPCError(err, "MESSAGE_EMPTY") {
		t.Fatalf("the first: %v", err)
	}
	refused := func(p *mtclient.Pending, name string) {
		t.Helper()
		_, err := p.Wait(ctx)
		if e, ok := err.(*mtclient.RPCError); !ok || e.Code != 500 || e.Message != "MSG_WAIT_FAILED" {
			t.Errorf("%s: %v, want 500 MSG_WAIT_FAILED", name, err)
		}
	}
	for i, name := range []string{"second", "third", "fourth"} {
		refused(chain[i+1], name)
	}
	if _, err = chain[4].Wait(ctx); err != nil {
		t.Errorf("an independent message: %v", err)
	}

	start := time.Now()
	lost, err := alice.c.Start(plain(c.after(c.send("after a message that never came"), chain[4].MsgID()+1<<20)))
	if err != nil {
		t.Fatal(err)
	}
	sendMessageID(ctx, t, alice, c.peer, "meanwhile", randomID())
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Logf("a message sent while another waits took %s", d)
	}
	refused(lost[0], "after a message that never came")
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("refused after %s", d)
	}
	if got, want := c.texts(ctx), []string{"free", "meanwhile"}; !slices.Equal(got, want) {
		t.Errorf("the chat holds %q, want %q", got, want)
	}
}

// Files go up and down in many requests at once, as the clients move them,
// and arrive whole; messages sent meanwhile are not queued behind them. The
// speeds are logged.
func TestMessagesDuringTransfer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	u := login(ctx, t, testPhones(t, 1)[0], "Alice")
	self := &mtproto.InputPeer{Constructor: u.c.Constructor(mtproto.Predicate_inputPeerSelf)}

	const part, parts, window = 512 << 10, 128, 16
	file := make([]byte, part*parts)
	if _, err := rand.Read(file); err != nil {
		t.Fatal(err)
	}
	// transfer runs n requests, window at a time, while messages are sent.
	transfer := func(name string, n int, req func(i int) mtproto.TLObject, done func(i int, raw []byte)) {
		t.Helper()
		stop, stopped := make(chan struct{}), make(chan []time.Duration)
		go func() {
			var took []time.Duration
			for {
				select {
				case <-stop:
					stopped <- took
					return
				default:
				}
				d, err := sendTimed(ctx, u, self, name)
				if err != nil {
					t.Errorf("a message during the %s: %v", name, err)
				}
				took = append(took, d)
				time.Sleep(20 * time.Millisecond)
			}
		}()
		start := time.Now()
		var flying []*mtclient.Pending
		for i := range n + window {
			if at := i - window; at >= 0 {
				raw, err := flying[at].Wait(ctx)
				if err != nil {
					t.Fatalf("%s, part %d: %v", name, at, err)
				}
				done(at, raw)
			}
			if i < n {
				p, err := u.c.Start(plain(req(i)))
				if err != nil {
					t.Fatal(err)
				}
				flying = append(flying, p...)
			}
		}
		took := time.Since(start)
		close(stop)
		sends := <-stopped
		t.Logf("%s: %.0f MB/s, %d messages meanwhile: %s", name, float64(len(file))/took.Seconds()/(1<<20), len(sends), percentiles(sends))
	}

	fileId := randomID()
	transfer("upload", parts, func(i int) mtproto.TLObject {
		return &mtproto.TLUploadSaveBigFilePart{
			Constructor: u.c.Constructor(mtproto.Predicate_upload_saveBigFilePart),
			FileId:      fileId, FilePart: int32(i), FileTotalParts: parts, Bytes: file[i*part : (i+1)*part],
		}
	}, func(int, []byte) {})

	o, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
		Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMedia),
		Peer:        self,
		Media: mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
			File:     mtproto.MakeTLInputFileBig(&mtproto.InputFile{Id_INT64: fileId, Parts: parts, Name: "data.bin"}).To_InputFile(),
			MimeType: "application/octet-stream",
			Attributes: []*mtproto.DocumentAttribute{
				mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: "data.bin"}).To_DocumentAttribute(),
			},
		}).To_InputMedia(),
		RandomId: randomID(),
	})
	if err != nil {
		t.Fatalf("messages.sendMedia: %v", err)
	}
	var doc *mtproto.Document
	for _, m := range sentMessages(t, o) {
		if d := m.GetMedia().GetDocument(); d.GetId() != 0 {
			doc = d
		}
	}
	if doc == nil {
		t.Fatal("no document in the answer")
	}

	got := make([]byte, len(file))
	transfer("download", parts, func(i int) mtproto.TLObject {
		return &mtproto.TLUploadGetFile{
			Constructor: u.c.Constructor(mtproto.Predicate_upload_getFile),
			Location: mtproto.MakeTLInputDocumentFileLocation(&mtproto.InputFileLocation{
				Id: doc.GetId(), AccessHash: doc.GetAccessHash(), FileReference: doc.GetFileReference(),
			}).To_InputFileLocation(),
			Offset_INT64: int64(i) * part, Limit: part,
		}
	}, func(i int, raw []byte) {
		d := mtproto.NewDecodeBuf(raw)
		f, ok := d.Object().(interface{ To_Upload_File() *mtproto.Upload_File })
		if !ok || d.GetError() != nil {
			t.Fatalf("part %d: %v", i, d.GetError())
		}
		copy(got[i*part:], f.To_Upload_File().GetBytes())
	})
	if !bytes.Equal(got, file) {
		t.Error("the file came back different")
	}
}
