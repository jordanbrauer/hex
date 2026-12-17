Feature: Beta suite

  Scenario: suite-local step shadows sibling suites
    Given the expected suite is "beta"
    When the suite identifies itself
    And the counter page starts at zero
