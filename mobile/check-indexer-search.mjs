// The Add links screen searches the instance's Newznab indexers as the web's
// link collector does: the category picks the search function or the Newznab
// category, a result is added by its id alone, and an indexer that failed is
// named with its reason in this app's words.
//
// The check compiles src/api/indexerSearch.ts against a stand-in for the calls
// to the instance and src/api/fileIntake.ts for the result lines.
//
// Run by hand and by CI, from mobile/: `node check-indexer-search.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const { en } = await import(pathToFileURL(join(here, 'src', 'i18n', 'en.ts')).href);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};
const t = (key, vars = {}) => Object.entries(vars).reduce((s, [k, v]) => s.replaceAll(`{${k}}`, String(v)), en[key] ?? key);

class ApiError extends Error {
  constructor(message, status, code, params) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

let calls = [];
let answer = () => ({});
const client = {
  ApiError,
  errorText: (_t, e) => (e instanceof Error ? e.message : String(e)),
  request: async (_conn, base, path, init) => {
    calls.push({ base, path, body: init?.body ? JSON.parse(init.body) : undefined });
    const r = answer(path);
    if (r instanceof Error) throw r;
    return r;
  },
};
const intake = compile(join(here, 'src', 'api', 'fileIntake.ts'), {
  './client': client,
  './base64': {},
  './stats': { fmtBytes: (n) => `${n} B` },
});
const search = compile(join(here, 'src', 'api', 'indexerSearch.ts'), { './client': client, './fileIntake': intake });

expect('a plain search', search.searchPath(' show s01 ', 'all'), '/usenet/search?q=show%20s01');
expect('a TV search', search.searchPath('show', 'tv'), '/usenet/search?q=show&mode=tv');
expect('a music search', search.searchPath('band', 'audio'), '/usenet/search?q=band&cat=3000');
for (const c of search.CATEGORIES) if (!(c.label in en)) problems.push(`no English text for ${c.label}`);

const result = { id: 'abc', title: 'Show.S01E01', indexer: 'Geek', size: 1 };
answer = () => ({ kind: 'nzb', handedTo: 'usenet', service: 'TorBox', own: false });
const sent = await search.addResult({}, '/api', result, 'Pkg');
expect('the add names the result by its id', calls.at(-1), { base: '/api', path: '/usenet/search/add', body: { id: 'abc', package: 'Pkg' } });
expect('a sent result', search.resultLine(t, sent).text, t('addFile.usenet', { file: 'Show.S01E01', service: 'TorBox' }));

answer = () => new ApiError('gone', 410, 'resultGone');
expect('an old result', search.resultLine(t, await search.addResult({}, '/api', result, '')).text,
  t('addFile.failed', { file: 'Show.S01E01', reason: en['indexerSearch.gone'] }));
answer = () => new ApiError('x', 502, 'indexer.refused', { indexer: 'Geek', detail: 'Daily limit reached' });
expect('a refusing indexer', search.resultLine(t, await search.addResult({}, '/api', result, '')).text,
  t('addFile.failed', { file: 'Show.S01E01', reason: 'Geek refused: Daily limit reached' }));
expect('a failed search', search.failureText(t, { indexer: 'Geek', code: 'timeout' }), 'Geek did not answer in time');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: the indexer search asks with the category, adds by id and words what an indexer refused');
