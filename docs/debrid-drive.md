# Debrid drive

The debrid drive shows what is on your debrid accounts as a read-only network drive. Plex or Jellyfin can stream from it without downloading anything first. It works with TorBox, Real-Debrid, AllDebrid, Premiumize.me and Debrid-Link.

## Switch it on {#on}

1. Open **Settings > Integrations** and switch on **Debrid drive**.
2. Under **Settings > Security**, create an API token with **Read only**.
3. Copy the **rclone configuration** from the card and put your token in it.

![The Debrid drive card with its address and the rclone configuration.](assets/screenshots/debrid-drive-card.png)

Each account is a folder with one folder per download:

```text
dav/
  TorBox/
    Some Movie (2024)/
      Some.Movie.2024.1080p.mkv
  Real-Debrid/
    ...
```

## Mount it with rclone {#rclone}

1. Add the configuration to `rclone.conf`. `rclone config file` prints where that file is.

    ```ini
    [knightloader]
    type = webdav
    url = http://192.168.1.10:8749/dav/
    vendor = other
    bearer_token = your-read-token
    ```

2. Check that rclone sees your accounts:

    ```sh
    rclone lsd knightloader:
    ```

3. Mount the drive:

    ```sh
    rclone mount knightloader: /mnt/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G
    ```

`--allow-other` lets Plex or Jellyfin read the mount. The cache keeps up to 20 GB on disk, so jumping back does not fetch the same part again.

Other WebDAV clients take the token as the password, with any user name. The login password does not work here.

### On Unraid {#on-unraid}

1. Install the **rclone** plugin from Community Applications.
2. In the Unraid terminal, run `rclone config file` and paste the configuration into that file.
3. Create a script in the **User Scripts** plugin that runs at array start. The mount point can be any folder, such as `/mnt/remotes/debrid`:

    ```sh
    rclone mount knightloader: /mnt/remotes/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G --daemon
    ```

4. In the Plex or Jellyfin template, add a path for `/mnt/remotes/debrid` and set its access mode to **Read Only - Slave**. Without it the container only sees an empty folder.
5. Add a library that points at that path.

### With Docker {#with-docker}

```yaml
services:
  rclone:
    image: rclone/rclone
    command: >
      mount knightloader: /data --read-only --allow-other
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G
    volumes:
      - ./rclone:/config/rclone
      - /mnt/debrid:/data:rshared
    devices:
      - /dev/fuse
    cap_add:
      - SYS_ADMIN
    security_opt:
      - apparmor:unconfined
    restart: unless-stopped
```

Put `rclone.conf` into `./rclone`. Mount `/mnt/debrid` into Plex or Jellyfin with `:rslave` at the end of the volume.

## Good to know {#limits}

| | |
|---|---|
| New downloads | Show up after five minutes at most, plus rclone's own five. Change the first with **Refresh listings every**. |
| Previews and intro detection | Read whole files from the service. Switch them off for this library if your service counts traffic. |
| Deleting and renaming | Not possible. Delete on the service's website. |
| Real-Debrid | Shows the newest 100 torrents and leaves out those it packed into archives. Played files appear in its Downloads list. |
| TorBox | Shows up to 1000 of each kind of download. |

## When it does not work {#help}

| What you see | What to check |
|---|---|
| 404 | **Debrid drive** is switched off. |
| 401 or 403 | The token is wrong, or it cannot read. |
| 502 | The service could not deliver the file. The reason is in the log. |
| Wrong paths behind a reverse proxy | A proxy that strips the path has to send it in `X-Forwarded-Prefix`. |
