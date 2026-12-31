package audio

// Resample converts mono S16_LE PCM using linear interpolation.
func Resample(w []byte, from, to int) []byte {
	if from <= 0 || to <= 0 {
		return nil
	}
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
