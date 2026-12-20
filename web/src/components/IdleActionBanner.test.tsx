// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { IdleActionState } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { IdleActionBanner } from './IdleActionBanner';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

class QuietSocket {
  readyState = 0;
  send() {}
  close() {}
}

const state: IdleActionState = {
  config: { action: 'command', delaySeconds: 30, command: { program: '/scripts/backup.sh', timeoutSeconds: 60 } },
  idle: true,
  armed: false,
  lastRun: {
    action: 'command',
    at: '2026-12-09T10:00:00Z',
    ok: false,
    problem: 'timeout',
    program: '/scripts/backup.sh',
  },
};

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('WebSocket', QuietSocket);
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) =>
      url === '/api/idle-action'
        ? new Response(JSON.stringify(state), { headers: { 'Content-Type': 'application/json' } })
        : new Response('', { status: 404 }),
    ),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

it('names the configured limit when a program run timed out', async () => {
  await act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <ToastProvider>
            <IdleActionBanner />
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
  await vi.waitFor(() => expect(host.textContent).toContain('still running after 60 seconds'));
});
