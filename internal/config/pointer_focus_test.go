package config

import (
	"testing"
	"time"
)

func TestPointerFocusAndHidingSettings(t *testing.T) {
	cfg, err := Parse("test", []byte(`input {
    focus-follows-mouse max-scroll-amount="10%"
    warp-mouse-to-focus mode="center-xy"
}
cursor {
    hide-when-typing
    hide-after-inactive-ms 1500
}
`))
	if err != nil {
		t.Fatal(err)
	}
	follow, warp := cfg.Input.FocusFollowsMouse, cfg.Input.WarpMouseToFocus
	if follow == nil || follow.MaxScrollAmount == nil || *follow.MaxScrollAmount != 0.1 {
		t.Errorf("focus-follows-mouse = %+v, want a limit of 0.1", follow)
	}
	if warp == nil || warp.Mode != "center-xy" {
		t.Errorf("warp-mouse-to-focus = %+v, want center-xy", warp)
	}
	if after := cfg.Cursor.HideAfterInactive; !cfg.Cursor.HideWhenTyping || after == nil || *after != 1500*time.Millisecond {
		t.Errorf("cursor = %+v, want typing and 1500 ms", cfg.Cursor)
	}
	for _, bad := range []string{
		`input { focus-follows-mouse max-scroll-amount="10"; }`,
		`input { warp-mouse-to-focus mode="corner"; }`,
		`input { warp-mouse-to-focus max-scroll-amount="10%"; }`,
	} {
		if _, err := Parse("test", []byte(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}
