# Architecture

```
                    +------------------------------------------+
  browser --------> |  api      REST + WebSocket + embedded UI  |
  CnL button -----> |  cnl      127.0.0.1:9666                  |
  dropped file ---> |  watch    link lists, .torrent, .nzb      |
                    +--------------------+---------------------+
                                         |
                              +----------v----------+
                              |  app                |  tasks, scheduler,
                              |                     |  packages, retries
                              +----------+----------+
                                         |
              +--------------+-----------+-----------+--------------+
              |              |           |           |              |
        +-----v-----+  +-----v-----+ +---v----+ +----v-----+  +-----v-----+
        | crawler   |  | resolver  | | engine | | extract  |  | checksum  |
        | page ->   |  | direct    | | Gopeed | | zip rar  |  | sfv md5   |
        | files     |  | debrid    | | + rate | | 7z tar   |  | sha crc   |
        |           |  | torrent   | |  limit | | gz xz    |  |           |
        |           |  | yt-dlp    | |  proxy | | bz2 zst  |  |           |
        +-----------+  +-----------+ +--------+ +----------+  +-----------+
```

Every link goes to a resolver, which decides how it is fetched: a debrid
service, a hoster client, the torrent engine, yt-dlp, your own FTP, SFTP or
WebDAV server, or a plain download. The hoster clients are listed under
[Supported hosters](hosters.md). When more than one can take a link, the order
on the Accounts page decides. yt-dlp and the plain download come last.

A hoster login is stored only for a hoster KnightLoader has a client for
(`internal/ownlogin`). Captchas of free downloads go through one package
(`internal/captcha`), whichever hoster asks.

The rate limit lives in a loopback proxy because the embedded engine offers no
hook for one. Everything else is a plain Go package with its own tests.

Built on [Gopeed](https://github.com/GopeedLab/gopeed) (download engine),
[yt-dlp](https://github.com/yt-dlp/yt-dlp) (media),
[Wails](https://github.com/wailsapp/wails) (desktop) and
[React](https://react.dev) with [Tailwind](https://tailwindcss.com).
