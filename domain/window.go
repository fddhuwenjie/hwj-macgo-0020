package domain

import (
	"fmt"
	"time"
)

// WindowOwnsSequence uses the persisted monotonic window sequence rather than
// a wall-clock timestamp to determine ownership.
func WindowOwnsSequence(windowSequence, sampleWindowSequence int64) bool {
	return windowSequence > 0 && windowSequence == sampleWindowSequence
}

// ObservationWindow 观测窗口值对象，界定一组样本的有效时间范围。
type ObservationWindow struct {
	Start      time.Time
	End        time.Time
	Generation int64
}

// NewObservationWindow 创建观测窗口。
func NewObservationWindow(start, end time.Time, generation int64) (ObservationWindow, error) {
	if generation < 1 {
		return ObservationWindow{}, fmt.Errorf("%w: 代次至少为1", ErrInvalidWindow)
	}
	if end.Before(start) {
		return ObservationWindow{}, fmt.Errorf("%w: 结束时间不得早于开始时间", ErrInvalidWindow)
	}
	if end.Sub(start) > 24*time.Hour {
		return ObservationWindow{}, fmt.Errorf("%w: 窗口不超过24小时", ErrInvalidWindow)
	}
	return ObservationWindow{Start: start, End: end, Generation: generation}, nil
}

// Contains 判断时间点是否在窗口内（含边界）。
func (w ObservationWindow) Contains(t time.Time) bool {
	return !t.Before(w.Start) && !t.After(w.End)
}

// Active 判断在指定时刻窗口是否活跃（尚未结束）。
func (w ObservationWindow) Active(t time.Time) bool {
	return !t.After(w.End) && !t.Before(w.Start)
}

// Overlaps 判断与另一个窗口是否有重叠。
func (w ObservationWindow) Overlaps(other ObservationWindow) bool {
	return w.Start.Before(other.End) && other.Start.Before(w.End)
}

// Copy 返回深拷贝。
func (w ObservationWindow) Copy() ObservationWindow {
	return w
}
