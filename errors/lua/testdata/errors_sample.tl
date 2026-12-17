-- Exercises the generated errors module stub: kind helpers, records, options,
-- immutable :with/:wrap methods, errors.is, and errors.raise.
local errors = require("errors")

local def, err = errors.conflict(
    "widget.out_of_stock",
    "insufficient stock for {sku}",
    {
        fields = {
            { field = "sku", path = { "items", "sku" }, code = "required", message = "sku is required" },
        },
        attrs = { sku = "A-1" },
        details = { hint = "retry later" },
        retryable = false,
        visibility = "public",
    }
)

local updated = def:with({ sku = "B-2", requested = 3 })
local wrapped = updated:wrap("root cause")
local code: string = wrapped.code
local message: string = wrapped.message
local field = wrapped.fields[1]
local path: { string } = field.path
local attrs: { string:any } = wrapped.attrs
local details: { string:any } = wrapped.details
local retryable: boolean = wrapped.retryable
local visibility: string = wrapped.visibility

local missing, newErr = errors.not_found("widget.missing", "widget {id} not found", {
    attrs = { id = "w1" },
})
local plain, plainErr = errors.new("app.failed", "something failed")
local limited = errors.rate_limited("app.throttled", "slow down")
local internal = errors.internal("app.internal", "secret detail")

local match, isErr = errors.is(updated, def)
local byCode: boolean = errors.is(wrapped, "widget.out_of_stock")

errors.raise(updated)

if code == "" or message == "" or #path == 0 or attrs == nil or details == nil then
    return 0
end

return 1
