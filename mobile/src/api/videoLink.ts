import { atHome } from '../net/localHost';
import { request } from './client';
import type { ServerConnection, Task } from './types';
import type { Conversions, LinkChoice, LinkMenus } from './videoPick';

/**
 * What one video link offers, from a probe on the instance, or null for a
 * link the instance does not give yt-dlp, which it refuses with a 400. Any
 * other failure is thrown, so the caller can still add the link as it is.
 * `page` is the page that handed the link over through Click'n'Load, and one
 * outside the home network has the probe stay on the internet.
 */
export async function fetchLinkMenus(conn: ServerConnection, url: string, base = '/api', page?: string): Promise<LinkMenus | null> {
  // An instance from before the conversions route offers the source's own
  // formats alone.
  const conversions = request<Conversions>(conn, base, '/ytdlp/conversions').catch(() => undefined);
  let menus: LinkMenus;
  try {
    const limit = page !== undefined && !atHome(page) ? '&publicLinks=1' : '';
    menus = await request<LinkMenus>(conn, base, `/ytdlp/link?url=${encodeURIComponent(url)}${limit}`);
  } catch (e) {
    if ((e as { status?: number }).status === 400) return null;
    throw e;
  }
  return { ...menus, conversions: await conversions };
}

/** Adds one video link with the rows and qualities picked for it, and the page a Click'n'Load one came from. */
export async function addVideo(
  conn: ServerConnection,
  url: string,
  choice: LinkChoice,
  base = '/api',
  pkg?: string,
  page?: string,
): Promise<Task[]> {
  return request<Task[]>(conn, base, '/links', {
    method: 'POST',
    body: JSON.stringify({ links: url, choice, package: pkg || undefined, ...(page && { origin: 'cnl', page }) }),
  });
}
