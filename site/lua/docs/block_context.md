One `:::name` block invocation, as its handler receives it.

`name` is the block name from the opening fence, `args` is the rest of that
line verbatim, and `body` is the block's inner markdown source. The handler
returns the HTML that replaces the block.
