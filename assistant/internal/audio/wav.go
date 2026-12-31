package audio

// WaveHeader describes mono S16_LE PCM at the given sample rate.
func WaveHeader(size, rate int) [44]byte {
	var h [44]byte
	copy(h[:], "RIFF")
	le.PutUint32(h[4:], uint32(36+size))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], 1)
	le.PutUint16(h[22:], 1)
	le.PutUint32(h[24:], uint32(rate))
	le.PutUint32(h[28:], uint32(2*rate))
	le.PutUint16(h[32:], 2)
	le.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(size))
	return h
}

// Wave wraps PCM for WAV playback.
func Wave(p []byte, rate int) []byte {
	h := WaveHeader(len(p), rate)
	return append(h[:], p...)
}
