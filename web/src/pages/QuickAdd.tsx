import { useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { addLinksWithOptions, remove, type Task } from '../lib/api';
import { useT } from '../lib/i18n';
import { stagedReport } from '../lib/intake';
import { Button, Card, Field, TextArea } from '../components/ui';
import { IconAdd, IconClose, IconCollector, IconDownload, IconUndo } from '../lib/icons';

/**
 * QuickAdd is the page the bookmarklet and a PWA share open
 * (lib/browserTools.ts). It sits outside <Layout> because the bookmarklet opens
 * it in a small window. AuthGate never navigates, so the query string survives
 * signing in.
 *
 * What arrives in the query string is only filled in, never sent on its own:
 * any website can open this address in a signed-in browser, so the Add press
 * is what tells a share from a drive-by.
 */

// `staged` leaves out what the link filter or the download history held back,
// which `held` puts in words, since this window never shows the held area.
type Phase =
  | { kind: 'form' }
  | { kind: 'busy' }
  | { kind: 'done'; staged: Task[]; held: string | null }
  | { kind: 'error'; message: string }
  | { kind: 'undone' };

/** SETTLE_MS is how long the page is in front before Add answers. A site that
 *  opens it under a double-click would otherwise get the second click. */
const SETTLE_MS = 600;

export function QuickAdd() {
  const { t } = useT();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const url = params.get('url') ?? '';
  const text = params.get('text') ?? '';
  const title = params.get('title') ?? '';
  // The peer the link is for, empty for this instance. It reaches peers the
  // browser cannot open, such as a desktop build or a relay-only instance,
  // through this one's federation (routes_federation.go).
  const to = params.get('to') ?? '';
  const apiBase = to ? `/api/instances/${encodeURIComponent(to)}` : '/api';
  // A share can carry a url and text; linkscan extracts the links from both.
  // A blank line keeps its hard-wrap rejoin (continuesURL) from gluing the url
  // to a following line that starts lowercase.
  const shared = [url, text].filter(Boolean).join('\n\n');

  const [phase, setPhase] = useState<Phase>({ kind: 'form' });
  const [manual, setManual] = useState(shared);
  const inFrontSince = useRef(performance.now());
  useEffect(() => {
    const came = () => {
      inFrontSince.current = performance.now();
    };
    window.addEventListener('focus', came);
    return () => window.removeEventListener('focus', came);
  }, []);
  const isPopup = typeof window !== 'undefined' && !!window.opener;

  async function stage(blob: string) {
    setPhase({ kind: 'busy' });
    try {
      const { tasks: created, opening } = await addLinksWithOptions(blob, { package: title || undefined }, apiBase);
      if (!created.length) {
        setPhase(
          opening.length
            ? { kind: 'done', staged: [], held: t('collector.opening', { n: opening.length }) }
            : { kind: 'error', message: t('quickadd.none') },
        );
        return;
      }
      const staged = created.filter((x) => !x.skipped);
      setPhase({ kind: 'done', staged, held: staged.length < created.length ? stagedReport(t, created).text : null });
    } catch (e) {
      setPhase({ kind: 'error', message: t('quickadd.failed', { error: String(e).replace(/^Error:\s*/, '') }) });
    }
  }

  async function undo(created: Task[]) {
    // `remove` resolves on a 502 too, and with `?to=` the peer may have gone
    // offline, so every result is checked.
    try {
      const results = await Promise.all(created.map((t) => remove(t.id, apiBase)));
      const failed = results.filter((r) => !r.ok);
      if (failed.length > 0) {
        setPhase({ kind: 'error', message: t('quickadd.undoFailed', { error: String(failed[0].status) }) });
        return;
      }
      setPhase({ kind: 'undone' });
    } catch (e) {
      setPhase({ kind: 'error', message: t('quickadd.undoFailed', { error: String(e).replace(/^Error:\s*/, '') }) });
    }
  }

  return (
    <div className="flex min-h-[calc(100dvh-var(--window-bar))] items-center justify-center bg-stone-ground p-6">
      <div className="flex w-full max-w-sm flex-col gap-4">
        <div className="flex items-center gap-2">
          <IconDownload width={20} height={20} className="text-accentGlyph" />
          <span className="text-title font-semibold text-stone-text">{t('quickadd.title')}</span>
        </div>

        {/* A link bound for another machine always names it. */}
        {to !== '' && <p className="-mt-2 text-xs text-stone-textMuted">{t('quickadd.toPeer', { name: to })}</p>}

        <Card className="flex flex-col gap-4">
          {phase.kind === 'form' && (
            <>
              <Field label={t('quickadd.manualLabel')} hint={t(shared ? 'quickadd.sharedHint' : 'quickadd.manualHint')}>
                <TextArea
                  rows={4}
                  autoFocus={!shared}
                  value={manual}
                  placeholder={t('quickadd.manualPlaceholder')}
                  onChange={(e) => setManual(e.target.value)}
                />
              </Field>
              {/* Focused for a share, so Enter adds what came in. */}
              <Button
                icon={<IconAdd />}
                autoFocus={!!shared}
                disabled={manual.trim() === ''}
                onKeyDown={(e) => {
                  // An Enter still held from the page before is not an answer.
                  if (e.repeat) e.preventDefault();
                }}
                onClick={() => {
                  if (performance.now() - inFrontSince.current >= SETTLE_MS) void stage(manual);
                }}
              >
                {t('quickadd.add')}
              </Button>
            </>
          )}

          {phase.kind === 'busy' && <p className="text-sm text-stone-textSub">{t('quickadd.adding')}</p>}

          {phase.kind === 'done' && (
            <>
              {phase.held !== null ? (
                <p className={`text-sm ${phase.staged.length > 0 ? 'text-statusOk' : 'text-stone-textSub'}`}>
                  {phase.held}
                </p>
              ) : (
                <p className="text-sm text-statusOk">
                  {phase.staged.length === 1
                    ? phase.staged[0].name
                      ? t('quickadd.stagedNamed', { name: phase.staged[0].name })
                      : t('quickadd.staged')
                    : t('quickadd.stagedCount', { n: phase.staged.length })}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-3">
                {phase.staged.length > 0 && (
                  <Button
                    kind="secondary"
                    icon={<IconUndo />}
                    className="px-2.5 text-xs"
                    onClick={() => void undo(phase.staged)}
                  >
                    {t('quickadd.undo')}
                  </Button>
                )}
                {isPopup ? (
                  <Button
                    kind="secondary"
                    icon={<IconClose />}
                    className="px-2.5 text-xs"
                    onClick={() => window.close()}
                  >
                    {t('quickadd.close')}
                  </Button>
                ) : (
                  <Button
                    kind="secondary"
                    icon={<IconCollector />}
                    className="px-2.5 text-xs"
                    onClick={() => navigate('/collector')}
                  >
                    {t('quickadd.openCollector')}
                  </Button>
                )}
              </div>
            </>
          )}

          {phase.kind === 'undone' && <p className="text-sm text-stone-textSub">{t('quickadd.undone')}</p>}

          {phase.kind === 'error' && (
            <>
              <p className="text-sm text-statusFail">{phase.message}</p>
              <Button kind="secondary" icon={<IconAdd />} onClick={() => setPhase({ kind: 'form' })}>
                {t('quickadd.add')}
              </Button>
            </>
          )}
        </Card>
      </div>
    </div>
  );
}
