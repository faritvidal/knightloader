# Sonarr and Radarr

Sonarr, Radarr and Prowlarr can send their downloads to KnightLoader. They see it as qBittorrent for torrents and as SABnzbd for Usenet.

## Prepare KnightLoader {#prepare}

1. Open **Settings > Security**.
2. Switch on **Download client for Sonarr and Radarr**.
3. Under **API tokens**, click **Create a token**, choose **Add and read** and click **Create**. Copy the token.

![The Security page with Download client for Sonarr and Radarr switched on.](assets/screenshots/sonarr-radarr-switch.png)

Make one token per app, so you can revoke one without cutting off the others.

## Add it for torrents {#torrents}

1. In Sonarr or Radarr, open **Settings > Download Clients** and add **qBittorrent**.
2. Fill it in:

    | Field | Sonarr | Radarr |
    |---|---|---|
    | Host | KnightLoader's address | KnightLoader's address |
    | Port | `8749` | `8749` |
    | URL Base | `api/qbittorrent` | `api/qbittorrent` |
    | Username | any name, but not empty | any name, but not empty |
    | Password | the API token | the API token |
    | Category | `tv-sonarr` | `radarr` |

3. Test and save.

If your version shows an API Key field for qBittorrent, you can put the token there and leave username and password empty.

KnightLoader seeds to the targets under **Settings > Torrents**, whatever the indexer asks for. Set them at least as high as your trackers want, see [Torrents](torrents.md#seeding). A torrent that stops short of its indexer's ratio or seed time stays in the list until you remove it.

A torrent that is already in your list is refused.

## Add it for Usenet {#usenet}

This also works for DDL indexers whose "NZB" is a list of links. For real `.nzb` files you need a server or an account, see [Usenet](usenet.md).

1. In Sonarr or Radarr, open **Settings > Download Clients** and add **SABnzbd**.
2. Fill it in:

    | Field | Sonarr | Radarr |
    |---|---|---|
    | Host | KnightLoader's address | KnightLoader's address |
    | Port | `8749` | `8749` |
    | URL Base | `api/sabnzbd` | `api/sabnzbd` |
    | API Key | the API token | the API token |
    | Category | `tv` | `movies` |

3. Test and save.

A release that cannot be completed or repaired shows up as failed in the app's history, so the app can block it and search for another.

## Where the files land {#categories}

The category in Sonarr or Radarr is a KnightLoader category of the same name. If there is none, KnightLoader creates it with its own folder. Every download gets a folder inside it:

```text
/downloads/tv/Show.S01E01.1080p.WEB
```

Change a category's folder or priority under **Settings > Rules & categories**. A Packagizer rule can change the category of such a download, but it cannot move the files out of that folder.

With **Remove Completed** on, Sonarr and Radarr clear a download after the import and once seeding has ended. With an **Add and read** token it stays in KnightLoader's list. If it should go from there too, with its files, use a token with **Full access**.

## When it does not work {#help}

| What you see | What to check |
|---|---|
| 404 | The switch under **Settings > Security** is off. |
| A release does not arrive, and the link collector lists its link as not added | The link leads into your home network. Only links you add yourself may do that. |
| The login is refused | The token was revoked or lacks **Add and read**, or the username is empty. |
| A paused torrent cannot be resumed, or an unfinished one deleted | The token needs **Full access**. |
| A download folder set in the app is refused | The token needs **Full access**. Better leave the folder empty and use the category. |
| Torrents wait in the link collector | **Initial State** in the app is set to Stopped. |
