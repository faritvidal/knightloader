// The accounts page's card for the Newznab indexers the link collector
// searches. An indexer is a settings row plus an API key sealed on the
// instance (internal/api/routes_indexers.go), edited through its own routes
// like the Usenet servers beside it.
import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import {
  REDACTED_HEADER,
  type UsenetIndexerRow,
  type UsenetIndexerSave,
  deleteIndexer,
  fetchIndexers,
  saveIndexer,
  testIndexer,
} from '../lib/api';
import { useT } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { message } from '../lib/intake';
import { IconCheck, IconClose, IconSearch, IconSave, IconTrash } from '../lib/icons';
import { ConnectionList, ServiceConnection, switchAction } from './AccountConnection';
import type { ConnectionTest } from './ConnectionRow';
import { TestButton } from './TestButton';
import { Button, EmptyState, ErrorCard, LabelBadge, Modal, PasswordInput, SectionTitle, TextInput, type ButtonVerdict } from './ui';
import { SettingRow } from '../pages/settings/controls';
import { AccountSwitches } from './AccountSwitches';

type Checked = { ok: boolean; detail: string };

const BLANK: UsenetIndexerSave = { id: '', name: '', url: '', enabled: true, apiKey: '' };

export function IndexersSection({
  hue,
  add,
  adding,
  onAddClose,
}: {
  hue: number;
  /** The Add button at the end of the card's heading. */
  add: ReactNode;
  adding: boolean;
  onAddClose: () => void;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [rows, setRows] = useState<UsenetIndexerRow[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [editing, setEditing] = useState<UsenetIndexerSave | null>(null);
  const [confirming, setConfirming] = useState<UsenetIndexerRow | null>(null);
  const [checked, setChecked] = useState<Record<string, Checked>>({});
  const [testing, setTesting] = useState<ReadonlySet<string>>(new Set());

  const load = useCallback(async () => {
    try {
      setRows(await fetchIndexers());
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function onToggle(r: UsenetIndexerRow, enabled: boolean) {
    setRows((cur) => cur?.map((x) => (x.id === r.id ? { ...x, enabled } : x)) ?? cur);
    try {
      setRows(await saveIndexer({ ...asSave(r), enabled }));
    } catch {
      toast(t('common.loadFailed'), 'fail');
      await load();
    }
  }

  async function onAll(enabled: boolean) {
    for (const r of rows ?? []) if (r.enabled !== enabled) await onToggle(r, enabled);
  }

  async function onTest(r: UsenetIndexerRow) {
    setTesting((s) => new Set(s).add(r.id));
    try {
      const res = await testIndexer(asSave(r));
      setChecked((c) => ({ ...c, [r.id]: res }));
    } catch {
      setChecked((c) => ({ ...c, [r.id]: { ok: false, detail: t('common.loadFailed') } }));
    } finally {
      setTesting((s) => {
        const next = new Set(s);
        next.delete(r.id);
        return next;
      });
    }
  }

  async function doRemove(r: UsenetIndexerRow) {
    setConfirming(null);
    try {
      await deleteIndexer(r.id);
      toast(t('accounts.removed'), 'info');
      await load();
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
  }

  const form = editing ?? (adding ? BLANK : null);

  return (
    <>
      <SectionTitle
        hint={t('indexers.hint')}
        right={
          <span className="flex items-center gap-2">
            <AccountSwitches
              hue={hue}
              accounts={(rows ?? []).map((r) => ({
                key: r.id,
                label: r.name,
                iconHost: hostOf(r.url),
                enabled: r.enabled,
                onToggle: (v) => void onToggle(r, v),
              }))}
              onAll={(v) => void onAll(v)}
            />
            {add}
          </span>
        }
      >
        {t('indexers.title')}
      </SectionTitle>
      {rows === null && failed ? (
        <ErrorCard nested message={t('common.loadFailed')} retry={() => void load()} retryLabel={t('common.retry')} />
      ) : rows === null ? (
        <p className="text-sm text-stone-textMuted">{t('common.loading')}</p>
      ) : rows.length === 0 ? (
        <EmptyState nested icon={<IconSearch width={26} height={26} />} title={t('indexers.empty')} />
      ) : (
        <ConnectionList label={t('indexers.title')}>
          {rows.map((r) => (
            <IndexerConnection
              key={r.id}
              row={r}
              checked={checked[r.id]}
              busy={testing.has(r.id)}
              onTest={() => void onTest(r)}
              onToggle={(v) => void onToggle(r, v)}
              onEdit={() => setEditing(asSave(r))}
              onRemove={() => setConfirming(r)}
            />
          ))}
        </ConnectionList>
      )}

      {form && (
        <IndexerDialog
          hue={hue}
          initial={form}
          onClose={() => {
            setEditing(null);
            onAddClose();
          }}
          onSave={async (x) => {
            setRows(await saveIndexer(x));
            setChecked((c) => {
              const next = { ...c };
              delete next[x.id];
              return next;
            });
          }}
        />
      )}

      {confirming && (
        <Modal
          title={t('accounts.remove')}
          hue={hue}
          onClose={() => setConfirming(null)}
          footer={
            <>
              <span className="flex-1" />
              <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={() => setConfirming(null)} />
              <Button kind="secondary" icon={<IconTrash width={16} height={16} />} onClick={() => void doRemove(confirming)}>
                {t('accounts.remove')}
              </Button>
            </>
          }
        >
          <p className="text-sm text-stone-text">{t('accounts.removeConfirm', { name: confirming.name })}</p>
        </Modal>
      )}
    </>
  );
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname;
  } catch {
    return '';
  }
}

/** asSave is a listed row as a form starts from it: the stored key stays
 *  stored unless somebody types a new one. */
function asSave(r: UsenetIndexerRow): UsenetIndexerSave {
  const { hasKey, ...rest } = r;
  return { ...rest, apiKey: hasKey ? REDACTED_HEADER : '' };
}

function IndexerConnection({
  row,
  checked,
  busy,
  onTest,
  onToggle,
  onEdit,
  onRemove,
}: {
  row: UsenetIndexerRow;
  checked?: Checked;
  busy: boolean;
  onTest: () => void;
  onToggle: (enabled: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const test = useMemo<ConnectionTest | undefined>(
    () =>
      busy
        ? { busy: true }
        : checked && (checked.ok ? { tone: 'ok', title: t('accounts.ok') } : { tone: 'danger', title: checked.detail }),
    [busy, checked, t],
  );
  const badge = !row.enabled ? (
    <LabelBadge label={t('accounts.disabled')} />
  ) : (
    checked && !checked.ok && <LabelBadge tone="fail" label={t('accounts.failed')} />
  );
  return (
    <ServiceConnection
      name={row.name}
      host={hostOf(row.url)}
      status={!checked ? t('accounts.unchecked') : checked.ok ? t('accounts.ok') : checked.detail}
      badges={badge || undefined}
      test={test}
      text={{ test: t('indexers.test'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[switchAction(t, row.enabled, onToggle)]}
      onTest={onTest}
      onEdit={onEdit}
      onRemove={onRemove}
    />
  );
}

function IndexerDialog({
  hue,
  initial,
  onClose,
  onSave,
}: {
  hue: number;
  initial: UsenetIndexerSave;
  onClose: () => void;
  onSave: (x: UsenetIndexerSave) => Promise<void>;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [x, setX] = useState<UsenetIndexerSave>(initial);
  const [result, setResult] = useState<Checked | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (patch: Partial<UsenetIndexerSave>) => {
    setX((cur) => ({ ...cur, ...patch }));
    setResult(null);
  };

  async function onTest(): Promise<ButtonVerdict> {
    try {
      const answer = await testIndexer(x);
      setResult(answer);
      return answer.ok ? 'ok' : 'fail';
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
      return 'fail';
    }
  }

  async function onSaveClick() {
    setSaving(true);
    try {
      await onSave(x);
      toast(t('accounts.saved'), 'ok');
      onClose();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setSaving(false);
    }
  }

  const filled = x.url.trim() !== '';
  return (
    <Modal
      title={initial.id ? t('indexers.editTitle', { name: initial.name }) : t('indexers.addTitle')}
      hint={initial.id ? undefined : t('indexers.hint')}
      hue={hue}
      onClose={onClose}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          <TestButton
            icon={<IconCheck />}
            label={t('indexers.test')}
            busyLabel={t('accounts.verifying')}
            words={{ ok: t('test.connected'), fail: t('test.notConnected') }}
            disabled={!filled || saving}
            run={onTest}
            resetKey={JSON.stringify(x)}
          />
          <Button icon={<IconSave />} onClick={() => void onSaveClick()} disabled={!filled || saving}>
            {saving ? t('accounts.saving') : t('accounts.save')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <SettingRow control="long" label={t('indexers.name')}>
          <TextInput autoComplete="off" value={x.name} onChange={(e) => set({ name: e.target.value })} />
        </SettingRow>
        <SettingRow control="long" label={t('indexers.url')} hint={t('indexers.urlHint')}>
          <TextInput autoComplete="off" dir="ltr" value={x.url} onChange={(e) => set({ url: e.target.value })} />
        </SettingRow>
        <SettingRow control="long" label={t('indexers.apiKey')} hint={t('indexers.apiKeyHint')}>
          <PasswordInput
            autoComplete="new-password"
            value={x.apiKey}
            onChange={(apiKey) => set({ apiKey })}
            showLabel={t('common.showPassword')}
            hideLabel={t('common.hidePassword')}
          />
        </SettingRow>
        {result && !result.ok && <p className="text-xs text-stone-textSub">{t('accounts.verifyFailed', { detail: result.detail })}</p>}
      </div>
    </Modal>
  );
}
