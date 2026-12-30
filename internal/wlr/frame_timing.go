package wlr

import "time"

// drawnFrame is a frame an output has drawn and not shown yet.
type drawnFrame struct {
	seq     uint32
	started time.Duration
	took    time.Duration // without what the GPU did after
	waited  time.Duration // when it was to be drawn, if it was held back
	clock   screenClock   // as it was when the drawing started
}

// missed is how many refreshes the frame showed after the first it could have
// made. It isn't timed where nothing predicts that refresh.
func (f drawnFrame) missed(shown time.Duration) (refreshes int, timed bool) {
	refresh := f.clock.refresh
	if refresh <= 0 || f.clock.last <= 0 {
		return 0, false
	}
	late := shown - f.clock.next(f.started)
	return max(0, int((late+refresh/2)/refresh)), true
}
