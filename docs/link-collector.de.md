# Linksammler

Jeder Link, den du hinzufügst, wartet zuerst hier. KnightLoader sieht nach, wie die Datei heißt, wie groß sie ist und ob es sie noch gibt. Heruntergeladen wird erst, wenn du startest.

## Deine Links prüfen {#check}

1. Öffne den **Linksammler**, füg deine Links in das Feld ein, einen pro Zeile, und klick auf **Links hinzufügen**. Die anderen Wege stehen unter [Links hinzufügen](getting-links-in.md).
2. Sieh zu, wie sich die Spalte **Status** füllt. Kann nichts einen Link herunterladen, bleibt er mit dem Grund in der Liste.
3. Willst du nur bestimmte Zustände sehen, öffne den Filterpfeil im Spaltenkopf **Status** und wähl **Online**, **Offline** oder **Nicht prüfbar**.
4. Willst du alle Links einer Seite entfernen, klick auf den kleinen Pfeil neben dem Spaltentitel **Hoster**. Es öffnet sich ein Fenster mit allen Seiten aus deiner Liste. Am Ende der Zeile klickst du auf **Die Links von … auswählen**, dann mit der rechten Maustaste auf einen markierten Link und auf **Entfernen**. Willst du nur die Links einer Seite sehen, klick im Fenster auf ihren Namen. **Zurücksetzen** im selben Fenster zeigt wieder alle Links.

![Der Linksammler mit dem Feld für neue Links, zwei Paketen und dem Knopf „Alle starten“.](assets/screenshots/link-collector-list.png)

Mit einem Rechtsklick auf einen Link und **Erneut prüfen** fragst du noch einmal nach. **Alle prüfen** im Menü der leeren Fläche unter der Liste macht das für jeden Link. Mit **Aufräumen > Offline entfernen** im selben Menü wirfst du die toten hinaus.

## Ordner oder Paket ändern {#change}

Bei neuen Links klickst du vor **Links hinzufügen** auf **Optionen**. Dort legst du Paket, Ziel, Kategorie, Priorität und Passwörter für den ganzen Stapel fest.

Stehen die Links schon in der Liste, klick sie oder ihr Paket mit der rechten Maustaste an:

| Du möchtest | Wähl |
|---|---|
| sie woanders speichern | **Download-Ordner festlegen** |
| sie woanders entpacken | **Entpack-Ordner festlegen** |
| sie einer Kategorie zuordnen | **Kategorie** |
| sie in einem Paket sammeln | **In ein Paket verschieben** |
| dem Paket oder der Datei einen anderen Namen geben | **Umbenennen** |
| einen auslassen | **Deaktivieren** |

[Regeln](rules.md) nehmen dir das jedes Mal ab.

## Die Downloads starten {#start}

Klick auf **Alle starten**. Sollen nur einige starten, wähl sie aus, klick mit der rechten Maustaste und nimm **Starten**.

Sind Links offline oder schon in deiner Liste, fragt ein Fenster, was mit ihnen passieren soll. Die anderen starten so oder so.

![Das Fenster „Welche Links sollen starten?“ mit einer Auswahl für Offline-Links und einer für Links, die schon da sind.](assets/screenshots/link-collector-start-question.png)

Setz den Haken bei **Nicht mehr nachfragen**, damit deine Antwort dauerhaft gilt. Ändern kannst du sie unter **Einstellungen > Linksammler** mit **Offline-Links beim Starten** und **Doppelte Links beim Starten**.

## Links von selbst starten lassen {#auto-start}

1. Öffne **Einstellungen > Linksammler** und schalte **Hinzugefügte Links sofort starten** ein.
2. Stell **Warten vor dem automatischen Bestätigen** ein. So viel Zeit hast du, um einen Stapel durchzusehen. Bei 0 geht es sofort los.

Für jeden Stapel läuft oben rechts ein Countdown. Mit **Countdown anhalten** bleiben seine Links im Linksammler. Offline-Links und doppelte bleiben ebenfalls dort, es sei denn, du hast für sie eine andere Antwort gewählt.

## Die Qualität eines Videos wählen {#quality}

Aus einem Video-Link werden bis zu fünf Zeilen: Video, Ton, Vorschaubild, Untertitel und Beschreibung. Zeilen, die du nicht brauchst, kannst du deaktivieren oder entfernen.

1. Warte, bis in der Spalte **Variante** die Qualitäten stehen.
2. Wähl in der Videozeile ein Format und eine Qualität, zum Beispiel **MP4 (H.264)** und **1080p**.
3. Wähl in der Tonzeile ein Format und eine Bitrate. Die Formate unter **Umwandeln in** bietet die Seite nicht an, dafür wandelt KnightLoader den Ton um.

![Ein Video im Linksammler mit seinen Zeilen und den Menüs für Format und Qualität in der Spalte „Variante“.](assets/screenshots/link-collector-quality.png)

Soll die Auswahl für alle Links einer Seite gelten, klick auf das Zahnrad am Paket. Es öffnet die **Variantenvorgaben** für diese Seite.

## Doppelte Links und Mirrors {#duplicates}

Denselben Link ein zweites Mal lehnt KnightLoader immer ab und sagt es dir. Ein anderer Link zur selben Datei ist ein Mirror. Was mit Mirrors passiert, bestimmt die Karte **Kopien derselben Datei** unter **Einstellungen > Linksammler**:

| Einstellung | Was sie macht |
|---|---|
| **Wann zwei Links dieselbe Datei sind** | **Gleicher Name und gleiche Größe**, solange du nichts änderst. **Nie** schaltet die Prüfung ab. |
| **Kopie behalten statt verwerfen** | Mirrors bleiben deaktiviert als Reserve in der Liste. |
| **Bei Ausfall auf die Kopie umschalten** | Eine Reservekopie springt ein, wenn der erste Link endgültig gescheitert ist. |
| **Schon heruntergeladene Links ablehnen** | Vergleicht neue Links auch mit deinem Download-Verlauf. Downloads, die du aus der Liste entfernt hast, zählen nicht. |

Reservekopien können auch [einen Download beschleunigen](downloads.md#sources).

## Einen abgelehnten Link zurückholen {#rejected}

Ein Link wird abgelehnt, wenn der [Linkfilter](rules.md#filter) oder die Liste der gesperrten Tracker ihn aussortiert oder wenn du ihn schon heruntergeladen hast. Verloren ist er nicht: Ein Hinweis über der Liste zeigt jeden davon mit seinem Grund.

![Der Hinweis auf abgelehnte Links, jeder mit seinem Grund und einem Knopf zum Wiederherstellen.](assets/screenshots/link-collector-rejected.png)

- **Wiederherstellen** nimmt einen Link doch noch in die Liste auf. Hast du ihn schon heruntergeladen, heißt der Knopf **Trotzdem herunterladen**.
- **Alle wiederherstellen** holt sämtliche Links zurück.
- **Leeren** löscht sie aus dem Hinweis.
