// The link collector's indexer search: the categories it offers, and the
// sentences for an indexer that failed a search or an add, built from the
// codes internal/newznab sends rather than from its English.
import { ApiError, type IndexerFailure } from './api';
import type { TranslationKey } from './i18n';
import { containerRefusal } from './intake';

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

/** A category the search offers and the query arguments it stands for. */
export interface IndexerCategory {
  id: 'all' | 'tv' | 'movies' | 'audio' | 'books';
  label: TranslationKey;
  params: Record<string, string>;
}

// TV and movies use the Newznab search functions for them; the rest are the
// standard category numbers, which every indexer shares.
export const INDEXER_CATEGORIES: IndexerCategory[] = [
  { id: 'all', label: 'indexerSearch.cat.all', params: {} },
  { id: 'tv', label: 'indexerSearch.cat.tv', params: { mode: 'tv' } },
  { id: 'movies', label: 'indexerSearch.cat.movies', params: { mode: 'movie' } },
  { id: 'audio', label: 'indexerSearch.cat.audio', params: { cat: '3000' } },
  { id: 'books', label: 'indexerSearch.cat.books', params: { cat: '7000' } },
];

const FAILURES: Record<string, TranslationKey> = {
  unreachable: 'indexerSearch.fail.unreachable',
  timeout: 'indexerSearch.fail.timeout',
  refused: 'indexerSearch.fail.refused',
  status: 'indexerSearch.fail.status',
  notNewznab: 'indexerSearch.fail.notNewznab',
  notNzb: 'indexerSearch.fail.notNzb',
};

/** failureText says why one indexer could not be asked. */
export function failureText(t: Translate, f: IndexerFailure): string {
  return t(FAILURES[f.code] ?? 'indexerSearch.fail.unreachable', { indexer: f.indexer, detail: f.detail ?? '' });
}

/** addRefusal is why a result was not added, as the reason in container.failed. */
export function addRefusal(t: Translate, e: unknown): string {
  if (e instanceof ApiError && e.code === 'resultGone') return t('indexerSearch.gone');
  if (e instanceof ApiError && e.code?.startsWith('indexer.')) {
    return failureText(t, {
      indexer: String(e.params?.indexer ?? ''),
      code: e.code.slice('indexer.'.length),
      detail: String(e.params?.detail ?? ''),
    });
  }
  return containerRefusal(t, e);
}
