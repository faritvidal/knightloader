import { afterEach, describe, expect, it, vi } from 'vitest';

import type { Task } from '../api';

const api = vi.hoisted(() => ({
  pause: vi.fn(),
  resume: vi.fn(),
  pauseTasks: vi.fn(),
  resumeTasks: vi.fn(),
}));
vi.mock('../api', async (actual) => ({
  ...(await actual<typeof import('../api')>()),
  ...api,
}));

import { downloadsCommands } from './downloads';
import type { CommandContext } from './types';

const command = (id: string) => downloadsCommands.find((c) => c.id === id)!;
const task = (id: string, status: Task['status']) => ({ id, status }) as Task;

function context(over: Partial<CommandContext>): CommandContext {
  return {
    instance: '',
    base: '/api',
    tasks: [],
    selection: [],
    visible: [],
    cleanup: { classes: ['finished'], preview: vi.fn() },
    t: (key: string, vars?: Record<string, string | number>) => (vars ? `${key} ${JSON.stringify(vars)}` : key),
    toast: vi.fn(),
    ...over,
  } as CommandContext;
}

afterEach(() => vi.clearAllMocks());

describe('clearing finished downloads', () => {
  it('is offered for this instance', () => {
    const ctx = context({ tasks: [task('a', 'done')] });
    expect(command('downloads.clearFinished').visible(ctx)).toBe(true);
    expect(command('downloads.clearFinished').enabled(ctx)).toBe(true);
  });

  it('is not offered while a peer list is shown, since clean-up only runs here', () => {
    const ctx = context({
      instance: 'nas',
      base: '/api/instances/nas',
      tasks: [task('a', 'done')],
    });
    expect(command('downloads.clearFinished').visible(ctx)).toBe(false);
    expect(command('downloads.clearFinished').enabled(ctx)).toBe(false);
  });
});

describe('pausing all downloads', () => {
  it('pauses the running and the waiting rows in one request', async () => {
    api.pauseTasks.mockResolvedValue({ changed: 3 });
    const ctx = context({
      base: '/api/instances/nas',
      tasks: [task('r', 'running'), task('q', 'queued'), task('d', 'done'), task('p', 'paused')],
    });
    await command('downloads.pauseAll').run(ctx);
    expect(api.pauseTasks).toHaveBeenCalledWith(['r', 'q'], '/api/instances/nas');
    expect(api.pause).not.toHaveBeenCalled();
  });

  it('says so when the pause is refused', async () => {
    api.pauseTasks.mockRejectedValue(new Error('gone'));
    const ctx = context({ tasks: [task('r', 'running')] });
    await command('downloads.pauseAll').run(ctx);
    expect(ctx.toast).toHaveBeenCalledWith(expect.stringContaining('list.failed'), 'fail');
  });

  it('resumes the paused rows in one request', async () => {
    api.resumeTasks.mockResolvedValue({ changed: 1 });
    const ctx = context({ tasks: [task('p', 'paused'), task('r', 'running')] });
    await command('downloads.resumeAll').run(ctx);
    expect(api.resumeTasks).toHaveBeenCalledWith(['p'], '/api');
    expect(api.resume).not.toHaveBeenCalled();
  });
});
