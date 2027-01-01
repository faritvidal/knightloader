// Which addresses belong to this phone or to a home network, as
// extension/src/capture.js tells them for the browser. Kept free of imports so
// the checks run it.

/** hostOf is the host of an address, '' where it does not read. */
export function hostOf(url: string): string {
  // Whatever stands before the last @ is the login.
  const authority = /^[a-z][a-z0-9+.-]*:\/\/([^/\\?#]*)/i.exec(url)?.[1] ?? '';
  return /^(\[[^\]]+\]|[^:]+)/.exec(authority.slice(authority.lastIndexOf('@') + 1))?.[1].toLowerCase() ?? '';
}

/** privateIPv4 says whether host is an IPv4 address of a private network. */
export function privateIPv4(host: string): boolean {
  const m = /^(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/.exec(host);
  if (!m) return false;
  const [a, b] = [Number(m[1]), Number(m[2])];
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168);
}

/**
 * localHost says whether host is this device or the local network: loopback,
 * private and link-local addresses, a name without a dot, and the suffixes
 * home networks use. A number written any other way than as four decimals
 * counts too, since programs disagree on the address it stands for.
 */
export function localHost(host: string): boolean {
  // Browsers and Go both read wide digits and the ideographic full stop as the
  // plain ones.
  const h = host.normalize('NFKC').replace(/\u3002/g, '.').replace(/^\[|\]$/g, '').replace(/\.$/, '').toLowerCase();
  if (h.includes(':')) return /^::/.test(h) || /^f[cd]/.test(h) || /^fe[89ab]/.test(h);
  if (!h.includes('.') || /[\x00-\x20%]/.test(h)) return true;
  if (/\.(local|lan|home|internal|localhost|home\.arpa)$/.test(h)) return true;
  if (!/(^|\.)(\d+|0x[0-9a-f]*)$/.test(h)) return false;
  const v4 = /^(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/.exec(h);
  if (!v4 || privateIPv4(h)) return true;
  const [a, b] = [Number(v4[1]), Number(v4[2])];
  return a === 0 || a === 127 || (a === 169 && b === 254) || (a === 100 && b >= 64 && b <= 127);
}

/** atHome says whether the page at origin is in the home network, which one that names no host is not. */
export function atHome(origin: string): boolean {
  const host = hostOf(origin);
  return !!host && localHost(host);
}
