-- Exercises every function in the generated ai/lua/ai.d.tl record, and uses
-- the auxiliary records through inference: ask's return type is
-- `ai_response`, whose `usage` field is an `ai_usage`.
local ai = require("ai")

local response = ai.ask("session-1", "hello", {
    temperature = 0.3,
    top_p = 0.9,
    max_tokens = 500,
    tools = { "get_incident" },
})

local text: string = response.text
local input: integer = response.usage.input_tokens
local output: integer = response.usage.output_tokens
local total: integer = response.usage.total_tokens
local steps: integer = response.steps

local names = ai.tools()
local first: string = names[1]

local forgotten: boolean = ai.forget("session-1")

if text ~= "" and input >= 0 and output >= 0 and total >= 0 and steps >= 0 and forgotten then
    return first
end

return ""
