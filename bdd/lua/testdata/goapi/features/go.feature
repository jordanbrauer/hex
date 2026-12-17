Feature: Go step API compatibility

  Scenario: regex and parameter-type Go steps coexist with Lua
    Given I have 3 items via regex
    And a custom color "blue" is chosen
    And I set the Lua marker to "go-api"
    Then the Lua marker is "go-api"
