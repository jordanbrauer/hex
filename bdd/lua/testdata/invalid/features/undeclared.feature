Feature: Undeclared arguments

  Scenario: doc string without declaration
    Given a plain Lua step:
      """
      body
      """

  Scenario: data table without declaration
    Given a plain Lua table step:
      | a | b |

  Scenario: declared doc string without a doc string
    Given a doc string step without a body

  Scenario: declared data table without a data table
    Given a table step without rows
