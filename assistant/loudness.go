package main

// Apply only to synthesized speech. Smoothly compress peaks above the knee.
func (s settings) enhance(p []byte) []byte {
	if s.Boost < 0 || len(p) < 2 {
		return p
	}
	gain := 1.584893
	if s.Boost > 0 {
		gain = 1.995262
	}
	const knee = 19000.0
	const room = 12000.0
	out := make([]byte, len(p))
	for i := 0; i+1 < len(p); i += 2 {
		x := float64(int16(le.Uint16(p[i:]))) * gain
		sign := 1.0
		if x < 0 {
			x = -x
			sign = -1
		}
		if x > knee {
			d := x - knee
			x = knee + room*d/(room+d)
		}
		le.PutUint16(out[i:], uint16(int16(sign*x)))
	}
	return out
}
