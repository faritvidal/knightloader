import { useState } from 'react';
import { FREE_AMOUNT, watchFreeAmount } from '@glimstone/core';

import { Button, Modal } from './ui';
import { PayPalLogo } from './donateMarks';
import { Tabs } from './Tabs';
import { IconClose } from '../lib/icons';
import { PAYPAL, PAYPAL_AMOUNTS } from '../lib/donate';
import { parseAmount, type GiveFrequency } from '../lib/paypal';
import { usePaypalButtons } from '../lib/usePaypalButtons';
import { useT } from '../lib/i18n';
import { SettingRow } from '../pages/settings/controls';

const DEFAULT_AMOUNT = '25';

/**
 * PaypalDialog asks how often and how much in the app's own controls, then
 * shows PayPal's two buttons: the PayPal one opens PayPal's login popup, and
 * the card one opens a card form inside this window for somebody without a
 * PayPal account. PayPal draws its buttons itself and allows no more than a
 * colour, a radius and a height, so the window keeps them apart from the
 * controls above them.
 */
export function PaypalDialog({ onClose }: { onClose: () => void }) {
  const { t } = useT();
  const [frequency, setFrequency] = useState<GiveFrequency>('once');
  // Null while the free amount is picked.
  const [preset, setPreset] = useState<string | null>(DEFAULT_AMOUNT);
  const [typed, setTyped] = useState('');
  const [status, setStatus] = useState<'idle' | 'done' | 'failed'>('idle');

  const buttons = usePaypalButtons({
    config: PAYPAL,
    frequency,
    amount: preset ?? parseAmount(typed),
    description: 'KnightLoader',
    onDone: () => setStatus('done'),
    onError: () => setStatus('failed'),
  });

  const frequencyLabel = t('settings.about.paypalFrequency');
  const amountLabel = t('settings.about.paypalAmount');
  const otherLabel = t('settings.about.paypalOtherAmount');
  return (
    <Modal
      logo={{
        id: 'paypal',
        name: 'PayPal',
        mark: <PayPalLogo />,
        wordmark: true,
        paint: { tile: '#ffffff', ink: '#002991' },
      }}
      title="PayPal"
      titleInLogo
      height="capped"
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <Button
          kind="primary"
          labelled
          icon={<IconClose width={16} height={16} />}
          title={t('common.close')}
          onClick={onClose}
        />
      }
    >
      <SettingRow label={frequencyLabel}>
        <Tabs
          variant="well"
          size="sm"
          label={frequencyLabel}
          active={frequency}
          onSelect={(id) => {
            setFrequency(id as GiveFrequency);
            setStatus('idle');
          }}
          items={[
            { id: 'once', label: t('settings.about.paypalOnce') },
            { id: 'month', label: t('settings.about.paypalMonthly') },
            { id: 'year', label: t('settings.about.paypalYearly') },
          ]}
        />
      </SettingRow>

      <SettingRow fit label={amountLabel}>
        <div className="glim-give-amounts min-w-0">
          <Tabs
            variant="well"
            size="sm"
            label={amountLabel}
            active={preset ?? FREE_AMOUNT}
            onSelect={(id) => setPreset(id === FREE_AMOUNT ? null : id)}
            items={[
              ...PAYPAL_AMOUNTS.map((a) => ({ id: a, label: `${a} €` })),
              { id: FREE_AMOUNT, label: otherLabel },
            ]}
          />
          {preset === null && (
            <label ref={watchFreeAmount} className="glim-give-free">
              <span className="glim-give-free-value" data-typed={typed || '0'}>
                <input
                  type="text"
                  className="glim-focus-drawn"
                  inputMode="decimal"
                  value={typed}
                  placeholder="0"
                  aria-label={otherLabel}
                  aria-invalid={typed !== '' && !parseAmount(typed)}
                  onChange={(e) => setTyped(e.target.value)}
                />
              </span>
              <span aria-hidden>€</span>
            </label>
          )}
        </div>
      </SettingRow>

      {/* PayPal's frames are drawn light, and inside a dark color-scheme the
          browser paints them an opaque white strip, so their box declares the
          light scheme. The margin adds to the window's gap to set PayPal's
          controls apart from the app's. */}
      <div className="mt-2">
        <div ref={buttons.container} className="[color-scheme:light]" />
        {!buttons.ready && status !== 'failed' && (
          <p className="py-2 text-center text-xs text-stone-textMuted">{t('settings.about.paypalLoading')}</p>
        )}
      </div>

      {status === 'done' && <p className="text-sm text-statusOk">{t('settings.about.paypalThanks')}</p>}
      {status === 'failed' && <p className="text-sm text-statusFail">{t('settings.about.paypalFailed')}</p>}
    </Modal>
  );
}
