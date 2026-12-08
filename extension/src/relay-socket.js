// One relay socket, run as a worker of the offscreen document (offscreen.js),
// which passes its events on to the service worker and frames back to it.
let socket = null;

onmessage = ({ data }) => {
  if (data.url && !socket) {
    socket = new WebSocket(data.url);
    socket.onopen = () => postMessage({ open: true });
    socket.onmessage = (e) => postMessage({ message: String(e.data) });
    socket.onerror = () => postMessage({ closed: true, error: true });
    socket.onclose = () => postMessage({ closed: true });
  } else if (typeof data.send === 'string') {
    socket?.send(data.send);
  }
};
