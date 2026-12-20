// The two pictures of the first-run tour. The welcome shows what the app
// does, a file coming from a hoster through the knight into a folder; the
// closing one shows the folder and the account it was just given, and the
// green seal that says it is ready. They hold still unless motion is on.
import logoUrl from '../../assets/logo.svg';
import { ART, Glint, Kit, Mote, Part, Seal } from './art';

const W = 360;
const H = 150;
const MID = W / 2;
const Y = 78;
// The logo's own box, 699 by 919.
const LOGO_H = 104;
const LOGO_W = (LOGO_H * 699) / 919;

function Knight() {
  return (
    <Part name="knight" layer={3}>
      <image href={logoUrl} x={MID - LOGO_W / 2} y={Y - LOGO_H / 2} width={LOGO_W} height={LOGO_H} />
    </Part>
  );
}

function Route({ from, to }: { from: number; to: number }) {
  return <path d={`M${from} ${Y}H${to}`} className="kl-art-track" />;
}

/** WelcomeArt stands at the top of the tour's first step. */
export function WelcomeArt({ label }: { label: string }) {
  return (
    <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={label} className={`${ART} block w-full`}>
      <Part name="route">
        <Route from={92} to={MID - 44} />
        <Route from={MID + 44} to={268} />
      </Part>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={58} y={Y} width={72} />
      </Part>
      <Part name="sheet" layer={2}>
        <Kit name="sheet" x={112} y={Y - 2} width={20} />
      </Part>
      <Knight />
      <Part name="folder" layer={1}>
        <Kit name="folder" x={302} y={Y} width={66} />
      </Part>
      <Part name="glints" layer={5}>
        <Glint x={MID + 44} y={Y - 50} size={14} />
        <Glint x={MID - 46} y={Y - 34} size={9} beat={1.2} />
        <Glint x={MID + 52} y={Y + 26} size={8} beat={2.1} />
      </Part>
      <Part name="motes" layer={4}>
        <Mote x={24} y={30} r={4} />
        <Mote x={336} y={34} r={3.5} />
      </Part>
    </svg>
  );
}

/** FinishedArt stands at the top of the tour's last step. */
export function FinishedArt({ label }: { label: string }) {
  return (
    <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={label} className={`${ART} block w-full`}>
      <Part name="route">
        <Route from={92} to={MID - 44} />
        <Route from={MID + 44} to={268} />
      </Part>
      <Part name="card" layer={1}>
        <Kit name="card" x={58} y={Y} width={70} />
      </Part>
      <Knight />
      <Part name="folder" layer={1}>
        <Kit name="folder" x={302} y={Y} width={66} />
      </Part>
      <Seal x={MID + 30} y={Y + 32} r={15} layer={5} />
      <Part name="glints" layer={6}>
        <Glint x={MID - 44} y={Y - 44} size={14} />
        <Glint x={MID + 48} y={Y - 40} size={10} beat={1.2} />
        <Glint x={MID - 50} y={Y + 30} size={8} beat={2.1} />
      </Part>
      <Part name="motes" layer={4}>
        <Mote x={24} y={30} r={4} />
        <Mote x={336} y={34} r={3.5} />
      </Part>
    </svg>
  );
}
