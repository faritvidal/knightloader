import { ApiError, request } from './client';
import { outcomeText, type Outcome } from './fileIntake';
import type { ServerConnection } from './types';
import type { TranslationKey } from '../i18n/en';

// The indexer search of the Add links screen, as the web's link collector has
// it (web/src/components/IndexerSearch.tsx). A result is added by its id, so
// the indexer's link with its API key never leaves the instance
// (internal/api/routes_indexers.go).

export interface IndexerResult {
  id: string;
  title: string;
  indexer: string;
  size: number;
  published?: string;
  grabs?: number;
}

export interface IndexerFailure {
  indexer: string;
  code: string;
  detail?: string;
}

export interface IndexerSearch {
  indexers: string[];
  results: IndexerResult[];
  failures: IndexerFailure[];
}

export type CategoryId = 'all' | 'tv' | 'movies' | 'audio' | 'books';

// TV and movies use the Newznab search functions for them; the rest are the
// standard category numbers.
export const CATEGORIES: { id: CategoryId; label: TranslationKey; params: Record<string, string> }[] = [
  { id: 'all', label: 'indexerSearch.cat.all', params: {} },
  { id: 'tv', label: 'indexerSearch.cat.tv', params: { mode: 'tv' } },
  { id: 'movies', label: 'indexerSearch.cat.movies', params: { mode: 'movie' } },
  { id: 'audio', label: 'indexerSearch.cat.audio', params: { cat: '3000' } },
  { id: 'books', label: 'indexerSearch.cat.books', params: { cat: '7000' } },
];

/** searchPath is the call for text in a category. Empty text only names the indexers. */
export function searchPath(text: string, category: CategoryId): string {
  const params = CATEGORIES.find((c) => c.id === category)?.params ?? {};
  const q = Object.entries({ q: text.trim(), ...params })
    .map(([k, v]) => `${k}=${encodeURIComponent(v)}`)
    .join('&');
  return `/usenet/search?${q}`;
}

export async function searchIndexers(conn: ServerConnection, base: string, text: string, category: CategoryId): Promise<IndexerSearch> {
  return request<IndexerSearch>(conn, base, searchPath(text, category));
}

/** addResult hands a result's .nzb to Usenet and says what became of it, as a picked .nzb does. */
export async function addResult(conn: ServerConnection, base: string, r: IndexerResult, pkg: string): Promise<Outcome> {
  try {
    const a = await request<{ service?: string; own?: boolean }>(conn, base, '/usenet/search/add', {
      method: 'POST',
      body: JSON.stringify({ id: r.id, package: pkg }),
    });
    return { file: r.title, kind: 'nzb-sent', service: a.service ?? '', own: !!a.own };
  } catch (error) {
    return { file: r.title, kind: 'failed', reason: { error } };
  }
}

type T = (key: TranslationKey, vars?: Record<string, string | number>) => string;

const FAILURES: Record<string, TranslationKey> = {
  unreachable: 'indexerSearch.fail.unreachable',
  timeout: 'indexerSearch.fail.timeout',
  refused: 'indexerSearch.fail.refused',
  status: 'indexerSearch.fail.status',
  notNewznab: 'indexerSearch.fail.notNewznab',
  notNzb: 'indexerSearch.fail.notNzb',
};

/** failureText says why one indexer could not be asked. */
export function failureText(t: T, f: IndexerFailure): string {
  return t(FAILURES[f.code] ?? 'indexerSearch.fail.unreachable', { indexer: f.indexer, detail: f.detail ?? '' });
}

/** resultLine is the line an added result shows, with the indexer's refusals in this app's words. */
export function resultLine(t: T, o: Outcome): ReturnType<typeof outcomeText> {
  if (o.kind === 'failed' && 'error' in o.reason && o.reason.error instanceof ApiError) {
    const e = o.reason.error;
    let reason = '';
    if (e.code === 'resultGone') reason = t('indexerSearch.gone');
    else if (e.code?.startsWith('indexer.')) {
      reason = failureText(t, { indexer: e.params?.indexer ?? '', code: e.code.slice('indexer.'.length), detail: e.params?.detail });
    }
    if (reason) return { text: t('addFile.failed', { file: o.file, reason }), tone: 'fail' };
  }
  return outcomeText(t, o);
}
