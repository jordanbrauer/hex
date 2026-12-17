Feature: Callback failure boundaries

  Scenario: A typed module handler panic becomes a step failure
    Given a module handler panics

  Scenario: A structured Lua error table fails with its message and trace
    Given a structured Lua error is raised
