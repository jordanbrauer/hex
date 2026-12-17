Feature: Broken steps

  Scenario: two unknown steps
    Given a known step
    When an unknown Lua step happens
    Then another missing step appears

  Scenario Outline: outline row references an undefined step
    Given a known step
    When outline value <value> is missing

    Examples:
      | value |
      | one   |
      | two   |
