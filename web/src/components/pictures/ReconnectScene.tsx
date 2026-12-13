import type { ReactNode } from 'react';
import logoUrl from '../../assets/logo.svg';
import { useT } from '../../lib/i18n';
import { ART, Kit, Lit, Part, Pop } from './art';
import { HUE, SURFACE, TRAVEL, keyed, trip, useStage } from './scene';
import { Answer, Hop, Traveller, litFrom, loopOf } from './station';

// The line of the picture: this app on the left, the router in the middle,
// the internet on the right.
const Y = 62;
const APP = 40;
const ROUTER = 180;
const NET = 318;
const LOOP = 7.6;
// The router is drawn this wide; its lights stand where the kit's router has them.
const BOX = 78;
const SCALE = BOX / 260;
const LIGHTS = [56, 88, 120].map((x) => ROUTER - BOX / 2 + x * SCALE);
const LIGHT_Y = Y - 4 - (170 * SCALE) / 2 + 110 * SCALE;

/** A walk between two figures that sets off `leaves` seconds into the loop and fills the rest of it. */
function leg(from: number, to: number, leaves: number) {
  return trip([[from, Y], [to, Y]], () => 0, leaves, LOOP - leaves - Math.abs(to - from) / TRAVEL);
}

/**
 * ReconnectScene plays one reconnect in the chosen method: the app asks the
 * router, the router lets go of its address, and a new one comes back. `from`
 * and `to` are the addresses of the last run, and `off` stands the picture grey.
 */
export function ReconnectScene({
  method,
  glyph,
  off,
  from,
  to,
}: {
  /** Names the take, so another method starts the scene over. */
  method: string;
  /** The chosen method's glyph at 16px, which the request carries to the router. */
  glyph: ReactNode;
  off: boolean;
  from?: string;
  to?: string;
}) {
  const { t } = useT();
  const { stage, still: gated } = useStage(method);
  const still = gated || off;

  const ask = leg(APP + 24, ROUTER - 36, 0.6);
  const answer = leg(NET - 26, ROUTER + 36, 3.6);
  const loop = loopOf(ask);
  const asked = ask.stops[1].arrive;
  const dropped = asked + 0.4 / LOOP;
  const back = answer.stops[1].arrive;

  // The line and the router's lights are on, go dark when the address is let go and come back with the new one.
  const online = keyed([[0, 1], [dropped - 0.01, 1], [dropped, 0], [back - 0.01, 0], [back, 1], [1, 1]]);

  return (
    <svg
      ref={stage}
      viewBox="0 0 360 112"
      role="img"
      aria-label={off ? t('settings.reconnect.offState') : t('picture.reconnect.alt')}
      data-state={off ? 'off' : 'on'}
      data-new="reconnect-scene"
      className={`${ART} mx-auto block w-full max-w-[30rem] overflow-visible`}
    >
      <Part name="ways">
        <path d={`M${APP + 24} ${Y}H${ROUTER - 42}M${ROUTER + 42} ${Y}H${NET - 30}`} className="kl-art-track" />
        {!off && (
          <path d={`M${ROUTER + 42} ${Y}H${NET - 30}`} stroke={HUE} strokeWidth="2.5" strokeLinecap="round">
            {!still && <animate attributeName="opacity" {...online} {...loop.smil} />}
          </path>
        )}
      </Part>

      {/* The app's own mark stands for the app. */}
      <Part name="app" layer={1}>
        <image href={logoUrl} x={APP - 17} y={Y - 27} width="34" height="54" opacity={off ? 0.45 : undefined} />
      </Part>

      <Part name="router" layer={2}>
        <Pop x={ROUTER} y={Y}>
          <g>
            {!still && <Answer radius={34} at={asked} loop={loop} />}
            {!still && <Answer radius={34} at={back} loop={loop} />}
            <g>
              {!still && <Hop at={asked} loop={loop} />}
              <g transform={`translate(${-ROUTER} ${-Y})`}>
                <Kit name="router" only={['router-body']} x={ROUTER} y={Y - 4} width={BOX} />
                {LIGHTS.map((x) => (
                  <circle key={x} cx={x} cy={LIGHT_Y} r="2.7" className="glim-art-fill-stone-shade" />
                ))}
                {!off && (
                  <g>
                    {!still && <animate attributeName="opacity" {...online} {...loop.smil} />}
                    {LIGHTS.map((x) => (
                      <Lit key={x} tone="ok" shape={{ cx: x, cy: LIGHT_Y, r: 2.7 }} />
                    ))}
                  </g>
                )}
              </g>
            </g>
          </g>
        </Pop>
      </Part>
      <Caption x={ROUTER}>{t('picture.reconnect.router')}</Caption>

      <Part name="internet" layer={3}>
        <Kit name="globe" x={NET} y={Y} width={48} />
      </Part>
      <Caption x={NET}>{t('picture.reconnect.internet')}</Caption>

      {!off && (
        <Part name="address" layer={4}>
          {/* The old address rises off the line and is gone; the still frame shows the new one alone. */}
          {!still && (
            <g>
              <animate attributeName="opacity" {...keyed([[0, 0], [0.02, 1], [dropped, 1], [dropped + 1 / LOOP, 0], [1, 0]])} {...loop.smil} />
              <animateTransform
                attributeName="transform"
                type="translate"
                {...keyed([[0, '0 0'], [dropped, '0 0'], [dropped + 1 / LOOP, '0 -12'], [1, '0 -12']])}
                {...loop.smil}
              />
              <Address>{from ?? t('picture.reconnect.oldAddress')}</Address>
            </g>
          )}
          <g opacity={still ? undefined : 0}>
            {!still && <animate attributeName="opacity" {...litFrom(back, loop)} {...loop.smil} />}
            <Address fresh>{to ?? t('picture.reconnect.newAddress')}</Address>
          </g>
        </Part>
      )}

      {!still && (
        <Part name="travellers" layer={6}>
          <Traveller trip={ask} loop={loop} taking={ask.stops} stays>
            <Lit tone="accent" shape={{ cx: 0, cy: 0, r: 10 }} />
            <g color={SURFACE} transform="translate(-7 -7) scale(.875)">
              {glyph}
            </g>
          </Traveller>
          <Traveller trip={answer} loop={loop} taking={answer.stops} stays>
            <Lit tone="accent" shape={{ x: -9, y: -5, width: 18, height: 10, rx: 5 }} />
          </Traveller>
        </Part>
      )}
    </svg>
  );
}

function Caption({ x, children }: { x: number; children: string }) {
  return (
    <foreignObject x={x - 50} y={Y + 30} width="100" height="18">
      <div className="truncate text-center text-meta leading-[18px] text-stone-textSub">{children}</div>
    </foreignObject>
  );
}

// The address the router holds, over the line it holds it on. Outlined, so its
// words read in every accent.
function Address({ fresh = false, children }: { fresh?: boolean; children: string }) {
  return (
    <foreignObject x={ROUTER + 28} y={Y - 44} width={NET - ROUTER - 30} height="24">
      <div className="flex h-full items-center justify-center">
        <span
          dir="auto"
          className={`glim-num max-w-full truncate rounded-[var(--radius-pill)] border px-2 text-meta leading-[18px] ${
            fresh ? 'border-accentInk text-stone-text' : 'border-stone-textMuted text-stone-textMuted'
          }`}
        >
          {children}
        </span>
      </div>
    </foreignObject>
  );
}
