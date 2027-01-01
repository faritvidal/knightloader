// Which instances the phone counts as its group's.
//
// The twelve words alone put an instance on the relay, one that was removed or
// waits for approval included. Every approved instance keeps the group's list,
// so the phone goes by what those it knows say of the others, as the browser
// extension does (approvedSiblings in extension/src/group.js).

const listsAll = (lists: Map<string, Set<string>>, id: string, others: string[]) =>
  others.every((o) => o === id || lists.get(id)?.has(o));

/**
 * approvedAfter works out the group's instances from what each of lists, by
 * id, says of the others. With nobody known yet, everyone online has to list
 * all the others. From then on the known ones decide: one that another known
 * one does not list is out, and a new one comes in once all of them list it
 * and it lists them. null while it is not settled.
 */
export function approvedAfter(known: string[] | null, online: string[], lists: Map<string, Set<string>>): string[] | null {
  if (!known) {
    if (online.length === 0 || !online.every((id) => lists.has(id) && listsAll(lists, id, online))) return null;
    known = online;
  }
  const saying = (ids: string[]) => ids.filter((id) => lists.has(id));
  const kept = known.filter((id) => saying(known).every((o) => o === id || lists.get(o)?.has(id)));
  const voices = saying(kept);
  if (voices.length === 0) return kept;
  const joined = [...lists.get(voices[0])!].filter(
    (id) => !kept.includes(id) && voices.every((o) => lists.get(o)?.has(id)) && (!lists.has(id) || listsAll(lists, id, kept)),
  );
  return [...kept, ...joined];
}

/** contradicted is whether an instance that answered leaves out another one that is there. */
export function contradicted(online: string[], lists: Map<string, Set<string>>): boolean {
  return [...lists.keys()].some((id) => !listsAll(lists, id, online));
}
