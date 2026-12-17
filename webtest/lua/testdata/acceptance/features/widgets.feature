Feature: Lua page objects over HTTP

  Scenario: signs in and creates a widget through a page object
    Given I open the widgets page
    When I sign in with token "abc" and create a widget named "Gear" with description "Shiny"
    Then the page status is 200
    And the page shows "Saved Gear"
    And the page lists the widget "Gear"
    And the page does not show "Unauthorized"
    And the widget list has 3 cards
    And the first widget card links to "/widgets/1"
    And the Go step records 2

  Scenario: Teal steps drive the webtest module directly
    Given the Teal step signs in and checks the widgets page
