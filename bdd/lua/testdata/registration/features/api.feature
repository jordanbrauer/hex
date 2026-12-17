Feature: Registration API

  Scenario: all four authoring aliases register
    Given the Lua given alias works
    When the Lua when alias works
    Then the Lua then alias works
    And the Lua step alias works

  Scenario: a module installed with WithModules is requireable
    Then the probe module adds 2 and 3 to 5
