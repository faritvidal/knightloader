# Fehlerbehebung

Sieh zuerst unter **Einstellungen > Zustand & Diagnose** nach. Dort prüft KnightLoader die Ordner, die Programme, das Netzwerk und die Konten und sagt dir, was nicht stimmt.

## Dein Problem finden {#find}

| Problem | Das hilft |
|---|---|
| Die Seite öffnet sich nicht | [Die Seite öffnet sich nicht](#page) |
| Dateien gehören dem falschen Benutzer, oder es lässt sich nichts schreiben | [Rechte der Ordner](#permissions) |
| Ein Download schlägt fehl oder wartet | [Ein Download startet nicht](#waiting) |
| Ein Hoster lehnt die Anmeldung ab | [Wenn eine Anmeldung nicht klappt](accounts.md#login-not-accepted) |
| Jedes Mal kommt ein Captcha | [Captchas](captchas.md) |
| Ein Video hat nur eine Qualität oder schlägt fehl | [Videos](#videos) |
| Ein Torrent startet nicht | [Torrents](#torrents) |
| Click'n'Load tut nichts | [Click'n'Load: Es klappt nicht](clicknload.md#problems) |
| Handy oder Erweiterung verbindet sich nicht | [Verbinden](connecting.md#relay) |
| Sonarr oder Radarr meldet einen Fehler | [Sonarr und Radarr](sonarr-radarr.md#help) |
| Ich habe das Passwort vergessen | [Passwort vergessen](security.md#forgotten) |

## Die Seite öffnet sich nicht {#page}

- Prüf, ob der Container läuft und der Port freigegeben ist: `docker ps` zeigt `0.0.0.0:8749->8749/tcp`.
- Sieh ins Log: `docker logs knightloader`.
- Hinter einem Reverse-Proxy öffnest du `http://<host>:8749` direkt. Klappt das, liegt es am Proxy, siehe [Hinter einem Reverse-Proxy](installing.md#behind-a-reverse-proxy).

## Rechte der Ordner {#permissions}

Der Container läuft als Benutzer und Gruppe 1000 oder mit den Werten aus `PUID` und `PGID`. Kann er in einen Ordner nicht schreiben, steht im Log der passende `chown`-Befehl für den Host. Auf Unraid sind `PUID=99`, `PGID=100` und `UMASK=000` üblich.

Welcher Benutzer und welche Maske gelten, zeigt **Einstellungen > Zustand & Diagnose**.

## Ein Download startet nicht {#waiting}

Zeig in der Liste auf den Zustand, dann siehst du den Grund. Die häufigsten:

| Grund | Das hilft |
|---|---|
| Die Warteschlange ist gestoppt oder pausiert | Klick in der oberen Leiste auf **Wiedergabe**. |
| Das Volumen eines Kontos ist aufgebraucht | Warte oder füg ein zweites Konto hinzu. KnightLoader macht von selbst weiter. |
| Kein Konto kann den Link laden, und Free-Downloads sind aus | [Erlaub Free-Downloads](accounts.md#free-downloads) oder füg ein Konto hinzu. |
| Der Hoster lässt dich warten | KnightLoader zählt herunter und startet von selbst. |
| Die Platte ist voll | Schaff etwas Platz. |

Ist ein Download fehlgeschlagen, lies [Einen fehlgeschlagenen Download wiederholen](downloads.md#retry).

## Videos {#videos}

- Aktualisier zuerst yt-dlp: **Einstellungen > Info**, **Komponenten aktualisieren**.
- Ohne Deno bietet YouTube weniger Qualitäten an. Ob es da ist, siehst du auf derselben Seite unter **Komponenten**.
- Ein Video für Mitglieder oder Erwachsene braucht deine Anmeldung, siehe [Mit deinem Browser anmelden](accounts.md#browser-sign-in).
- Ein Video, das in deinem Land gesperrt ist, kann über einen Proxy laufen, siehe [Wenn ein Video bei dir gesperrt ist](subscriptions.md#blocked).

## Torrents {#torrents}

KnightLoader bringt sein eigenes qBittorrent mit. Ob es läuft, zeigt **Einstellungen > Info** unter **Komponenten**. Fehlt es, konnte KnightLoader es beim ersten Start nicht herunterladen. Prüf, ob das Gerät GitHub erreicht, und starte KnightLoader neu.

## Einen Fehler melden {#bug-report}

1. Öffne **Einstellungen > Info** und klick auf **Fehlerbericht**. Du bekommst eine ZIP-Datei.
2. Öffne ein [Issue](https://github.com/junkerderprovinz/knightloader/issues/new/choose) und häng sie an.

In der Datei stehen Angaben zu deinem System, die Einstellungen ohne Passwörter und das Log. Sieh sie vorher durch, denn im Log können Namen von Dateien stehen, die du heruntergeladen hast.
