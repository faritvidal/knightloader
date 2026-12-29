# Getting links in

Everything you want to download starts in the link collector. Paste a link there, or pick another way in from this table.

| Way in | What it takes | More |
|---|---|---|
| Paste or drop | Links, a whole text, files | [Paste or drop](#paste) |
| Container file | `.txt`, `.dlc`, `.rsdf`, `.ccf` | [Container files](#containers) |
| Link protector | Filecrypt and Keeplinks pages | [Filecrypt and Keeplinks](#protectors) |
| Web page | Every file the page links to | [Collect the files of a page](#pages) |
| Watched folder | Link lists, containers, `.torrent`, `.nzb` | [Watched folder](#watch) |
| Browser extension | Links, downloads and videos from your browser | [Browser tools](browser-tools.md) |
| Click'n'Load | The CnL button on a website | [Click'n'Load](clicknload.md) |
| Torrents | Magnet links and `.torrent` files | [Torrents](torrents.md) |
| Usenet | `.nzb` files | [Usenet](usenet.md) |
| Subscriptions | Feeds, channels and searches | [Subscriptions](subscriptions.md) |
| Sonarr and Radarr | What they grab | [Sonarr and Radarr](sonarr-radarr.md) |
| Seedbox or NAS | FTP, SFTP and WebDAV links | [Seedboxes](#seedboxes-ftp-sftp-webdav) |

Video links work like any other. yt-dlp fetches them in the quality you pick.

## Paste or drop {#paste}

1. Open **Link collector**.
2. Paste your links into the field, or drop text or a file onto it.
3. For a package name, a folder or a password, open **Options**.
4. Click **Add links**.

![The Options window with the package name, the folder and the fields for the archive and the link password.](assets/screenshots/getting-links-in-paste.png)

The text can be untidy. KnightLoader finds links inside a sentence and joins one that a mail program broke across two lines. Links that could not be added are listed below with the reason.

If the hoster asks for a password, enter it as **Link password** under **Options**. The **Archive password** is for unpacking.

## Open a container file {#containers}

Click **Choose a file** and pick a `.txt`, `.dlc`, `.rsdf` or `.ccf`, or drop it onto the field. If it does not open, KnightLoader names the reason.

A `.dlc` needs a key that only the official builds carry. A build you made yourself cannot open one.

## Filecrypt and Keeplinks {#protectors}

Paste the page like any other link. A moment later its links arrive as one package.

| The page asks for | What happens |
|---|---|
| A captcha | It opens in the captcha window and the phone app, and your [captcha accounts](captchas.md) can answer it. |
| A password | KnightLoader tries the **Link password**, then your **Archive passwords**, then asks you up to three times. |
| A browser check or a Cutcaptcha | Click **Open the page** in the captcha window and get past it there. This works in the web interface only. |

## Collect the files of a page {#pages}

1. Open **Settings > Link collector** and switch on **Page crawler**.
2. Paste the address of the page.

Each file the page links to becomes a download of its own. A **Crawl depth** of 2 also opens the pages it links to.

## Use a watched folder {#watch}

1. Open **Settings > Link collector** and switch on **Watch folder**.
2. Enter the **Folder**, for example `/watch`. In a container it has to be a folder you mapped.
3. Drop a file into it.

It takes `.txt`, `.magnet`, `.crawljob`, `.torrent`, `.nzb` and the container files above. A `.crawljob` can carry the package name, the folder and the archive password.

| File name | Meaning |
|---|---|
| `films.txt.done` | Taken |
| `films.dlc.opening` | Being read. After a restart it is taken again. |
| `films.dlc` still there | KnightLoader could not open it. The log says why. |

An `.nzb` without a Usenet server or account stays there until you add one.

Keep the watched folder apart from the folders you download and unpack to. If one lies inside the other, a finished download or an unpacked file could add new links by itself, so KnightLoader refuses to save such a folder. That goes for the folders of a category, a [Packagizer rule](rules.md#packagizer), a subscription and a single download too. If you saved such a folder in an older version, it keeps working, and **Settings > Link collector** shows a notice.

## Torrents {#torrents}

Magnet links and `.torrent` files work without an account, see [Torrents](torrents.md).

## Usenet {#usenet}

`.nzb` files go to your Usenet servers or a debrid service, see [Usenet](usenet.md).

## Sonarr and Radarr {#sonarr-and-radarr}

They use KnightLoader as their download client, see [Sonarr and Radarr](sonarr-radarr.md).

## Seedboxes (FTP, SFTP, WebDAV) {#seedboxes-ftp-sftp-webdav}

A seedbox is a rented server that downloads torrents for you. KnightLoader fetches the finished files from it, and from any other FTP, SFTP or WebDAV server such as a NAS.

1. Open **Accounts** and click **Own server**.
2. Enter the **Hostname** as it appears in the links, for example `seedbox.example.net`.
3. Pick the **Protocol** and check the **Port**. If you paste a whole link as the hostname, both fill in by themselves.
4. Enter **Username** and **Password** and click **Save**.
5. Paste a link to a file or a folder into the link collector:

    ```text
    sftp://seedbox.example.net/downloads/
    ```

![The window Add a seedbox with the hostname, protocol, port, username and password.](assets/screenshots/getting-links-in-seedbox.png)

A folder link adds every file in it, subfolders included.

| Good to know | |
|---|---|
| Links | `ftp://`, `ftps://`, `sftp://`, `webdav://` and `webdavs://`. WebDAV is access to files over a web address. Once you stored a WebDAV login for a server and port, KnightLoader signs in with it for `https://` links too and reads their folders. |
| Two services on one server | Add a login for each. A login is only used for its own protocol and port, so the password never reaches another program on the same server. FTP and FTPS on one port share a login. |
| Logins from older versions | A login saved without a protocol works for the whole server, `https://` links included, until the first download finishes. From then on it belongs to the protocol and port of that download. |
| Password in the link | Refused, because it would end up in the download list in plain text. |
| Wrong password | Shows on the download once it starts. For a folder link you see a single entry in place of the files in it. Save the right password under **Accounts** and paste the link again. |
| Outside your network | With a stored login, `ftp://` is fetched encrypted and `webdav://` is refused. Use `webdavs://`. |
| Public FTP servers | Need no login. |
| SFTP says "host key changed" | The server shows another SSH key than the first time. If you rebuilt it, click **Forget SSH key** on its entry under **Accounts** and start the download again. If not, do not click it, and ask whoever runs the server whether they changed the key. Another machine may be posing as your server. |

## Sites that want their own headers {#headers}

Some sites hand over a file only with a certain referrer, a cookie or a basic sign-in. A header profile stores those headers for one site.

1. Open **Settings > Network** and click **Add a profile** under **Header profiles**.
2. Enter a **Profile name** and paste the page's address as **Site**.
3. Under **Headers**, enter each **Name** and **Value**, for example `Referer` and `https://forum.example.org/`.
4. Click **Save profile**.

The headers go along with every download from exactly that address. A subdomain, another port or `http` in place of `https` needs a profile of its own. KnightLoader stores the values encrypted, never shows them again, and does not pass them on when the site redirects elsewhere.
