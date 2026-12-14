// The link collector's search over the Newznab indexers set up under Accounts.
// A result is added by its id (internal/api/routes_indexers.go): the instance
// fetches the .nzb and queues it as an uploaded one, so its files land in the
// collector the same way.
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { addIndexerResult, searchIndexers, type IndexerSearch as Found } from '../lib/api';
import { fmtBytes, fmtDate } from '../lib/format';
import { INDEXER_CATEGORIES, addRefusal, failureText, type IndexerCategory } from '../lib/indexerSearch';
import { useT } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { message } from '../lib/intake';
import { IconAdd, IconClose, IconGlobe } from '../lib/icons';
import { Dropdown } from './Dropdown';
import { SearchBox } from './SearchBox';
import { Button, EmptyState, IconBadge, Modal } from './ui';

/** useIndexerNames is the switched-on indexers, empty until they are known. */
export function useIndexerNames(): string[] {
  const [names, setNames] = useState<string[]>([]);
  useEffect(() => {
    let alive = true;
    searchIndexers('')
      .then((r) => alive && setNames(r.indexers))
      .catch(() => {
        // A token without the add right, or an older instance: no search then.
      });
    return () => {
      alive = false;
    };
  }, []);
  return names;
}

export function IndexerSearchDialog({ pkg, hue, onClose }: { pkg: string; hue: number; onClose: () => void }) {
  const { t } = useT();
  const { toast } = useToast();
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<IndexerCategory['id']>('all');
  const [busy, setBusy] = useState(false);
  const [found, setFound] = useState<Found | null>(null);
  const [added, setAdded] = useState<ReadonlySet<string>>(new Set());
  const [adding, setAdding] = useState<string | null>(null);
  const field = useRef<HTMLInputElement>(null);

  useEffect(() => field.current?.focus(), []);

  async function search(e?: FormEvent) {
    e?.preventDefault();
    if (!query.trim()) return;
    setBusy(true);
    try {
      const cat = INDEXER_CATEGORIES.find((c) => c.id === category)!;
      setFound(await searchIndexers(query.trim(), cat.params));
    } catch (err) {
      toast(t('list.failed', { error: message(err) }), 'fail');
    } finally {
      setBusy(false);
    }
  }

  async function add(id: string, title: string) {
    setAdding(id);
    try {
      const r = await addIndexerResult(id, pkg);
      setAdded((s) => new Set(s).add(id));
      toast(r.own ? t('container.usenetOwn', { file: title }) : t('container.usenet', { file: title, service: r.service }), 'ok');
    } catch (err) {
      toast(t('container.failed', { file: title, reason: addRefusal(t, err) }), 'fail');
    } finally {
      setAdding(null);
    }
  }

  return (
    <Modal
      title={t('indexerSearch.title')}
      hue={hue}
      wide
      height="capped"
      onClose={onClose}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <form className="flex flex-wrap items-center gap-3" onSubmit={(e) => void search(e)}>
          <SearchBox className="min-w-48 flex-1" label={t('indexerSearch.query')} value={query} onChange={setQuery} inputRef={field} />
          <Dropdown
            look="field"
            width="widest"
            label={t('indexerSearch.cat.all')}
            value={category}
            options={INDEXER_CATEGORIES.map((c) => ({ value: c.id, label: t(c.label) }))}
            onChange={setCategory}
          />
          <Button type="submit" icon={<IconGlobe />} disabled={busy || !query.trim()}>
            {t('indexerSearch.search')}
          </Button>
        </form>

        {found?.failures.map((f) => (
          <p key={f.indexer} className="text-xs text-stone-textSub">
            {failureText(t, f)}
          </p>
        ))}

        {found && found.indexers.length === 0 ? (
          <EmptyState nested icon={<IconGlobe width={26} height={26} />} title={t('indexerSearch.noIndexers')} />
        ) : found && found.results.length === 0 ? (
          <EmptyState nested icon={<IconGlobe width={26} height={26} />} title={t('indexerSearch.none')} />
        ) : (
          <ul className="flex flex-col gap-1">
            {found?.results.map((r) => (
              <li key={r.id} className="flex items-center gap-3 rounded-[var(--radius-control)] bg-carbon-surface2 px-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm text-stone-text" title={r.title} dir="auto">
                    {r.title}
                  </p>
                  <p className="text-xs text-stone-textMuted">
                    {[
                      r.indexer,
                      fmtBytes(r.size),
                      fmtDate(r.published),
                      r.grabs !== undefined ? t('indexerSearch.grabs', { n: r.grabs }) : '',
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                <IconBadge
                  labelled
                  hue={hue}
                  icon={<IconAdd width={16} height={16} />}
                  title={t('indexerSearch.add')}
                  aria-label={t('indexerSearch.add')}
                  disabled={added.has(r.id) || adding !== null}
                  onClick={() => void add(r.id, r.title)}
                />
              </li>
            ))}
          </ul>
        )}
      </div>
    </Modal>
  );
}
