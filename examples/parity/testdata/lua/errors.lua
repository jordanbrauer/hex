local projects = require("projects")

local value, err = projects.store({
    id = "bad",
    name = "",
    status = "nope",
    description = "",
})
assert(value == nil, "value should be nil on validation failure")
assert(err ~= nil, "expected validation error")
assert(string.find(tostring(err), "model Project action store", 1, true), "missing model/action context: " .. tostring(err))
assert(string.find(tostring(err), "validation failed", 1, true), "missing validation message: " .. tostring(err))
assert(string.find(tostring(err), "name", 1, true), "missing name field: " .. tostring(err))
assert(string.find(tostring(err), "status", 1, true), "missing status field: " .. tostring(err))

local tasks = require("tasks")

local taskValue, taskErr = tasks.store({
    id = "bad-task",
    project_id = "p1",
    title = "",
    status = "nope",
    priority = 9,
})
assert(taskValue == nil, "task value should be nil on validation failure")
assert(taskErr ~= nil, "expected task validation error")
assert(string.find(tostring(taskErr), "model Task action store", 1, true), "missing task context: " .. tostring(taskErr))
assert(string.find(tostring(taskErr), "title", 1, true), "missing title field: " .. tostring(taskErr))
assert(string.find(tostring(taskErr), "status", 1, true), "missing task status field: " .. tostring(taskErr))
assert(string.find(tostring(taskErr), "priority", 1, true), "missing priority field: " .. tostring(taskErr))
