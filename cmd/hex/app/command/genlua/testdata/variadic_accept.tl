-- A variadic function accepts its fixed argument plus any number of
-- trailing arguments of the declared type.
local probe = require("probe")

local total, err = probe.sum(10, 1, 2, 3)
if err ~= nil then
	error(err)
end

if total ~= 16 then
	error("total=" .. tostring(total))
end

-- The default variadic type is any, so a mixed tail type-checks; collect
-- declares no returns, so the call stands alone.
probe.collect("a", 1, true)
