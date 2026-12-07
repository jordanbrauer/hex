List the tools the agent's registry exposes.

The result is a sorted array of tool names, or an empty table when the module
has no registry configured. Use it for introspection — a script can show the
available tools, or guard a call before passing names to `ai.ask`'s `tools`
option.

```lua
local names, err = ai.tools()
if err ~= nil then
    error(err)
end

for _, name in ipairs(names) do
    print(name)
end
```
