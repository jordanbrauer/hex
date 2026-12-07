---
title: hex documentation
summary: The framework's public documentation — served or built by the hex site engine.
tags: [overview]
---

# hex documentation

This site is static content in the hex repository (`docs/wiki/`), served or
built by the very `hex` binary the repository produces — the same relationship
`docs/man/` has with the CLI's manpages.

- [[REPL]] — the interactive console reference.
- [[Lua bindings]] — module descriptors, typed arguments, and generated Teal
  stubs.
- [[Site hooks]] — the build pipeline's filters and actions.
- [[Releasing hex]] — the release pipeline.
- Framework decisions live in `docs/adr/`, rendered by any site you point at
  them; they are deliberately not part of this content tree.
