import { Fragment, useState, type ReactNode } from 'react';
import { resolveConflict, type ConflictAnswer, type FileConflict, type Task } from '../../lib/api';
import { fmtBytes, fmtDateFull } from '../../lib/format';
import { useT } from '../../lib/i18n';
import { IconCheck, IconKeepBoth } from '../../lib/icons';
import { message } from '../../lib/intake';
import { useToast } from '../../lib/toast';
import { Button, Card, LabelBadge } from '../ui';

type Side = 'existing' | 'incoming';

const SIDES: readonly Side[] = ['existing', 'incoming'];

/**
 * newerSide is the side with the later date. The incoming file has none of its
 * own before it is fetched, so the moment its link was added stands for it.
 */
export function newerSide(task: Task, c: FileConflict): Side {
  return Date.parse(c.modified) > Date.parse(task.createdAt) ? 'existing' : 'incoming';
}

const hostOf = (task: Task): string => {
  if (task.host) return task.host;
  try {
    return new URL(task.url).hostname;
  } catch {
    return '';
  }
};

const folderOf = (path: string): string => path.slice(0, Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1) || path;

/**
 * ConflictCard is the question a download asks when a file of its name is
 * already in its folder: the two versions side by side, each with a button that
 * keeps it, the newer one lit and what differs between them marked. Keeping
 * both stands under the two.
 */
export function ConflictCard({ task, conflict: c, base, hue }: { task: Task; conflict: FileConflict; base: string; hue?: number }) {
  const { t } = useT();
  const { toast } = useToast();
  const [busy, setBusy] = useState(false);
  const newer = newerSide(task, c);
  const sizesDiffer = task.size > 0 && task.size !== c.size;

  const decide = async (keep: ConflictAnswer) => {
    setBusy(true);
    try {
      await resolveConflict(task.id, keep, base);
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setBusy(false);
    }
  };

  const sides: Record<Side, { label: string; place: string; size: string; dateLabel: string; date: string; tip: string; keep: ConflictAnswer }> = {
    existing: {
      label: t('conflict.existing'),
      place: folderOf(c.path),
      size: fmtBytes(c.size),
      dateLabel: t('conflict.changed'),
      date: fmtDateFull(c.modified),
      tip: t('conflict.keepExisting'),
      keep: 'existing',
    },
    incoming: {
      label: t('conflict.incoming'),
      place: hostOf(task),
      size: task.size > 0 ? fmtBytes(task.size) : t('conflict.unknown'),
      dateLabel: t('conflict.added'),
      date: fmtDateFull(task.createdAt),
      tip: t('conflict.keepNew'),
      keep: 'new',
    },
  };

  return (
    <Card hue={hue} className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span
            dir="ltr"
            className="min-w-0 basis-full text-start font-mono text-section font-semibold text-stone-text [overflow-wrap:anywhere] sm:basis-0 sm:flex-1"
          >
            {task.name}
          </span>
          {task.package && (
            <span className="shrink-0 text-subline text-stone-textMuted">{t('conflict.package', { name: task.package })}</span>
          )}
        </div>
        <p className="text-body text-stone-textSub">{t('conflict.why')}</p>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        {SIDES.map((side) => {
          const s = sides[side];
          const lit = newer === side;
          return (
            <div
              key={side}
              data-side={side}
              className={`flex flex-col justify-between gap-4 rounded-[var(--radius-card)] p-4 ${
                lit ? 'bg-accentSoft shadow-[inset_0_0_0_1px_var(--color-accent)]' : 'bg-stone-surface2'
              }`}
            >
              <SideHolds
                label={s.label}
                place={s.place}
                newer={lit}
                rows={[
                  { label: t('conflict.size'), value: s.size, marked: sizesDiffer },
                  // The two dates are different moments, so they always differ.
                  { label: s.dateLabel, value: s.date, marked: true },
                ]}
              />
              <Button
                kind={lit ? 'primary' : 'secondary'}
                icon={<IconCheck />}
                title={s.tip}
                disabled={busy}
                className="w-full"
                onClick={() => void decide(s.keep)}
              >
                {t('conflict.keepThis')}
              </Button>
            </div>
          );
        })}
      </div>

      <div className="flex flex-col items-center gap-2">
        <Button kind="secondary" icon={<IconKeepBoth />} disabled={busy} onClick={() => void decide('both')}>
          {t('settings.archives.collision.rename')}
        </Button>
        {c.bothName && (
          <span className="text-center text-subline text-stone-textMuted [overflow-wrap:anywhere]">
            {t('conflict.bothHint', { name: c.bothName })}
          </span>
        )}
      </div>
    </Card>
  );
}

/** What one side's version is: where it is, and how big and how old the file is. */
function SideHolds({
  label,
  place,
  newer,
  rows,
}: {
  label: string;
  place: string;
  newer: boolean;
  /** marked says the other side has another value, so the eye finds the difference first. */
  rows: { label: string; value: string; marked: boolean }[];
}) {
  const { t } = useT();
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div className="flex flex-col gap-0.5">
        <span className="glim-eyebrow">{label}</span>
        <div className="flex flex-wrap items-center gap-2">
          {place && (
            <span dir="ltr" className="text-start font-mono text-body font-semibold text-stone-text [overflow-wrap:anywhere]">
              {place}
            </span>
          )}
          {newer && <LabelBadge label={t('conflict.newer')} tone="ok" />}
        </div>
      </div>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-0.5 text-subline">
        {rows.map((r) => (
          <Fragment key={r.label}>
            <dt className="text-stone-textSub">{r.label}</dt>
            <dd className="text-stone-text">
              <Differs marked={r.marked}>{r.value}</Differs>
            </dd>
          </Fragment>
        ))}
      </dl>
    </div>
  );
}

function Differs({ marked, children }: { marked: boolean; children: ReactNode }) {
  if (!marked) return children;
  return (
    <mark className="rounded-[4px] bg-[color-mix(in_srgb,var(--color-accent)_24%,transparent)] px-1.5 font-semibold text-stone-text">
      {children}
    </mark>
  );
}
