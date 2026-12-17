Query the last response document for elements matching `selector`.

Returns an `element` table carrying the portable assertion and read methods
(`exists`, `does_not_exist`, `count`, `has_text`, `has_exact_text`,
`has_class`, `has_attribute`, `has_attribute_value`, `attr`, `text`, `find`,
`first`, `nth`) plus the capability-gated browser element methods. Assertions
return the element table so calls chain with colon syntax:

```lua
webtest.find(".widget-card"):first():find("a"):has_attribute_value("href", "/widgets/1")
```

Returns `(element, nil)` on success or `(nil, errTable)` when no driver is
configured or `selector` is not a string. A selector that matches nothing is
not an error; use `exists` or `count` to assert the result.
