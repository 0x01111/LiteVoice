package audio

import (
	"testing"
)

func TestPanelResample(t *testing.T) {
	for _, rate := range []int{16000, 22050, 24000, 44100} {
		b := make([]byte, rate*2)
		for i := 0; i < rate; i++ {
			le.PutUint16(b[2*i:], uint16(i%2*10000))
		}
		pcm := Resample(b, rate, 24000)
		if len(pcm) != 48000 {
			t.Fatal(rate)
		}
		for i := 0; i < len(pcm); i += 2 {
			if le.Uint16(pcm[i:]) > 10000 {
				t.Fatal("bad interpolation")
			}
		}
	}
}
