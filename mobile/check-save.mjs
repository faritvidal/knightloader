// Saving a file onto the phone: which rows offer it, and that the copy comes
// a piece at a time, says how far it has got, asks again for a piece that did
// not come, leaves nothing behind when it is stopped, and goes on from what
// arrived after it failed.
//
// src/api/saveCopy.ts imports nothing at run time, so node strips its types
// and these checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-save.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const save = await import(pathToFileURL(join(here, 'src', 'api', 'saveCopy.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const x = JSON.stringify(want);
  if (g !== x) problems.push(`${what}: got ${g}, want ${x}`);
};

const task = (extra) => ({ id: 't', url: 'https://host.example/f', name: 'film.mkv', resolver: 'http', status: 'done', ...extra });
expect('a finished file', save.canSave(task({})), true);
expect('a download still running', save.canSave(task({ status: 'running' })), false);
expect('a torrent of several files saves them all', [save.canSave(task({ torrentFileCount: 3 })), save.isFileSet(task({ torrentFileCount: 3 }))], [true, true]);
expect('a torrent of one file', save.canSave(task({ torrentFileCount: 1 })), true);
expect('a link never resolved', save.canSave(task({ name: 'https://host.example/f' })), false);
expect('the name on the phone is the file name', save.saveName(task({ name: 'Season 1/e01.mkv' })), 'e01.mkv');
expect('a type keeps no parameters', save.saveType('text/plain; charset=utf-8'), 'text/plain');
expect('a file of no known type', save.saveType(''), 'application/octet-stream');

// The files of a torrent.
{
  const set = task({ name: 'Season 1', torrentFileCount: 3 });
  const files = [
    { path: 'e01.mkv', size: 10, selected: true, done: 10 },
    { path: 'extras/../making of.mkv', size: 5, selected: true },
    { path: 'e02.mkv', size: 8, selected: false },
  ];
  expect('a file it fetched in full can be saved', save.canSaveTorrentFile(set, files[0]), true);
  expect('a file it left out cannot', save.canSaveTorrentFile(set, files[2]), false);
  expect('a file still coming cannot', save.canSaveTorrentFile(set, { ...files[0], done: 4 }), false);
  expect('a running torrent saves no file', save.canSaveTorrentFile({ ...set, status: 'running' }, files[0]), false);
  expect('the whole set goes into a folder of its name, by place in the list', save.torrentItems(set, files), [
    { file: '0', path: ['Season 1', 'e01.mkv'], size: 10, type: '' },
    { file: '1', path: ['Season 1', 'extras', 'making of.mkv'], size: 5, type: '' },
  ]);
  expect('one file goes in by its own name', save.torrentItems(set, files, 1), [
    { file: '1', path: ['making of.mkv'], size: 5, type: '' },
  ]);
}

const file = (size) => Uint8Array.from({ length: size }, (_, i) => i % 251);
const target = () => {
  const t = { written: [], closed: 0, removed: 0 };
  t.write = async (b) => {
    t.written.push(b.length);
  };
  t.close = () => t.closed++;
  t.remove = () => t.removed++;
  return t;
};

// A whole copy.
{
  const bytes = file(10);
  const asked = [];
  const out = target();
  const seen = [];
  await save.copyFile({
    size: 10,
    piece: 4,
    read: async (from, length) => {
      asked.push([from, length]);
      return bytes.subarray(from, from + length);
    },
    target: out,
    signal: new AbortController().signal,
    onProgress: (d) => seen.push(d),
  });
  expect('the file is asked for in pieces', asked, [[0, 4], [4, 4], [8, 2]]);
  expect('each piece is written as it comes', out.written, [4, 4, 2]);
  expect('progress follows the pieces', seen, [4, 8, 10]);
  expect('a finished copy is closed and kept', [out.closed, out.removed], [1, 0]);
}

// A piece shorter than asked moves on from where it ended.
{
  const asked = [];
  await save.copyFile({
    size: 6,
    piece: 4,
    read: async (from, length) => {
      asked.push(from);
      return file(Math.min(length, 3));
    },
    target: target(),
    signal: new AbortController().signal,
    onProgress() {},
  });
  expect('a short piece is followed from its end', asked, [0, 3]);
}

// Stopped halfway.
{
  const stop = new AbortController();
  const out = target();
  let error;
  await save
    .copyFile({
      size: 12,
      piece: 4,
      read: async () => file(4),
      target: out,
      signal: stop.signal,
      onProgress: (d) => d >= 4 && stop.abort(),
    })
    .catch((e) => (error = e));
  expect('a stopped copy says so', error instanceof save.SaveStopped, true);
  expect('a stopped copy leaves nothing behind', [out.closed, out.removed], [1, 1]);
  expect('a stopped copy writes no more', out.written, [4]);
}

// A piece that does not come at first.
{
  const out = target();
  const asked = [];
  let down = 2;
  await save.copyFile({
    size: 8,
    piece: 4,
    pauses: [0, 0, 0],
    read: async (from) => {
      asked.push(from);
      if (from === 4 && down-- > 0) throw new Error('relay down');
      return file(4);
    },
    target: out,
    signal: new AbortController().signal,
    onProgress() {},
  });
  expect('a piece that failed is asked for again', asked, [0, 4, 4, 4]);
  expect('a copy with a dropout is whole', [out.written, out.closed, out.removed], [[4, 4], 1, 0]);
}

// A piece that never comes.
{
  const out = target();
  let error;
  let asked = 0;
  await save
    .copyFile({
      size: 8,
      piece: 4,
      pauses: [0, 0],
      read: async (from) => {
        if (from > 0) {
          asked++;
          throw new Error('relay down');
        }
        return file(4);
      },
      target: out,
      signal: new AbortController().signal,
      onProgress() {},
    })
    .catch((e) => (error = e));
  expect('a failed copy reports why', error?.message, 'relay down');
  expect('a failed copy has asked once more after each pause', asked, 3);
  expect('a failed copy keeps what arrived', [out.written, out.closed, out.removed], [[4], 1, 0]);

  asked = 0;
  error = undefined;
  await save
    .copyFile({
      size: 4,
      pauses: [0, 0],
      read: async () => {
        asked++;
        throw Object.assign(new Error('no such file'), { status: 404 });
      },
      target: target(),
      signal: new AbortController().signal,
      onProgress() {},
    })
    .catch((e) => (error = e));
  expect('a refusal is not asked about again', [asked, error?.message], [1, 'no such file']);

  const empty = target();
  error = undefined;
  await save
    .copyFile({ size: 4, pauses: [0], read: async () => new Uint8Array(0), target: empty, signal: new AbortController().signal, onProgress() {} })
    .catch((e) => (error = e));
  expect('an empty answer ends the copy rather than asking forever', error?.message, 'the instance sent no bytes');
}

// Stopped while it waits to ask again.
{
  const stop = new AbortController();
  const out = target();
  let error;
  setTimeout(() => stop.abort(), 20);
  const began = Date.now();
  await save
    .copyFile({
      size: 4,
      pauses: [60_000],
      read: async () => {
        throw new Error('relay down');
      },
      target: out,
      signal: stop.signal,
      onProgress() {},
    })
    .catch((e) => (error = e));
  expect('a stop ends the pause', [error instanceof save.SaveStopped, Date.now() - began < 5000], [true, true]);
  expect('a copy stopped in a pause leaves nothing behind', out.removed, 1);
}

// Stopped while a piece is on its way.
{
  const out = target();
  const stop = new AbortController();
  setTimeout(() => stop.abort(), 20);
  const copy = save.copyFile({
    size: 10,
    piece: 4,
    signal: stop.signal,
    target: out,
    onProgress: () => {},
    read: () => new Promise(() => {}),
  });
  const waited = new Promise((resolve) => setTimeout(resolve, 1000, 'still copying'));
  const end = await Promise.race([copy.catch((e) => e), waited]);
  expect('a stop does not wait for the piece on its way', end instanceof save.SaveStopped, true);
  expect('a copy stopped in a piece leaves nothing behind', [out.closed, out.removed], [1, 1]);
}

// Going on from what an earlier copy left.
{
  const asked = [];
  const seen = [];
  const out = target();
  await save.copyFile({
    size: 10,
    start: 5,
    piece: 4,
    read: async (from, length) => {
      asked.push([from, length]);
      return file(length);
    },
    target: out,
    signal: new AbortController().signal,
    onProgress: (d) => seen.push(d),
  });
  expect('a copy goes on where the file ends', asked, [[5, 4], [9, 1]]);
  expect('what was there already counts', seen, [5, 9, 10]);
}

// Several files in turn.
{
  const opened = [];
  const seen = [];
  await save.copyAll({
    items: [
      { file: '0', path: ['a'], size: 5, type: '' },
      { file: '1', path: ['b'], size: 3, type: '' },
    ],
    piece: 4,
    read: async (item, from, length) => file(length),
    open: (item) => {
      opened.push(item.file);
      return { target: target(), start: 0 };
    },
    signal: new AbortController().signal,
    onProgress: (done, total) => seen.push([done, total]),
  });
  expect('each file of a set is written in turn', opened, ['0', '1']);
  expect('progress counts over the whole set', seen.at(-1), [8, 8]);
  expect('progress never goes back', seen.every(([d], i) => i === 0 || d >= seen[i - 1][0]), true);
}

// A set that had stopped in its second file.
{
  const asked = [];
  const have = { a: 5, b: 1, c: 0 };
  await save.copyAll({
    items: [
      { file: '0', path: ['a'], size: 5, type: '' },
      { file: '1', path: ['b'], size: 3, type: '' },
      { file: '2', path: ['c'], size: 2, type: '' },
    ],
    piece: 4,
    read: async (item, from, length) => {
      asked.push([item.file, from, length]);
      return file(length);
    },
    open: (item) => ({ target: target(), start: have[item.path[0]] }),
    signal: new AbortController().signal,
    onProgress() {},
  });
  expect('a set goes on in the file it stopped in', asked, [['1', 1, 2], ['2', 0, 2]]);
}

// Which copies are waiting to go on.
{
  const one = { key: 'a', folders: { '': 'content://f' }, files: { x: 'content://f/x' } };
  const two = { ...one, key: 'b' };
  expect('an unfinished save is found by its key', save.keepUnfinished([one], two).map((u) => u.key), ['b', 'a']);
  expect('a save is held once', save.keepUnfinished([two, one], one).map((u) => u.key), ['a', 'b']);
  const many = Array.from({ length: 30 }, (_, i) => ({ ...one, key: String(i) }));
  expect('only the latest are held', save.keepUnfinished(many, one).length, 20);
  const items = [{ file: '3', path: ['x'], size: 9, type: '' }];
  const key = save.unfinishedKey('inst', '/api', 't1', items);
  expect('another file of the same torrent is another save', key === save.unfinishedKey('inst', '/api', 't1', [{ ...items[0], file: '4' }]), false);
  expect('a file that changed its size is another save', key === save.unfinishedKey('inst', '/api', 't1', [{ ...items[0], size: 8 }]), false);
  expect('another instance is another save', key === save.unfinishedKey('other', '/api', 't1', items), false);
}

// The way over the local network, tried again after it failed.
{
  let now = 0;
  let up = false;
  const ways = [];
  const read = save.preferDirect({
    direct: async () => {
      ways.push('direct');
      if (!up) throw new Error('no route');
      return file(1);
    },
    relayed: async () => {
      ways.push('relay');
      return file(1);
    },
    now: () => now,
  });
  await read(0, 1);
  await read(1, 1);
  expect('a direct way that failed rests', ways.splice(0), ['direct', 'relay', 'relay']);
  now = 60_000;
  await read(2, 1);
  now = 120_000;
  await read(3, 1);
  expect('it rests longer after each failure', ways.splice(0), ['direct', 'relay', 'relay']);
  up = true;
  now = 180_000;
  await read(4, 1);
  await read(5, 1);
  expect('a direct way that came back is used again', ways.splice(0), ['direct', 'direct']);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: a file is saved to the phone piece by piece');
