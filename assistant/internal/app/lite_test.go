package app

import (
	"testing"

	"xiaoya/internal/audio"
)

func TestCloudWithoutNAS(t *testing.T) {
	a := newTestApp("")
	v := a.prefs.Current()
	if !v.Cloud(false) || v.Endpoint(a.prefs.LocalURL) != "" || !v.Valid() {
		t.Fatal("unexpected network default")
	}
}

func TestSpeechLimiter(t *testing.T) {
	pcm := []byte{0, 0, 0x10, 0x27, 0xff, 0x7f, 0, 0x80}
	for _, boost := range []int{0, 1} {
		out := audio.Enhance(pcm, boost)
		if le.Uint16(out) != 0 || le.Uint16(out[2:]) <= 10000 || int16(le.Uint16(out[4:])) < 19000 || int16(le.Uint16(out[6:])) > -19000 {
			t.Fatal("invalid level or clipping", boost)
		}
	}
	if string(audio.Enhance(pcm, -1)) != string(pcm) || le.Uint16(pcm[2:]) != 10000 {
		t.Fatal("changed original audio")
	}
}
