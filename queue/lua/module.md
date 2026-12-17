Publish a message to a queue topic.

The module wraps the application's `queue.Queue` — hex/queue/provider binds
the in-memory backend by default, or the backend the application supplies —
so a Lua-published message reaches Go subscribers immediately.

The body is a string on the Lua side; hex/queue stores raw bytes. Structured
payloads should be JSON-encoded before publishing.

```lua
local queue = require("queue")

local id, err = queue.publish("send_email", '{"to":"a@b.c"}')
if err ~= nil then error(err) end
```

Publishing is one-way: Lua cannot subscribe to a topic yet.

Every function returns the `(value, err)` tuple (ADR-0026): the published
message ID and `nil` on success, `nil` and a structured error table on failure.
