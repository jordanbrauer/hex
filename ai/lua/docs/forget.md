Drop a conversation's stored history.

Returns `true` when the history is gone and `(nil, errTable)` when the store
refuses. With no `ConversationStore` configured there is no history to drop and
the call succeeds — a missing conversation is not an error, matching
`ai.ConversationStore.Delete`.

```lua
local ok, err = ai.forget("thread-42")
if err ~= nil then
    error(err)
end
```
