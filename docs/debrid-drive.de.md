# Debrid-Laufwerk

Das Debrid-Laufwerk zeigt als schreibgeschütztes Netzlaufwerk, was auf deinen Debrid-Konten liegt. Plex oder Jellyfin können davon streamen, ohne vorher etwas herunterzuladen. Es funktioniert mit TorBox, Real-Debrid, AllDebrid, Premiumize.me und Debrid-Link.

## Einschalten {#on}

1. Öffne **Einstellungen > Anbindungen** und schalte **Debrid-Laufwerk** ein.
2. Erstell unter **Einstellungen > Sicherheit** ein API-Token mit **Nur lesen**.
3. Kopier die **rclone-Konfiguration** von der Karte und setz dein Token ein.

![Die Karte Debrid-Laufwerk mit ihrer Adresse und der rclone-Konfiguration.](assets/screenshots/debrid-drive-card.png)

Jedes Konto ist ein Ordner, und darin hat jeder Download seinen eigenen:

```text
dav/
  TorBox/
    Some Movie (2024)/
      Some.Movie.2024.1080p.mkv
  Real-Debrid/
    ...
```

## Mit rclone einhängen {#rclone}

1. Trag die Konfiguration in die `rclone.conf` ein. Wo diese Datei liegt, zeigt `rclone config file`.

    ```ini
    [knightloader]
    type = webdav
    url = http://192.168.1.10:8749/dav/
    vendor = other
    bearer_token = your-read-token
    ```

2. Prüf, ob rclone deine Konten sieht:

    ```sh
    rclone lsd knightloader:
    ```

3. Häng das Laufwerk ein:

    ```sh
    rclone mount knightloader: /mnt/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G
    ```

Mit `--allow-other` dürfen Plex oder Jellyfin das Laufwerk lesen. Der Cache behält bis zu 20 GB auf der Platte. Springst du zurück, wird derselbe Teil also nicht noch einmal geholt.

Andere WebDAV-Programme nehmen das Token als Passwort, der Benutzername ist beliebig. Dein Anmeldepasswort funktioniert hier nicht.

### Auf Unraid {#on-unraid}

1. Installier das Plugin **rclone** aus den Community Applications.
2. Führ im Unraid-Terminal `rclone config file` aus und füg die Konfiguration in die angezeigte Datei ein.
3. Leg im Plugin **User Scripts** ein Skript an, das beim Start des Arrays läuft. Einhängen kannst du das Laufwerk in jedem Ordner, zum Beispiel in `/mnt/remotes/debrid`:

    ```sh
    rclone mount knightloader: /mnt/remotes/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G --daemon
    ```

4. Füg in der Vorlage von Plex oder Jellyfin einen Pfad für `/mnt/remotes/debrid` hinzu und stell seinen Zugriffsmodus auf **Read Only - Slave**. Sonst sieht der Container nur einen leeren Ordner.
5. Leg eine Bibliothek an, die auf diesen Pfad zeigt.

### Mit Docker {#with-docker}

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

Leg die `rclone.conf` in `./rclone` ab. Bei Plex oder Jellyfin bindest du `/mnt/debrid` als Volume ein und hängst `:rslave` ans Ende.

## Gut zu wissen {#limits}

| | |
|---|---|
| Neue Downloads | Erscheinen nach höchstens fünf Minuten, dazu kommen die fünf Minuten von rclone. Die ersten fünf änderst du mit **Listen neu laden alle**. |
| Vorschaubilder und Intro-Erkennung | Lesen ganze Dateien vom Dienst. Schalte sie für diese Bibliothek ab, wenn dein Dienst den Traffic zählt. |
| Löschen und umbenennen | Geht hier nicht. Lösch auf der Website des Dienstes. |
| Real-Debrid | Zeigt die neuesten 100 Torrents und lässt die weg, die es in Archive gepackt hat. Abgespielte Dateien tauchen dort in der Liste Downloads auf. |
| TorBox | Zeigt von jeder Art Download bis zu 1000. |

## Wenn es nicht klappt {#help}

| Du siehst | Das prüfst du |
|---|---|
| 404 | **Debrid-Laufwerk** ist ausgeschaltet. |
| 401 oder 403 | Das Token ist falsch oder darf nicht lesen. |
| 502 | Der Dienst konnte die Datei nicht liefern. Der Grund steht im Log. |
| Falsche Pfade hinter einem Reverse-Proxy | Schneidet der Proxy den Pfad ab, muss er ihn in `X-Forwarded-Prefix` mitschicken. |
