Feature: Alpha suite

  Scenario: suite-local step shadows sibling suites
    Given the expected suite is "alpha"
    When the suite identifies itself
    And the counter page starts at zero
