// The window a removal asks in while files are on disk: one choice of what goes
// with the links, the last answer proposed again, and a second press before
// anything is erased.
//
// src/components/RemoveQuestion.tsx is mounted with stand-ins, and the rules it
// asks are the real src/api/taskActions.ts.
//
// Run by hand and by CI, from mobile/: `node check-remove-question.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const taskActions = await import(pathToFileURL(join(here, 'src', 'api', 'taskActions.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

let kept = 'nothing';
const { RemoveQuestion } = compile(join(here, 'src', 'components', 'RemoveQuestion.tsx'), {
  'react-native': { StyleSheet: { create: (s) => s } },
  '../api/eraseChoice': { lastErase: () => kept, keepErase: (next) => (kept = next) },
  '../api/stats': { fmtBytes: (n) => `${n} B` },
  '../api/taskActions': taskActions,
  '../i18n/I18nContext': {
    useT: () => ({ t: (key, vars) => (vars ? `${key} ${Object.values(vars).join(' ')}` : key) }),
  },
  '../theme/AppearanceContext': { useAppearance: () => ({ c: {} }) },
  '../theme/tokens': { TYPE: {} },
  './glim': { GlimButton: 'GlimButton', WellSelector: 'WellSelector' },
  './IconBadge': { Cross: 'Cross', Trash: 'Trash', TrashFiles: 'TrashFiles' },
  './Sheet': { Sheet: 'Sheet' },
  './Text': { Text: 'Text' },
});

function ask(weight) {
  const answers = [];
  const view = mount(() =>
    RemoveQuestion({ title: 'Remove?', weight, onCancel: () => answers.push('cancel'), onConfirm: (erase) => answers.push(erase) }),
  );
  const of = (type, test = () => true) => view.shown().elements.find((e) => e.type === type && test(e.props))?.props;
  return {
    answers,
    choice: () => of('WellSelector'),
    remove: () => of('GlimButton', (p) => p.label === 'actions.remove'),
    says: (words) => view.shown().words.includes(words),
    async pick(value) {
      of('WellSelector').onPick(value);
      await view.settle();
    },
  };
}

const weight = { files: 3, bytes: 30, archives: 1, archiveBytes: 10 };
{
  const q = ask(weight);
  expect('three choices', q.choice()?.options.map((o) => o.label), [
    'actions.removeLinkOnly',
    'actions.removeLinkAndArchives',
    'actions.removeLinkAndFiles',
  ]);
  expect('it opens on the link alone', q.choice()?.value, 'nothing');
  expect('which says everything stays', q.says('actions.removeKeepsFiles 3 30 B'), true);
  expect('and goes on the first press, since it can be undone', q.remove()?.ask, undefined);

  await q.pick('archives');
  expect('the archives name what goes', q.says('actions.removeErasesArchives 1 10 B'), true);
  expect('and ask once more', q.remove()?.ask, 'ask.remove');
  expect('a choice is kept only with the answer', kept, 'nothing');
  q.remove().onPress();
  expect('the answer names the archives', q.answers, ['archives']);
  expect('and is kept', kept, 'archives');
}
{
  const q = ask(weight);
  expect('the next question proposes the last answer', q.choice()?.value, 'archives');
  await q.pick('files');
  expect('every file is named', q.says('actions.removeErasesFiles 3 30 B'), true);
}
{
  const q = ask({ files: 2, bytes: 20, archives: 0, archiveBytes: 0 });
  expect('without an unpacked archive it says so', q.says('actions.removeNoArchives'), true);
  expect('and has nothing to ask twice about', q.remove()?.ask, undefined);
  q.remove().onPress();
  expect('so only the links go', q.answers, ['nothing']);
  expect('and the kept choice stays', kept, 'archives');
}
{
  const q = ask({ files: 2, bytes: 20 });
  expect('an instance that weighs no archives is asked for the link alone', q.choice()?.value, 'nothing');
  expect('and offers two choices', q.choice()?.options.length, 2);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):\n  ${problems.join('\n  ')}`);
  process.exit(1);
}
console.log('ok: a removal asks what goes from disk, says how much, and proposes the last answer again');
