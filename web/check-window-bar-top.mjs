// The sidebar, the settings navigation and a page's first card start on one
// line because app/Layout.tsx pulls <main> up through the shell's top gutter
// and pads it by as much. Under the desktop app's window bar the stylesheet has
// to leave the gutter and the pull alone: without the gutter the sidebar stands
// higher than the page, and with only the pull left the page loses its top.
//
// Run by hand and by CI, from web/: `node check-window-bar-top.mjs`
import { readFileSync } from 'node:fs';

const css = readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const moved = [...css.matchAll(/:root:has\(\.glim-window-bar\) (\.glim-shell[^{]*)\{([^}]*)\}/g)].filter(([, , body]) =>
  /(padding|margin)(-top|-block)?\s*:/.test(body),
);

if (moved.length) {
  console.error('src/index.css moves the top of the page under the window bar, so it no longer lines up with the sidebar:');
  for (const [, selector] of moved) console.error(`  ${selector.trim()}`);
  process.exit(1);
}
console.log('page under the window bar ok');
