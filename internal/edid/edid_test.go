package edid

import (
	"math"
	"testing"
)

// withCTA is an EDID whose one extension holds the given CTA data blocks.
func withCTA(blocks ...byte) []byte {
	edid := make([]byte, 256)
	copy(edid, []byte{0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0})
	edid[126] = 1
	cta := edid[128:]
	cta[0], cta[1], cta[2] = 0x02, 3, byte(4+len(blocks))
	copy(cta[4:], blocks)
	return edid
}

// TestHDRMetadata reads the static metadata block of a desktop monitor, after
// a block of another kind.
func TestHDRMetadata(t *testing.T) {
	video := []byte{0x42, 0x10, 0x1f}
	got, ok := HDRMetadata(withCTA(append(video, 0xe6, 0x06, 0x05, 0x01, 0x53, 0x49, 0x00)...))
	if !ok || !got.PQ || math.Abs(got.MaxLuminance-301.8) > 0.1 ||
		math.Abs(got.MaxFrameAverage-243.0) > 0.1 || got.MinLuminance != 0 {
		t.Errorf("metadata = %+v, %t, want PQ, 301.8, 243.0 and 0", got, ok)
	}

	// The luminances are optional, and the minimum is a share of the maximum.
	got, ok = HDRMetadata(withCTA(0xe3, 0x06, 0x04, 0x01))
	if !ok || got != (Metadata{PQ: true}) {
		t.Errorf("without luminances = %+v, %t, want only PQ", got, ok)
	}
	got, ok = HDRMetadata(withCTA(0xe6, 0x06, 0x01, 0x01, 0x60, 0x00, 0xff))
	if !ok || got.PQ || got.MaxLuminance != 400 || got.MaxFrameAverage != 0 || math.Abs(got.MinLuminance-4) > 1e-9 {
		t.Errorf("without PQ = %+v, %t, want no PQ, 400, no average and 4", got, ok)
	}
}

func TestHDRMetadataOfBadEDID(t *testing.T) {
	block := []byte{0xe6, 0x06, 0x05, 0x01, 0x53, 0x49, 0x00}
	good := withCTA(block...)
	bare := append([]byte(nil), good[:128]...)
	noExtension := append([]byte(nil), good...)
	noExtension[128] = 0x70 // DisplayID
	pastEnd := withCTA(0xff, 0x06, 0x05)
	offsetPastEnd := append([]byte(nil), good...)
	offsetPastEnd[130] = 0xff
	noBlocks := append([]byte(nil), good...)
	noBlocks[130] = 0
	for name, data := range map[string][]byte{
		"empty": nil, "base block only": bare, "truncated extension": good[:133], "other extension": noExtension,
		"block past the end": pastEnd, "no data blocks": noBlocks, "short block": withCTA(0xe2, 0x06, 0x05),
		"empty block": withCTA(0xe0), "no HDR block": withCTA(0x42, 0x10, 0x1f),
	} {
		if got, ok := HDRMetadata(data); ok {
			t.Errorf("%s gave %+v", name, got)
		}
	}
	if _, ok := HDRMetadata(offsetPastEnd); !ok {
		t.Error("a descriptor offset past the end hid the HDR block")
	}
}
