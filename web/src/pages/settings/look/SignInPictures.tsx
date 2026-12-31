import { useEffect, useRef, type KeyboardEvent } from 'react';
import { SIGN_IN_SCENES, hueChoiceStep, paintSceneTiles, type SignInScene } from '@glimstone/core';
import { IconButton } from '@glimstone/react/IconButton';

import { IconBack, IconForward } from '../../../lib/icons';
import { SIGN_IN_MARK } from '../../../lib/signInPicture';

/**
 * SignInPictures picks the sign-in screen: one picture at a time, with an arrow
 * on either side of its name. Each arrow is named after the screen it leads to.
 */
export function SignInPictures({
  value,
  text,
  onChange,
}: {
  value: SignInScene;
  text: Record<SignInScene | 'label', string>;
  onChange: (scene: SignInScene) => void;
}) {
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
    <div role="group" aria-label={text.label} className="kl-scene-pick" onKeyDown={onKeyDown}>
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
