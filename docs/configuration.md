# Configuration

You set almost everything in the web interface. The environment variables below are for what has to be known before it starts. None of them is required.

| Var | Default | Meaning |
|---|---|---|
| `KL_ADDR` | `:8749` | address and port KnightLoader listens on |
| `KL_BASE_PATH` | | folder it is served under behind a reverse proxy, e.g. `/kl`. See [In a folder of another site](installing.md#subfolder) |
| `KL_DATA` | user config dir | data folder with the settings, the accounts, the database and the key. `/data` in the container |
| `KL_CNL` | `9666` | port for [Click'n'Load](clicknload.md) on `127.0.0.1`, `0` switches it off. A container uses it only when this is set |
| `PUID` | `1000` | user the container runs as and its files belong to. Not read when you start it with `--user` |
| `PGID` | `1000` | the group, as for `PUID` |
| `UMASK` | the container's own, usually `022` | rights taken away from new files and folders, as an octal mask. `000` suits Unraid |
| `KL_YTDLP` | found by itself | path to yt-dlp. A copy KnightLoader fetched itself goes first |
| `KL_DENO` | found by itself | path to Deno, which yt-dlp needs for YouTube |
| `KL_UNRAR` | found by itself | path to RARLAB's UnRAR. Without it, the built-in reader unpacks RAR archives |
| `KL_SYSTEM_PROGRAMS` | | `1` takes yt-dlp, FFmpeg, Deno and UnRAR from the system and fetches none of them. The switch in the Linux app wins once it was used |
| `KL_QBITTORRENT` | `1` | `0` stops KnightLoader from fetching and starting qBittorrent. Torrents then fail |
| `KL_QBITTORRENT_RELEASES` | `junkerderprovinz/knightloader` | GitHub repository with the Windows and macOS builds of qBittorrent, for a fork that builds its own |
| `KL_PACKAGED` | | `1` for a Linux package, so that the app leaves updates to the package manager |
| `KL_TORBOX` | | TorBox API key |
| `KL_ALLDEBRID` | | AllDebrid API key |
| `KL_REALDEBRID` | | Real-Debrid API token |
| `KL_DEBRIDLINK` | | Debrid-Link API key |
| `KL_PREMIUMIZE` | | Premiumize.me API key |
| `KL_OFFCLOUD` | | Offcloud API key |

In a container, set them with `-e` or in the Compose file:

```yaml
    environment:
      TZ: Europe/Berlin
      PUID: 1000
      PGID: 1000
```

The keys of the debrid services are better kept on the [Accounts](accounts.md) page. It stores them encrypted and needs no restart.

There is no variable for the password. `KL_APP_KEY` from old versions is taken over at the first start, and you can remove it afterwards.

## Every setting by name {#advanced}

**Settings > Advanced** lists all settings under their internal names. You can search them, change them and see which ones differ from the default. A few settings have no other place.

## A forgotten password {#a-forgotten-password}

Click **Forgot password?** on the sign-in page and read the code in the container log or in the data folder. A code is valid for 10 minutes. The steps are under [I forgot the password](security.md#forgotten).
