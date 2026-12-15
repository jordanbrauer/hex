-- Child scope: shadows root brand and shout, but inherits root greet/version
-- and can call root helpers while loading and at render time.
function childLabel(name)
  return "child:" .. name
end

function shout(name)
  return "child-shout:" .. name
end

function greetChild(name)
  return childLabel(name) .. " <- " .. greet(name) .. " / " .. tagline
end

brand = "Pages Brand"
loaded_greeting = greet("Load")
