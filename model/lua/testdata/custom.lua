local widgets = require("widgets")

local published, err = widgets.publish({
    id = "w1",
    channel = "email",
    request_id = "req-1",
    dry_run = true,
})
assert(err == nil, tostring(err))
assert(published.id == "w1", "id=" .. tostring(published.id))
assert(published.channel == "email", "channel=" .. tostring(published.channel))
assert(published.published == true, "published=" .. tostring(published.published))
assert(published.request_id == "req-1", "request_id=" .. tostring(published.request_id))
assert(published.dry_run == true, "dry_run=" .. tostring(published.dry_run))
assert(published.hidden == nil, "hidden leaked")
assert(published.hidden_leak == nil, "generic json tag leaked")

local pong, pingErr = widgets.ping()
assert(pingErr == nil, tostring(pingErr))
assert(type(pong) == "table", "ping result type=" .. type(pong))

local echoed, echoErr = widgets.echo("hello")
assert(echoErr == nil, tostring(echoErr))
assert(echoed == "echo:hello", "echoed=" .. tostring(echoed))
