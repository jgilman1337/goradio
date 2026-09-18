package station

// NotifyFillNext wakes the queue filler so it can scan the library and load
// into an open next-queue slot. Calls coalesce while the filler has not
// consumed the previous wakeup.
func (s *Station) NotifyFillNext() {
	if s == nil || s.fillWake == nil {
		return
	}
	select {
	case s.fillWake <- struct{}{}:
	default:
	}
}
