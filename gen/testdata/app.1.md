---
title: acme
section: 1
header: acme manual
footer: acme
---

# NAME

acme - widget management CLI

# COMMANDS

## acme serve

Serve widgets over HTTP.

Usage:

```
acme serve [flags]
```

Options:

`--addr` *string*
:   listen address (default ":8080")

`--dev`
:   disable caching

Examples:

```sh
acme serve --addr :8080
```

# SEE ALSO

**acme**(3) for the scripting API.
