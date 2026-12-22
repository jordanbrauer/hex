---
title: Deploy, observe and secure a hex app
summary: "Take a hex app to production: an identified build, deployable config and secrets, health and graceful shutdown, OpenTelemetry with trace-correlated logs, honest security boundaries, a runnable local check, and a production checklist."
aliases: [deployment guide, deploy a hex app, production guide, production checklist, telemetry and security, observability guide, security posture]
tags: [guides, operations, telemetry, security]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Deploy, observe and secure a hex app

A hex app is a normal Go binary plus a provider lifecycle. Production asks for
five things around it: a build you can identify, configuration and secrets that
come from the platform, probes and a shutdown path that match how the app
actually behaves, telemetry with a flush you do not forget, and a clear line
between trusted and untrusted surfaces.

This guide walks that path against a scaffolded app. Every command and output
below ran against this checkout. The exact package surfaces are in
[[Telemetry]], [[Logging]], [[Policy]], [[HTTP server]], and [[Configuration]];
the framework's own release pipeline is in [[Releasing hex]].

## Before you start

- Go 1.26.12 or newer and a checkout of this repository.
- The repo CLI built with `just bin` (it writes `./hex`). Do not use a
  Homebrew-installed `hex`, which may be an older release.
- `curl` for the probe checks, and an empty temp directory for the scratch app.
- No database server and no collector. The example uses an embedded file check
  as the readiness dependency and the stdout exporter for telemetry.

The commands use a scratch app under `/tmp`. If you already have an app, skip
the scaffold and adapt the paths. If your `hex` CLI was built from this checkout,
its pseudo-version is not on the module proxy, so add the `go mod edit -replace`
directive shown with the example; a released CLI writes a normal `require` line
instead.

## Build an artifact you can identify

A deployable binary should say which version, commit, and build time it is.
`hex/build` resolves that metadata from `-ldflags` first, then from Go's
`debug.ReadBuildInfo`, then falls back to `dev` and `HEAD`. See [[Build metadata]]
for the full resolution order.

Stamp the fields on the `hex/build` package path:

```bash
go build -trimpath \
  -ldflags "-X github.com/jordanbrauer/hex/build.version=v1.2.3 \
            -X github.com/jordanbrauer/hex/build.commit=local \
            -X github.com/jordanbrauer/hex/build.date=2026-12-08T00:00:00Z" \
  -o bin/deployapp .
```

```bash
./bin/deployapp version
```

```text
deployapp v1.2.3 (local) 2026-12-08
```

`version --long` prints the whole record, which is what you paste into a
release note or a support ticket:

```bash
./bin/deployapp version --long
```

```text
deployapp
version:  v1.2.3
commit:   local
branch:   HEAD
built:    2026-12-08T00:00:00Z
go:       1.27.4
platform: darwin/arm64
compiler: gc
```

The Go version and platform vary with the build host. The `version` command is
the one the scaffolder mounts from `hex/cli`; an app that does not use the
scaffolder can mount the same command itself.

> [!WARNING]
> The scaffold's `just build` recipe and generated `.goreleaser.yaml` pass their
> version variables to the app's own `app/build` package. `hex/build` reads
> ldflags on `github.com/jordanbrauer/hex/build`, so a generated build can still
> report `dev`. Verify `./bin/<app> version` after every build, and add the
> `-X github.com/jordanbrauer/hex/build.version=…` form above (plus the commit
> and date companions) when it does.

Cross-compilation does not need GoReleaser. The generated release config does
the same thing with a release wrapper:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o /tmp/deployapp-linux-amd64 .
```

```text
/tmp/deployapp-linux-amd64: ELF 64-bit LSB executable, x86-64, version 1 (SYSV), statically linked, Go BuildID=…, BuildID[sha1]=…, with debug_info, not stripped
```

BuildID values vary per build. The generated `.goreleaser.yaml` is the supported starting point: it builds
darwin and linux on amd64 and arm64 with `CGO_ENABLED=0`, archives each build as
a `.tar.gz`, and writes `checksums.txt`. `hex init --github` adds a workflow that
runs it on a `v*` tag. It does **not** render hex's manpages or the
documentation-site archive — those belong to a hex release, not to your app.
[[Releasing hex]] covers that pipeline, including the manpage render and the
`hex-docs-site-<tag>.tar.gz` artifact.

If your app publishes its own documentation, `hex gen docs` emits a static
directory you can serve or archive; see [[Site engine]]. That is separate from
the binary and from hex's release artifacts.

## Make the configuration deployable

A scaffolded app embeds its config in the binary, so the artifact is still
self-contained:

```bash
hex init deployapp --module example.com/deployapp --db none --web --telemetry stdout --yes
```

```text
…
hex project created at deployapp

Next steps:
  cd deployapp
  go mod tidy
  go run .
```

The `…` stands for the per-file `→` lines; it is a trimmed transcript, not a
claim that the CLI prints nothing else.

If your `hex` came from this checkout, add the `go mod edit -replace` line
before `go mod tidy`; a released CLI needs no edit. Then inspect the config
directory:

```bash
cd deployapp
ls config
```

```text
app.toml  config.go  log.toml  repl.toml  schema.cue  server.toml  telemetry.toml
```

`config/config.go` owns the `embed.FS`; `app/provider/config.go` puts the
framework defaults first and the app's `config/` last, then reads `env.yaml`
bindings and the optional `.env` file. The full precedence table is in
[[Configuration]]; for deployment, the important order is:

```text
Store.Set (runtime override, tests and tooling only)
  > OS environment
  > .env.<environment>
  > .env
  > UserDir/<namespace>.toml
  > config/*.toml
  > provider Configs() defaults
```

`Store.Set` is the only entry that is not a deployment input; the rest are.

The generated `config/telemetry.toml` already names the service and selects an
exporter:

```toml
# config/telemetry.toml
service_name = "deployapp"
exporter = "stdout"
```

For production, change the exporter to `otlp` and add the environment label:

```toml
# config/telemetry.toml
service_name = "deployapp"
service_version = ""          # empty: the telemetry provider uses build.Version()
environment = "production"
exporter = "otlp"
```

Values that differ per deployment belong in environment variables, not in
committed TOML. Add the bindings and make the embedded file discoverable:

```yaml
# config/env.yaml
server:
  address: SERVER_ADDRESS

telemetry:
  service_name: TELEMETRY_SERVICE_NAME
  environment: TELEMETRY_ENVIRONMENT
```

```go
// config/config.go
//go:embed *.toml *.cue env.yaml
var Files embed.FS

// EnvMapFile is the path inside Files to the env-var binding YAML.
const EnvMapFile = "env.yaml"
```

The embed pattern and the constant are both required, and they fail differently.
An empty `EnvMapFile` silently disables env bindings; the app boots with the
TOML values. A non-empty `EnvMapFile` that names a file missing from the embed
pattern fails `Load`, and the app never boots. That is a common
deployment-config mistake in a scaffold.

Start the app with the production environment and the bound address:

```bash
HEX_ENV=production \
SERVER_ADDRESS=127.0.0.1:8099 \
TELEMETRY_SERVICE_NAME=deployapp-prod \
./bin/deployapp serve > serve.log 2>&1 &

echo $! > serve.pid
sleep 1
curl -s -o /dev/null -w 'health %{http_code}\n' http://127.0.0.1:8099/healthz
curl -s -o /dev/null -w 'ready %{http_code}\n' http://127.0.0.1:8099/readyz
kill -TERM "$(cat serve.pid)"
sleep 1
cat serve.log
```

```text
health 200
ready 200
```

```text
2026/12/08 13:44:50 INFO db/provider: ready driver=sqlite
2026/12/08 13:44:50 INFO web: serving (press Ctrl+C to stop)
2026/12/08 13:44:51 INFO http method=GET path=/healthz status=200 latency=3.208µs remote_ip=127.0.0.1 request_id=eflSBhKNQrxASqdVHGvRdvtZmUOzQMfJ
2026/12/08 13:44:51 INFO http method=GET path=/readyz status=200 latency=88µs remote_ip=127.0.0.1 request_id=iYnCzuKXDxHEyOpDEBfCzKgayMYXHDIK
2026/12/08 13:44:51 INFO web: shutdown signalled
{"Resource":[{"Key":"service.name","Value":{"Type":"STRING","Value":"deployapp-prod"}},{"Key":"service.version","Value":{"Type":"STRING","Value":"v1.2.3"}}],"ScopeMetrics":null}
```

The address override took effect because `SERVER_ADDRESS` is bound in
`env.yaml`; without the binding, the TOML address `:8080` wins. Request IDs and
latencies vary per run.

`web: shutdown signalled` is the `serve` command returning on the signal; the
scaffold's deferred `kernel.Shutdown` then drains the server and flushes
telemetry, which is the JSON metrics line on stdout. The
[shutdown section](#wire-health-readiness-and-shutdown) below adds a deadline
and the registration order that matters.

`HEX_ENV` has exactly three canonical values — `development`, `test`, and
`production` — with aliases such as `dev`, `prod`, and `ci`. `staging` is not an
alias, and an unrecognised value is ignored rather than rejected, so a typo
silently selects development. Use `env.Parse` in startup code that must reject
unknown environments, and deploy a `production` build with a separate config key
for any staging distinction. [[Environments]] has the detection rules.

### Keep secrets out of committed config

The boundary is the source of the value, not the file extension:

| Location | Committed? | What belongs there |
|---|---|---|
| `config/*.toml`, `config/*.cue` | yes | Non-secret defaults and schema constraints. |
| `config/env.yaml` | yes | Variable **names** only. |
| `.env` | no (gitignored) | Local values, which may be secrets. |
| `.env.test`, `.env.production` | yes | Non-secret per-environment overrides. |
| The platform's environment or secret manager | no | Production secrets and credentials. |

Do not put an API key in `config/ai.toml`, a DSN password in `database.toml`, or
a secret in a telemetry resource attribute. Set it in the deployment platform's
environment and bind its name in `env.yaml`. `.env.dist` is the committed
template that lists the variable names a new environment needs;
[[Configure environments and secrets]] walks through the whole layering stack.

## Wire health, readiness and shutdown

`hex/web` mounts two probes by default. Liveness answers "is the process
serving"; readiness answers "should the load balancer send traffic yet".

| Route | Default body | Status |
|---|---|---|
| `/healthz` | `ok` | Always 200 while the process is serving. |
| `/readyz` | `ready` | 200 when `ReadyFn` is nil or returns nil. |

When `ReadyFn` returns an error, `/readyz` responds 503 with the error text as
the body. An empty `HealthPath` or `ReadyPath` means "use the default"; the
sentinel `"-"` disables the route. The provider reads the same conventions from
`server.health_path` and `server.ready_path`.

> [!WARNING]
> A scaffolded app sets no `ReadyFn`, so `/readyz` returns 200 from the first
> request — before migrations, cache warm-up, or any dependency is ready. Wire a
> real readiness check before putting the app behind a load balancer. A probe
> that always says "ready" is worse than no probe, because it makes the
> orchestrator send traffic during startup.

Wire the check through `ExtraOptions` when you use the web provider. When your
factory already holds the database handle, its `PingContext` method is already
the right shape:

```go
import (
	"database/sql"

	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/provider"
)

func Web(db *sql.DB) *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		ExtraOptions: web.Options{
			ReadyFn: db.PingContext,
		},
	}
}
```

Use the same shape for a cache ping or a migration-marker check: any
`func(context.Context) error` works. Keep it cheap — it runs on every probe. The
runnable example below uses a file marker so the transition from 503 to 200 is
visible.

Shutdown is the other half of the contract. `web.Server.Shutdown` closes the
listener and waits for in-flight requests, bounded by the context it is given.
`hex/web/provider` implements `provider.Shutdowner`, so a kernel shutdown drains
the server.

The generated `main` already shuts the kernel down: `main` only calls
`os.Exit(run())`, and `run` defers `kernel.Shutdown(ctx)` after booting, so the
`serve` command returning on `SIGINT`/`SIGTERM` drains the HTTP server and
flushes telemetry. The scaffold's context is `context.Background()`, though —
unbounded. A stuck request (or an exporter that cannot drain) can hold the
process open until the platform's kill timeout.

Give the shutdown a deadline in production, before you exit:

```go
func run() int {
	ctx := context.Background()
	kernel := hex.New()

	if err := app.Bootstrap(ctx, kernel); err != nil {
		log.Fatal("boot", "error", err)
	}

	code := command.Execute(kernel)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := kernel.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "error", err)
	}

	return code
}
```

A zero or unbounded context lets a stuck request hold the process open; a
context that is too short cuts in-flight requests and can lose the last
telemetry batch. Fifteen seconds is a reasonable starting point for a small
service; tune it against your slowest request and your collector's latency.

Provider shutdown runs in reverse registration order. The generated boot
registers `Web` before `Telemetry`, so a kernel shutdown flushes telemetry first
and drains the server second; a span created by an in-flight request after the
flush is lost. Move `provider.Telemetry()` above `provider.Web()` in
`app/boot.go` so HTTP drains first and telemetry flushes last, or orchestrate
the two explicitly in the order the example below uses: `srv.Shutdown` first,
then `tp.Shutdown`.

> [!NOTE]
> `log.Fatal` and `os.Exit` both skip deferred functions. Use `log.Fatal` only
> for a failure before the kernel boots; after that, run the shutdown explicitly
> and leave through one exit path.

## Instrument telemetry and correlate logs

`hex/telemetry` wraps OpenTelemetry. `Setup` builds a tracer provider, a meter
provider, a service resource, and W3C propagation, then installs them as the OTel
globals. One `Shutdown` flushes and closes both providers. ADR-0014
(`docs/adr/0014-telemetry-wraps-otel.md`) records the wrapper decision; ADR-0024
(`docs/adr/0024-telemetry-log-correlation-bridge.md`) records the log bridge.

The scaffold registers the provider; its factory is deliberately small:

```go
func Telemetry() *provider.Provider {
	return &provider.Provider{
		Namespace: "telemetry",
	}
}
```

Register it after the config provider, because its `Boot` resolves the
`*config.Store`. The provider's keys are:

| Key | Default | Effect |
|---|---|---|
| `telemetry.service_name` | `""` | `service.name`. `Setup` fails when it is empty, so set it. |
| `telemetry.service_version` | `""` | `service.version`; empty means `build.Version()`. |
| `telemetry.environment` | `""` | `deployment.environment`. |
| `telemetry.exporter` | `stdout` | `stdout`, `otlp`/`grpc`/`otlp-grpc`, or `none`/`off`/`disabled`. |

The full provider fields, CUE schema, and failure table are in [[Telemetry]].

Use stdout for a local run and OTLP for production. The OTLP exporter reads the
standard OpenTelemetry environment variables — `OTEL_EXPORTER_OTLP_ENDPOINT`,
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT`, and
their headers and timeout companions. There is no `telemetry.endpoint` config
key, and `hex/telemetry` does not add a second endpoint surface. A collector that
speaks OTLP over gRPC (Grafana Alloy, the OTel Collector, a vendor agent) needs
no extra configuration on the app side beyond the exporter choice and endpoint:

```bash
HEX_ENV=production \
OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4317 \
./bin/deployapp serve
```

`Setup` does not require a reachable collector; export failures happen
asynchronously through the exporter. That is convenient in development and a
trap in production: a wrong endpoint does not fail startup, it just drops
telemetry. Watch the collector's receive rate after a deploy.

Every span and metric carries the service resource:

```text
service.name            <- telemetry.service_name
service.version         <- telemetry.service_version, or build.Version()
deployment.environment  <- telemetry.environment
<key>=<value>           <- ResourceAttributes
```

The automatic `service.version` is why [[Build metadata]] matters: a release
stamped with `-X github.com/jordanbrauer/hex/build.version=…` identifies its own
telemetry without a second config value. Do not put secrets in
`ResourceAttributes`; resource attributes are exported with every span and
metric.

Ask for a tracer or meter by instrumentation name at the point of use. Do not
cache one before `Setup`; a tracer obtained from OTel's default no-op provider
before setup records nothing.

```go
ctx, span := telemetry.Tracer("deployapp/http").Start(ctx, "GET /work")
defer span.End()

requests, err := telemetry.Meter("deployapp/http").Int64Counter("http.requests")
if err != nil {
	return err
}

requests.Add(ctx, 1)
```

Enable trace-correlated logs once, at startup:

```go
log.Init(
	log.WithLevel(log.InfoLevel),
	log.WithTimestamp(true),
	log.WithTraceCorrelation(),
)
```

Then log with a context that carries a span:

```go
log.Logger().InfoContext(ctx, "handled work", log.String("route", "/work"))
```

The record gains `trace_id`, `span_id`, and `trace_flags`:

```text
2026/12/08 13:46:19 INFO handled work route=/work trace_id=244385685d8a2e19cf161fa009060e55 span_id=c507c0bca8bd5354 trace_flags=01
2026/12/08 13:46:19 INFO http method=GET path=/work status=200 latency=93.958µs remote_ip=127.0.0.1 request_id=…
```

The second line is the built-in request logger. It uses the package-level
`log.Info` helper, which passes a background context, so it has **no**
`trace_id`. Correlation is opt-in and context-only: use
`Logger().InfoContext` or `Logger().LogAttrs` inside the handler. `log.Fatal`
takes no context and never correlates. See [[Logging]] for the limits.

This is a correlation bridge, not an OTel logs pipeline. hex does not emit OTel
`LogRecord`s and does not ship a logs exporter; `trace_id` and `span_id` are
ordinary record attributes. Ship stdout/stderr with the platform's log pipeline
and teach that pipeline to parse those fields if you want log-to-trace joins. The
collector does not have to be the same process that receives the OTLP traces.

Shutdown is not optional. Traces are batched and metrics are exported by a
periodic reader (60 seconds by default), so a process that exits without
`Shutdown` loses the last batch. The telemetry provider calls `Shutdown` when
the kernel shuts down — which the scaffolded `main` must invoke explicitly, as
[above](#wire-health-readiness-and-shutdown). A program that calls
`telemetry.Setup` directly must defer it:

```go
defer func() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_ = tp.Shutdown(ctx)
}()
```

`Shutdown` is idempotent and flushes both signals. Give it enough time for the
exporter to drain; a context that expires interrupts the flush and loses
telemetry. `Setup` called twice replaces the OTel globals, while the first
provider still owns its exporters — call it once per process.

### Exporter defaults and the zero value

`ExporterNone` is the zero value of `telemetry.Exporter`. A direct call of
`telemetry.Setup(ctx, telemetry.Options{ServiceName: "app"})` therefore installs
no exporter and silently discards spans and metrics.

The provider avoids that trap: an empty or unset `telemetry.exporter` maps to
stdout before it calls `Setup`. Pass `ExporterStdout` or `ExporterOTLP`
explicitly when you call `Setup` yourself. An unrecognised exporter value that
bypasses the CUE schema falls back to stdout; the schema rejects it at config
load.

## Run a local deploy check

The example combines the pieces: stdout telemetry, trace-correlated logs, a
liveness route, a readiness gate, a counter, and a graceful drain. It uses a
`READY` file as a stand-in for a real dependency probe so you can flip readiness
without a database.

Create a scratch module that points at your checkout:

```bash
mkdir -p /tmp/hex-deploy-check
cd /tmp/hex-deploy-check
go mod init example.com/deploy-check
go mod edit -replace github.com/jordanbrauer/hex=/Users/jorb/Code/github.com/jordanbrauer/hex
```

Write `main.go`:

```go
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/telemetry"
	"github.com/jordanbrauer/hex/web"
)

func main() {
	ctx := context.Background()

	tp, err := telemetry.Setup(ctx, telemetry.Options{
		ServiceName:    "deploy-check",
		ServiceVersion: "1.0.0",
		Environment:    "production",
		Exporter:       telemetry.ExporterStdout,
	})
	if err != nil {
		panic(err)
	}

	log.Init(
		log.WithLevel(log.InfoLevel),
		log.WithTimestamp(true),
		log.WithTraceCorrelation(),
	)

	srv := web.New(web.Options{
		Address: "127.0.0.1:8099",
		ReadyFn: func(context.Context) error {
			if _, err := os.Stat("READY"); err != nil {
				return errors.New("migrations not finished")
			}

			return nil
		},
	})

	requests, err := telemetry.Meter("deploy-check/http").Int64Counter("http.requests")
	if err != nil {
		panic(err)
	}

	srv.Echo().GET("/work", func(c *echo.Context) error {
		ctx, span := telemetry.Tracer("deploy-check/http").Start(c.Request().Context(), "GET /work")
		defer span.End()

		requests.Add(ctx, 1)
		log.Logger().InfoContext(ctx, "handled work", log.String("route", "/work"))

		return c.String(http.StatusOK, "done")
	})

	srv.Echo().GET("/slow", func(c *echo.Context) error {
		time.Sleep(2 * time.Second)

		return c.String(http.StatusOK, "slow done")
	})

	go func() {
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", log.String("error", err.Error()))
		}
	}()

	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-sig.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown", log.String("error", err.Error()))
	}

	if err := tp.Shutdown(shutdownCtx); err != nil {
		log.Error("telemetry shutdown", log.String("error", err.Error()))
	}

	log.Info("shutdown complete")
}
```

Build and run it, capturing both streams because logs and stdout telemetry share
the terminal:

```bash
go mod tidy
go build -o deploy-check .
rm -f READY deploy-check.log deploy-check.pid
./deploy-check > deploy-check.log 2>&1 &
echo $! > deploy-check.pid

sleep 1
curl -si http://127.0.0.1:8099/healthz
curl -si http://127.0.0.1:8099/readyz

touch READY
curl -si http://127.0.0.1:8099/readyz
curl -s http://127.0.0.1:8099/work
```

```text
HTTP/1.1 200 OK
Content-Type: text/plain; charset=UTF-8
X-Request-Id: dcDUERClSoXxcqwyFHpTDIhEkHBBdmBP
Date: Tue, 08 Dec 2026 18:46:19 GMT
Content-Length: 2

ok
HTTP/1.1 503 Service Unavailable
Content-Type: text/plain; charset=UTF-8
X-Request-Id: KhJthIctnzBrqTEMwzCRmmlEHKkelwKC
Date: Tue, 08 Dec 2026 18:46:19 GMT
Content-Length: 23

migrations not finished
HTTP/1.1 200 OK
Content-Type: text/plain; charset=UTF-8
X-Request-Id: cvcPZqrqpaSplukqvWADDtpqVjPNyoZB
Date: Tue, 08 Dec 2026 18:46:19 GMT
Content-Length: 5

ready
done
```

Now start a slow request and send `SIGTERM` while it is in flight. The server
must finish the request before shutdown and telemetry can complete:

```bash
curl -s http://127.0.0.1:8099/slow &
sleep 0.2
kill -TERM "$(cat deploy-check.pid)"
sleep 3
cat deploy-check.log
```

```text
2026/12/08 13:46:19 INFO http method=GET path=/healthz status=200 latency=3.125µs remote_ip=127.0.0.1 request_id=dcDUERClSoXxcqwyFHpTDIhEkHBBdmBP
2026/12/08 13:46:19 ERRO http method=GET path=/readyz status=503 latency=33.75µs remote_ip=127.0.0.1 request_id=KhJthIctnzBrqTEMwzCRmmlEHKkelwKC
2026/12/08 13:46:19 INFO http method=GET path=/readyz status=200 latency=20.084µs remote_ip=127.0.0.1 request_id=cvcPZqrqpaSplukqvWADDtpqVjPNyoZB
2026/12/08 13:46:19 INFO handled work route=/work trace_id=244385685d8a2e19cf161fa009060e55 span_id=c507c0bca8bd5354 trace_flags=01
2026/12/08 13:46:19 INFO http method=GET path=/work status=200 latency=93.958µs remote_ip=127.0.0.1 request_id=miiNNycQBQEnIwBIItgppuRCCNdBNGJX
2026/12/08 13:46:21 INFO http method=GET path=/slow status=200 latency=2.000483167s remote_ip=127.0.0.1 request_id=avTgxazYhrjwSfgsNCdPDVOkfUoiPMbU
2026/12/08 13:46:22 INFO shutdown complete
```

The stdout exporter writes one indented JSON object per span when `Shutdown`
flushes, plus one metrics object. A trimmed excerpt shows the resource and the
join keys:

```text
"Name": "GET /work",
"TraceID": "244385685d8a2e19cf161fa009060e55",
"SpanID": "c507c0bca8bd5354",
"Key": "deployment.environment", "Value": {"Type": "STRING", "Value": "production"},
"Key": "service.name", "Value": {"Type": "STRING", "Value": "deploy-check"},
"Key": "service.version", "Value": {"Type": "STRING", "Value": "1.0.0"},
"Name": "http.requests", "Value": 1
```

The `slow` request logged at `13:46:21`, and `shutdown complete` only appears
after the 2-second drain and the span/metric flush. Without the `tp.Shutdown`
call, the same exit would drop that last batch. IDs, latencies, and timestamps
vary per run.

## Draw the security boundaries

hex gives you mechanisms, not a security blanket. The framework ships session
and Basic authentication, htpasswd users, typed authorization, hybrid CSRF,
secure cookie defaults, CORS/security headers, and AEAD encryption/key
rotation, but your app owns its users, login UX, role/claim source, and
authorization rules. The framework does not sandbox Lua. Each boundary below
is something you configure or accept explicitly; the full threat model,
residual risks, and checklist are in [[Threat model and security checklist]].

### Configuration and secrets

The committed/deployed split is in
[Keep secrets out of committed config](#keep-secrets-out-of-committed-config):
TOML and `env.yaml` are declarations, the platform environment holds the values,
and `.env` stays out of git. Two framework-specific edges matter:

- A value in `env.yaml` is only a binding name. A literal secret there is
  committed without doing anything.
- `Store.Set` bypasses CUE validation and outranks environment variables. It is
  for tests and tooling, not a runtime secret switch.

### HTTP middleware

`web.New` installs panic recovery, request ID, the structured request logger,
the baseline security headers, and the shared error boundary by default. CORS
and compression are opt-in. The recommended order for application middleware
is `panic recovery → request ID/logger → security headers → CORS/preflight →
session → auth guard → CSRF → authz → handler`; install session/auth/CSRF
through the provider or `Echo().Use` after the built-in stack. The generated
session-auth app wires `hex/session/http`, the optional session guard, and
`hex/web/csrf` globally in that order, with `/me` behind the required guard
and route `Can` guards after CSRF. Session cookies default to `Secure`,
`HttpOnly`, and `SameSite=Lax`; CSRF failures return canonical `csrf.invalid`
(403 by default, or 419 via `csrf.ErrorMapping`); see [[Session]], [[CSRF]],
and [[Authorize requests with auth]].

The baseline security headers set `X-Content-Type-Options: nosniff`,
`Referrer-Policy: strict-origin-when-cross-origin`, and
`X-Frame-Options: DENY`. HSTS is emitted on HTTPS requests (or trusted-proxy
`X-Forwarded-Proto: https` when `SecurityHeaders.TrustProxy` is true) with a
one-year default max age. Configure CSP, frame policy, referrer policy, or HSTS
in the server config (`server.security_headers.*`) or `web.Options`, and disable
with `DisableSecurityHeaders` when another layer owns the headers. Never enable
`TrustProxy` unless a trusted proxy overwrites `X-Forwarded-Proto`.

Rate limiting and other application policy stay in the web provider's
`Configure` hook so they run after the built-in stack:

```go
package provider

import (
	"github.com/jordanbrauer/hex/ratelimit"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/provider"
	"github.com/jordanbrauer/hex/web/ratelimit"
)

func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		Configure: func(server *web.Server) error {
			mw, err := webratelimit.New(webratelimit.Options{
				Limiter: ratelimit.NewKeyed(10, 20, 10_000),
			})
			if err != nil {
				return err
			}

			server.Echo().Use(mw.Handler())

			return nil
		},
	}
}
```

The default response carries the baseline headers:

```bash
curl -si http://127.0.0.1:8098/healthz
```

```text
HTTP/1.1 200 OK
Content-Type: text/plain; charset=UTF-8
Referrer-Policy: strict-origin-when-cross-origin
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
X-Request-Id: hyIQtXgtQHUBDraqOZEqilqzxRWzVXzk
Date: Tue, 08 Dec 2026 18:46:41 GMT
Content-Length: 2

ok
```

CSP is configurable and empty by default; set `ContentSecurityPolicy` or
`server.security_headers.content_security_policy` when the app has a policy.
HSTS only makes sense on HTTPS, behind a TLS-terminating proxy you trust.
CORS is opt-in and explicit-origin on purpose: `ValidateCORSConfig` rejects
wildcard origins combined with credentials or explicit origins, and preflight
requests short-circuit before session/auth/CSRF. Never enable a custom
`UnsafeAllowOriginFunc` that reflects `*` with credentials.

Compression is opt-in through `web.Options{Compression: true}` when you
construct the server. It is streaming-safe and deliberately does not pre-set
`Content-Encoding`, so vendor error pages and SSE keep working. The provider's
config keys do not include compression, so an app that uses the provider either
constructs the server itself, adds another compression middleware through
`Configure`, or accepts the default. See [[HTTP server]] for the skip rules.

`hex/ratelimit` stays transport-free; generic Echo middleware lives in
`hex/web/ratelimit`. Key by a stable, bounded identity — an authenticated user
or tenant ID, not a client-supplied header. The middleware's default
`KeyByIP` keys on `c.RealIP()`, which is the socket peer, so behind a load
balancer every request shares one bucket and the limiter throttles the proxy,
not the client. Set `Echo().IPExtractor` to
`echo.ExtractIPFromXFFHeader` or `echo.ExtractIPFromRealIPHeader` with explicit
trust options when a trusted proxy overwrites the forwarding headers; once you
do, untrusted clients can spoof those headers unless the trust range is correct.
`maxKeys` bounds the map. Each process keeps its own buckets, so `N` replicas
admit up to `N` times the configured rate; a shared quota belongs in a gateway
or a shared store. [[Rate limiting]] covers `Allow`, `Wait`, `Reserve`, and
eviction; [[Rate-limit middleware]] covers the Echo adapter's keying,
`Retry-After` response, and custom key functions.

### Authorization

hex has two authorization layers. Application authorization is typed Go policy
in `hex/auth`: build one immutable `Authorizer` from collection, resource, and
named abilities, install it in request context, and return canonical 401/403
with safe metadata. `hex/model/authz` wires those abilities into the model
dispatcher policy seam: collection/named abilities are checked there, while
resource ownership abilities are deferred to resource-loading route guards or
controllers (`authhttp.Can`) so missing records are 404 before denied
ownership is 403. Missing abilities, missing resource types, and a missing
Authorizer all deny; public actions must be explicit with `auth.Allow()`. See
[[Auth]], [[Model authorization]], and [[Authorize requests with auth]].

`hex/policy` is the optional dynamic RBAC/Casbin wrapper for rule engines. The
provider builds an `*Enforcer` from the model and adapter your factory supplies
(usually embedded files), and a handler or middleware calls it:

```go
allowed, err := enf.Enforce(user.ID, c.Request().URL.Path, c.Request().Method)
if err != nil {
	return echo.NewHTTPError(http.StatusInternalServerError, "authorization check failed")
}

if !allowed {
	return echo.ErrForbidden
}
```

Three rules keep that call honest:

- **A denial is not an error.** `allowed == false` with `err == nil` is a
  decision. An error means the question could not be evaluated — usually an
  argument count that does not match the model's request definition — and should
  not become a 403 without a log.
- **Pass the authenticated subject.** The Enforcer trusts the request shape you
  give it. Passing a client-supplied user ID, role, or path answers a different
  question than the one you meant.
- **Default deny.** No matching policy row returns `false, nil`. An embedded
  `NewFileAdapterFS` refuses writes, so a handler or script cannot rewrite the
  shipped baseline. A file adapter's `AddPolicy` changes memory only until an
  explicit `SavePolicy`, which is easy to lose across a restart.

Authentication is separate from both layers: session guards
(`hex/auth/http`), HTTP Basic (`hex/auth/basic`), and htpasswd files
(`hex/auth/file`) establish the `auth.Principal` and typed application user
before policy runs. Default roles are provider/IdP claims in
`Principal.Roles`; no role tables are generated and there is no `--roles`
simple-claim flag. Optional managed RBAC (`hex/auth/rbac` +
`hex/auth/rbac/provider`) sits over `hex/policy` with a neutral `authz_rules`
table, role enrichment, and typed Option A ability helpers; it remains opt-in
via `hex init --auth --rbac` / `hex make auth --rbac` and keeps
`auth.Authorizer` as the single enforcement spine. See [[RBAC management]] and
[[Manage roles with RBAC]]; [[Policy]] is the exact surface for the Casbin
engine.

### Lua plugins and the REPL

Lua, Teal, and Fennel command plugins under `.hex/command/` are **trusted,
repo-local code**. Each invocation gets the full Lua standard library (`os`,
`io`, `require`) plus `disk`, `log`, and whatever modules the app preloads. A
plugin can read and write files and spawn processes; it has the same authority as
a Makefile, a git hook, or a test helper in the same repository. There is **no
sandbox**. [[Lua plugins]] and `SECURITY.md` state the posture publicly;
ADR-0017 (`docs/adr/0017-lua-plugin-discovery.md`) records the discovery shape
and the no-sandbox posture.

Two consequences are operational, not theoretical:

- **A trust boundary is a repository boundary.** Do not load plugins from a
  remote registry, a third-party generator, or a config-publish flow that
  downloads code. Sandbox mode is deferred until after 1.0; until it lands, any
  feature that loads non-repo-local Lua is blocked. Treat a pull request that
  adds such a path as a security review.
- **Hardening is the host's job.** `hex/lua`'s `WithoutStandardLibraries()` and
  a custom `plugin.Executor` let you build a restricted runtime when you need
  one. `plugin.NewRuntimeExecutor` is the convenient trusted-code path, not the
  hardened one.

The REPL and `run` commands are local CLI entry points, not HTTP routes. The
REPL's `require("repl")` UI hooks and embedded `app/repl` scripts also run in the
trusted shared Lua environment (same repo-local trust posture as plugins). When
the app environment is production, the REPL prints one banner line:

```text
⚠  connected to PRODUCTION — writes are real.
```

That is the only guardrail. There is no dry-run mode: a write in the REPL is a
real write against the live database, cache, or queue. The `policy` Lua module is
read-only, but `db`, `disk`, and the other preloaded modules are not. Do not wrap
the REPL or a plugin runner in an HTTP handler, do not expose an admin console
without authentication and authorization, and restrict shell access to the
people who already have production database credentials. See [[REPL]] and
[[Lua scripting and REPL]].

## Production checklist

- [ ] The binary reports the release version, commit, and build date with
  `<app> version --long`.
- [ ] `HEX_ENV=production` (or `prod`) is set; no `staging` typo.
- [ ] Secrets come from the platform environment or a secret manager, not TOML,
  `env.yaml`, `.env`, or telemetry resource attributes.
- [ ] `config/env.yaml` is embedded and `EnvMapFile` names it.
- [ ] `telemetry.service_name` is set; `service_version` is left empty so
  `build.Version()` fills it; `environment` is `production`.
- [ ] `telemetry.exporter` is `otlp` and `OTEL_EXPORTER_OTLP_ENDPOINT` points at
  a reachable collector; the collector receives spans and metrics after a test
  request.
- [ ] `/healthz` and `/readyz` are wired to the platform's liveness and
  readiness probes; `ReadyFn` checks a real dependency and returns 503 until it
  is ready.
- [ ] `SIGTERM` drains the HTTP server and flushes telemetry; the shutdown
  context has a deadline and the platform's grace period is longer than it.
- [ ] `log.WithTraceCorrelation()` is enabled, the log pipeline ships
  `trace_id`/`span_id`, and no secret or full request body is logged.
- [ ] Error boundaries emit structured `error.*` fields and bounded
  `hex.errors` labels; public payloads carry no cause, stack, or internal
  attributes.
- [ ] Security headers are installed (or deliberately supplied by the proxy),
  CORS is explicit-origin (never `*` with credentials), rate limits are keyed
  by a trusted identity, and every mutating route enforces policy.
- [ ] Auth session cookies are `Secure`/`HttpOnly`/`SameSite=Lax`, login
  rotates the session, logout destroys it, and cookie mutations (including
  login/logout) run behind `hex/web/csrf`.
- [ ] The default login throttle is enabled (or replaced by a shared/gateway
  limit), invalid credentials are generic, and Basic requires TLS.
- [ ] `HEX_APP_KEY`/`HEX_APP_KEY_PREVIOUS` come from the environment or secret
  manager, keys are rotated by version ID, and generated `User` CRUD/projections
  stay disabled unless deliberately exposed.
- [ ] If managed RBAC is enabled, `authz_rules` is migrated and reviewed,
  RBAC is the single role source (no custom role column/claim dual-write), the
  management CLI is local-only, deny rules are intentional, and denial payloads
  contain no roles or policy rows.
- [ ] The threat model checklist in [[Threat model and security checklist]] has
  been reviewed for custom providers, projections, and admin surfaces.
- [ ] No REPL, plugin runner, or admin route is reachable over the network;
  `.hex/command` plugins and the admin surface are reviewed like code.
- [ ] `go vet ./...` and `go test -race ./...` pass; a scaffolded app's
  `just check` passes locally.

## Pitfalls

- **`ExporterNone` is the zero value.** A direct `telemetry.Setup` with no
  `Exporter` discards everything. The provider maps an unset config key to
  stdout; direct callers must pass `ExporterStdout` or `ExporterOTLP`.
- **Forgetting `Shutdown` loses the tail.** Spans are batched and metrics are
  periodic. A process that exits without flushing loses the last batch, and a
  shutdown context that is too short interrupts the flush.
- **`os.Exit` and `log.Fatal` skip deferred shutdown.** The scaffolded `main`
  avoids `os.Exit` in the same function as the deferred shutdown — `main` calls
  `os.Exit(run())` and `run` defers `kernel.Shutdown`. If you move `os.Exit`
  next to the defer, or call `log.Fatal` after the kernel boots, provider
  shutdown is skipped.
- **Telemetry can flush before the server drains.** Shutdown runs in reverse
  registration order. Register telemetry before the web provider (or shut them
  down explicitly) so in-flight requests finish before the exporter closes.
- **`/readyz` is a liar by default.** A nil `ReadyFn` returns 200 before
  migrations or dependencies are ready. Probe the thing that actually has to be
  ready.
- **The request logger is not trace-correlated.** It uses package-level helpers
  with a background context. Put `Logger().InfoContext` inside the handler for
  `trace_id`/`span_id`; the access-log line will not have them.
- **`env.yaml` is not config until it is wired.** An empty `EnvMapFile`
  silently disables the bindings. A literal value written where a variable name
  belongs becomes the variable name and resolves nothing. A non-empty
  `EnvMapFile` whose file is missing from the embed pattern fails `Load` loudly,
  so the app never boots.
- **`staging` is not an environment.** Unknown values fall through to
  development detection; validate with `env.Parse` if the distinction matters.
- **An empty `telemetry.service_name` fails boot.** `Setup` returns
  `telemetry: ServiceName is required`; the provider boot fails before the app
  serves.
- **An unreachable OTLP endpoint does not fail startup.** Export errors are
  asynchronous. Check the collector's receive rate after a deploy instead of
  assuming a green boot means telemetry is flowing.
- **Plugins are not a sandbox.** `.hex/command` code runs with the repository's
  authority. Do not load third-party or remote Lua before sandbox mode lands.
- **The REPL production banner is not a guardrail.** It warns, then executes
  real writes. Do not expose it, or an admin console you build, to untrusted
  networks. The same applies to hook scripts under `app/repl/`.

## Where to go next

- [[Telemetry]] — the full `Setup`/`Shutdown` API, exporter table, resource
  attributes, and failure modes.
- [[Logging]] — levels, handlers, `Fatal` semantics, and the correlation
  option's limits.
- [[Threat model and security checklist]] — protected assets, trust
  boundaries, auth/session/CSRF/crypto controls, residual risks, and deferred
  features.
- [[Authorize requests with auth]] and [[Auth]] — principals, providers,
  guards, login throttle, and typed authorization.
- [[Session]], [[CSRF]], and [[Crypt]] — cookie sessions, hybrid CSRF, and
  keyring encryption/rotation.
- [[Policy]] — Casbin models, adapters, `Enforce`, roles, and the read-only Lua
  module.
- [[RBAC management]] and [[Manage roles with RBAC]] — optional managed RBAC
  service/provider, neutral `authz_rules` storage, CLI, and typed ownership
  integration.
- [[HTTP server]] — the middleware order, readiness details, compression rules,
  and graceful shutdown.
- [[Rate limiting]] — token buckets, keyed limiters, keying, and eviction.
- [[Handle and report errors]] — the full error-handling and reporting path from
  domain sentinel to HTTP/Lua/MCP/REPL/BDD and log/telemetry attributes.
- [[Configuration]] and [[Configure environments and secrets]] — the layered
  store, `env.yaml`, CUE validation, and the secrets boundary.
- [[Build metadata]] — how `hex/build` resolves version, commit, and date.
- [[Releasing hex]] — the framework's tag, GoReleaser, manpage, and docs-site
  artifacts.
- [[Lua plugins]], [[REPL]], [[REPL Lua hooks]], and [[Lua scripting and REPL]]
  — the trust model and the local scripting surfaces.
- `SECURITY.md` — the public vulnerability-reporting and Lua-plugin posture.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs.
