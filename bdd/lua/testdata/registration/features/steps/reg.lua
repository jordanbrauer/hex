local bdd = require("bdd")

local function expect_error(label, ok, err)
  if ok ~= nil then
    error(label .. ": expected nil value, got " .. tostring(ok))
  end
  if type(err) ~= "table" or err.message == "" then
    error(label .. ": expected non-empty structured error table, got " .. tostring(err))
  end
end

local ok, err = bdd.step("(", function() end)
expect_error("bad regex", ok, err)

ok, err = bdd.step("^x$", "not a function")
expect_error("non-function", ok, err)

ok, err = bdd.step("^x$", function() end, { nope = true })
expect_error("unknown option", ok, err)

ok, err = bdd.step("(a)(b)(c)(d)(e)(f)(g)(h)(i)", function() end)
expect_error("too many captures", ok, err)

local function ok_or_error(label, value, err_value)
  if value ~= true or err_value ~= nil then
    error(label .. ": " .. tostring(err_value))
  end
end

local g_ok, g_err = bdd.given("^the Lua given alias works$", function() end)
ok_or_error("given", g_ok, g_err)

local w_ok, w_err = bdd.when("^the Lua when alias works$", function() end)
ok_or_error("when", w_ok, w_err)

local t_ok, t_err = bdd["then"]("^the Lua then alias works$", function() end)
ok_or_error("then", t_ok, t_err)

local s_ok, s_err = bdd.step("^the Lua step alias works$", function() end)
ok_or_error("step", s_ok, s_err)
