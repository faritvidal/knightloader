# Konfiguration

Fast alles stellst du in der Weboberfläche ein. Die Umgebungsvariablen hier sind für das, was vor dem Start feststehen muss. Keine davon ist Pflicht.

| Variable | Vorgabe | Bedeutung |
|---|---|---|
| `KL_ADDR` | `:8749` | Adresse und Port, unter denen KnightLoader erreichbar ist |
| `KL_BASE_PATH` | | Ordner, unter dem es hinter einem Reverse-Proxy liegt, z. B. `/kl`. Siehe [In einem Ordner einer anderen Seite](installing.md#subfolder) |
| `KL_DATA` | Konfigurationsordner des Benutzers | Datenordner mit den Einstellungen, den Konten, der Datenbank und dem Schlüssel. Im Container `/data` |
| `KL_CNL` | `9666` | Port für [Click'n'Load](clicknload.md) auf `127.0.0.1`, `0` schaltet es ab. Ein Container nutzt ihn nur, wenn die Variable gesetzt ist |
| `PUID` | `1000` | Benutzer, als der der Container läuft und dem seine Dateien gehören. Gilt nicht, wenn du ihn mit `--user` startest |
| `PGID` | `1000` | die Gruppe, wie bei `PUID` |
| `UMASK` | die des Containers, meist `022` | Rechte, die neuen Dateien und Ordnern entzogen werden, als oktale Maske. Für Unraid passt `000` |
| `KL_YTDLP` | wird selbst gefunden | Pfad zu yt-dlp. Eine Kopie, die KnightLoader selbst geholt hat, geht vor |
| `KL_DENO` | wird selbst gefunden | Pfad zu Deno, das yt-dlp für YouTube braucht |
| `KL_UNRAR` | wird selbst gefunden | Pfad zu UnRAR von RARLAB. Ohne UnRAR entpackt KnightLoader RAR-Archive mit Bordmitteln |
| `KL_SYSTEM_PROGRAMS` | | `1` nimmt yt-dlp, FFmpeg, Deno und UnRAR vom System und holt keines davon selbst. Der Schalter in der Linux-App hat Vorrang, sobald er einmal benutzt wurde |
| `KL_QBITTORRENT` | `1` | Mit `0` holt und startet KnightLoader kein qBittorrent. Torrents schlagen dann fehl |
| `KL_QBITTORRENT_RELEASES` | `junkerderprovinz/knightloader` | GitHub-Repository mit den Windows- und macOS-Versionen von qBittorrent, für einen Fork, der seine eigenen baut |
| `KL_PACKAGED` | | `1` für ein Linux-Paket, damit die App Updates der Paketverwaltung überlässt |
| `KL_TORBOX` | | API-Schlüssel für TorBox |
| `KL_ALLDEBRID` | | API-Schlüssel für AllDebrid |
| `KL_REALDEBRID` | | API-Token für Real-Debrid |
| `KL_DEBRIDLINK` | | API-Schlüssel für Debrid-Link |
| `KL_PREMIUMIZE` | | API-Schlüssel für Premiumize.me |
| `KL_OFFCLOUD` | | API-Schlüssel für Offcloud |

Bei einem Container setzt du sie mit `-e` oder in der Compose-Datei:

```yaml
    environment:
      TZ: Europe/Berlin
      PUID: 1000
      PGID: 1000
```

Die Schlüssel der Debrid-Dienste sind auf der Seite [Konten](accounts.md) besser aufgehoben. Dort werden sie verschlüsselt gespeichert und gelten ohne Neustart.

Für das Passwort gibt es keine Variable. `KL_APP_KEY` aus alten Versionen übernimmt KnightLoader beim ersten Start, danach kannst du sie entfernen.

## Jede Einstellung beim Namen {#advanced}

**Einstellungen > Erweitert** listet alle Einstellungen unter ihren internen Namen auf. Du kannst sie durchsuchen, ändern und sehen, welche von der Vorgabe abweichen. Einige wenige gibt es nur dort.

## Passwort vergessen {#a-forgotten-password}

Klick auf der Anmeldeseite auf **Passwort vergessen?** und lies den Code im Container-Log oder im Datenordner ab. Ein Code gilt 10 Minuten. Die einzelnen Schritte stehen unter [Passwort vergessen](security.md#forgotten).
