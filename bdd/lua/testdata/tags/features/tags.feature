Feature: Tag filtering

  @active
  Scenario: active step
    Given a tagged step works

  @skip
  Scenario: skipped unknown step
    Given a step that is intentionally unregistered
