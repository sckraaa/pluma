//go:build e2e

package e2e

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
)

// The round video bot of the service (task 172), run from the image of the
// services as in production: found by its name with its description, it
// turns a portrait video over a minute long into a round one, and answers a
// text with what it does, in the language of the user.
func TestRoundBot(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	compose := func(args ...string) []byte {
		t.Helper()
		out, err := exec.CommandContext(ctx, runScript, append([]string{"compose"}, args...)...).Output()
		if err != nil {
			t.Fatalf("compose %s: %v", args[0], err)
		}
		return out
	}

	token := strings.TrimSpace(strings.SplitN(admin(t, "bot", "token", "round"), "\n", 2)[0])
	der, err := x509.MarshalPKIXPublicKey(publicKey(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "roundbot")
	if err = os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"token": []byte(token), "server.pub": pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})} {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// dfs has ffmpeg at work in production too, and the memory for it.
	compose("cp", dir, "dfs:/tmp/roundbot")
	compose("exec", "-T", "dfs", "ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=rate=5:size=180x320:duration=65",
		"-f", "lavfi", "-i", "sine", "-t", "65", "/tmp/roundbot/in.mp4")
	video := compose("exec", "-T", "dfs", "cat", "/tmp/roundbot/in.mp4")
	bot := exec.CommandContext(ctx, runScript, "compose", "exec", "-T", "dfs", "timeout", "240", "./roundbot", "-addr=gnetway:10443",
		"-key=/tmp/roundbot/server.pub", "-token=/tmp/roundbot/token", "-data=/tmp/roundbot/data", "-etcd=etcd:2379")
	var log strings.Builder
	bot.Stdout, bot.Stderr = &log, &log
	if err = bot.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command(runScript, "compose", "exec", "-T", "dfs", "sh", "-c", "pkill roundbot; rm -rf /tmp/roundbot").Run()
		_ = bot.Wait()
		if t.Failed() {
			t.Logf("the bot: %s", log.String())
		}
	})

	alice := login(ctx, t, testPhones(t, 1)[0], "Alice")
	getState(ctx, t, alice)
	peer := resolveBot(ctx, t, alice, "round")
	o, err := alice.c.Invoke(ctx, &mtproto.TLUsersGetFullUser{
		Constructor: alice.c.Constructor(mtproto.Predicate_users_getFullUser), Id: inputUserOfPeer(alice.c, peer),
	})
	if err != nil {
		t.Fatalf("users.getFullUser: %v", err)
	}
	const help = "Send me a video of any shape and length"
	if d := o.(interface {
		To_Users_UserFull() *mtproto.Users_UserFull
	}).To_Users_UserFull().GetFullUser().GetBotInfo().GetDescription_FLAGSTRING().GetValue(); !strings.HasPrefix(d, help) {
		t.Errorf("the description: %q", d)
	}

	if _, err = alice.c.Invoke(ctx, &mtproto.TLMessagesSendMessage{
		Constructor: alice.c.Constructor(mtproto.Predicate_messages_sendMessage), Peer: peer, Message: "/start", RandomId: randomID(),
	}); err != nil {
		t.Fatalf("messages.sendMessage: %v", err)
	}
	waitUpdate(ctx, t, alice, mtproto.Predicate_updateNewMessage, func(u *mtproto.Update) bool {
		return strings.HasPrefix(u.GetMessage_MESSAGE().GetMessage(), help)
	})

	const part = 512 << 10
	fileId, parts := randomID(), int32(0)
	for off := 0; off < len(video); off += part {
		if _, err = alice.c.Invoke(ctx, &mtproto.TLUploadSaveFilePart{
			Constructor: alice.c.Constructor(mtproto.Predicate_upload_saveFilePart),
			FileId:      fileId, FilePart: parts, Bytes: video[off:min(off+part, len(video))],
		}); err != nil {
			t.Fatalf("upload.saveFilePart: %v", err)
		}
		parts++
	}
	if _, err = alice.c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
		Constructor: alice.c.Constructor(mtproto.Predicate_messages_sendMedia), Peer: peer, RandomId: randomID(),
		Media: mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
			File:     mtproto.MakeTLInputFile(&mtproto.InputFile{Id_INT64: fileId, Parts: parts, Name: "in.mp4"}).To_InputFile(),
			MimeType: "video/mp4",
			Attributes: []*mtproto.DocumentAttribute{mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{
				W: 180, H: 320, Duration: 65, Duration_FLOAT64: 65, Duration_INT32: 65,
			}).To_DocumentAttribute()},
		}).To_InputMedia(),
	}); err != nil {
		t.Fatalf("messages.sendMedia: %v", err)
	}
	waitUpdate(ctx, t, alice, mtproto.Predicate_updateNewMessage, func(u *mtproto.Update) bool {
		m := u.GetMessage_MESSAGE()
		if m.GetOut() || m.GetMedia().GetDocument() == nil {
			return false
		}
		for _, a := range m.GetMedia().GetDocument().GetAttributes() {
			if a.GetPredicateName() != mtproto.Predicate_documentAttributeVideo {
				continue
			}
			if d := max(a.GetDuration_FLOAT64(), a.GetDuration(), float64(a.GetDuration_INT32())); !a.GetRoundMessage() || a.GetW() != 640 || a.GetH() != 640 || d < 64 || d > 67 {
				t.Errorf("the round video: %v", a)
			}
			return true
		}
		return false
	})
}
