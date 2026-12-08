// Chromium's service worker hands its relay sockets to the offscreen document,
// where relay-socket.js holds each one in a worker. Brave since 1.98 takes the
// whole browser down when a service worker's socket meets a login challenge,
// a 401 from a relay behind a password or a 407 from a VPN extension's proxy
// (brave/brave-browser#60118), while a document's socket only fails.
//
// The document also reads the clipboard for the watch (offscreen.js), and a
// browser allows one per extension, so it stays while either needs it.

const RELAY_SOCKET_PORT = 'knightloader-relay-socket';

let offscreenSockets = 0;
let offscreenQueue = Promise.resolve();

/** Creates or closes the offscreen document to match what needs it, one call
 *  after another, since both take a moment. */
function syncOffscreen() {
  offscreenQueue = offscreenQueue
    .catch(() => {})
    .then(async () => {
      if (offscreenSockets > 0 || (await clipState()).on) {
        // Rejects when there is one already.
        await chrome.offscreen
          .createDocument({
            url: 'offscreen.html',
            reasons: ['WORKERS', 'CLIPBOARD'],
            justification: 'Holds the connection to the relay in a worker, and reads the clipboard while the clipboard watch is on.',
          })
          .catch(() => {});
      } else {
        await chrome.offscreen.closeDocument().catch(() => {});
      }
    });
  return offscreenQueue;
}

/**
 * bridgeRelaySocket stands in for a WebSocket to `url` with what relaySession
 * uses of one: the four handlers, send and close.
 */
function bridgeRelaySocket(url) {
  const socket = { onopen: null, onmessage: null, onerror: null, onclose: null };
  let port = null;
  let ended = false;
  const end = (failed) => {
    if (ended) return;
    ended = true;
    port?.disconnect();
    offscreenSockets--;
    void syncOffscreen();
    if (failed) socket.onerror?.();
    socket.onclose?.();
  };
  socket.send = (data) => port?.postMessage({ send: data });
  socket.close = () => end(false);

  offscreenSockets++;
  void syncOffscreen().then(() => {
    if (ended) return;
    port = chrome.runtime.connect({ name: RELAY_SOCKET_PORT });
    port.onMessage.addListener((m) => {
      if (m.open) socket.onopen?.();
      else if (typeof m.message === 'string') socket.onmessage?.({ data: m.message });
      else if (m.closed) end(m.error === true);
    });
    port.onDisconnect.addListener(() => end(true));
    port.postMessage({ url });
  });
  return socket;
}

/** Set only where there is an offscreen document to hand the socket to;
 *  openRelaySocket in relay.js opens a plain WebSocket otherwise. */
const relaySocketBridge = globalThis.chrome?.offscreen ? bridgeRelaySocket : undefined;
