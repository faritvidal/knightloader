import { useRef, useState } from 'react';
import { Button, Modal } from './ui';
import { addLinksWithOptions, apiBase } from '../lib/api';
import { linkNames } from '../lib/clipboardWatch';
import { useT } from '../lib/i18n';
import { IconAdd, IconClose } from '../lib/icons';
import { message, SETTLE_MS, stagedReport } from '../lib/intake';
import { useToast } from '../lib/toast';

/** HeldLinks asks about the links the clipboard watch does not add by itself. */
export function HeldLinks({ links, target, onClose }: { links: string[]; target: string; onClose: () => void }) {
  const { t } = useT();
  const { toast } = useToast();
  const [busy, setBusy] = useState(false);
  const openedAt = useRef(performance.now());

  async function add() {
    if (performance.now() - openedAt.current < SETTLE_MS) return;
    setBusy(true);
    try {
      const { tasks, opening } = await addLinksWithOptions(links.join('\n'), { package: '' }, apiBase(target));
      const { text, tone } = stagedReport(t, tasks, links.length, opening.length);
      toast(text, tone);
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    }
    setBusy(false);
    onClose();
  }

  return (
    <Modal
      art="gather"
      title={links.length === 1 ? t('intake.heldTitleOne') : t('intake.heldTitle')}
      hint={t('intake.heldHint')}
      sub={linkNames(links)}
      onClose={onClose}
      footer={
        <>
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} disabled={busy} onClick={onClose} />
          <Button icon={<IconAdd />} disabled={busy} onClick={() => void add()}>
            {t('intake.heldAdd')}
          </Button>
        </>
      }
    />
  );
}
