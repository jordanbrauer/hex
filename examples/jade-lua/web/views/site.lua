-- Root scope: inherited by every template and script below web/views/.
site_name = "Jade & Lua"
site_tagline = "Server-side Pug components with colocated Lua data"

function format_price(cents)
  return string.format("$%.2f", (cents or 0) / 100)
end
