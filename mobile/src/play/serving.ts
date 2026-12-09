import { KnightWatch } from '../../modules/watch';

// One service keeps the app in front of Android's freezer for a player and a
// copy to the phone alike, so it stops only once the last of them is done, and
// its notification names the latest one still going.
const holders: { title: string; text: string }[] = [];

/**
 * keepAwake starts the service, or retitles it, for one reader of a file and
 * returns what ends that reader's hold. Calling it again changes nothing.
 */
export function keepAwake(title: string, text: string): () => void {
  const hold = { title, text };
  holders.push(hold);
  KnightWatch?.serve(title, text);
  return () => {
    const at = holders.indexOf(hold);
    if (at < 0) return;
    holders.splice(at, 1);
    const left = holders.at(-1);
    if (!left) KnightWatch?.endServe();
    else if (at === holders.length) KnightWatch?.serve(left.title, left.text);
  };
}
