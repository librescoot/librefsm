package librefsm

import (
	"time"
)

// timerEntry tracks a running timer
type timerEntry struct {
	timer      *time.Timer
	event      Event
	scope      TimerScope
	ownerState StateID
	duration   time.Duration
	action     func(*Context) error // Optional callback to run before sending event
}

// startTimerInternal starts a named timer with scope tracking
func (m *Machine) startTimerInternal(name string, duration time.Duration, event Event, scope TimerScope, owner StateID) {
	m.startTimerInternalWithAction(name, duration, event, scope, owner, nil)
}

// startTimerInternalWithAction starts a named timer with an optional action callback
func (m *Machine) startTimerInternalWithAction(name string, duration time.Duration, event Event, scope TimerScope, owner StateID, action func(*Context) error) {
	m.timerMu.Lock()
	defer m.timerMu.Unlock()

	// Cancel existing timer with same name
	if existing, ok := m.timers[name]; ok {
		existing.timer.Stop()
		delete(m.timers, name)
	}

	entry := &timerEntry{
		event:      event,
		scope:      scope,
		ownerState: owner,
		duration:   duration,
		action:     action,
	}
	entry.timer = time.AfterFunc(duration, func() { m.fireTimer(name, entry) })
	m.timers[name] = entry

	m.logger.Debug("timer started", "name", name, "duration", duration, "event", event.ID)
}

// fireTimer delivers an expired timer's event. Stop cannot recall a callback
// that is already waiting for timerMu, so a fire is honored only while its
// own entry is still registered under the name; a restarted timer has
// replaced it.
func (m *Machine) fireTimer(name string, entry *timerEntry) {
	m.timerMu.Lock()
	if m.timers[name] != entry {
		m.timerMu.Unlock()
		return
	}
	delete(m.timers, name)
	m.timerMu.Unlock()

	m.logger.Debug("timer fired", "name", name, "event", entry.event.ID)

	if entry.action == nil {
		m.Send(entry.event)
		return
	}
	m.Send(Event{
		ID:      entry.event.ID,
		Payload: &timerEventPayload{original: entry.event.Payload, action: entry.action, name: name},
	})
}

// timerEventPayload carries a timer action to the event loop, which runs it
// under the machine lock immediately before processing the timer's event.
type timerEventPayload struct {
	original any
	action   func(*Context) error
	name     string
}

// StartTimer starts a named timer (global scope by default from external calls)
func (m *Machine) StartTimer(name string, duration time.Duration, event Event) {
	m.startTimerInternal(name, duration, event, TimerScopeGlobal, "")
}

// StopTimer stops a timer by name
func (m *Machine) StopTimer(name string) {
	m.timerMu.Lock()
	defer m.timerMu.Unlock()

	if entry, ok := m.timers[name]; ok {
		entry.timer.Stop()
		delete(m.timers, name)
		m.logger.Debug("timer stopped", "name", name)
	}
}

// StopAllTimers stops all running timers
func (m *Machine) StopAllTimers() {
	m.timerMu.Lock()
	defer m.timerMu.Unlock()

	for name, entry := range m.timers {
		entry.timer.Stop()
		m.logger.Debug("timer stopped (cleanup)", "name", name)
	}
	m.timers = make(map[string]*timerEntry)
}

// TimerActive checks if a timer is running
func (m *Machine) TimerActive(name string) bool {
	m.timerMu.Lock()
	defer m.timerMu.Unlock()
	_, ok := m.timers[name]
	return ok
}

// resetTimer resets a timer to a new duration (preserving the event)
func (m *Machine) resetTimer(name string, duration time.Duration) {
	m.timerMu.Lock()
	entry, ok := m.timers[name]
	if !ok {
		m.timerMu.Unlock()
		return
	}
	event := entry.event
	scope := entry.scope
	owner := entry.ownerState
	action := entry.action
	entry.timer.Stop()
	delete(m.timers, name)
	m.timerMu.Unlock()

	m.startTimerInternalWithAction(name, duration, event, scope, owner, action)
}

// cleanupTimersForState cancels all state-scoped timers owned by the given state
func (m *Machine) cleanupTimersForState(stateID StateID) {
	m.timerMu.Lock()
	defer m.timerMu.Unlock()

	for name, entry := range m.timers {
		if entry.scope == TimerScopeState && entry.ownerState == stateID {
			entry.timer.Stop()
			delete(m.timers, name)
			m.logger.Debug("timer cleaned up (state exit)", "name", name, "state", stateID)
		}
	}
}
