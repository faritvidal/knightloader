// The service that keeps the app awake for a player or a copy to the phone
// stays up until the last of them is done.
//
// A film that stops playing must not end the protection of a copy still
// running, or Android freezes the app halfway through it.
// src/play/serving.ts runs here on a stand-in for the native module.
//
// Run by hand and by CI, from mobile/: `node check-serving.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const calls = [];
const { keepAwake } = compile(join(here, 'src', 'play', 'serving.ts'), {
  '../../modules/watch': {
    KnightWatch: {
      serve: (title) => {
        calls.push(`serve ${title}`);
        return true;
      },
      endServe: () => calls.push('end'),
    },
  },
});

const copy = keepAwake('Saving', 'film.mkv');
const film = keepAwake('Playing', 'other.mkv');
expect('both start the service', calls, ['serve Saving', 'serve Playing']);
film();
expect('the film ending leaves the copy protected', calls.includes('end'), false);
expect('and the notice names the copy again', calls.at(-1), 'serve Saving');
film();
expect('and ending it twice counts once', calls.includes('end'), false);
copy();
expect('the last one done stops the service', calls.at(-1), 'end');

if (problems.length) {
  console.error('Keeping the app awake:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Serving: the service stays up until the last player or copy is done.');
