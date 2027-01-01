// Reads the QR code the web UI shows beside the phrase, or the text its Copy
// button gives, as relay.PairingCode writes them: the twelve words, and on a
// second line the relay the instance dials when that is not the project relay.
// A code without that line pairs on DEFAULT_RELAY_URL, the same as typed words.
// Right after the words it may name the instance that shows it, by its relay id
// with each byte in three digits. Digits alone, since splitPhrase drops them
// and an app that does not know the id still reads the twelve words.
//
// Imports nothing at run time, so check-pairing-code.mjs can run it in node.

export type PairingCode =
  | {
      words: string;
      relay?: string;
      /** The id of the instance that shows the code. */
      instance?: string;
    }
  | {
      words: string;
      /** A relay the code names that this app will not dial. */
      refused: string;
    };

const NAMED_RELAY = /\s(\S+:\/\/\S*)\s*$/;
const NAMED_INSTANCE = /\s(\d{60})\s*$/;

export function readPairingCode(text: string): PairingCode {
  const m = text.match(NAMED_RELAY);
  const before = m ? text.slice(0, m.index) : text;
  const digits = before.match(NAMED_INSTANCE);
  const words = (digits ? before.slice(0, digits.index) : before).trim();
  const instance = digits ? instanceOf(digits[1]) : null;
  const named = instance ? { instance } : {};
  if (!m) return { words, ...named };
  const relay = secureRelay(m[1]);
  return relay ? { words, ...named, relay } : { words, refused: m[1] };
}

function instanceOf(digits: string): string | null {
  const bytes = digits.match(/\d{3}/g)!.map(Number);
  return bytes.every((b) => b < 256) ? bytes.map((b) => b.toString(16).padStart(2, '0')).join('') : null;
}

// wss only. The app permits no cleartext traffic, and an address that arrives
// in a QR code is one nobody on the phone typed or looked at.
function secureRelay(address: string): string | null {
  const m = address.match(/^wss:\/\/([^/?#@]+)(\/[^?#]*)?$/i);
  return m ? `wss://${m[1]}${m[2] ?? ''}` : null;
}
