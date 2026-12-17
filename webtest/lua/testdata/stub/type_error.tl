local webtest = require("webtest")

local page = webtest.page(42)
local status: string = page:status()
