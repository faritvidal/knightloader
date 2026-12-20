import { afterEach, describe, expect, it, vi } from 'vitest';

import type { Task } from '../api';
import { collectorCommands } from './collector';
import type { CommandContext } from './types';

const checkAll = collectorCommands.find((c) => c.id === 'collector.checkAll')!;

function context(): CommandContext {
  return {
    instance: '',
    base: '/api',
    tasks: [{ id: 'a', status: 'collected' } as Task],
    t: (key: string, vars?: Record<string, string | number>) => (vars ? `${key} ${JSON.stringify(vars)}` : key),
    toast: vi.fn(),
  } as unknown as CommandContext;
}

afterEach(() => vi.unstubAllGlobals());

describe('checking every staged link', () => {
  it('says the check started once the server took it', async () => {
    vi.stubGlobal('fetch', async () => new Response(null, { status: 204 }));
    const ctx = context();
    await checkAll.run(ctx);
    expect(ctx.toast).toHaveBeenCalledWith('task.recheck', 'info');
  });

  it('says so when the server refuses the check', async () => {
    vi.stubGlobal('fetch', async () => new Response('this token may not control downloads', { status: 403 }));
    const ctx = context();
    await checkAll.run(ctx);
    expect(ctx.toast).toHaveBeenCalledWith('list.failed {"error":"this token may not control downloads"}', 'fail');
    expect(ctx.toast).not.toHaveBeenCalledWith('task.recheck', 'info');
  });
});
