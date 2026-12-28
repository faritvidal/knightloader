/**
 * The group this browser belongs to.
 *
 * The phrase is stored and the keys are derived from it again on every
 * connect; who is online comes from the relay. A group that moved into a
 * fortress hands the browser the keys of the pairing there instead, which
 * take the place of the words: the fortress phrase opens every app of the
 * household, so it never reaches a browser.
 *
 * Both live in the extension's own IndexedDB rather than in storage.local,
 * which the Click'n'Load content scripts on every site can read. Only the
 * extension's pages and its background share that origin. A browser that
 * refuses the extension IndexedDB, as Firefox does when it always browses
 * privately, or lets it be read but not written, keeps them and the member key
 * in storage.local after all, since a group that cannot be joined is worse.
 *
 * `defaultInstance` holds a relay instance id, so renaming a member keeps the
 * choice on the same machine. `approvedInstances` holds the ids of the
 * instances this browser counts as the group's (approvedSiblings).
 */

const SECRET_DB = 'knightloader';
const SECRET_STORE = 'secrets';

/**
 * Runs one request against the secret store and resolves with its result once
 * the transaction commits. Rejects where the browser refuses the store.
 */
function secretStore(mode, request) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(SECRET_DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore(SECRET_STORE);
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const db = open.result;
      let tx, req;
      try {
        tx = db.transaction(SECRET_STORE, mode);
        req = request(tx.objectStore(SECRET_STORE));
      } catch (e) {
        db.close();
        reject(e);
        return;
      }
      tx.oncomplete = () => {
        db.close();
        resolve(req.result);
      };
      tx.onabort = () => {
        db.close();
        reject(tx.error);
      };
    };
  });
}

/** Reads the stored phrase, or '' when this browser has not joined a group. */
async function readPhrase() {
  let kept;
  try {
    kept = await secretStore('readonly', (s) => s.get('phrase'));
  } catch {
    const { phrase } = await chrome.storage.local.get('phrase');
    return typeof phrase === 'string' ? phrase : '';
  }
  if (typeof kept === 'string') return kept;
  // A phrase found in storage.local moves out of the content scripts' reach
  // the first time it is read.
  const { phrase } = await chrome.storage.local.get('phrase');
  if (typeof phrase !== 'string' || !phrase) return '';
  let keys;
  try {
    keys = await secretStore('readwrite', (s) => {
      const held = s.get('keys');
      held.onsuccess = () => {
        if (!held.result) s.put(phrase, 'phrase');
      };
      return held;
    });
  } catch {
    // A store that can be read but not written is where writePhrase fell back
    // to storage.local, so the phrase stays there.
    return phrase;
  }
  await chrome.storage.local.remove('phrase');
  // Content scripts can write storage.local, so a phrase in it does not
  // replace the keys of the group this browser is in.
  return keys ? '' : phrase;
}

/**
 * Stores the phrase after checking that it decodes, so a typo is reported
 * instead of turning into a relay that never connects. Throws PhraseError.
 */
async function writePhrase(phrase) {
  const normalised = String(phrase).trim().toLowerCase().split(/\s+/).filter(Boolean).join(' ');
  await decodePhrase(normalised);
  if (normalised !== (await readPhrase()) && (await inGroup())) await endGroup();
  try {
    await secretStore('readwrite', (s) => {
      s.delete('keys');
      return s.put(normalised, 'phrase');
    });
  } catch {
    await chrome.storage.local.set({ phrase: normalised });
    await chrome.storage.local.remove('keys');
  }
  return normalised;
}

/**
 * endGroup drops what this browser kept about its group, and what it was
 * allowed to pass on there. The clipboard watch would carry on in the next
 * group without asking who else watches, and that group's instances would get
 * the sign-ins allowed for this one, so passing them on waits for a click.
 */
async function endGroup() {
  const { clipWatch, signinEnabled } = await chrome.storage.local.get(['clipWatch', 'signinEnabled']);
  await chrome.storage.local.set({
    ...(clipWatch === true && { clipWatch: false, clipNotice: 'noGroup' }),
    ...(signinEnabled !== false && { signinEnabled: 'ask' }),
  });
  await chrome.storage.local.remove(['defaultInstance', 'approvedInstances', 'signinSites', 'signinHanded', 'signinChanged', 'signinReads']);
}

/** Leaves the group, dropping the phrase or the keys handed over and the member key, and with it the member id. */
async function forgetGroup() {
  await endGroup();
  await secretStore('readwrite', (s) => {
    s.delete('memberKey');
    s.delete('keys');
    return s.delete('phrase');
  }).catch(() => {});
  await chrome.storage.local.remove(['phrase', 'keys', 'memberKey']);
}

/**
 * Where an instance whose group moved into a fortress hands a phone or browser
 * of the group the keys of the pairing there (kit/fortress's Moved).
 */
const MOVED_PATH = '/kit/fortress/v1/moved';

/** How long a page waits before it asks again whether its group moved. */
const MOVED_CHECK_MS = 5 * 60 * 1000;
let movedAskedAt = 0;

const HEX_KEY = /^[0-9a-f]{64}$/;

/** movedKeys is the three keys of a pairing in o, or null for anything else. */
function movedKeys(o) {
  const { groupKey, frameKey, peerAuthKey } = o ?? {};
  if (![groupKey, frameKey, peerAuthKey].every((k) => typeof k === 'string' && HEX_KEY.test(k))) return null;
  return { groupKey, frameKey, peerAuthKey };
}

function bytesOfHex(hex) {
  return new Uint8Array(hex.match(/../g).map((b) => parseInt(b, 16)));
}

/** hexOfBase64 is b64, a []byte as Go marshals it, in hex, or '' where it is no base64. */
function hexOfBase64(b64) {
  try {
    return [...atob(b64)].map((c) => c.charCodeAt(0).toString(16).padStart(2, '0')).join('');
  } catch {
    return '';
  }
}

/** handedKeys is the keys a kit/fortress Moved answer o holds, as this browser keeps them, or null. */
function handedKeys(o) {
  const { group, frame, peerAuth } = o ?? {};
  if (typeof frame !== 'string' || typeof peerAuth !== 'string') return null;
  return movedKeys({ groupKey: group, frameKey: hexOfBase64(frame), peerAuthKey: hexOfBase64(peerAuth) });
}

/** The keys handed over when the group moved into a fortress, or null. */
async function readMovedKeys() {
  try {
    return movedKeys(await secretStore('readonly', (s) => s.get('keys')));
  } catch {
    return movedKeys((await chrome.storage.local.get('keys')).keys);
  }
}

/** Whether this browser is in a group, by its words or by the keys it followed a move with. */
async function inGroup() {
  return (await readPhrase()) !== '' || (await readMovedKeys()) !== null;
}

/**
 * Whether this browser followed its group into a fortress, so it holds the
 * keys of the pairing there and no words to show.
 */
async function followedIntoFortress() {
  return (await readPhrase()) === '' && (await readMovedKeys()) !== null;
}

/**
 * readGroupKeys is what this browser dials its group with: the relay key, the
 * frame key, and the phrase or relay key they came from, which followMove
 * compares before it replaces them. null without a group.
 */
async function readGroupKeys() {
  const phrase = await readPhrase();
  if (phrase) return { ...(await keysFromPhrase(phrase)), phrase, movedKey: '' };
  const moved = await readMovedKeys();
  if (!moved) return null;
  return { key: moved.groupKey, frameKey: bytesOfHex(moved.frameKey), phrase: '', movedKey: moved.groupKey };
}

/** Whether this browser is still in the group `held` dialled, since another page can join a different one meanwhile. */
async function stillIn(held) {
  return (await readPhrase()) === held.phrase && ((await readMovedKeys())?.groupKey ?? '') === held.movedKey;
}

/**
 * followMove asks the instance this browser sends to whether the group moved
 * into a fortress, and follows it there with the keys it hands over, in place
 * of what `held` dialled with. `siblings` are approved in the group and the
 * answer is signed by that instance's key, so holding the old words is not
 * enough to send the browser elsewhere.
 */
async function followMove({ siblings, call }, held) {
  const target = defaultOf(siblings, await readDefaultTarget());
  if (!target || Date.now() - movedAskedAt < MOVED_CHECK_MS) return;
  movedAskedAt = Date.now();
  const res = await call(target, 'GET', MOVED_PATH).catch(() => null);
  if (res?.status !== 200) return;
  let keys = null;
  try {
    keys = handedKeys(JSON.parse(res.body));
  } catch {
    return;
  }
  if (!keys || keys.groupKey === held.key) return;
  // Words entered on another page while this session ran win.
  const stillHeld = (phrase, kept) => (phrase ?? '') === held.phrase && (kept?.groupKey ?? '') === held.movedKey;
  try {
    await secretStore('readwrite', (s) => {
      const phrase = s.get('phrase');
      const kept = s.get('keys');
      kept.onsuccess = () => {
        if (!stillHeld(phrase.result, kept.result)) return;
        s.delete('phrase');
        s.put(keys, 'keys');
      };
      return kept;
    });
  } catch {
    const local = await chrome.storage.local.get(['phrase', 'keys']);
    if (!stillHeld(local.phrase, local.keys)) return;
    await chrome.storage.local.set({ keys });
    await chrome.storage.local.remove('phrase');
  }
}

/** How long an instance may take to say who is in the group before the others are heard without it. */
const APPROVED_WAIT_MS = 4000;
/** How long a page goes by its last answer while the same instances are online. */
const APPROVED_CHECK_MS = 60 * 1000;
let approvedChecked = { at: 0, online: '', waiting: [] };

/** The ids of the instances this browser counts as the group's, or null before the first were settled. */
async function readApproved() {
  const { approvedInstances } = await chrome.storage.local.get('approvedInstances');
  return Array.isArray(approvedInstances) ? approvedInstances : null;
}

/** Counts an instance the user picked as one of the group's. */
async function confirmInstance(instanceId) {
  const known = (await readApproved()) ?? [];
  if (!known.includes(instanceId)) await chrome.storage.local.set({ approvedInstances: [...known, instanceId] });
}

/**
 * approvedBy asks an instance who is approved in its group and resolves with
 * their ids, 'removed' where it took this browser out, or null where it does
 * not say.
 */
async function approvedBy(call, instanceId) {
  let timer;
  const late = new Promise((resolve) => (timer = setTimeout(resolve, APPROVED_WAIT_MS, null)));
  const res = await Promise.race([call(instanceId, 'GET', '/api/group/apps').catch(() => null), late]);
  clearTimeout(timer);
  if (res?.status === 410 && res.body === 'removed') return 'removed';
  if (res?.status !== 200) return null;
  try {
    const { members, away, behind } = JSON.parse(res.body);
    const listed = [members, away, (behind ?? []).filter((d) => d?.kind === 'instance')].flatMap((l) => l ?? []);
    return new Set(listed.map((m) => m?.id).filter((id) => typeof id === 'string'));
  } catch {
    return null;
  }
}

/**
 * approvedAfter works out which instances count as the group's from what each
 * of `lists`, by id, says of the others. With nobody known yet, everyone
 * `online` has to list all the others: a stranger holding the words is missing
 * from a real instance's list. From then on the known ones decide. One that
 * another known one does not list is out, and a new one comes in once all of
 * them list it and it lists them. null while it is not settled.
 */
function approvedAfter(known, online, lists) {
  const listsAll = (id, others) => others.every((o) => o === id || lists.get(id).has(o));
  if (!known) {
    if (online.length === 0 || !online.every((id) => lists.has(id) && listsAll(id, online))) return null;
    known = online;
  }
  const saying = (ids) => ids.filter((id) => lists.has(id));
  const kept = known.filter((id) => saying(known).every((o) => o === id || lists.get(o).has(id)));
  const voices = saying(kept);
  if (voices.length === 0) return kept;
  const joined = [...lists.get(voices[0])].filter(
    (id) => !kept.includes(id) && voices.every((o) => lists.get(o).has(id)) && (!lists.has(id) || listsAll(id, kept)),
  );
  return [...kept, ...joined];
}

/**
 * approvedSiblings splits who is on the relay by whether the group approved
 * it. The words alone put an instance on the relay, one that was removed
 * included, so `siblings` are those a known instance vouches for, as every
 * instance keeps its own list. `waiting` are those nobody known has spoken
 * against, which count once the user picks them. The default instance is one
 * the user picked.
 */
async function approvedSiblings({ siblings, call }, held) {
  const before = await readApproved();
  const chosen = await readDefaultTarget();
  const known = before ?? (chosen ? [chosen] : null);
  const online = siblings.filter((s) => s.sealed || known?.includes(s.instanceId)).map((s) => s.instanceId);
  const split = (approved, waiting) => ({
    siblings: siblings.filter((s) => approved.includes(s.instanceId)),
    waiting: siblings
      .filter((s) => waiting.includes(s.instanceId) && !approved.includes(s.instanceId))
      .map((s) => ({ ...s, waiting: true, key: fingerprintOfId(s.instanceId) })),
  });
  if (before && Date.now() - approvedChecked.at < APPROVED_CHECK_MS && approvedChecked.online === online.join()) {
    return split(before, approvedChecked.waiting);
  }

  const lists = new Map();
  let turnedAway = 0;
  const ask = (ids) =>
    Promise.all(
      ids.map(async (id) => {
        const says = await approvedBy(call, id);
        if (says === 'removed') turnedAway++;
        else if (says) lists.set(id, says);
      }),
    );
  await ask(known ? online.filter((id) => known.includes(id)) : online);
  if (known) {
    const named = new Set([...lists.values()].flatMap((l) => [...l]));
    await ask(online.filter((id) => !known.includes(id) && named.has(id)));
  } else if (online.length > 0 && turnedAway === online.length && (await stillIn(held))) {
    await forgetGroup();
  }
  if (!(await stillIn(held))) return split([], []);

  const after = approvedAfter(known, online, lists);
  const voices = (after ?? []).filter((id) => lists.has(id));
  const waiting = online.filter((id) => voices.every((o) => lists.get(o).has(id)));
  // A pick made on another page meanwhile wins.
  if (after && after.join() !== before?.join() && (await readApproved())?.join() === before?.join()) {
    await chrome.storage.local.set({ approvedInstances: after });
  }
  approvedChecked = { at: Date.now(), online: online.join(), waiting };
  return split(after ?? [], waiting);
}

/** The key of an instance as its Pairing page shows it (relayFingerprint), read off the id made from it. */
function fingerprintOfId(instanceId) {
  return instanceId.slice(0, 16).replace(/(.{4})(?=.)/g, '$1 ');
}

/** The relay instance id this browser sends to when it is not asked. */
async function readDefaultTarget() {
  const stored = await chrome.storage.local.get('defaultInstance');
  return typeof stored.defaultInstance === 'string' ? stored.defaultInstance : '';
}

/**
 * defaultOf resolves the current default instance of the group. Until someone
 * chooses, or when the stored choice has left, the first approved instance
 * stands in. The fallback is not stored, since the order changes as instances
 * come and go.
 */
function defaultOf(siblings, stored) {
  const approved = siblings.filter((s) => !s.waiting);
  if (stored && approved.some((s) => s.instanceId === stored)) return stored;
  return approved[0]?.instanceId ?? '';
}

async function writeDefaultTarget(instanceId) {
  await confirmInstance(instanceId);
  await chrome.storage.local.set({ defaultInstance: instanceId });
}

/**
 * The relay this browser dials as it was entered, or '' for the project relay.
 * It stays when the browser leaves the group, like the device name, since the
 * browser joins again on the relay its instances use.
 */
async function readRelayAddress() {
  const { relayAddress } = await chrome.storage.local.get('relayAddress');
  return typeof relayAddress === 'string' ? relayAddress : '';
}

/**
 * Stores a relay address, or goes back to the project relay for an empty one.
 * Returns false and keeps the stored one for an address relayDialURL refuses.
 */
async function writeRelayAddress(address) {
  const kept = String(address ?? '').trim();
  if (kept && !relayDialURL(kept)) return false;
  if (kept) await chrome.storage.local.set({ relayAddress: kept });
  else await chrome.storage.local.remove('relayAddress');
  return true;
}

/** The longest name the options page takes, well inside what the relay keeps. */
const DEVICE_NAME_MAX = 60;

/**
 * The name this browser announces to the group and the instances list it
 * under. Until one is set it is the browser and its system.
 */
async function readDeviceName() {
  const { deviceName } = await chrome.storage.local.get('deviceName');
  return typeof deviceName === 'string' && deviceName.trim() ? deviceName.trim() : defaultDeviceName();
}

/** Stores a name; an empty one goes back to the default. Returns the name in force. */
async function writeDeviceName(name) {
  const kept = String(name ?? '').trim().slice(0, DEVICE_NAME_MAX);
  if (kept) await chrome.storage.local.set({ deviceName: kept });
  else await chrome.storage.local.remove('deviceName');
  return kept || defaultDeviceName();
}

/**
 * defaultDeviceName names the browser and its system, such as "Brave on
 * Windows". Brave lists itself among the client hints' brands and sets
 * navigator.brave in a page; Firefox has no client hints, so the user agent
 * decides there.
 */
function defaultDeviceName() {
  const nav = globalThis.navigator ?? {};
  const ua = nav.userAgent ?? '';
  const brands = (nav.userAgentData?.brands ?? []).map((b) => b.brand);
  const byBrand = [
    ['Brave', 'Brave'],
    ['Microsoft Edge', 'Edge'],
    ['Opera', 'Opera'],
    ['Vivaldi', 'Vivaldi'],
    ['Google Chrome', 'Chrome'],
    ['Chromium', 'Chromium'],
  ].find(([brand]) => brands.includes(brand))?.[1];
  const browser =
    (nav.brave ? 'Brave' : byBrand) ??
    (/Firefox\//.test(ua) ? 'Firefox' : /Edg\//.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : 'Chrome');
  // Android first, since its user agent also says Linux.
  const where = `${nav.userAgentData?.platform ?? ''} ${ua}`;
  const system = [
    [/Windows|Win32|Win64/, 'Windows'],
    [/Android/, 'Android'],
    [/CrOS|Chrome OS/, 'ChromeOS'],
    [/macOS|Mac OS X|Macintosh/, 'macOS'],
    [/Linux/, 'Linux'],
  ].find(([rule]) => rule.test(where))?.[1];
  return system ? t('options.deviceNameDefault', { browser, system }) : browser;
}

/**
 * A fresh relay id for every session. The relay takes a second join under an
 * id it already holds for a reconnect and drops the first socket, and the
 * popup, the options page and a send often have sessions open at once. The
 * group recognises the browser by its member id instead (readMember).
 */
function sessionInstanceId() {
  const bytes = crypto.getRandomValues(new Uint8Array(20));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

/**
 * The member key this browser signs its calls with, and the id the group
 * knows it by, made from the key (relayMemberId): "browser-" and the hex of
 * the key's SHA-256. It is sealed into every announce and call, and an
 * instance lists the browser once under it, turns it away once removed and
 * takes a call under it only when that key signed it. The private half never
 * leaves WebCrypto, except where the browser refuses IndexedDB (localMember).
 * A browser without Ed25519 in WebCrypto gets null and calls unsigned, which
 * every instance refuses with a reason.
 */
async function readMember() {
  let kept;
  try {
    kept = await storedMember();
  } catch {
    kept = await localMember();
  }
  return kept ? { id: await relayMemberId('extension', kept.publicKey), key: kept } : null;
}

/** The member key from IndexedDB, made and stored on first use. */
async function storedMember() {
  let kept = await secretStore('readonly', (s) => s.get('memberKey'));
  if (!(kept && kept.privateKey && kept.publicKey)) {
    let pair;
    try {
      pair = await crypto.subtle.generateKey({ name: 'Ed25519' }, false, ['sign', 'verify']);
    } catch {
      return null;
    }
    const made = {
      privateKey: pair.privateKey,
      publicKey: new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey)),
    };
    // Two sessions starting together each made a key; the first one stored
    // wins and both sign with it.
    await secretStore('readwrite', (s) => {
      const got = s.get('memberKey');
      got.onsuccess = () => {
        if (!(got.result && got.result.privateKey)) s.put(made, 'memberKey');
      };
      return got;
    });
    kept = (await secretStore('readonly', (s) => s.get('memberKey'))) ?? made;
  }
  return kept;
}

/**
 * The member key kept in storage.local. That cannot hold a CryptoKey, so the
 * private half is stored as PKCS #8 and imported again for every session.
 */
async function localMember() {
  let { memberKey } = await chrome.storage.local.get('memberKey');
  if (!(memberKey && memberKey.pkcs8 && memberKey.publicKey)) {
    let pair;
    try {
      pair = await crypto.subtle.generateKey({ name: 'Ed25519' }, true, ['sign', 'verify']);
    } catch {
      return null;
    }
    const pkcs8 = new Uint8Array(await crypto.subtle.exportKey('pkcs8', pair.privateKey));
    const publicKey = new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey));
    await chrome.storage.local.set({ memberKey: { pkcs8: [...pkcs8], publicKey: [...publicKey] } });
    // Read back, so two sessions starting together sign with the key stored last.
    ({ memberKey } = await chrome.storage.local.get('memberKey'));
  }
  return {
    privateKey: await crypto.subtle.importKey('pkcs8', new Uint8Array(memberKey.pkcs8), { name: 'Ed25519' }, false, ['sign']),
    publicKey: new Uint8Array(memberKey.publicKey),
  };
}

/**
 * withGroup opens a relay session for the group and hands it to `work`, like
 * relaySession, asking alongside whether the group moved into a fortress.
 * `siblings` are the instances approved in the group, the only ones `call`
 * reaches, and `waiting` those the user would have to pick first
 * (approvedSiblings), which `ask` reaches too. Without a group it throws an
 * Error with code 'no-phrase' for callers to translate.
 */
async function withGroup(work) {
  const held = await readGroupKeys();
  if (!held) {
    const err = new Error('no-phrase');
    err.code = 'no-phrase';
    throw err;
  }
  const member = await readMember();
  return relaySession(
    {
      url: relayDialURL(await readRelayAddress()) ?? DEFAULT_RELAY_URL,
      key: held.key,
      frameKey: held.frameKey,
      selfId: sessionInstanceId(),
      memberId: member?.id,
      memberKey: member?.key,
      selfName: await readDeviceName(),
      // An instance took this browser out of the group. It starts over like a
      // fresh install: the phrase entered again joins it as a new member.
      onRemoved: async (id) => {
        if (!(await stillIn(held))) return;
        if (((await readApproved()) ?? [await readDefaultTarget()]).includes(id)) await forgetGroup();
      },
    },
    async (relay) => {
      const { siblings, waiting } = await approvedSiblings(relay, held);
      const session = {
        siblings,
        waiting,
        ask: relay.call,
        call: async (target, ...asked) => {
          if (!siblings.some((s) => s.instanceId === target)) throw new Error('not an approved instance of the group');
          return relay.call(target, ...asked);
        },
      };
      const [done] = await Promise.all([work(session), followMove(session, held).catch(() => {})]);
      return done;
    },
  );
}

/** The instances a send can go to, those marked `waiting` only once the user
 *  picks them. relaySession already leaves out clients such as other browsers
 *  and the phone, which cannot take a download. */
async function groupInstances() {
  return withGroup(async ({ siblings, waiting }) => [...siblings, ...waiting]);
}

/**
 * groupStatus is the group plus what each instance is doing, asked in parallel
 * over one relay session through routes a member may reach (groupRoutes in
 * internal/api/group_routes.go). An instance that does not answer gets
 * `status: null`, so its card can say offline.
 *
 * The web address is asked for inside the encrypted frame rather than
 * announced, where the relay could read it.
 */
async function groupStatus() {
  return withGroup(instancesOf);
}

/** instancesOf is every approved instance with what it is doing, then the
 *  waiting ones with why they turned this browser away, if they did. */
async function instancesOf({ siblings, waiting, call, ask }) {
  const [approved, unsettled] = await Promise.all([
    statusOf(siblings, call),
    Promise.all(
      waiting.map(async (s) => {
        const refused = {};
        await readJSON(ask, s.instanceId, '/api/queue', refused);
        return { ...s, status: null, refusal: refused.key };
      }),
    ),
  ]);
  return [...approved, ...unsettled];
}

/**
 * groupView is groupStatus with the group's phones and browsers, the
 * instances that are away and the devices left behind on the old phrase when
 * the group moved into a fortress, asked in the same session of the default
 * instance, or of the first that answered when the default did not.
 */
async function groupView(defaultTarget) {
  return withGroup(async (session) => {
    const { siblings, call } = session;
    const instances = await instancesOf(session);
    const live = instances.filter((s) => s.status !== null);
    const ask = defaultOf(live, defaultTarget);
    const roster = ask ? await groupRoster(call, ask) : { apps: [], away: [], behind: [] };
    return { instances, apps: roster.apps, away: awayFrom(roster.away, siblings, roster.behind), behind: roster.behind };
  });
}

/** readJSON is one GET over `call`, parsed, or null for any answer but a 2xx. */
async function readJSON(call, id, path, refused) {
  const res = await call(id, 'GET', path).catch(() => null);
  if (!res || res.status < 200 || res.status >= 300) {
    if (res && refused) refused.key = refusalKey(res);
    return null;
  }
  try {
    return JSON.parse(res.body);
  } catch {
    return null;
  }
}

/** statusOf asks every sibling what it is doing, in parallel. */
function statusOf(siblings, call) {
  return Promise.all(
    siblings.map(async (s) => {
      const refused = {};
      const [queue, counters, remote] = await Promise.all([
        readJSON(call, s.instanceId, '/api/queue', refused),
        readJSON(call, s.instanceId, '/api/queue/counters'),
        readJSON(call, s.instanceId, '/api/remote-access'),
      ]);
      // Connected to the relay but not serving, which differs from idle. An
      // instance that turned this browser away says why.
      if (!queue && !counters) return { ...s, status: null, refusal: refused.key };
      return { ...s, status: { queue, counters, webUrl: bestWebUrl(remote) } };
    }),
  );
}

/**
 * groupRoster is the group's phones and browsers, the instances approved in
 * the group that are not there now, and the devices that did not follow it
 * into a fortress, as `instanceId` lists them. An instance from before a list,
 * or one that keeps them from this browser, answers with none.
 */
async function groupRoster(call, instanceId) {
  const r = await readJSON(call, instanceId, '/api/group/apps');
  const listed = (list) => (Array.isArray(list) ? list.filter((a) => a && typeof a.id === 'string') : []);
  return { apps: listed(r?.apps), away: listed(r?.away), behind: listed(r?.behind) };
}

/**
 * awayFrom leaves out of `away` every instance the relay shows now, since the
 * instance asked may not have seen one come back yet, and one that is back
 * has its own card. One left behind on the old phrase is listed only as that,
 * should an answer have it in both.
 */
function awayFrom(away, siblings, behind) {
  const shown = new Set([...siblings.map((s) => s.instanceId), ...behind.map((b) => b.id)]);
  return away.filter((m) => !shown.has(m.id));
}

/**
 * bestWebUrl picks the reported address most likely to work from this browser.
 * Loopback addresses are dropped, since here they mean this machine, and a
 * domain wins over a bare IP because someone set it up for outside access.
 */
function bestWebUrl(remote) {
  const list = Array.isArray(remote?.addresses) ? remote.addresses : [];
  const usable = list.filter((a) => a && a.url && !a.loopback);
  const domain = usable.find((a) => a.domain);
  return (domain ?? usable[0])?.url ?? '';
}

/**
 * The refusals an instance answers a browser with when it will not take its
 * key (internal/federation/members.go) or a call a member may not make
 * (internal/api/group_routes.go), each with its sentence.
 * check-member-refusals.mjs holds this map to the server's codes.
 */
const REFUSAL_KEYS = {
  memberPending: 'refusal.memberPending',
  memberKeyChanged: 'refusal.memberKeyChanged',
  memberUnsigned: 'refusal.memberUnsigned',
  memberBusy: 'refusal.memberBusy',
  groupFull: 'refusal.groupFull',
  groupJoinsBusy: 'refusal.groupJoinsBusy',
  memberNotPinned: 'refusal.memberNotPinned',
  ownLoginNeeded: 'refusal.ownLoginNeeded',
  desktopLocked: 'refusal.desktopLocked',
};

/** refusalKey is the catalogue key for why an instance refused a call: its
 *  own sentence where the code is in REFUSAL_KEYS, else the plain one. An
 *  instance that was reset answers the old words with a plain 410 "reset"
 *  (internal/api/retired_group.go). */
function refusalKey(res) {
  if (res.status === 410 && res.body === 'reset') return 'refusal.groupReset';
  try {
    const code = JSON.parse(res.body)?.code;
    if (typeof code === 'string' && Object.hasOwn(REFUSAL_KEYS, code)) return REFUSAL_KEYS[code];
  } catch {
    // A plain-text refusal.
  }
  return 'send.refused';
}

/** What an instance is called in a list, falling back to the start of its id so
 *  two unnamed instances still differ. */
function instanceLabel(inst) {
  return inst.name && inst.name.trim() ? inst.name.trim() : inst.instanceId.slice(0, 8);
}
