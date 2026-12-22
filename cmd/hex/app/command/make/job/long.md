Generate a typed queued job at `app/job/<snake>.go`.

The file carries the job name constant, a `Payload` struct, and a
`Register<Name>(runner *jobs.Runner)` function that decodes the JSON payload
and calls `runner.Register`. Register it with the application's
`jobs.Runner` during provider boot.

No marker wiring is generated: hex has no built-in jobs-runner provider seam,
so the runner is application-owned.
