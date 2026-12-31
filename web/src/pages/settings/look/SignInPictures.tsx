import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import {
  SIGN_IN_SCENES,
  hueChoiceStep,
  paintSceneTiles,
  selectRootClass,
  selectTriggerClass,
  type SignInScene,
} from '@glimstone/core';
import { IconButton } from '@glimstone/react/IconButton';
import { Popover } from '@glimstone/react/Popover';

import { IconBack, IconExpand, IconForward } from '../../../lib/icons';
import { SIGN_IN_MARK } from '../../../lib/signInPicture';

interface Props {
  value: SignInScene;
  text: Record<SignInScene | 'label', string>;
  onChange: (scene: SignInScene) => void;
}

/** SignInPictures picks the sign-in screen: a dropdown field that opens on the picture. */
export function SignInPictures(props: Props) {
  const { value, text } = props;
  const field = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  // The browser closes the popover on the press, before the click that must
  // not open it again.
  const wasOpen = useRef(false);
  return (
    <div className={selectRootClass('steady')}>
      <button
        ref={field}
        type="button"
        className={selectTriggerClass('field', false)}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={`${text.label}: ${text[value]}`}
        onPointerDown={() => {
          wasOpen.current = open;
        }}
        onClick={() => {
          setOpen(!open && !wasOpen.current);
          wasOpen.current = false;
        }}
      >
        <span className="glim-select-value">
          {SIGN_IN_SCENES.map((scene) => (
            <span key={scene} aria-hidden={scene !== value || undefined} className={scene === value ? undefined : 'glim-select-ghost'}>
              {text[scene]}
            </span>
          ))}
        </span>
        <span className="glim-select-indicator" data-state={open ? 'open' : 'closed'}>
          <IconExpand width={14} height={14} />
        </span>
      </button>
      <Popover open={open} anchor={field.current} label={text.label} onClose={() => setOpen(false)}>
        <Pictures {...props} />
      </Popover>
    </div>
  );
}

/**
 * One picture at a time, with an arrow on either side of its name. Each arrow
 * is named after the screen it leads to.
 */
function Pictures({ value, text, onChange }: Props) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => paintSceneTiles(box.current!, SIGN_IN_MARK), []);
  const at = SIGN_IN_SCENES.indexOf(value);
  const beside = (by: number) => SIGN_IN_SCENES[(at + by + SIGN_IN_SCENES.length) % SIGN_IN_SCENES.length];
  const onKeyDown = (e: KeyboardEvent) => {
    const next = hueChoiceStep(e.key, at, SIGN_IN_SCENES.length, document.documentElement.dir === 'rtl');
    if (next === undefined) return;
    e.preventDefault();
    onChange(SIGN_IN_SCENES[next]);
  };
  const arrow = (by: 1 | -1) => (
    <IconButton
      tip={text[beside(by)]}
      glyph={by < 0 ? <IconBack className="rtl:-scale-x-100" /> : <IconForward className="rtl:-scale-x-100" />}
      onClick={() => onChange(beside(by))}
    />
  );
  return (
    <div className="kl-scene-pick" onKeyDown={onKeyDown}>
      <div ref={box} className="kl-scene-picture">
        {SIGN_IN_SCENES.map((scene) => (
          <canvas key={scene} data-scene={scene} data-shown={scene === value || undefined} aria-hidden />
        ))}
      </div>
      <div className="kl-scene-foot">
        {arrow(-1)}
        <span className="kl-scene-name">
          <span aria-live="polite">{text[value]}</span>
          <span aria-hidden className="kl-scene-marks">
            {SIGN_IN_SCENES.map((scene) => (
              <span key={scene} data-shown={scene === value || undefined} />
            ))}
          </span>
        </span>
        {arrow(1)}
      </div>
    </div>
  );
}
