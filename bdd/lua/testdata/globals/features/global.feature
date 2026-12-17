Feature: Global step DSL

  Scenario: all four global aliases register
    Given the global Given alias records "g"
    When the global When alias records "w"
    Then the global Then alias records "t"
    And the global Step alias records "s"
    And the global alias log is "g,w,t,s"

  Scenario: global step options and captures
    Given global scenario state is empty
    When the global step records 2 rows for "Ada":
      | alpha |
      | beta  |
    Then the global step recorded 2 rows starting "alpha" for "Ada"
    When the global step reads:
      """
      global doc body
      """
    Then the global doc is "global doc body"

  Scenario: global scenario state resets
    Given global scenario state is empty
    When the global scenario stores "first"
    Then the global scenario value is "first"

  Scenario: require bdd remains compatible alongside globals
    Then the module alias registers via require
    And the global module marker is set
