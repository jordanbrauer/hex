local projects = require("projects")

local project, err = projects.store({
    id = "run1",
    name = "Run Project",
    status = "active",
    description = "scripted",
})
assert(err == nil, tostring(err))
assert(project.name == "Run Project", tostring(project.name))
print(project.name)
