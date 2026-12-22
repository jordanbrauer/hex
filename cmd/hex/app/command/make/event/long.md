Generate an event payload struct and topic constant at `app/event/<snake>.go`.

The struct name is PascalCase and the topic is the lower-case snake_case name
with underscores replaced by dots (`order-placed` -> `order.placed`). Emit the
event with `app.Emit(event.OrderPlacedName, event.OrderPlaced{...})`; pair it
with `hex make listener` to subscribe a handler.
