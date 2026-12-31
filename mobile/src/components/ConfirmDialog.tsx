import type { ReactNode } from 'react';
import type { WindowKind } from '../pictures/windowDrawings';
import { GlimButton } from './glim';
import { Cross } from './IconBadge';
import { Sheet } from './Sheet';

/**
 * GlimStone's ConfirmDialog, drawn on the phone as a sheet from the foot of the
 * screen: the title, the question, and the answers in its foot with the way out
 * first. It is for a question the app asks by itself, such as after an import
 * or a removed group; a button whose press removes something asks on its
 * second press instead.
 */
export function ConfirmDialog({
  visible,
  art,
  title,
  message,
  cancelLabel,
  confirmLabel,
  confirmIcon,
  onCancel,
  onConfirm,
}: {
  visible: boolean;
  art?: WindowKind;
  title: string;
  message: string;
  cancelLabel: string;
  confirmLabel: string;
  /** The glyph of the act being confirmed, which no fixed key can name. */
  confirmIcon: (ink: string) => ReactNode;
  onCancel: () => void;
  /** A promise keeps the asked button busy until it is settled. */
  onConfirm: () => unknown;
}) {
  return (
    <Sheet
      visible={visible}
      art={art}
      title={title}
      sub={message}
      onClose={onCancel}
      foot={
        <>
          <GlimButton tone="quiet" label={cancelLabel} icon={(ink) => <Cross color={ink} />} onPress={onCancel} />
          <GlimButton label={confirmLabel} icon={confirmIcon} onPress={onConfirm} />
        </>
      }
    />
  );
}
