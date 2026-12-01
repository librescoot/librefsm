# librefsm

A lightweight, hierarchical finite state machine library for Go.

Part of the [Librescoot](https://librescoot.org/) open-source platform.

## Overview

librefsm is a flexible FSM library designed for building robust state machines with support for hierarchical states, guards, timers, and conditional transitions. Originally developed for the Librescoot project to manage vehicle state logic.

## Features

- **Hierarchical States**: Organize states in parent-child relationships
- **Condition & Junction States**: Automatic state transitions based on runtime conditions
- **Guards**: Conditional transition execution
- **Timers**: Declarative timeout support with automatic cleanup
- **Event Queue**: Asynchronous and synchronous event processing
- **Type Safety**: Strongly-typed state and event IDs
- **State Callbacks**: Entry and exit actions for each state
- **Transition Actions**: Execute code during state transitions

## Installation

```bash
go get github.com/librescoot/librefsm
```

## Quick Start

```go
package main

import (
    "context"
    "github.com/librescoot/librefsm"
)

func main() {
    // Build state machine - string literals work directly
    def := librefsm.NewDefinition().
        State("off").
        State("on").
        Transition("off", "toggle", "on").
        Transition("on", "toggle", "off").
        Initial("off")

    // Create and start machine
    m, _ := def.Build()
    m.Start(context.Background())

    // Send events
    m.Send(librefsm.Event{ID: "toggle"}) // off -> on
    m.Send(librefsm.Event{ID: "toggle"}) // on -> off

    m.Stop()
}
```

## Advanced Example

With callbacks, typed constants, and timers:

```go
package main

import (
    "context"
    "fmt"
    "time"

    "github.com/librescoot/librefsm"
)

// Define typed constants for compile-time safety
const (
    StateOff  librefsm.StateID = "off"
    StateOn   librefsm.StateID = "on"
    EvToggle  librefsm.EventID = "toggle"
    EvTimeout librefsm.EventID = "timeout"
)

func main() {
    def := librefsm.NewDefinition().
        State(StateOff,
            librefsm.WithOnEnter(func(c *librefsm.Context) error {
                fmt.Println("Light off")
                return nil
            }),
        ).
        State(StateOn,
            librefsm.WithTimeout(5*time.Second, EvTimeout),
            librefsm.WithOnEnter(func(c *librefsm.Context) error {
                fmt.Println("Light on (auto-off in 5s)")
                return nil
            }),
        ).
        Transition(StateOff, EvToggle, StateOn).
        Transition(StateOn, EvToggle, StateOff).
        Transition(StateOn, EvTimeout, StateOff).
        Initial(StateOff)

    m, _ := def.Build()
    m.Start(context.Background())

    m.SendSync(librefsm.Event{ID: EvToggle}) // off -> on
    time.Sleep(6 * time.Second)               // wait for timeout -> off

    m.Stop()
}
```

### Simplified Timeout Transitions

Use `WithTimeoutTransition` to automatically create the timeout transition without manually defining the event:

```go
def := librefsm.NewDefinition().
    State(StateOff,
        librefsm.WithOnEnter(func(c *librefsm.Context) error {
            fmt.Println("Light off")
            return nil
        }),
    ).
    State(StateOn,
        // Automatically transitions to StateOff after 5 seconds
        librefsm.WithTimeoutTransition(5*time.Second, StateOff),
        librefsm.WithOnEnter(func(c *librefsm.Context) error {
            fmt.Println("Light on (auto-off in 5s)")
            return nil
        }),
    ).
    Transition(StateOff, EvToggle, StateOn).
    Transition(StateOn, EvToggle, StateOff).
    // No need to manually define the timeout transition
    Initial(StateOff)
```

## Execution Model

- One event loop goroutine processes queued events in order. Guards, transition actions, `OnEnter`, `OnExit`, conditions and timer actions all run on it while it holds the machine lock, so they must not call locking `Machine` methods such as `CurrentState`, `IsInState` or `SendSync`. Use `ctx.Send` to queue follow-up events.
- `Send` never blocks: when the queue (default 100, see `WithEventQueueSize`) is full, the event is dropped and an error is logged. `SendSync` never drops: it waits for queue space, then for the event to be processed, and returns the context error if the machine stops first.
- A firing timer queues its event like `Send`. A timer action (the optional callback of `WithTimeout`, `WithTimeoutTransition` and `Context.StartTimer`) runs on the event loop immediately before that event is processed.
- Restarting a timer under the same name replaces it; a fire of the old timer that was already in flight is discarded.

## Transition Semantics

A transition exits states from the current leaf up to, but not including, the least common ancestor (LCA) of the leaf and the target, runs the transition action, then enters states from the LCA down to the target. The target's `DefaultChild` chain is then entered. The LCA of a state and one of its ancestors is that ancestor, and the LCA of a state with itself is the state. This gives the following behavior for transitions that stay within a state:

| Transition | Callbacks |
|---|---|
| `a -> a` (self-transition on a leaf) | transition action, `OnEnter(a)`. `OnExit(a)` does not run. |
| `child -> parent` | `OnExit(child)`, transition action, `OnEnter(parent)`, then `parent`'s default child is entered. `OnExit(parent)` does not run, although `OnEnter(parent)` runs again. |
| `parent -> parent` while in `child` | Same as `child -> parent`: the current leaf is the exit origin, regardless of which state declared the transition. |
| `parent -> child` | `OnEnter(child)` only. |

Because the re-entered state is never exited, its timers are not cleaned up: state-scoped timers it started and timers declared with `WithTimer` keep running, unless `OnEnter` restarts them by name. Its declarative timeout (`WithTimeout`/`WithTimeoutTransition`) is restarted on re-entry.

The state change callback fires only when the leaf state differs before and after the transition. `a -> a`, and `child -> parent` that ends in the same default child, do not fire it.

`SetState` uses the same exit/enter rules, except that `SetState` to the current leaf does nothing, and the state change callback fires on every other call, even when the resulting leaf equals the previous one.

## Documentation

See [example_test.go](example_test.go) for comprehensive examples including:
- Traffic light FSM with timers
- Vehicle state machine with hierarchical states and guards
- Condition and junction state usage

## Testing

```bash
go test -v
```

## License

Original Librescoot code in this repository is available, at your option, under
[AGPL-3.0-only](LICENSE) or [CC-BY-NC-SA-4.0](LICENSE.CC-BY-NC-SA-4.0).
Third-party code retains its existing license.

The maintainers reserve the right to grant separate licenses for commercial distribution; please contact the maintainers to discuss commercial licensing.

[![AGPL v3][agpl-image]][agpl-3.0]

[agpl-3.0]: https://www.gnu.org/licenses/agpl-3.0.en.html
[agpl-image]: https://www.gnu.org/graphics/agplv3-88x31.png

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

---

Part of the [Librescoot](https://github.com/librescoot/librescoot) project
