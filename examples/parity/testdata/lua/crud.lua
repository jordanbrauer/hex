local projects = require("projects")

local project, err = projects.store({
    id = "p1",
    name = "Sprocket",
    status = "active",
    description = "project from lua",
})
assert(err == nil, tostring(err))
assert(project.id == "p1", "id=" .. tostring(project.id))
assert(project.name == "Sprocket", "name=" .. tostring(project.name))
assert(project.status == "active", "status=" .. tostring(project.status))
assert(project.description == "project from lua", "description=" .. tostring(project.description))
assert(project.created_at ~= nil and project.created_at ~= "", "created_at missing")
assert(project.updated_at ~= nil and project.updated_at ~= "", "updated_at missing")

local page, indexErr = projects.index({limit = 10, offset = 0})
assert(indexErr == nil, tostring(indexErr))
local listed = page.items
assert(#listed == 1, "index count=" .. tostring(#listed))
assert(listed[1].id == "p1", "index id=" .. tostring(listed[1].id))

local shown, showErr = projects.show("p1")
assert(showErr == nil, tostring(showErr))
assert(shown.name == "Sprocket", "shown name=" .. tostring(shown.name))

local updated, updateErr = projects.update("p1", {
    name = "Gear",
    status = "active",
    description = "updated from lua",
})
assert(updateErr == nil, tostring(updateErr))
assert(updated.name == "Gear", "updated name=" .. tostring(updated.name))
assert(updated.description == "updated from lua", "updated description=" .. tostring(updated.description))

local tasks = require("tasks")
local task, taskErr = tasks.store({
    id = "t1",
    project_id = "p1",
    title = "Lua Task",
    status = "open",
    priority = 2,
})
assert(taskErr == nil, tostring(taskErr))
assert(task.id == "t1", "task id=" .. tostring(task.id))
assert(task.project_id == "p1", "task project_id=" .. tostring(task.project_id))
assert(task.priority == 2, "task priority=" .. tostring(task.priority))

local taskShown, taskShowErr = tasks.show("t1")
assert(taskShowErr == nil, tostring(taskShowErr))
assert(taskShown.title == "Lua Task", "task title=" .. tostring(taskShown.title))

local taskUpdated, taskUpdateErr = tasks.update("t1", {
    project_id = "p1",
    title = "Lua Task Updated",
    status = "in_progress",
    priority = 4,
})
assert(taskUpdateErr == nil, tostring(taskUpdateErr))
assert(taskUpdated.status == "in_progress", "task status=" .. tostring(taskUpdated.status))
assert(taskUpdated.priority == 4, "task priority=" .. tostring(taskUpdated.priority))

local _, taskDestroyErr = tasks.destroy("t1")
assert(taskDestroyErr == nil, tostring(taskDestroyErr))

local missingTask, missingTaskErr = tasks.show("t1")
assert(missingTask == nil, "destroyed task still returned")
assert(missingTaskErr ~= nil, "expected missing task error")

local _, destroyErr = projects.destroy("p1")
assert(destroyErr == nil, tostring(destroyErr))

local missing, missingErr = projects.show("p1")
assert(missing == nil, "destroyed project still returned")
assert(missingErr ~= nil, "expected missing project error")
