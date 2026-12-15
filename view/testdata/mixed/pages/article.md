---
title: Mixed Article
tags: [docs, sample]
---

# Mixed Article

Content by default: {{ .NotAnAction }} stays literal, even in prose.

## Code sample

Inline `{{ .AlsoLiteral }}` and a fence:

```go
package main

func main() { println("{{ .StillLiteral }}") }
```
