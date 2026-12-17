Feature: routes and assertions

  Scenario: sends a header and asserts response metadata
    When I send header "HX-Request" = "true"
    And I get "/headers"
    Then the response status should be 200
    And the response header "X-Reply" should be "yes"
    And I should see "HX-Request=true"
    And "p.header" should exist
    And "p.header" should have exact text "HX-Request=true"
    And "p.header" should have attribute "class"
    And there should be no elements matching ".absent"

  Scenario: deletes a note
    When I delete "/notes/1"
    Then the response status should be 204
