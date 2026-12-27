package main

import (
	"errors"
	"net/url"
)

// The lab selects its model in JSON and returns Python wave's 44-byte PCM header.
func localEngine(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && names[u.Query().Get("model")] != "" {
		return u.Query().Get("model")
	}
	return "piper"
}

func matchaPCM(w []byte) ([]byte, error) {
	if len(w) < 48 || string(w[:4]) != "RIFF" || string(w[8:16]) != "WAVEfmt " ||
		le.Uint32(w[16:]) != 16 || le.Uint16(w[20:]) != 1 || le.Uint16(w[22:]) != 1 ||
		le.Uint16(w[34:]) != 16 || string(w[36:40]) != "data" ||
		int(le.Uint32(w[40:])) != len(w)-44 || len(w)%2 != 0 {
		return nil, errors.New("unexpected Matcha WAV")
	}
	rate := int(le.Uint32(w[24:]))
	if rate != 22050 && rate != 16000 && rate != 44100 && rate != 24000 {
		return nil, errors.New("unsupported sample rate")
	}
	frames := int(int64(len(w)-44) * 12000 / int64(rate))
	if frames < 2400 || frames > 2400000 {
		return nil, errors.New("invalid Matcha length")
	}
	return resample(w[44:], rate, 24000), nil
}
func resample(w []byte, from, to int) []byte {
	if from == to {
		return w
	}
	n := len(w) / 2
	frames := n * to / from
	pcm := make([]byte, frames*2)
	for i := 0; i < frames; i++ {
		pos := i * from
		j, r := pos/to, pos%to
		a := int(int16(le.Uint16(w[j*2:])))
		b := int(int16(le.Uint16(w[min(j+1, n-1)*2:])))
		le.PutUint16(pcm[i*2:], uint16((a*(to-r)+b*r)/to))
	}
	return pcm
}
