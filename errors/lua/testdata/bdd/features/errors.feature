Feature: Structured errors from BDD steps

  Scenario: the errors module is available in a BDD step environment
    Given a structured conflict error is built in Lua
    Then the step observes its code kind message and attributes
