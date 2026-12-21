// pluma: tests of the numbers of the privacy keys (tasks 130, 140)

package mtproto

import "testing"

// A key keeps its number both ways; one the server does not keep is
// KEY_TYPE_INVALID instead of a panic.
func TestFromInputPrivacyKeyType(t *testing.T) {
	for _, c := range []struct {
		in   *InputPrivacyKey
		want int
		key  string
	}{
		{MakeTLInputPrivacyKeySavedMusic(nil).To_InputPrivacyKey(), SAVED_MUSIC, Predicate_privacyKeySavedMusic},
		{MakeTLInputPrivacyKeyPlumaListening(nil).To_InputPrivacyKey(), PLUMA_LISTENING, Predicate_privacyKeyPlumaListening},
	} {
		got := FromInputPrivacyKeyType(c.in)
		if got != c.want {
			t.Errorf("%s: %d, want %d", c.in.GetPredicateName(), got, c.want)
			continue
		}
		if key := ToPrivacyKey(got).GetPredicateName(); key != c.key {
			t.Errorf("key %d is %s, want %s", got, key, c.key)
		}
	}
	if got := FromInputPrivacyKeyType(&InputPrivacyKey{PredicateName: "inputPrivacyKeyUnknown"}); got != KEY_TYPE_INVALID {
		t.Errorf("an unknown key: %d, want KEY_TYPE_INVALID", got)
	}
}
