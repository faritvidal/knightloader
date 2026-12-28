import { useEffect, useState } from 'react';
import { fetchHosts, type HostNames } from './api';
import { signIn } from './signin/kit';

/**
 * The host names this instance opens under, null until they are read. Read
 * again when somebody comes back to the page, since they were refused in
 * another tab, and after a change of the password.
 */
export function useHosts(): [HostNames | null, (names: HostNames) => void] {
  const [names, setNames] = useState<HostNames | null>(null);
  useEffect(() => {
    let live = true;
    const read = () =>
      void fetchHosts().then(
        (next) => live && setNames(next),
        () => {},
      );
    read();
    window.addEventListener('focus', read);
    const stop = signIn.subscribe(read);
    return () => {
      live = false;
      window.removeEventListener('focus', read);
      stop();
    };
  }, []);
  return [names, setNames];
}

/** What the server has against a name, in the reader's language where it is known. */
export const HOST_REFUSALS = { hostNoName: 'hosts.noName', hostWorksAnyway: 'hosts.worksAnyway' } as const;
