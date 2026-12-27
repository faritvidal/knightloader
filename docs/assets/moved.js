// Headings that live on another page or under another name. A link to the old
// place, from the app, a forum post or a search result, goes to where the
// answer is.
const MOVED = {
  "browser-tools": {
    "browser-extension-manifest-v3": "#extension",
    "setup-is-one-connection-phrase": "connecting/#extension",
    "the-clipboard-watch": "#clipboard",
    "clicknload-in-the-browser": "#clicknload",
    "taking-over-downloads-and-finding-media": "#take-over",
    "passing-sign-ins-on": "#sign-ins",
    "reading-the-sign-in-from-the-browsers-on-the-machine": "accounts/#browser-sign-in",
    "signing-in-without-the-extension": "accounts/#browser-sign-in",
    "the-download-button-on-videos": "#video-button",
    "why-the-bookmarklet-and-the-share-target-open-a-window": "#bookmarklet",
    "pwa-share-target": "#share",
  },
  clicknload: {
    "the-three-things-that-stop-it-working": "#problems",
    "private-network-access": "#problems",
    "cross-origin-rules": "#problems",
    "mixed-content": "#problems",
    "when-knightloader-is-not-on-your-desktop": "#other-machine",
    configuration: "#two",
    "two-knightloaders-on-one-computer": "#two",
    "checking-it-by-hand": "#check",
    "container-files-and-addcrypted-v1": "getting-links-in/#containers",
    "ambient-clipboard-watching-bridge-only": "browser-tools/#clipboard",
  },
  configuration: {
    "the-password": "security/#password",
    "services-without-a-variable": "accounts/#debrid",
    "sign-ins-read-from-the-browser": "accounts/#browser-sign-in",
    "trusted-proxies": "security/#trusted-proxies",
  },
  connecting: {
    "on-one-network": "#same-network",
    "across-networks-the-connection-phrase": "#twelve-words",
    "when-neither-can-reach-the-other-the-relay": "#relay",
    "or-let-one-instance-be-the-relay": "#instance-relay",
    "the-android-app": "#android",
    "the-browser-extension": "#extension",
  },
  "debrid-drive": {
    "switching-it-on": "#on",
    "how-it-behaves": "#limits",
  },
  "from-jdownloader": {
    "pointing-it-at-the-folder": "#import",
    "what-you-see-before-anything-is-written": "#import",
    "what-comes-over-and-how": "#what",
    "debrid-services": "#what",
    "download-list": "#what",
    "what-is-not-read": "#not",
  },
  "getting-links-in": {
    "your-own-usenet-servers": "usenet/#servers",
    "checking-and-repairing-with-par2": "usenet/#repair",
    "through-torbox-premiumizeme-or-deepbrid": "usenet/#debrid",
    "searching-your-indexers": "usenet/#indexers",
    "when-knightloader-cannot-use-a-login": "accounts/#login-not-accepted",
    "when-a-hoster-asks-for-a-browser-check": "accounts/#browser-check",
    "sites-signed-in-through-the-browser": "accounts/#browser-sign-in",
    "other-sites-that-want-you-signed-in": "accounts/#other-sites",
    "torrents-through-qbittorrents-api": "sonarr-radarr/#torrents",
    "usenet-and-ddl-indexers-through-sabnzbds-api": "sonarr-radarr/#usenet",
    "sites-that-want-their-own-headers": "#headers",
  },
  installing: {
    "moving-to-another-machine": "security/#move",
    "updating-from-an-older-version": "configuration/",
    backups: "backups/",
    "reading-an-encrypted-file": "security/#unseal",
    "building-the-image-yourself": "development/#image",
    "building-it-from-source": "development/#build",
    "from-a-checkout": "development/#checkout",
    "why-the-task-runs-as-system": "#windows",
    "as-a-desktop-app": "#desktop",
    uninstalling: "#windows",
    "keeping-the-components-current": "#components",
    "the-android-app": "#android",
    "the-browser-extension": "#extension",
  },
  mcp: { "set-up-a-client": "#setup" },
  subscriptions: {
    "adding-one": "#add",
    "importing-and-exporting": "#opml",
    "the-first-check": "#add",
    "what-gets-added": "#filter",
    "names-and-folders": "#folders",
    "when-a-video-is-blocked-where-you-are": "#blocked",
    "checking-and-timing": "#interval",
  },
  "where-files-land": {
    "removing-a-download-with-its-files": "downloads/#remove",
    "never-in-the-data-folder": "#folder",
    "two-variables-that-differ-from-jdownloader": "from-jdownloader/#variables",
    "renaming-a-package": "#rename",
    "telling-a-media-library-to-rescan": "#media-library",
    "starting-a-program-of-your-own": "automation/#programs",
  },
};

function forward() {
  const id = decodeURIComponent(location.hash.slice(1));
  if (!id || document.getElementById(id)) return;
  const page = location.pathname.replace(/\/+$/, "").split("/").pop();
  let target = MOVED[page]?.[id];
  if (!target && page === "getting-links-in") target = `hoster-notes/#${id}`;
  if (!target) return;
  location.replace(target.startsWith("#") ? target : new URL(`../${target}`, location.href));
}

document$.subscribe(forward);
window.addEventListener("hashchange", forward);
