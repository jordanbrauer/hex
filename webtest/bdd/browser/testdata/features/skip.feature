Feature: capability skip

  Scenario: a browser-only step without the capability skips clearly
    When I visit "/"
    And I click "#trigger"
