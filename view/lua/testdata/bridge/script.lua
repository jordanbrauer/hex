function formatUser(user, tags)
  return {
    name = string.upper(user.name),
    label = user.name .. " [" .. table.concat(tags, ",") .. "]",
    count = #tags,
  }
end

function listTags(prefix, first, second)
  return { prefix .. first, prefix .. second }
end

function withErr(ok)
  if ok then
    return "fine", nil
  end

  return nil, "bad request"
end

function runtimeFail()
  error("kaboom")
end

function structuredFail()
  return nil, {
    code = "widget.out_of_stock",
    kind = "conflict",
    message = "insufficient stock for A-1",
    visibility = "public",
    retryable = false,
    attrs = { sku = "A-1" },
  }
end

function echo(value)
  return value
end

function trusted()
  return SafeHTML("<strong>trusted</strong>")
end

function escaped()
  return "<em>escaped</em>"
end

function nestedTrusted()
  return {
    badge = SafeHTML("<b>badge</b>"),
    text = "<i>plain</i>",
  }
end

local calls = 0

function nextCall()
  calls = calls + 1
  return calls
end

banner = SafeHTML("<u>welcome</u>")
plain = "<script>plain</script>"
