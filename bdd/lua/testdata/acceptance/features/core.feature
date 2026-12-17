Feature: Lua step authoring

  Scenario: captures coerce in Lua
    Given I start with 4 items
    When I add 6 items
    Then the item count is 10

  Scenario: doc strings reach the step
    When I describe the item:
      """
      a small blue widget
      """
    Then the description is "a small blue widget"

  Scenario: data tables reach the step
    When I fill the profile from:
      | key  | value |
      | name | Ada   |
      | role | admin |
    Then the profile has name "Ada" and role "admin"

  Scenario: captures combine with a declared data table
    When I load 2 rows for "demo":
      | alpha |
      | beta  |
    Then the loaded table has 2 rows starting "alpha" for "demo"

  Scenario: pages and actions resolve from the embedded tree
    When I prepare the widgets page for "Ada"
    Then the widgets page greets "Welcome, Ada"

  Scenario: scenario state starts fresh
    Then scenario state is empty
    When I store "first" in scenario state
    Then scenario state value is "first"

  Scenario: scenario state is cleared per scenario
    Then scenario state is empty
    When I store "second" in scenario state
    Then scenario state value is "second"

  Scenario: Teal steps typecheck and register
    When the Teal step records "teal-value"
    Then the Teal state is "teal-value"

  Scenario: Teal steps can require Teal action modules
    When the Teal action wraps "hello" as "[hello]"

  Scenario: Teal page modules use declaration stubs
    When the tagged Teal page labels "Ada" as "tag:Ada"

  Scenario: Fennel steps register too
    When the Fennel step records "fnl-value"
    Then the Fennel state is "fnl-value"

  Scenario: Go and Lua steps coexist
    Given I start with 1 items
    And the Go step records 7
    Then the item count is 1

  Scenario: script output is captured
    When I print "hello from lua print"
    And I log "hello from lua log"
