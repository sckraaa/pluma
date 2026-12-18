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

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

var fakeCodesAddr = os.Getenv("PLUMA_E2E_FAKECODES")

// senderPhone is phone as bff gives it to the sender: digits only.
func senderPhone(phone string) string { return strings.TrimPrefix(phone, "+") }

// codesAnswer makes test/e2e/fakecodes answer result for phone.
func codesAnswer(t *testing.T, phone, result string) {
	t.Helper()
	resp, err := http.Post("http://"+fakeCodesAddr+"/e2e/result?phone="+senderPhone(phone)+"&result="+result, "", nil)
	if err != nil {
		t.Fatalf("fakecodes: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("fakecodes: %s", resp.Status)
	}
}

// codesWritten are the codes fakecodes "wrote" to phone's Telegram.
func codesWritten(t *testing.T, phone string) []string {
	t.Helper()
	resp, err := http.Get("http://" + fakeCodesAddr + "/e2e/codes?phone=" + url.QueryEscape(senderPhone(phone)))
	if err != nil {
		t.Fatalf("fakecodes: %v", err)
	}
	defer resp.Body.Close()
	var codes []string
	if err := json.NewDecoder(resp.Body).Decode(&codes); err != nil {
		t.Fatalf("fakecodes: %v", err)
	}
	return codes
}

// codesResends are the resend flags of every code bff gave fakecodes for
// phone, oldest first: true for the person's "Send again" (task 124).
func codesResends(t *testing.T, phone string) []bool {
	t.Helper()
	resp, err := http.Get("http://" + fakeCodesAddr + "/e2e/resends?phone=" + url.QueryEscape(senderPhone(phone)))
	if err != nil {
		t.Fatalf("fakecodes: %v", err)
	}
	defer resp.Body.Close()
	var resends []bool
	if err := json.NewDecoder(resp.Body).Decode(&resends); err != nil {
		t.Fatalf("fakecodes: %v", err)
	}
	return resends
}

func sentCodeOf(t *testing.T, o mtproto.TLObject, err error, step string) *mtproto.TLAuthSentCode {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	sent, ok := o.(*mtproto.TLAuthSentCode)
	if !ok {
		t.Fatalf("%s returned %T", step, o)
	}
	return sent
}

// The login code screens of task 076: a code in the person's Telegram is
// sentCodeTypeFragmentSms with the chat of the account; "Didn't get the
// code?" leads to the screen of a code that did not reach Telegram
// (sentCodeTypeSms, "Send again" after 30 s); "Send again" tries Telegram
// anew; the administrator's code works throughout.
func TestLoginCodeThroughTelegram(t *testing.T) {
	if fakeCodesAddr == "" {
		t.Skip("PLUMA_E2E_FAKECODES is not set: the stand has no code sender")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	phone := testPhones(t, 1)[0]
	admin(t, "allowlist", "add", phone, "e2e test")
	codesAnswer(t, phone, "sent")
	resetTelegramCodesPerAddress(t)

	c, err := mtclient.Dial(ctx, config(t, "e2e codes"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	closeChecked(t, "codes", c)

	sendCode := &mtproto.TLAuthSendCode{
		Constructor: c.Constructor(mtproto.Predicate_auth_sendCode),
		PhoneNumber: phone,
		ApiId:       mtclient.TestAPIID,
		ApiHash:     mtclient.TestAPIHash,
		Settings:    &mtproto.CodeSettings{Constructor: c.Constructor(mtproto.Predicate_codeSettings)},
	}
	o, err := c.Invoke(ctx, sendCode)
	if e := (*mtclient.RPCError)(nil); errors.As(err, &e) && strings.HasPrefix(e.Message, "FLOOD_WAIT_") {
		resetLoginsPerAddress(t)
		o, err = c.Invoke(ctx, sendCode)
	}
	sent := sentCodeOf(t, o, err, "auth.sendCode")
	typ := sent.GetType()
	if typ.GetPredicateName() != mtproto.Predicate_auth_sentCodeTypeFragmentSms || typ.GetUrl() != "tg://resolve?domain=pluma_codes" {
		t.Fatalf("a code in Telegram: %s %q", typ.GetPredicateName(), typ.GetUrl())
	}
	if sent.GetNextType().GetPredicateName() != mtproto.Predicate_auth_codeTypeSms || sent.GetTimeout() != nil {
		t.Fatalf("next %v, timeout %v", sent.GetNextType(), sent.GetTimeout())
	}
	hash := sent.GetPhoneCodeHash()
	if n := len(codesWritten(t, phone)); n != 1 {
		t.Fatalf("the account wrote %d codes", n)
	}

	resend := func(step string) *mtproto.TLAuthSentCode {
		o, err := c.Invoke(ctx, &mtproto.TLAuthResendCode{
			Constructor:   c.Constructor(mtproto.Predicate_auth_resendCode),
			PhoneNumber:   phone,
			PhoneCodeHash: hash,
		})
		return sentCodeOf(t, o, err, step)
	}

	// "Didn't get the code?": the fallback, nothing written again.
	fallback := resend("didn't get the code")
	if fallback.GetType().GetPredicateName() != mtproto.Predicate_auth_sentCodeTypeSms ||
		fallback.GetNextType().GetPredicateName() != mtproto.Predicate_auth_codeTypeSms || fallback.GetTimeout().GetValue() != 30 {
		t.Fatalf("fallback: %v", fallback)
	}
	if n := len(codesWritten(t, phone)); n != 1 {
		t.Fatalf("the account wrote again: %d codes", n)
	}

	// "Send again" while Telegram still cannot find the person.
	codesAnswer(t, phone, "no_telegram")
	if again := resend("send again, not found"); again.GetType().GetPredicateName() != mtproto.Predicate_auth_sentCodeTypeSms {
		t.Fatalf("send again, not found: %v", again.GetType())
	}

	// The administrator's code, then "Send again" after the person allowed
	// Telegram to find them: a new code in Telegram, both valid.
	m := loginCodeRe.FindStringSubmatch(admin(t, "login-code", phone))
	if m == nil {
		t.Fatal("pluma-admin login-code printed no code")
	}
	codesAnswer(t, phone, "sent")
	if again := resend("send again, found"); again.GetType().GetPredicateName() != mtproto.Predicate_auth_sentCodeTypeFragmentSms {
		t.Fatalf("send again, found: %v", again.GetType())
	}
	if n := len(codesWritten(t, phone)); n != 2 {
		t.Fatalf("the account wrote %d codes", n)
	}
	// auth.sendCode is a first delivery, which the sender may answer from
	// its memory of phones Telegram did not find; both "Send again" ask it
	// to search Telegram anew.
	if got := fmt.Sprint(codesResends(t, phone)); got != "[false true true]" {
		t.Fatalf("resend flags %s, want [false true true]", got)
	}

	o, err = c.Invoke(ctx, &mtproto.TLAuthSignIn{
		Constructor:          c.Constructor(mtproto.Predicate_auth_signIn),
		PhoneNumber:          phone,
		PhoneCodeHash:        hash,
		PhoneCode_FLAGSTRING: mtproto.MakeFlagsString(m[1]),
	})
	if err != nil {
		t.Fatalf("auth.signIn with the administrator's code: %v", err)
	}
	if _, ok := o.(*mtproto.TLAuthAuthorizationSignUpRequired); !ok {
		t.Fatalf("auth.signIn returned %T, want a sign-up for a new phone", o)
	}
}

// A code in the person's other session (an old install's session still counts
// as one) goes to their Telegram too (task 126): "Didn't get the code?" shows
// "Check Telegram" without writing again, or, when Telegram did not take the
// copy, writes the code there at once; from there "Didn't get the code?" and "Send
// again" go on as for a code that went to Telegram first. Only the requests
// that write a code count under the per-address code limit
// (logincode.SendCodePerPhoneIP), so two whole rounds of it from one address,
// as after a reinstall and a failed sign-in, are not answered FLOOD_WAIT.
func TestLoginCodeResendFromApp(t *testing.T) {
	if fakeCodesAddr == "" {
		t.Skip("PLUMA_E2E_FAKECODES is not set: the stand has no code sender")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phone := testPhones(t, 1)[0]
	resetLoginsPerAddress(t)
	login(ctx, t, phone, "Owner")
	codesAnswer(t, phone, "sent")
	resetTelegramCodesPerAddress(t)

	written := len(codesWritten(t, phone))
	for round := 1; round <= 2; round++ {
		// Telegram takes the copy in the second round only.
		copied := 0
		if round == 1 {
			codesAnswer(t, phone, "busy")
		} else {
			copied = 1
		}
		c, err := mtclient.Dial(ctx, config(t, fmt.Sprintf("e2e reinstall %d", round)))
		if err != nil {
			t.Fatalf("round %d: connect: %v", round, err)
		}
		closeChecked(t, fmt.Sprintf("reinstall %d", round), c)

		o, err := c.Invoke(ctx, &mtproto.TLAuthSendCode{
			Constructor: c.Constructor(mtproto.Predicate_auth_sendCode),
			PhoneNumber: phone,
			ApiId:       mtclient.TestAPIID,
			ApiHash:     mtclient.TestAPIHash,
			Settings:    &mtproto.CodeSettings{Constructor: c.Constructor(mtproto.Predicate_codeSettings)},
		})
		sent := sentCodeOf(t, o, err, fmt.Sprintf("round %d: auth.sendCode", round))
		if sent.GetType().GetPredicateName() != mtproto.Predicate_auth_sentCodeTypeApp ||
			sent.GetNextType().GetPredicateName() != mtproto.Predicate_auth_codeTypeSms || sent.GetTimeout() != nil {
			t.Fatalf("round %d: a code in the other session: %v", round, sent)
		}
		written += copied
		if n := len(codesWritten(t, phone)); n != written {
			t.Fatalf("round %d: the account wrote %d codes, want %d", round, n, written)
		}
		codesAnswer(t, phone, "sent")
		hash := sent.GetPhoneCodeHash()
		resend := func(step string, want string, writes int) {
			t.Helper()
			o, err := c.Invoke(ctx, &mtproto.TLAuthResendCode{
				Constructor:   c.Constructor(mtproto.Predicate_auth_resendCode),
				PhoneNumber:   phone,
				PhoneCodeHash: hash,
			})
			got := sentCodeOf(t, o, err, fmt.Sprintf("round %d: %s", round, step))
			if got.GetType().GetPredicateName() != want {
				t.Fatalf("round %d: %s: %s, want %s", round, step, got.GetType().GetPredicateName(), want)
			}
			written += writes
			if n := len(codesWritten(t, phone)); n != written {
				t.Fatalf("round %d: %s: the account wrote %d codes, want %d", round, step, n, written)
			}
		}
		resend("didn't get the code in the app", mtproto.Predicate_auth_sentCodeTypeFragmentSms, 1-copied)
		resend("didn't get the code in Telegram", mtproto.Predicate_auth_sentCodeTypeSms, 0)
		resend("send again", mtproto.Predicate_auth_sentCodeTypeFragmentSms, 1)
		if round == 1 {
			// The sign-in did not go through: the person starts over.
			continue
		}

		codes := codesWritten(t, phone)
		o, err = c.Invoke(ctx, &mtproto.TLAuthSignIn{
			Constructor:          c.Constructor(mtproto.Predicate_auth_signIn),
			PhoneNumber:          phone,
			PhoneCodeHash:        hash,
			PhoneCode_FLAGSTRING: mtproto.MakeFlagsString(codes[len(codes)-1]),
		})
		if err != nil {
			t.Fatalf("auth.signIn with the code in Telegram: %v", err)
		}
		if _, ok := o.(*mtproto.TLAuthAuthorization); !ok {
			t.Fatalf("auth.signIn returned %T, want auth.authorization", o)
		}
	}
}
