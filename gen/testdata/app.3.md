---
title: acme
section: 3
header: acme manual
footer: acme
---

# NAME

acme - embedded Lua API

# MODULES

## audit

Type stub for the `audit` Lua module installed by acme/audit/provider.

`audit.record`
:   `function(message: string, ...: string): (boolean, string)`

## widget

Type stub for the `widget` Lua module installed by acme/widget/provider.

`widget.version`
:   `string`

`widget.create`
:   `function(name: string, size: integer): (integer, string)`

`widget.list`
:   `function(): ({widget_row}, string)`

# TYPES

## widget_row

A table used by the `widget` module.

`id`
:   `integer`

`name`
:   `string`

# SEE ALSO

**acme**(1)
