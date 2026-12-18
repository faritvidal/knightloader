// FortressRows are two rows of GlimStone's fortress that the package does not
// carry yet: Show phrase and Change for the card where the phrase lives, and
// the switch for the other apps as a row of the Fortress card. The phrase
// windows mirror the ones GlimStone's FortressPairing opens.
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import {
  COPIED_MS,
  copyText,
  createFortressFlow,
  fill,
  listOf,
  othersLine,
  qrCode,
  shake,
  windowFocusTarget,
  type ChangeAnswer,
  type FortressApp,
  type FortressFlow,
  type FortressState,
  type FortressText,
  type PhraseAnswer,
} from '@glimstone/core';
import { Button } from '@glimstone/react/Button';
import { FieldRow } from '@glimstone/react/FieldRow';
import { PasswordField } from '@glimstone/react/PasswordField';
import { Toggle } from '@glimstone/react/Toggle';
import { Window, type WindowAction } from '@glimstone/react/Window';

export interface FortressPhraseRowProps {
  text: FortressText;
  lang: string;
  app: { id: string; name: string };
  onShowPhrase?: (password?: string) => Promise<PhraseAnswer>;
  phrasePassword?: boolean;
  phraseQr?: (words: string[]) => string;
  onChangePhrase?: () => Promise<ChangeAnswer>;
}

/** FortressPhraseRow is Show phrase and Change, each behind its window. */
export function FortressPhraseRow(props: FortressPhraseRowProps) {
  const { text } = props;
  const latest = useRef(props);
  latest.current = props;
  const flow = useMemo(() => createFortressFlow(() => ({ ...latest.current, failed: latest.current.text.failed })), []);
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  if (!props.onShowPhrase && !props.onChangePhrase) return null;
  return (
    <>
      <FieldRow label={text.phraseTitle} hint={props.onChangePhrase && text.changePhraseAbout}>
        {props.onShowPhrase && (
          <Button
            label={text.showPhrase}
            labelKey="fortressShowPhrase"
            busy={s.busy === 'show'}
            onClick={() => void flow.openPhrase()}
            data-fortress="show"
          />
        )}
        {props.onChangePhrase && (
          <Button label={text.change} labelKey="fortressChangePhrase" onClick={flow.openChange} data-fortress="open-change" />
        )}
      </FieldRow>
      {s.window && <PhraseWindow flow={flow} state={s} props={props} />}
    </>
  );
}

/** FortressSwitchRow is the switch for the other apps as a row of the Fortress card. */
export function FortressSwitchRow({
  text,
  lang,
  apps,
  on,
  onChange,
}: {
  text: FortressText;
  lang: string;
  apps: FortressApp[];
  on: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <FieldRow
      label={text.showOthers}
      hint={text.about}
      drawn={
        <span className="glim-fortress-switch-text">
          <span className="glim-fortress-switch-name">{text.showOthers}</span>
          <span className="glim-fortress-sub">{othersLine(text, lang, apps)}</span>
        </span>
      }
    >
      <Toggle label={text.showOthers} hideLabel checked={on} onChange={onChange} data-fortress="others" />
    </FieldRow>
  );
}

function PhraseQr({ content, name }: { content: string; name: string }) {
  const code = useMemo(() => qrCode(content), [content]);
  const side = code.size + 8;
  // A camera reads dark modules on a light ground, so these two colours stay put in every theme.
  return (
    <svg
      className="glim-phrase-qr"
      data-fortress="qr"
      role="img"
      aria-label={name}
      viewBox={`-4 -4 ${side} ${side}`}
      shapeRendering="crispEdges"
    >
      <rect x={-4} y={-4} width={side} height={side} fill="#ffffff" />
      <path d={code.path} fill="#161616" />
    </svg>
  );
}

function PhraseWindow({ flow, state, props }: { flow: FortressFlow; state: FortressState; props: FortressPhraseRowProps }) {
  const { text, lang, app } = props;
  const w = state.window!;
  const card = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(false);
  const busy = state.busy !== null;

  useEffect(() => {
    const refused = state.refusal && card.current?.querySelector<HTMLElement>(`[data-fortress="${state.refusal.button}"]`);
    return refused ? shake(refused) : undefined;
  }, [state.refusal]);
  // The window stays mounted from one step to the next, so the focus it takes
  // on opening does not come again, and the button that was pressed may be gone.
  const kind = w.kind;
  const opened = useRef(false);
  useEffect(() => {
    if (!opened.current) {
      opened.current = true;
      return;
    }
    if (card.current) windowFocusTarget(card.current)?.focus();
  }, [kind]);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), COPIED_MS);
    return () => clearTimeout(t);
  }, [copied]);

  const error = state.error && (
    <p className="glim-fortress-error" role="alert">
      {state.error}
    </p>
  );
  const send = (button: string, run: () => Promise<void>, label: string, key: string, disabled = false): WindowAction => ({
    label,
    labelKey: key,
    primary: true,
    disabled: disabled || busy,
    attrs: { 'data-fortress': button },
    onClick: () => {
      void run();
      return false;
    },
  });
  const words = (list: string[]) => (
    <div className="glim-phrase-show">
      <ol className="glim-phrase-words" data-fortress="words">
        {list.map((word, i) => (
          <li key={i}>
            <span className="glim-phrase-number glim-num">{i + 1}</span>
            {word}
          </li>
        ))}
      </ol>
      <PhraseQr content={props.phraseQr ? props.phraseQr(list) : list.join(' ')} name={text.qrName} />
      <p className="glim-phrase-scan">{text.scanHint}</p>
    </div>
  );
  const copy = (list: string[]): WindowAction => ({
    label: text.copy,
    labelKey: 'copy',
    attrs: { 'data-fortress': 'copy' },
    onClick: () => {
      void copyText(list.join(' ')).then(setCopied);
      return false;
    },
  });
  const common = { ref: card, text: { cancel: text.cancel, close: text.close }, onClose: flow.close };

  switch (w.kind) {
    case 'phrase':
      if (w.step === 'password') {
        return (
          <Window {...common} title={text.phraseTitle} actions={[send('unlock', flow.unlock, text.unlock, 'unlock', w.password === '')]}>
            <form
              className="glim-fortress-text"
              onSubmit={(e) => {
                e.preventDefault();
                void flow.unlock();
              }}
            >
              <p>{fill(text.phrasePassword, { app: app.name })}</p>
              <PasswordField
                aria-label={fill(text.password, { app: app.name })}
                placeholder={fill(text.password, { app: app.name })}
                value={w.password}
                onChange={(e) => flow.setPassword(e.target.value)}
                text={{ show: text.showPassword, hide: text.hidePassword }}
              />
              {error}
            </form>
          </Window>
        );
      }
      return (
        <Window {...common} title={text.phraseTitle} size="wide" start={copied ? text.copied : undefined} actions={[copy(w.words)]}>
          <div className="glim-fortress-text">
            <p>{text.phraseBody}</p>
            {words(w.words)}
          </div>
        </Window>
      );
    case 'change':
      return (
        <Window {...common} title={text.changeTitle} actions={[send('change', flow.change, text.changeConfirm, 'fortressChangePhrase')]}>
          <div className="glim-fortress-text">
            <p>{text.changeBody}</p>
            <p className="glim-fortress-sub">{text.changeAway}</p>
            {error}
          </div>
        </Window>
      );
    case 'changed':
      return (
        <Window
          {...common}
          title={text.changedTitle}
          size="wide"
          start={copied ? text.copied : undefined}
          actions={[copy(w.words)]}
        >
          <div className="glim-fortress-text">
            <p>{text.phraseBody}</p>
            {words(w.words)}
            {w.left.length > 0 && <p className="glim-fortress-sub">{fill(text.changedLeft, { devices: listOf(lang, w.left) })}</p>}
          </div>
        </Window>
      );
    default:
      return null;
  }
}
