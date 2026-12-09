// RelayCard picks how the instances of a group reach each other, drawn by
// GlimStone's relay card. This side keeps the setting: every control saves on
// its own, as the rest of the settings do, and the page's reloads never undo
// what is being typed or picked.
import { useEffect, useRef, useState } from 'react';
import { relayFormOf, relayHost, relayModeOf, type RelayForm } from '@glimstone/core';
import { relayCardText } from '@glimstone/core/relayCardTexts';
import { RelayCard as GlimRelayCard } from '@glimstone/react/RelayCard';
import logoUrl from '../../../assets/logo.svg';
import { saveRelayConfig, type ConnectInfo, type RelayConfig } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { useToast } from '../../../lib/toast';

/**
 * The command that starts ParleyPort in plain mode, for a reverse proxy in
 * front. Only its domain mode keeps certificates, so this one needs no volume.
 */
export const RELAY_RUN_COMMAND =
  'docker run -d --name parleyport -p 8760:8760 --restart unless-stopped junkerderprovinz/parleyport:latest';

export function RelayCard({
  group,
  relay,
  onRelay,
  onRefresh,
  hue,
}: {
  group: ConnectInfo;
  relay: RelayConfig;
  /** Called with what the server stored, so the page reloads the group. */
  onRelay: (r: RelayConfig) => void;
  /** Asks the server again whether the relay is reachable. */
  onRefresh?: () => void;
  hue?: number;
}) {
  const { t, lang } = useT();
  const { toast } = useToast();
  const [form, setForm] = useState<RelayForm>(relayFormOf(relay));
  const [url, setUrl] = useState(relay.relayUrl);
  const [urlError, setUrlError] = useState<string>();
  const editing = useRef(false);
  const typed = useRef(0);
  const timer = useRef<number | null>(null);

  // The page reloads the relay every few seconds; that must not undo what is
  // being typed or picked right now.
  useEffect(() => {
    if (!editing.current) setUrl(relay.relayUrl);
  }, [relay.relayUrl]);
  useEffect(() => {
    setForm(relayFormOf(relay));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [relay.mode, relay.serve]);
  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  async function save(patch: { form?: RelayForm; url?: string; serve?: boolean }): Promise<boolean> {
    try {
      onRelay(await saveRelayConfig(patch.url ?? url, patch.serve, patch.form && relayModeOf(patch.form)));
      return true;
    } catch (e) {
      const msg = e instanceof Error && e.message ? e.message : t('relay.saveError');
      if (patch.url !== undefined) setUrlError(msg);
      else toast(msg, 'fail');
      return false;
    }
  }

  // Every pick stores the switch with the mode, so leaving the route on which
  // this instance serves also stops it serving. A failed save leaves the server
  // on its old route, and the picker goes back to it, or the address typed next
  // would be stored for a relay nobody uses.
  async function pick(next: RelayForm) {
    setForm(next);
    if (!(await save({ form: next, serve: next === 'instance' }))) setForm(relayFormOf(relay));
  }

  function typeUrl(v: string) {
    editing.current = true;
    const n = ++typed.current;
    setUrl(v);
    setUrlError(undefined);
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      void save({ url: v.trim() }).then(() => {
        // Still typing: the stored address must not replace the newer text.
        if (typed.current === n) editing.current = false;
      });
    }, 800);
  }

  // The words the settings search finds the card by are this app's; the rest
  // are GlimStone's.
  const text = {
    ...relayCardText(lang),
    title: t('relay.title'),
    project: t('relay.project'),
    own: t('relay.own'),
    off: t('relay.off'),
    address: t('relay.addressLabel'),
    serveHint: t('relay.serveHint'),
    noGroup: t('relay.noGroup'),
    needLabel: t('relay.needLabel'),
    seesTitle: t('relay.seesTitle'),
    seesLabel: t('relay.seesLabel'),
    notSeesLabel: t('relay.notSeesLabel'),
    checkTitle: t('pairing.relayCheckOpen'),
  };

  return (
    <div data-new="relay-serve">
      <div data-new="own-relay-run">
        <GlimRelayCard
          text={text}
          app="KnightLoader"
          lang={lang}
          form={form}
          projectHost={relayHost(group.projectRelayUrl)}
          address={url}
          addressError={urlError}
          connected={relay.connected}
          grouped={group.active}
          paired={group.active}
          canServe
          serving={relay.serve}
          serveClients={relay.serveClients}
          onPick={(next) => void pick(next)}
          onAddress={typeUrl}
          onServe={(on) => void save({ form: on ? 'instance' : 'own', serve: on })}
          onRefresh={onRefresh}
          ownRelay={RELAY_RUN_COMMAND}
          mark={logoUrl}
          hueIndex={hue}
        />
      </div>
    </div>
  );
}
