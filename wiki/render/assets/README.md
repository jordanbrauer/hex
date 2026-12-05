# Generated frontend assets

**Do not commit files here.** `wiki.js` and `wiki.css` are built by the
frontend toolchain in [`wiki/frontend`](../../frontend) and embedded into the
binary by this package. The build output is deliberately untracked — CI and
releases run `npm ci && npm run build` before `go build`, exactly like
rendered manpages (`man/`) and for the same reason: no generated artifacts in
git.

```sh
just frontend          # build once (needs Node)
cd wiki/frontend && npm run watch   # iterate on the frontend
```

Go tests that assert the built assets exist skip themselves when this
directory has not been built yet.
