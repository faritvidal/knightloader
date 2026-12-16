// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { VpnProvider, VpnState } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { VpnPicker } from './VpnPicker';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const provider = (id: string, name: string): VpnProvider => ({
  id,
  name,
  fields: ['privateKey'],
  portForwarding: false,
  configured: false,
  state: 'idle',
});

const VPN: VpnState = {
  active: '',
  routes: { torrents: true, hosters: false, ytdlp: false, debrid: false, usenet: false },
  providers: [provider('airvpn', 'AirVPN'), provider('custom', 'WireGuard')],
};

it('opens on the providers without a search field, its first tile focused', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <VpnPicker vpn={VPN} hue={0} onClose={() => {}} onState={() => {}} />
      </I18nProvider>,
    ),
  );
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(dialog.querySelector('input[type="search"]')).toBeNull();
  expect(document.activeElement).toBe(dialog.querySelector('.glim-provider-pick button'));
});
