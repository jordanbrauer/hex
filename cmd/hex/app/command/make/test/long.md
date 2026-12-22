Generate a black-box kernel test at `app/<snake>_test.go` (`package app_test`).

The generated test boots the application with `hex.New()` and
`app.Bootstrap`, registers `kernel.Shutdown` cleanup, and leaves a TODO for the
behaviour under test. Put test fixtures under `testdata/` and embed them with
`//go:embed`.
