# Sonarr und Radarr

Sonarr, Radarr und Prowlarr können ihre Downloads an KnightLoader schicken. Für Torrents sehen sie es als qBittorrent, für Usenet als SABnzbd.

## KnightLoader vorbereiten {#prepare}

1. Öffne **Einstellungen > Sicherheit**.
2. Schalte **Download-Client für Sonarr und Radarr** ein.
3. Klick unter **API-Tokens** auf **Token erstellen**, wähl **Hinzufügen und lesen** und klick auf **Erstellen**. Kopier das Token.

![Die Seite Sicherheit mit eingeschaltetem Download-Client für Sonarr und Radarr.](assets/screenshots/sonarr-radarr-switch.png)

Leg für jede App ein eigenes Token an. Dann kannst du eins widerrufen, ohne die anderen auszusperren.

## Für Torrents einrichten {#torrents}

1. Öffne in Sonarr oder Radarr **Settings > Download Clients** und füg **qBittorrent** hinzu.
2. Füll die Felder aus:

    | Feld | Sonarr | Radarr |
    |---|---|---|
    | Host | Adresse von KnightLoader | Adresse von KnightLoader |
    | Port | `8749` | `8749` |
    | URL Base | `api/qbittorrent` | `api/qbittorrent` |
    | Username | beliebiger Name, aber nicht leer | beliebiger Name, aber nicht leer |
    | Password | das API-Token | das API-Token |
    | Category | `tv-sonarr` | `radarr` |

3. Teste die Verbindung und speichere.

Zeigt deine Version bei qBittorrent ein Feld API Key, kannst du das Token dort eintragen und Username und Password leer lassen.

KnightLoader seedet bis zu den Zielen unter **Einstellungen > Torrents**, egal was der Indexer verlangt. Setz sie mindestens so hoch, wie deine Tracker es wollen, siehe [Torrents](torrents.md#seeding). Hört ein Torrent auf, bevor er Ratio oder Seedzeit seines Indexers erreicht hat, bleibt er in der Liste, bis du ihn entfernst.

Einen Torrent, der schon in deiner Liste steht, lehnt KnightLoader ab.

## Für Usenet einrichten {#usenet}

Das klappt auch mit DDL-Indexern, deren „NZB“ eine Liste von Links ist. Für echte `.nzb`-Dateien brauchst du einen Server oder ein Konto, siehe [Usenet](usenet.md).

1. Öffne in Sonarr oder Radarr **Settings > Download Clients** und füg **SABnzbd** hinzu.
2. Füll die Felder aus:

    | Feld | Sonarr | Radarr |
    |---|---|---|
    | Host | Adresse von KnightLoader | Adresse von KnightLoader |
    | Port | `8749` | `8749` |
    | URL Base | `api/sabnzbd` | `api/sabnzbd` |
    | API Key | das API-Token | das API-Token |
    | Category | `tv` | `movies` |

3. Teste die Verbindung und speichere.

Lässt sich ein Release nicht vollständig laden oder reparieren, steht es im Verlauf der App als fehlgeschlagen. Die App kann es dann sperren und ein anderes suchen.

## Wo die Dateien landen {#categories}

Die Kategorie in Sonarr oder Radarr ist die gleichnamige Kategorie in KnightLoader. Gibt es sie noch nicht, legt KnightLoader sie mit einem eigenen Ordner an. Darin bekommt jeder Download seinen Ordner:

```text
/downloads/tv/Show.S01E01.1080p.WEB
```

Ordner und Priorität einer Kategorie änderst du unter **Einstellungen > Regeln & Kategorien**. Eine Packagizer-Regel kann einem solchen Download eine andere Kategorie geben, aber die Dateien nicht aus diesem Ordner verschieben.

Ist **Remove Completed** an, räumen Sonarr und Radarr einen Download weg, sobald er importiert und das Seeden beendet ist. Mit einem Token für **Hinzufügen und lesen** bleibt er in der Liste von KnightLoader. Soll er samt seinen Dateien auch dort verschwinden, nimm ein Token mit **Vollzugriff**.

## Wenn es nicht klappt {#help}

| Was du siehst | Was du prüfst |
|---|---|
| 404 | Der Schalter unter **Einstellungen > Sicherheit** ist aus. |
| Ein Release kommt nicht an, und der Linksammler führt den Link als nicht hinzugefügt | Der Link führt in dein Heimnetz. Das dürfen nur Links, die du selbst hinzufügst. |
| Die Anmeldung wird abgelehnt | Das Token wurde widerrufen, ihm fehlt **Hinzufügen und lesen**, oder Username ist leer. |
| Ein pausierter Torrent lässt sich nicht fortsetzen oder ein unfertiger nicht löschen | Das Token braucht **Vollzugriff**. |
| Ein Download-Ordner aus der App wird abgelehnt | Das Token braucht **Vollzugriff**. Besser lässt du den Ordner leer und nimmst die Kategorie. |
| Torrents warten im Linksammler | In der App steht **Initial State** auf Stopped. |
