Generate a request payload and validation helper at `app/request/<snake>.go`.

The file contains the payload struct, a `validate.Struct` schema over
`validate.Shape` rules, a `Validate` method returning `validate.ToError`
(rendered by hex/web as RFC 9457 `application/problem+json`), and a
`Bind<Name>(*echo.Context)` helper that decodes and validates the request.

Add fields to the struct and matching rules to the schema. Wiring is left to
the receiving controller or handler.
