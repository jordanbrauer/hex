local webtest = require("webtest")

local page = webtest.page("/interactions")
local dump: integer = page:dump()
