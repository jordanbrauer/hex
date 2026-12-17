Feature: Web helper steps with Lua

  Scenario: HTTP steps and Lua steps coexist
    When I visit "/"
    Then the response status should be 200
    And I should see "hello from web helper"
    And a Lua step ran alongside the web steps
