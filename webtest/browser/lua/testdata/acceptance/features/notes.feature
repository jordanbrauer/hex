Feature: Shared Lua page objects across HTTP and browser tiers

  Scenario: creates a note through a portable page object
    Given I open the notes page
    When I create a note titled "Tier title" with body "Tier body"
    Then the page status is 200
    And the page shows "Created"
    And the page does not show "pinned=yes"
    And the note list has 3 cards
    And the first note card links to "/notes/1"

  Scenario: Teal step checks the installed module
    Given the Teal step checks the installed webtest module

  @browser
  Scenario: drives browser-only capabilities through a page object
    Given I open the browser interactions page
    When I run the browser-only flow
    Then the browser flow succeeded

  @browser
  Scenario: Teal step type-checks browser methods
    Given the Teal step checks the browser binding types
