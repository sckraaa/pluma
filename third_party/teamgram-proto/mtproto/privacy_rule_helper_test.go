// pluma: tests of FromInputPrivacyKeyType (task 130)

package mtproto

import "testing"

// FromInputPrivacyKeyType answers KEY_TYPE_INVALID for a key it does
// not map instead of panicking.
func TestFromInputPrivacyKeyType(t *testing.T) {
	if got := FromInputPrivacyKeyType(MakeTLInputPrivacyKeySavedMusic(nil).To_InputPrivacyKey()); got != SAVED_MUSIC {
		t.Errorf("savedMusic: %d, want %d", got, SAVED_MUSIC)
	}
	if got := FromInputPrivacyKeyType(MakeTLInputPrivacyKeyPlumaListening(nil).To_InputPrivacyKey()); got != KEY_TYPE_INVALID {
		t.Errorf("plumaListening: %d, want KEY_TYPE_INVALID", got)
	}
}
