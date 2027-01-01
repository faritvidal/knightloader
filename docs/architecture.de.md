# Aufbau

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

Jeder Link geht an einen Resolver, und der entscheidet, wie er geholt wird: über einen Debrid-Dienst, einen Hoster-Client, die Torrent-Engine, yt-dlp, deinen eigenen FTP-, SFTP- oder WebDAV-Server oder als normaler Download. Die Hoster-Clients stehen unter [Unterstützte Hoster](hosters.md). Kommen für einen Link mehrere infrage, entscheidet die Reihenfolge auf der Seite Konten. Zuletzt sind yt-dlp und der normale Download dran.

Zugangsdaten für einen Hoster speichert KnightLoader nur, wenn es für ihn einen Client hat (`internal/ownlogin`). Die Captchas der Free-Downloads laufen alle durch ein Paket (`internal/captcha`), egal welcher Hoster fragt.

Das Tempolimit sitzt in einem Loopback-Proxy, weil die eingebettete Engine dafür keinen Hook hat. Alles andere sind normale Go-Pakete mit eigenen Tests.

KnightLoader baut auf [Gopeed](https://github.com/GopeedLab/gopeed) (Download-Engine), [yt-dlp](https://github.com/yt-dlp/yt-dlp) (Medien), [Wails](https://github.com/wailsapp/wails) (Desktop) und [React](https://react.dev) mit [Tailwind](https://tailwindcss.com) auf.
