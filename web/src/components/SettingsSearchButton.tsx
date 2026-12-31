import type { CSSProperties } from 'react';
import { hueVars } from '../lib/appearance';
import { useT } from '../lib/i18n';
import { IconSearch } from '../lib/icons';
import { requestSearchFocus, useOpenSearch } from '../pages/settings/jump';
import { useTooltip } from './ui';

/**
 * SettingsSearchButton opens the settings search from the rail's Settings row
 * and puts it away again. It lies over the end of the row as the link's
 * sibling, since a link may not hold a button. The row is filled with the
 * accent there, so the glyph and its ground take the accent's contrast, and
 * `hue` is the row's own.
 */
export function SettingsSearchButton({ hue }: { hue: number }) {
  const { t } = useT();
  const close = useOpenSearch();
  const tip = useTooltip<HTMLButtonElement>(t('search.toggle'));
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipProps } = tip.triggerProps;
  return (
    <>
      <button
        type="button"
        {...tipProps}
        aria-label={t('settings.search.command')}
        aria-expanded={close !== null}
        onClick={close ?? requestSearchFocus}
        style={{ ...hueVars(hue), '--focus-ring': 'var(--accent-contrast)' } as CSSProperties}
        className="glim-hue absolute end-2 top-1/2 flex h-7 w-7 -translate-y-1/2 items-center justify-center
          rounded-[var(--radius-control)] text-accentContrast transition-colors
          hover:bg-[color-mix(in_srgb,var(--accent-contrast)_16%,transparent)]
          aria-expanded:bg-[color-mix(in_srgb,var(--accent-contrast)_16%,transparent)]"
      >
        <IconSearch width={16} height={16} />
      </button>
      {tip.node}
    </>
  );
}
