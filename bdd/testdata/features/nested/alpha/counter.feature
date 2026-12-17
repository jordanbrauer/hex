Feature: nested alpha counter

  Scenario: alpha scenario runs
    Given a counter starting at 0
    When I mark "alpha" as run
    Then the counter is 0
