local bdd = require("bdd")
local probe = require("probe")

local ok, err = bdd["then"]("^the probe module adds (\\d+) and (\\d+) to (\\d+)$", function(a, b, want)
  local got = probe.add(tonumber(a), tonumber(b))
  if got ~= tonumber(want) then
    error("probe add = " .. tostring(got) .. ", want " .. want)
  end
end)
if not ok then
  error(err)
end
