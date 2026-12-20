// The row the cards of the Pairing tab lay a setting out with, its control at
// the end.
import type { ReactNode } from 'react';
import { InfoBubble } from '../../../components/ui';

/**
 * SetRow is one setting on a line: what it is at the start, with its
 * explanation behind an (i), and the control at the end. A hairline parts two
 * rows under each other; the first row of a card has none above it, whatever
 * stands before it.
 */
export function SetRow({
  label,
  hint,
  htmlFor,
  sub,
  children,
}: {
  label: string;
  hint?: string;
  /** The id of the field the label names. */
  htmlFor?: string;
  /** A second line under the label, such as a count. */
  sub?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      data-set-row
      className="flex flex-wrap items-center gap-x-4 gap-y-2 border-stone-border py-0.5
        [[data-set-row]+&]:mt-2.5 [[data-set-row]+&]:border-t [[data-set-row]+&]:pt-3"
    >
      <div className="min-w-0 flex-[1_1_12.5rem]">
        {/* data-glim-label is where the settings search scrolls to. */}
        <span data-glim-label={label} className="inline-flex items-center gap-1.5 text-sm text-stone-text">
          <label htmlFor={htmlFor}>{label}</label>
          {hint && <InfoBubble tip={hint} />}
        </span>
        {sub && <div className="mt-0.5 text-subline text-stone-textMuted">{sub}</div>}
      </div>
      <div className="flex min-w-0 max-w-full flex-wrap items-center justify-end gap-2">{children}</div>
    </div>
  );
}
