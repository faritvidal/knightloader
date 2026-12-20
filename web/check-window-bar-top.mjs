// app/Layout.tsx pulls <main> up into the shell's top gutter. Under the
// desktop app's window bar the shell has no such gutter (index.css), so the
// pull lifts main out of the shell, which hides its overflow, and the top of
// the page is cut off. The stylesheet has to drop the pull there too.
//
// Run by hand and by CI, from web/: `node check-window-bar-top.mjs`
import { readFileSync } from 'node:fs';

const layout = readFileSync('src/app/Layout.tsx', 'utf8');
const css = readFileSync('src/index.css', 'utf8');

const pulled = /<main[\s\S]*?-mt-\[var\(--page-gutter\)\]/.test(layout);
const dropped = /:root:has\(\.glim-window-bar\) \.glim-shell > main\s*\{[^}]*margin-top:\s*0/.test(css);

if (pulled && !dropped) {
  console.error(
    'src/app/Layout.tsx pulls <main> up by the page gutter, but src/index.css does not drop that pull ' +
      'under the window bar (:root:has(.glim-window-bar) .glim-shell > main { margin-top: 0 }), ' +
      'so the top of the page is cut off in the desktop app.',
  );
  process.exit(1);
}
console.log('page under the window bar ok');
