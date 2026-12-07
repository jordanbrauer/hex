-- Exercises the i18n module's Lua surface: every function in the generated
-- i18n/lua/i18n.d.tl record is called with its declared argument and return
-- types, so a stub that drifts from the module descriptor fails to
-- type-check.
local i18n = require("i18n")

local plain: string = i18n.t("Hello, world")
local formatted: string = i18n.t("Hello, %s", {"world"})
local plural: string = i18n.tn("%d apple", "%d apples", 3, {3})
local context: string = i18n.tc("File", "menu")
local pluralContext: string = i18n.tnc("%d item", "%d items", 2, "cart", {2})
local domain: string = i18n.td("errors", "not found")
local pluralDomain: string = i18n.tdn("errors", "%d error", "%d errors", 2, {2})
local switched: boolean = i18n.use("es")
local current: string = i18n.current()
local fallback: string = i18n.fallback()
local languages: {string} = i18n.languages()
local translated: boolean = i18n.is_translated("Hello, world")

if switched and translated and #plain > 0 and #formatted > 0 and #plural > 0
    and #context > 0 and #pluralContext > 0 and #domain > 0 and #pluralDomain > 0
    and #languages > 0 then
    return #current + #fallback
end

return 0
