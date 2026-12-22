Generate an event listener at `app/listener/<snake>.go` and subscribe it to the
hex event bus.

On first use the command creates `app/provider/events.go` with an `Events`
provider and a `// hex:events` marker, registers `&provider.Events{}` above
`// hex:providers` in `app/boot.go`, and adds the listener import and call
above `// hex:events`. Later runs accumulate listeners above the same marker.

The listener subscribes to the event bus topic derived from the name
(`order-placed` -> `order.placed`); pair it with `hex make event` for the
payload type.
