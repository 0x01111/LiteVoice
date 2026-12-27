package main

import "testing"

func TestCloudWithoutNAS(t *testing.T) {
	old, prev := activeSettings.Load(), localTTSURL
	defer func() { activeSettings.Store(old); localTTSURL = prev }()
	activeSettings.Store(nil)
	localTTSURL = ""
	v := currentSettings()
	if !v.cloud(false) || v.endpoint() != "" || !v.valid() {
		t.Fatal("unexpected network default")
	}
}
func TestSpeechLimiter(t *testing.T) {
	pcm := []byte{0, 0, 0x10, 0x27, 0xff, 0x7f, 0, 0x80}
	for _, boost := range []int{0, 1} {
		out := (settings{Boost: boost}).enhance(pcm)
		if le.Uint16(out) != 0 || le.Uint16(out[2:]) <= 10000 || int16(le.Uint16(out[4:])) < 19000 || int16(le.Uint16(out[6:])) > -19000 {
			t.Fatal("invalid level or clipping", boost)
		}
	}
	if string((settings{Boost: -1}).enhance(pcm)) != string(pcm) || le.Uint16(pcm[2:]) != 10000 {
		t.Fatal("changed original audio")
	}
}
