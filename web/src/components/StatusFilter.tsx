// What the ▾ in a list's Status head opens: the quick filters, each with how
// many rows it matches. Two on at once show both kinds, since the states
// exclude each other (matchesQuickFilters). The panel is narrow, so the
// filters wrap onto as many lines as they need and every name shows whole,
// rather than sharing one line and cutting each name to its first letters.
import { useT } from '../lib/i18n';
import { IconClose } from '../lib/icons';
import type { QuickFilter, QuickFilterId } from './ListToolbar';
import { IconBadge, segBase, segOff, segOn } from './ui';

export function StatusFilter({
  filters,
  active,
  onToggle,
  onClear,
}: {
  filters: { f: QuickFilter; n: number }[];
  active: ReadonlySet<QuickFilterId>;
  onToggle: (id: QuickFilterId) => void;
  onClear: () => void;
}) {
  const { t } = useT();
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <span className="text-subline text-stone-textMuted">{t('filter.label')}</span>
        <span className="flex-1" />
        <IconBadge
          labelled
          icon={<IconClose width={16} height={16} />}
          title={t('filter.clear')}
          aria-label={t('filter.clear')}
          disabled={active.size === 0}
          onClick={onClear}
        />
      </div>
      <div role="group" aria-label={t('filter.label')} className="flex flex-wrap gap-1.5">
        {filters.map(({ f, n }) => {
          const on = active.has(f.id);
          return (
            <button
              key={f.id}
              type="button"
              aria-pressed={on}
              onClick={() => onToggle(f.id)}
              className={`${segBase} ${on ? `glim-active ${segOn}` : segOff} flex items-center gap-1.5 px-2.5 py-1
                text-xs`}
            >
              <span className="whitespace-nowrap">{t(f.label)}</span>
              <span
                className="glim-num rounded-[var(--radius-pill)] px-1 text-meta font-semibold leading-none
                  text-stone-textMuted [.glim-active_&]:bg-black/15 [.glim-active_&]:text-current"
              >
                {n}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
