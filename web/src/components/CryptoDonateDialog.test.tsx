// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { CRYPTO_COINS } from '../lib/donate';
import { I18nProvider } from '../lib/i18n';
import { CryptoDonateDialog } from './CryptoDonateDialog';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it('leads with the coin whose address it shows, and with no words beside it', async () => {
  await act(async () =>
    root.render(
      <I18nProvider>
        <CryptoDonateDialog onClose={() => {}} />
      </I18nProvider>,
    ),
  );
  const head = document.querySelector('.kl-window-lead')!;
  expect(head.textContent).toBe('Donate with crypto');
  expect(head.querySelector('.kl-window-head--in-logo')).not.toBeNull();

  const colour = () => document.querySelector<HTMLElement>('.kl-window-logo')!.style.getPropertyValue('--tile');
  expect(colour()).toBe(CRYPTO_COINS[0]!.tile.color);

  const next = CRYPTO_COINS[1]!;
  await act(async () => document.querySelector<HTMLButtonElement>(`[aria-label="${next.symbol}, ${next.name}"]`)!.click());
  expect(colour()).toBe(next.tile.color);
});
