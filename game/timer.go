package game

import "time"

func StartTimer(state *GameState, duration time.Duration, onFire func()) {
	StartTimerWithWarning(state, duration, 0, nil, onFire)
}

func StartTimerWithWarning(state *GameState, duration, warnBefore time.Duration, onWarn, onFire func()) {
	if duration <= 0 {
		CancelTimer(state)
		return
	}

	state.mu.Lock()
	state.timerToken++
	token := state.timerToken
	if state.timer != nil {
		state.timer.Stop()
	}
	if state.warnTimer != nil {
		state.warnTimer.Stop()
		state.warnTimer = nil
	}

	timer := time.NewTimer(duration)
	state.timer = timer
	state.phaseDeadline = time.Now().Add(duration)

	var warnTimer *time.Timer
	if onWarn != nil && warnBefore > 0 && duration > warnBefore {
		warnTimer = time.NewTimer(duration - warnBefore)
		state.warnTimer = warnTimer
	}
	state.mu.Unlock()

	if warnTimer != nil {
		go func() {
			<-warnTimer.C
			state.mu.Lock()
			stale := token != state.timerToken
			if !stale {
				state.warnTimer = nil
			}
			state.mu.Unlock()
			if !stale {
				onWarn()
			}
		}()
	}

	go func() {
		<-timer.C

		state.mu.Lock()
		stale := token != state.timerToken
		if !stale {
			state.timer = nil
			state.phaseDeadline = time.Time{}
		}
		state.mu.Unlock()

		if stale {
			return
		}
		onFire()
	}()
}

func CancelTimer(state *GameState) {
	state.mu.Lock()
	defer state.mu.Unlock()

	state.timerToken++
	state.phaseDeadline = time.Time{}
	if state.timer != nil {
		state.timer.Stop()
		state.timer = nil
	}
	if state.warnTimer != nil {
		state.warnTimer.Stop()
		state.warnTimer = nil
	}
}

func PhaseDeadline(state *GameState) time.Time {
	state.mu.RLock()
	defer gRLockDone(state)
	return state.phaseDeadline
}

func gRLockDone(state *GameState) {
	state.mu.RUnlock()
}

func Remaining(state *GameState) time.Duration {
	state.mu.RLock()
	deadline := state.phaseDeadline
	state.mu.RUnlock()
	if deadline.IsZero() {
		return 0
	}
	rem := time.Until(deadline)
	if rem < 0 {
		return 0
	}
	return rem.Round(time.Second)
}
