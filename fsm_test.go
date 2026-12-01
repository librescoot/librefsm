package librefsm

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// Test states
const (
	stateInit   StateID = "init"
	stateA      StateID = "a"
	stateB      StateID = "b"
	stateC      StateID = "c"
	stateParent StateID = "parent"
	stateChild1 StateID = "child1"
	stateChild2 StateID = "child2"
	stateCond   StateID = "condition"
	stateJunc   StateID = "junction"
	stateFinal  StateID = "final"
)

// Test events
const (
	evGo      EventID = "go"
	evBack    EventID = "back"
	evNext    EventID = "next"
	evTimeout EventID = "timeout"
	evDone    EventID = "done"
)

func TestBasicTransition(t *testing.T) {
	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evGo, stateB).
		Transition(stateB, evBack, stateA).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if m.CurrentState() != stateA {
		t.Errorf("expected state %s, got %s", stateA, m.CurrentState())
	}

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s, got %s", stateB, m.CurrentState())
	}

	if err := m.SendSync(Event{ID: evBack}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if m.CurrentState() != stateA {
		t.Errorf("expected state %s, got %s", stateA, m.CurrentState())
	}
}

func TestEntryExitActions(t *testing.T) {
	var entryCount, exitCount int32

	def := NewDefinition().
		State(stateA,
			WithOnEnter(func(c *Context) error {
				atomic.AddInt32(&entryCount, 1)
				return nil
			}),
			WithOnExit(func(c *Context) error {
				atomic.AddInt32(&exitCount, 1)
				return nil
			}),
		).
		State(stateB).
		Transition(stateA, evGo, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Entry should have fired once
	if atomic.LoadInt32(&entryCount) != 1 {
		t.Errorf("expected entry count 1, got %d", entryCount)
	}

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	// Exit should have fired
	if atomic.LoadInt32(&exitCount) != 1 {
		t.Errorf("expected exit count 1, got %d", exitCount)
	}
}

func TestGuard(t *testing.T) {
	var allowed bool

	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evGo, stateB,
			WithGuard(func(c *Context) bool {
				return allowed
			}),
		).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Guard blocks transition
	allowed = false
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateA {
		t.Errorf("guard should have blocked transition")
	}

	// Guard allows transition
	allowed = true
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateB {
		t.Errorf("guard should have allowed transition")
	}
}

func TestGuardFallthrough(t *testing.T) {
	var option1Allowed, option2Allowed bool

	def := NewDefinition().
		State(stateA).
		State(stateB).
		State(stateC).
		// Multiple transitions for same event, different guards
		Transition(stateA, evGo, stateB,
			WithGuard(func(c *Context) bool {
				return option1Allowed
			}),
		).
		Transition(stateA, evGo, stateC,
			WithGuard(func(c *Context) bool {
				return option2Allowed
			}),
		).
		// Add back transitions for resetting
		Transition(stateB, evBack, stateA).
		Transition(stateC, evBack, stateA).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Both guards block - no transition
	option1Allowed = false
	option2Allowed = false
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateA {
		t.Errorf("both guards blocked, should stay in stateA, got %v", m.CurrentState())
	}

	// First guard blocks, second allows - should take second transition (FALLTHROUGH!)
	option1Allowed = false
	option2Allowed = true
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateC {
		t.Errorf("second guard allowed (fallthrough), should be in stateC, got %v", m.CurrentState())
	}

	// Reset to stateA
	if err := m.SendSync(Event{ID: evBack}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	// First guard allows - should take first transition (doesn't try second)
	option1Allowed = true
	option2Allowed = false
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateB {
		t.Errorf("first guard allowed, should be in stateB, got %v", m.CurrentState())
	}
}

func TestTransitionAction(t *testing.T) {
	var actionData string

	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evGo, stateB,
			WithAction(func(c *Context) error {
				actionData = "executed"
				return nil
			}),
		).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if actionData != "executed" {
		t.Errorf("action was not executed")
	}
}

func TestHierarchicalStates(t *testing.T) {
	var entries []StateID

	def := NewDefinition().
		State(stateParent,
			WithDefaultChild(stateChild1),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateParent)
				return nil
			}),
		).
		State(stateChild1,
			WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild1)
				return nil
			}),
		).
		State(stateChild2,
			WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild2)
				return nil
			}),
		).
		State(stateB).
		Transition(stateChild1, evNext, stateChild2).
		Transition(stateParent, evGo, stateB). // Transition from parent applies to children
		Initial(stateParent)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Should have entered parent then child1
	if len(entries) != 2 || entries[0] != stateParent || entries[1] != stateChild1 {
		t.Errorf("expected [parent, child1], got %v", entries)
	}

	if m.CurrentState() != stateChild1 {
		t.Errorf("expected current state %s, got %s", stateChild1, m.CurrentState())
	}

	// IsInState should work for hierarchy
	if !m.IsInState(stateParent) {
		t.Error("should be in parent state")
	}
	if !m.IsInState(stateChild1) {
		t.Error("should be in child1 state")
	}

	// Transition within parent (child1 -> child2)
	entries = nil
	if err := m.SendSync(Event{ID: evNext}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if m.CurrentState() != stateChild2 {
		t.Errorf("expected current state %s, got %s", stateChild2, m.CurrentState())
	}

	// Parent entry should NOT have been called (LCA optimization)
	for _, e := range entries {
		if e == stateParent {
			t.Error("parent should not have been re-entered")
		}
	}
}

func TestConditionState(t *testing.T) {
	var goToB bool

	def := NewDefinition().
		State(stateA).
		ConditionState(stateCond, func(c *Context) StateID {
			if goToB {
				return stateB
			}
			return stateC
		}).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateCond).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Condition routes to C
	goToB = false
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateC {
		t.Errorf("expected state %s, got %s", stateC, m.CurrentState())
	}
}

func TestJunctionState(t *testing.T) {
	var actionRan bool

	def := NewDefinition().
		State(stateA).
		JunctionState(stateJunc,
			func(c *Context) StateID { return stateB },
			WithOnEnter(func(c *Context) error {
				actionRan = true
				return nil
			}),
		).
		State(stateB).
		Transition(stateA, evGo, stateJunc).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	// Junction entry action should have run
	if !actionRan {
		t.Error("junction entry action should have run")
	}

	// Should be in final state
	if m.CurrentState() != stateB {
		t.Errorf("expected state %s, got %s", stateB, m.CurrentState())
	}
}

func TestDeclarativeTimeout(t *testing.T) {
	def := NewDefinition().
		State(stateA,
			WithTimeout(50*time.Millisecond, evTimeout),
		).
		State(stateB).
		Transition(stateA, evTimeout, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Wait for timeout
	time.Sleep(100 * time.Millisecond)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timeout, got %s", stateB, m.CurrentState())
	}
}

func TestDeclarativeTimeoutWithCallback(t *testing.T) {
	stateAtAction := make(chan StateID, 1)

	def := NewDefinition().
		State(stateA,
			WithTimeout(50*time.Millisecond, evTimeout, func(c *Context) error {
				stateAtAction <- c.state
				return nil
			}),
		).
		State(stateB).
		Transition(stateA, evTimeout, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	assertTimerActionBeforeTransition(t, m, stateAtAction)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timeout, got %s", stateB, m.CurrentState())
	}
}

func TestImperativeTimer(t *testing.T) {
	def := NewDefinition().
		State(stateA,
			WithOnEnter(func(c *Context) error {
				c.StartTimer("test", 50*time.Millisecond, Event{ID: evTimeout})
				return nil
			}),
		).
		State(stateB).
		Transition(stateA, evTimeout, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Timer should be active
	if !m.TimerActive("test") {
		t.Error("timer should be active")
	}

	// Wait for timer
	time.Sleep(100 * time.Millisecond)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timer, got %s", stateB, m.CurrentState())
	}

	// Timer should be gone
	if m.TimerActive("test") {
		t.Error("timer should not be active after firing")
	}
}

func TestImperativeTimerWithCallback(t *testing.T) {
	stateAtAction := make(chan StateID, 1)

	def := NewDefinition().
		State(stateA,
			WithOnEnter(func(c *Context) error {
				c.StartTimer("test", 50*time.Millisecond, Event{ID: evTimeout}, func(ctx *Context) error {
					stateAtAction <- ctx.state
					return nil
				})
				return nil
			}),
		).
		State(stateB).
		Transition(stateA, evTimeout, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	assertTimerActionBeforeTransition(t, m, stateAtAction)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timer, got %s", stateB, m.CurrentState())
	}
}

func TestTimerCancelOnStateExit(t *testing.T) {
	def := NewDefinition().
		State(stateA,
			WithOnEnter(func(c *Context) error {
				c.StartTimer("test", 200*time.Millisecond, Event{ID: evTimeout})
				return nil
			}),
		).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateB).
		Transition(stateA, evTimeout, stateC). // Should never fire
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Exit state A before timer fires
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s, got %s", stateB, m.CurrentState())
	}

	// Wait past when timer would have fired
	time.Sleep(250 * time.Millisecond)

	// Should still be in B (timer was cancelled)
	if m.CurrentState() != stateB {
		t.Errorf("expected state %s (timer should be cancelled), got %s", stateB, m.CurrentState())
	}
}

func TestApplicationData(t *testing.T) {
	type AppData struct {
		Counter int
	}

	def := NewDefinition().
		State(stateA,
			WithOnEnter(func(c *Context) error {
				data := c.Data.(*AppData)
				data.Counter++
				return nil
			}),
		).
		Initial(stateA)

	appData := &AppData{}

	m, err := def.Build(WithData(appData))
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if appData.Counter != 1 {
		t.Errorf("expected counter 1, got %d", appData.Counter)
	}
}

func TestStateChangeCallback(t *testing.T) {
	var changes [][2]StateID

	def := NewDefinition().
		State(stateA).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateB).
		Transition(stateB, evNext, stateC).
		Initial(stateA)

	m, err := def.Build(
		WithStateChangeCallback(func(from, to StateID) {
			changes = append(changes, [2]StateID{from, to})
		}),
	)
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if err := m.SendSync(Event{ID: evNext}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if len(changes) != 2 {
		t.Errorf("expected 2 changes, got %d", len(changes))
	}

	if changes[0] != [2]StateID{stateA, stateB} {
		t.Errorf("unexpected first change: %v", changes[0])
	}

	if changes[1] != [2]StateID{stateB, stateC} {
		t.Errorf("unexpected second change: %v", changes[1])
	}
}

func TestWildcardTransition(t *testing.T) {
	def := NewDefinition().
		State(stateA).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateB).
		AnyStateTransition(evDone, stateC). // From any state
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Go to B first
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateB {
		t.Errorf("expected state %s, got %s", stateB, m.CurrentState())
	}

	// Wildcard transition from B to C
	if err := m.SendSync(Event{ID: evDone}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateC {
		t.Errorf("expected state %s, got %s", stateC, m.CurrentState())
	}
}

func TestValidation(t *testing.T) {
	tests := []struct {
		name    string
		def     *Definition
		wantErr bool
	}{
		{
			name:    "no initial state",
			def:     NewDefinition().State(stateA),
			wantErr: true,
		},
		{
			name:    "undefined initial",
			def:     NewDefinition().State(stateA).Initial(stateB),
			wantErr: true,
		},
		{
			name:    "undefined parent",
			def:     NewDefinition().State(stateA, WithParent(stateB)).Initial(stateA),
			wantErr: true,
		},
		{
			name:    "undefined transition target",
			def:     NewDefinition().State(stateA).Transition(stateA, evGo, stateB).Initial(stateA),
			wantErr: true,
		},
		{
			name:    "condition without function",
			def:     NewDefinition().ConditionState(stateCond, nil).Initial(stateCond),
			wantErr: true,
		},
		{
			name: "valid definition",
			def: NewDefinition().
				State(stateA).
				State(stateB).
				Transition(stateA, evGo, stateB).
				Initial(stateA),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.def.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestEventPayload(t *testing.T) {
	var receivedPayload string

	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evGo, stateB,
			WithAction(func(c *Context) error {
				if c.Event != nil && c.Event.Payload != nil {
					receivedPayload = c.Event.Payload.(string)
				}
				return nil
			}),
		).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evGo, Payload: "test-data"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}

	if receivedPayload != "test-data" {
		t.Errorf("expected payload 'test-data', got %q", receivedPayload)
	}
}

func TestTimeoutTransition(t *testing.T) {
	def := NewDefinition().
		State(stateA,
			WithTimeoutTransition(50*time.Millisecond, stateB),
		).
		State(stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if m.CurrentState() != stateA {
		t.Errorf("expected initial state %s, got %s", stateA, m.CurrentState())
	}

	// Wait for timeout transition
	time.Sleep(100 * time.Millisecond)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timeout transition, got %s", stateB, m.CurrentState())
	}
}

func TestTimeoutTransitionWithCallback(t *testing.T) {
	stateAtAction := make(chan StateID, 1)

	def := NewDefinition().
		State(stateA,
			WithTimeoutTransition(50*time.Millisecond, stateB, func(c *Context) error {
				stateAtAction <- c.state
				return nil
			}),
		).
		State(stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	assertTimerActionBeforeTransition(t, m, stateAtAction)

	if m.CurrentState() != stateB {
		t.Errorf("expected state %s after timeout transition, got %s", stateB, m.CurrentState())
	}
}

func TestTimeoutTransitionUndefinedTarget(t *testing.T) {
	def := NewDefinition().
		State(stateA,
			WithTimeoutTransition(50*time.Millisecond, "nonexistent"),
		).
		Initial(stateA)

	_, err := def.Build()
	if err == nil {
		t.Error("expected error for undefined timeout target, got nil")
	}
}

func TestBlockedEvents(t *testing.T) {
	var entryCount, exitCount int32

	def := NewDefinition().
		State(stateA,
			WithBlockedEvents(evGo),
			WithOnEnter(func(c *Context) error {
				atomic.AddInt32(&entryCount, 1)
				return nil
			}),
			WithOnExit(func(c *Context) error {
				atomic.AddInt32(&exitCount, 1)
				return nil
			}),
		).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateB).   // Should be pre-empted by BlockedEvents
		AnyStateTransition(evGo, stateC).   // Wildcard should also be pre-empted
		Transition(stateA, evNext, stateB). // Unblocked transition still works
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// Sending the blocked event must NOT transition or fire exit.
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateA {
		t.Errorf("blocked event should not transition; got state %s", m.CurrentState())
	}
	if atomic.LoadInt32(&exitCount) != 0 {
		t.Errorf("blocked event should not fire OnExit; exitCount=%d", exitCount)
	}

	// An unblocked event in the same state still transitions.
	if err := m.SendSync(Event{ID: evNext}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateB {
		t.Errorf("unblocked event should transition; got state %s", m.CurrentState())
	}
	if atomic.LoadInt32(&exitCount) != 1 {
		t.Errorf("unblocked event should fire OnExit; exitCount=%d", exitCount)
	}
}

// TestBlockedEventsInheritedFromParent verifies that BlockedEvents declared
// on a parent state apply to all descendants — useful for grouping inputs
// that should be ignored across a whole hierarchical region.
func TestBlockedEventsInheritedFromParent(t *testing.T) {
	def := NewDefinition().
		State(stateParent,
			WithBlockedEvents(evGo),
			WithDefaultChild(stateChild1),
		).
		State(stateChild1, WithParent(stateParent)).
		State(stateB).
		Transition(stateChild1, evGo, stateB).
		Initial(stateParent)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	// We auto-entered the default child of stateParent.
	if m.CurrentState() != stateChild1 {
		t.Fatalf("expected state %s, got %s", stateChild1, m.CurrentState())
	}

	// stateParent blocks evGo, so the child's transition is pre-empted.
	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if m.CurrentState() != stateChild1 {
		t.Errorf("parent BlockedEvents should pre-empt child transition; got %s", m.CurrentState())
	}
}

// An entry action is a side effect, not a veto: gating is what guards are
// for. So a failing OnEnter must still leave the machine in the target state
// and must still notify observers, or anything mirroring the state (a Redis
// hash, a dashboard) silently diverges from the machine.
func TestStateChangeCallbackFiresWhenEntryActionFails(t *testing.T) {
	var changes [][2]StateID
	entryErr := errors.New("entry action failed")

	def := NewDefinition().
		State(stateA).
		State(stateB, WithOnEnter(func(c *Context) error { return entryErr })).
		Transition(stateA, evGo, stateB).
		Initial(stateA)

	m, err := def.Build(
		WithStateChangeCallback(func(from, to StateID) {
			changes = append(changes, [2]StateID{from, to})
		}),
	)
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	sendErr := m.SendSync(Event{ID: evGo})

	if sendErr == nil {
		t.Error("SendSync returned nil; the entry action error must still reach the caller")
	} else if !errors.Is(sendErr, entryErr) {
		t.Errorf("SendSync error = %v; want it to wrap the entry action error", sendErr)
	}

	if got := m.CurrentState(); got != stateB {
		t.Errorf("CurrentState() = %q, want %q", got, stateB)
	}

	if len(changes) != 1 {
		t.Fatalf("callback fired %d times, want 1 (state changed, so observers must be told)", len(changes))
	}
	if changes[0] != [2]StateID{stateA, stateB} {
		t.Errorf("callback got %v, want [%s %s]", changes[0], stateA, stateB)
	}
}

func TestSetStateCallbackFiresWhenEntryActionFails(t *testing.T) {
	var changes [][2]StateID
	entryErr := errors.New("entry action failed")

	def := NewDefinition().
		State(stateA).
		State(stateB, WithOnEnter(func(c *Context) error { return entryErr })).
		Initial(stateA)

	m, err := def.Build(
		WithStateChangeCallback(func(from, to StateID) {
			changes = append(changes, [2]StateID{from, to})
		}),
	)
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	setErr := m.SetState(stateB)

	if setErr == nil || !errors.Is(setErr, entryErr) {
		t.Errorf("SetState error = %v; want it to wrap the entry action error", setErr)
	}
	if got := m.CurrentState(); got != stateB {
		t.Errorf("CurrentState() = %q, want %q", got, stateB)
	}
	if len(changes) != 1 || changes[0] != [2]StateID{stateA, stateB} {
		t.Errorf("callback changes = %v, want one [%s %s]", changes, stateA, stateB)
	}
}

// Entering an explicit child from outside the parent group must run that
// child's OnEnter exactly once. enterFromAncestor walks the chain parent ->
// child, and entering the parent already resolves its default child, so a
// child that is also the default was entered twice.
func TestEnterDefaultChildFromOutsideGroupOnce(t *testing.T) {
	var entries []StateID

	def := NewDefinition().
		State(stateParent, WithDefaultChild(stateChild1)).
		State(stateChild1, WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild1)
				return nil
			}),
		).
		State(stateChild2, WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild2)
				return nil
			}),
		).
		State(stateB).
		Transition(stateB, evGo, stateChild1).
		Transition(stateB, evNext, stateChild2).
		Initial(stateB)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evGo}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if got := m.CurrentState(); got != stateChild1 {
		t.Fatalf("CurrentState() = %q, want %q", got, stateChild1)
	}
	if len(entries) != 1 || entries[0] != stateChild1 {
		t.Errorf("child entries = %v, want exactly [%s]", entries, stateChild1)
	}
}

// Entering a non-default child directly must not run the default child's
// OnEnter on the way past the parent.
func TestEnterNonDefaultChildFromOutsideGroupSkipsDefault(t *testing.T) {
	var entries []StateID

	def := NewDefinition().
		State(stateParent, WithDefaultChild(stateChild1)).
		State(stateChild1, WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild1)
				return nil
			}),
		).
		State(stateChild2, WithParent(stateParent),
			WithOnEnter(func(c *Context) error {
				entries = append(entries, stateChild2)
				return nil
			}),
		).
		State(stateB).
		Transition(stateB, evNext, stateChild2).
		Initial(stateB)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer m.Stop()

	if err := m.SendSync(Event{ID: evNext}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if got := m.CurrentState(); got != stateChild2 {
		t.Fatalf("CurrentState() = %q, want %q", got, stateChild2)
	}
	if len(entries) != 1 || entries[0] != stateChild2 {
		t.Errorf("child entries = %v, want exactly [%s] with no %s", entries, stateChild2, stateChild1)
	}
}

// A fire that lost the race with a restart of the same timer name must not
// consume the replacement timer or deliver its event early.
func TestStaleTimerFireKeepsRestartedTimer(t *testing.T) {
	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evTimeout, stateB).
		Initial(stateA)

	m, err := def.Build()
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	m.StartTimer("t", time.Hour, Event{ID: evTimeout})
	m.timerMu.Lock()
	stale := m.timers["t"]
	m.timerMu.Unlock()

	m.StartTimer("t", time.Hour, Event{ID: evTimeout})
	defer m.StopAllTimers()

	m.fireTimer("t", stale)

	if !m.TimerActive("t") {
		t.Fatal("restarted timer was removed by the stale fire")
	}
	if n := len(m.events); n != 0 {
		t.Fatalf("stale fire queued %d events, want 0", n)
	}
}

// assertTimerActionBeforeTransition waits for a timer action to report the
// state it ran in, then lets the event loop finish the timer's event.
func assertTimerActionBeforeTransition(t *testing.T, m *Machine, stateAtAction <-chan StateID) {
	t.Helper()
	select {
	case s := <-stateAtAction:
		if s != stateA {
			t.Errorf("timer action ran in state %s, want %s (before the transition)", s, stateA)
		}
	case <-time.After(time.Second):
		t.Fatal("timer action did not run")
	}
	if err := m.SendSync(Event{ID: "barrier"}); err != nil {
		t.Fatalf("barrier: %v", err)
	}
}

// SendSync must wait for queue space instead of dropping the event and then
// waiting forever for a result that never comes.
func TestSendSyncWaitsForFullQueue(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	def := NewDefinition().
		State(stateA).
		State(stateB).
		State(stateC).
		Transition(stateA, evGo, stateB, WithAction(func(c *Context) error {
			close(entered)
			<-release
			return nil
		})).
		Transition(stateB, evNext, stateC).
		Initial(stateA)

	m, err := def.Build(WithEventQueueSize(1))
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer func() { _ = m.Stop() }()

	m.Send(Event{ID: evGo})
	<-entered
	m.Send(Event{ID: "filler"})

	result := make(chan error, 1)
	go func() { result <- m.SendSync(Event{ID: evNext}) }()

	// Let SendSync reach the full queue before the loop drains it.
	time.Sleep(20 * time.Millisecond)
	close(release)

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("SendSync: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("SendSync did not return; event was dropped")
	}
	if got := m.CurrentState(); got != stateC {
		t.Fatalf("state = %s, want %s", got, stateC)
	}
}

func TestSendSyncReturnsWhenMachineStopsWithFullQueue(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	def := NewDefinition().
		State(stateA).
		State(stateB).
		Transition(stateA, evGo, stateB, WithAction(func(c *Context) error {
			close(entered)
			<-release
			return nil
		})).
		Initial(stateA)

	m, err := def.Build(WithEventQueueSize(1))
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer func() { close(release); _ = m.Stop() }()

	m.Send(Event{ID: evGo})
	<-entered
	m.Send(Event{ID: "filler"})

	result := make(chan error, 1)
	go func() { result <- m.SendSync(Event{ID: "blocked"}) }()
	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("SendSync error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("SendSync did not return after the machine stopped")
	}
}
