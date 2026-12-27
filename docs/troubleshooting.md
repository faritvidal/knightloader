# Troubleshooting

Start with **Settings > Health & diagnostics**. It checks the folders, the programs, the network and the accounts, and says what is wrong.

## Find your problem {#find}

| Problem | What helps |
|---|---|
| The page does not open | [The page does not open](#page) |
| Files belong to the wrong user, or nothing can be written | [Folder permissions](#permissions) |
| A download fails or waits | [A download does not start](#waiting) |
| A hoster login is refused | [When a login does not work](accounts.md#login-not-accepted) |
| A captcha comes every time | [Captchas](captchas.md) |
| A video has only one quality, or fails | [Videos](#videos) |
| A torrent does not start | [Torrents](#torrents) |
| Click'n'Load does nothing | [Click'n'Load: it does not work](clicknload.md#problems) |
| Phone or extension does not connect | [Connecting](connecting.md#relay) |
| Sonarr or Radarr reports an error | [Sonarr and Radarr](sonarr-radarr.md#help) |
| I forgot the password | [I forgot the password](security.md#forgotten) |

## The page does not open {#page}

- Check that the container runs and that the port is published: `docker ps` shows `0.0.0.0:8749->8749/tcp`.
- Look at the log: `docker logs knightloader`.
- Behind a reverse proxy, open `http://<host>:8749` directly. If that works, the proxy is the reason, see [Behind a reverse proxy](installing.md#behind-a-reverse-proxy).

## Folder permissions {#permissions}

The container runs as user and group 1000, or as `PUID` and `PGID`. If it cannot write a folder, the log names the `chown` command to run on the host. On Unraid the usual values are `PUID=99`, `PGID=100` and `UMASK=000`.

**Settings > Health & diagnostics** shows the user and the mask in use.

## A download does not start {#waiting}

Point at the state in the list to read the reason. The common ones:

| Reason | What to do |
|---|---|
| The queue is stopped or paused | Click **Resume** at the foot of the page. |
| The volume of an account is used up | Wait, or add a second account. KnightLoader carries on by itself. |
| No account can load it and free downloads are off | [Allow free downloads](accounts.md#free-downloads) or add an account. |
| The hoster makes you wait | KnightLoader counts down and starts by itself. |
| The disk is full | Free some space. |

For a failed download, see [Retry a failed download](downloads.md#retry).

## Videos {#videos}

- Update yt-dlp first: **Settings > Info**, **Update components**.
- Without Deno, YouTube offers fewer qualities. **Components** on the same page shows whether it is there.
- A video for members or adults needs your sign-in, see [Sign in with your browser](accounts.md#browser-sign-in).
- A video blocked in your country can go through a proxy, see [When a video is blocked where you are](subscriptions.md#blocked).

## Torrents {#torrents}

KnightLoader runs its own qBittorrent. **Settings > Info** shows under **Components** whether it is running. If it is missing, KnightLoader could not download it at the first start. Check that the machine reaches GitHub and restart KnightLoader.

## Send a bug report {#bug-report}

1. Open **Settings > Info** and click **Bug report**. You get a ZIP file.
2. Open an [issue](https://github.com/junkerderprovinz/knightloader/issues/new/choose) and attach it.

The file holds details of your system, the settings without passwords, and the log. Look through it first, since the log can name files you downloaded.
