Feature: nested beta counter

  Scenario: beta scenario runs
    Given a counter starting at 100
    When I mark "beta" as run
    Then the counter is 100
