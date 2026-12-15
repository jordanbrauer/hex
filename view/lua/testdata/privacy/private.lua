local secret = "hidden"
local function hidden()
  return "hidden-fn"
end

function visible()
  return hidden()
end

brand = "Public"
