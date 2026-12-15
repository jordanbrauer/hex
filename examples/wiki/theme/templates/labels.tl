-- Teal template scripts type-check at load time. SafeHTML is a runtime global,
-- so a Teal script that calls it declares the global type first.

global SafeHTML: function(text: string): any

local function trim(value: string): string
  return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

function teal_badge(label: string): any
  return SafeHTML('<span class="inline-flex rounded-full border border-line bg-surface px-2.5 py-0.5 text-xs">' .. trim(label) .. "</span>")
end

global docs_section: string = "Template scripts"
