A page object table returned by `webtest.page` and passed through page
modules and steps.

Every method follows the module-wide `(value, err)` tuple. Methods that return
`page` return the same table, so colon calls chain — including custom methods a
page module adds to the table. `fill`/`submit` record and submit form values;
`submit_form` resolves the form's action and method on the HTTP tier. The last
six methods are browser-only and capability-gated: on the HTTP tier they return
an unsupported-capability error.
