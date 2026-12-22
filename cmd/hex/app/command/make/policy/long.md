Generate a typed authorization policy at `app/policy/<snake>.go`.

The file returns an `auth.Option` registering a named ability with
`auth.Define`, ready to pass to `auth.NewAuthorizer(...)` alongside the
application's other policy options. Add resource or collection abilities by
hand.

Policies use hex's typed Go `hex/auth` authorization seam, not Casbin policy
CSV files; no provider wiring is generated because the application owns its
`auth.Authorizer` composition.
