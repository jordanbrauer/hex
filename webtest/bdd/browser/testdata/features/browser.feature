Feature: browser interactions

  Scenario: portable assertions and JavaScript interactions
    When I visit "/"
    Then the response status should be 200
    And I should see "Browser BDD"
    And "h1" should have text "Browser BDD"
    And there should be 3 elements matching ".user-card"
    And ".user-card" should have class "active"
    And "button#add" should exist
    When I click "button#add"
    Then there should be 4 elements matching ".user-card"
    And "p#counter" should have text "Clicks: 1"
    When I fill "input[name=name]" with "Ada"
    And I wait for ".delayed-visible"
    Then ".delayed-visible" should have text "Ready"
    And "p#echo" should have text "Ada"
    And "input[name=name]" should have HTML containing "<input"
    When I evaluate script:
      """
      document.getElementById('counter').dataset.evaluated = 'yes'
      """
    Then "p#counter" should have attribute "data-evaluated" = "yes"
    And I take a screenshot

  Scenario: submits a form through the browser
    When I visit "/notes"
    And I submit the form "form.note-form" with:
      | title | From browser BDD |
      | body  | BDD body         |
    Then the response status should be 200
    And I should see "Created"
    And I should see "title=From browser BDD"
    And "p.flash" should have text "Created"
