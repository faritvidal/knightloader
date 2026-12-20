// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';

import type { ExtractJob } from '../lib/api';

vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  connectWS: () => () => {},
}));

const { useExtractJobs } = await import('./Archives');

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => vi.unstubAllGlobals());

it('keeps a late answer for this instance out of a peer picked meanwhile', async () => {
  const peerJob = { id: 'peer' } as ExtractJob;
  let replyLocal: (jobs: ExtractJob[]) => void = () => {};
  vi.stubGlobal('fetch', (url: string) =>
    url.startsWith('/api/instances/')
      ? Promise.resolve(Response.json([peerJob]))
      : new Promise<Response>((resolve) => (replyLocal = (jobs) => resolve(Response.json(jobs)))),
  );
  let jobs: ExtractJob[] = [];
  function Probe({ instance }: { instance: string }) {
    jobs = useExtractJobs(instance, false);
    return null;
  }
  const root = createRoot(document.createElement('div'));
  act(() => root.render(<Probe instance="" />));
  await act(async () => root.render(<Probe instance="nas" />));
  await act(async () => replyLocal([{ id: 'local' } as ExtractJob]));
  expect(jobs.map((j) => j.id)).toEqual(['peer']);
  act(() => root.unmount());
});
