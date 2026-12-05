// esbuild entrypoint: src/app.js -> ../render/assets/wiki.js
//
// The output is embedded by Go (wiki/render) and is deliberately not
// committed — CI/release runs `npm run build` before `go build`, exactly like
// manpage rendering. `--watch` is for local theme work.
import { context, build } from 'esbuild';

const watch = process.argv.includes('--watch');

/** @type {import('esbuild').BuildOptions} */
const options = {
  entryPoints: ['src/app.js'],
  outfile: '../render/assets/wiki.js',
  bundle: true,
  format: 'iife',
  platform: 'browser',
  target: ['es2022'],
  minify: !watch,
  sourcemap: false,
  legalComments: 'none',
  define: {
    'process.env.NODE_ENV': watch ? '"development"' : '"production"',
  },
};

if (watch) {
  const ctx = await context(options);
  await ctx.watch();
  console.warn('esbuild: watching src/app.js');
} else {
  await build(options);
}
