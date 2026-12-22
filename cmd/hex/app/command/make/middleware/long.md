Generate an Echo middleware at `app/middleware/<snake>.go` and wire it into the
web server above the `// hex:routes` marker in `app/provider/routes.go`.

The generated function returns `echo.MiddlewareFunc`; add your request
inspection or augmentation there. The generator also adds the
`<module>/app/middleware` import and an `e.Use(middleware.<Name>())` call.
The project must have been scaffolded with `--web` so the Routes provider and
its marker exist.
