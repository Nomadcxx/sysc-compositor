// Package edid reads what a monitor says about HDR.
package edid

import "math"

// Metadata is a monitor's HDR static metadata, in cd/m². A luminance of 0 was
// not given.
type Metadata struct {
	PQ                                          bool
	MaxLuminance, MaxFrameAverage, MinLuminance float64
}

// HDRMetadata finds the HDR static metadata block of an EDID (CTA-861.3).
func HDRMetadata(edid []byte) (Metadata, bool) {
	const block = 128
	for start := block; start+block <= len(edid); start += block {
		cta := edid[start : start+block]
		if cta[0] != 0x02 {
			continue
		}
		// Data blocks run from byte 4 to the first timing descriptor, or to the
		// checksum.
		for at, end := 4, min(int(cta[2]), block-1); at < end; {
			tag, next := cta[at]>>5, at+1+int(cta[at]&0x1f)
			if next > end {
				break
			}
			// Extended tag 6: the transfer functions, the metadata types and up
			// to three luminances.
			if data := cta[at+1 : next]; tag == 7 && len(data) >= 3 && data[0] == 6 {
				return metadata(data[1], data[3:]), true
			}
			at = next
		}
	}
	return Metadata{}, false
}

func metadata(transferFunctions byte, luminances []byte) Metadata {
	m := Metadata{PQ: transferFunctions&(1<<2) != 0}
	peak := func(i int) float64 {
		if i >= len(luminances) || luminances[i] == 0 {
			return 0
		}
		return 50 * math.Pow(2, float64(luminances[i])/32)
	}
	m.MaxLuminance, m.MaxFrameAverage = peak(0), peak(1)
	if len(luminances) > 2 {
		share := float64(luminances[2]) / 255
		m.MinLuminance = m.MaxLuminance * share * share / 100
	}
	return m
}
