package audio

import (
	"bytes"
	"testing"
)

func TestWaveSampleRates(t *testing.T) {
	pcm := []byte{1, 2, 3, 4}
	for _, rate := range []int{16000, 24000} {
		w := Wave(pcm, rate)
		if len(w) != 48 || string(w[:4]) != "RIFF" || le.Uint32(w[4:]) != 40 || le.Uint32(w[24:]) != uint32(rate) || le.Uint32(w[28:]) != uint32(2*rate) || le.Uint32(w[40:]) != 4 || !bytes.Equal(w[44:], pcm) {
			t.Fatalf("invalid WAV at %d Hz: %x", rate, w)
		}
	}
}
