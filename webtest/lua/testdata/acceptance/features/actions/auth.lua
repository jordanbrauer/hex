-- Reusable action module loaded from the test-owned features tree.
local webtest = require("webtest")
local auth = {}

function auth.sign_in(page, token)
  local ok, err = webtest.header("X-Token", token)
  if err ~= nil then
    error(err)
  end

  webtest.visit("/login")
  webtest.see("Signed in")

  return page
end

return auth
