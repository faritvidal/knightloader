import { getRandomBytes } from 'expo-crypto';
import TcpSocket from 'react-native-tcp-socket';

type Server = ReturnType<typeof TcpSocket.createServer>;
type Socket = ReturnType<typeof TcpSocket.createConnection>;

// The instance says the token as soon as it is connected. Whoever does not is
// somebody else on the network.
const TOKEN_MS = 5000;

// The request goes over the relay, and the connection comes back within
// milliseconds or not at all.
const WAIT_MS = 10_000;

// How often a call that waits looks whether the instance still connects.
const RECHECK_MS = 500;

// The port closes once no connection has been wanted for this long.
const IDLE_MS = 60_000;

/** Asks the instance to connect to `address`, saying `token` first. */
export type Ask = (address: string, token: string) => Promise<unknown>;

/**
 * DialBack is a port on this phone that an instance connects to, for one that
 * takes no calls itself on the local network, as the desktop app does. Each
 * connection carries one direct call of the phone's, and the instance makes
 * the next one by itself.
 */
export class DialBack {
  private server: Server | null = null;
  private listening: Promise<string> | null = null;
  private asked: Promise<unknown> | null = null;
  private readonly token = Array.from(getRandomBytes(16), (b) => b.toString(16).padStart(2, '0')).join('');
  private readonly sockets = new Set<Socket>();
  private ready: Socket[] = [];
  private waiting: ((s: Socket) => void)[] = [];
  private idle: ReturnType<typeof setTimeout> | undefined;

  /** `address` is the phone's own on the local network, null without one. */
  constructor(
    private readonly address: () => string | null,
    private readonly waitMs = WAIT_MS,
    private readonly idleMs = IDLE_MS,
  ) {}

  /** take is a connection the instance made, asked for with `ask` where none is open. */
  async take(ask: Ask): Promise<Socket> {
    this.rest();
    const at = await this.listen();
    const open = this.ready.shift();
    if (open) return open;
    return new Promise((resolve, reject) => {
      const got = (s: Socket) => {
        clearTimeout(timer);
        resolve(s);
      };
      const fail = (e: unknown) => {
        clearTimeout(timer);
        this.waiting = this.waiting.filter((w) => w !== got);
        reject(e);
      };
      const timer = setTimeout(() => fail(new Error('the instance did not connect on the local network')), this.waitMs);
      this.waiting.push(got);
      const need = () => {
        if (!this.waiting.includes(got)) return;
        // The instance follows a connection that carried a call with the next
        // one, but gives up on one that stayed unused.
        if (this.sockets.size > 0) {
          setTimeout(need, RECHECK_MS);
          return;
        }
        this.asked ??= ask(at, this.token).finally(() => {
          this.asked = null;
        });
        this.asked.catch(fail);
      };
      need();
    });
  }

  private rest(): void {
    clearTimeout(this.idle);
    this.idle = setTimeout(() => {
      // One not in `ready` is carrying a call.
      if (this.sockets.size > this.ready.length) this.rest();
      else this.close();
    }, this.idleMs);
  }

  close(): void {
    clearTimeout(this.idle);
    this.server?.close();
    this.server = null;
    this.listening = null;
    for (const s of this.sockets) s.destroy();
  }

  private listen(): Promise<string> {
    this.listening ??= new Promise<string>((resolve, reject) => {
      const host = this.address();
      if (!host) throw new Error('this phone is on no local network');
      const server = TcpSocket.createServer((s) => this.greet(s));
      this.server = server;
      server.on('error', reject);
      server.listen({ port: 0, host }, () => {
        const port = server.address()?.port;
        if (port) resolve(`${host}:${port}`);
        else reject(new Error('the phone could not be given a port'));
      });
    }).catch((e: unknown) => {
      this.close();
      throw e;
    });
    return this.listening;
  }

  /** greet keeps s for a call once it has said the token. */
  private greet(s: Socket): void {
    let said = '';
    let known = false;
    const slow = setTimeout(() => s.destroy(), TOKEN_MS);
    s.on('error', () => s.destroy());
    s.on('close', () => {
      clearTimeout(slow);
      this.sockets.delete(s);
      this.ready = this.ready.filter((r) => r !== s);
    });
    s.on('data', (chunk) => {
      if (known) return;
      said += typeof chunk === 'string' ? chunk : chunk.toString('latin1');
      if (said.length <= this.token.length) return;
      if (said !== `${this.token}\n`) {
        s.destroy();
        return;
      }
      known = true;
      clearTimeout(slow);
      this.sockets.add(s);
      const next = this.waiting.shift();
      if (next) next(s);
      else this.ready.push(s);
    });
  }
}
