// The offscreen document of Chromium's service worker. It reads the clipboard
// for the watch, where a service worker cannot (clipwatch.js), and holds the
// relay sockets (relay-offscreen.js), each in a worker of its own. It has no
// extension API but messaging, so links go to background.js, which sends them.
const tell = (msg) => chrome.runtime.sendMessage(msg).catch(() => {});

let stopClip = null;

function switchClip(on) {
  if (on && !stopClip) {
    stopClip = startClipPoller({
      remembered: null,
      onLinks: (links) => tell({ type: 'knightloader-clip', links }),
      onSeen: () => {},
      onRefused: () => tell({ type: 'knightloader-clip-refused' }),
    });
  } else if (!on && stopClip) {
    stopClip();
    stopClip = null;
  }
}

chrome.runtime.onMessage.addListener((msg) => {
  if (msg?.type === 'knightloader-clip-switch') switchClip(msg.on === true);
});
chrome.runtime.sendMessage({ type: 'knightloader-offscreen-ready' }).then(
  (answer) => switchClip(answer?.clip === true),
  () => {},
);

chrome.runtime.onConnect.addListener((port) => {
  if (port.name !== 'knightloader-relay-socket') return;
  const worker = new Worker('relay-socket.js');
  worker.onmessage = (e) => {
    // The service worker may have hung up while this was on its way.
    try {
      port.postMessage(e.data);
    } catch {
      worker.terminate();
    }
  };
  port.onMessage.addListener((m) => worker.postMessage(m));
  port.onDisconnect.addListener(() => worker.terminate());
});
