Feature: forms and request bodies

  Scenario: creates a note from a form data table
    When I post form to "/notes":
      | title | From Gherkin |
      | body  | Form body    |
    Then the response status should be 201
    And I should see "Saved From Gherkin"
    And I should see "Form body"
    And I should not see "Missing text"

  Scenario: posts JSON from a doc string
    When I post JSON to "/echo":
      """
      {"title":"JSON note"}
      """
    Then the response status should be 200
    And I should see "POST application/json"
    And I should see "JSON note"

  Scenario: puts JSON from a doc string
    When I put JSON to "/echo":
      """
      {"title":"Put note"}
      """
    Then the response status should be 200
    And I should see "PUT application/json"
    And I should see "Put note"

  Scenario: patches JSON from a doc string
    When I patch JSON to "/echo":
      """
      {"title":"Patch note"}
      """
    Then the response status should be 200
    And I should see "PATCH application/json"
    And I should see "Patch note"

  Scenario: posts text from a doc string
    When I post text to "/echo":
      """
      plain post body
      """
    Then the response status should be 200
    And I should see "POST text/plain"
    And I should see "plain post body"

  Scenario: puts text from a doc string
    When I put text to "/echo":
      """
      plain put body
      """
    Then the response status should be 200
    And I should see "PUT text/plain"
    And I should see "plain put body"

  Scenario: patches text from a doc string
    When I patch text to "/echo":
      """
      plain patch body
      """
    Then the response status should be 200
    And I should see "PATCH text/plain"
    And I should see "plain patch body"

  Scenario: sends a raw POST body with an explicit content type
    When I send a POST to "/echo" with content type "text/csv" and body:
      """
      title,body
      csv,row
      """
    Then the response status should be 200
    And I should see "POST text/csv"
    And I should see "title,body"

  Scenario: sends a raw PUT body with an explicit content type
    When I send a PUT to "/echo" with content type "application/xml" and body:
      """
      <note>xml</note>
      """
    Then the response status should be 200
    And I should see "PUT application/xml"
    And I should see "xml"

  Scenario: sends a raw PATCH body with an explicit content type
    When I send a PATCH to "/echo" with content type "application/merge-patch+json" and body:
      """
      {"title":"Merge patched"}
      """
    Then the response status should be 200
    And I should see "PATCH application/merge-patch+json"
    And I should see "Merge patched"
