local record format
  wrap: function(text: string): string
end

function format.wrap(text: string): string
  return "[" .. text .. "]"
end

return format
