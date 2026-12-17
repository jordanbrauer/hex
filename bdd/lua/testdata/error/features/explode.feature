Feature: Step failures

  Scenario: Lua error carries a line-numbered traceback
    Given the script fails inside a function

  Scenario: A Go panic inside a Lua binding becomes a failure
    Given the bound Go function panics
