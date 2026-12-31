# Click'n'Load

Manche Webseiten haben einen Click'n'Load-Knopf, der alle ihre Links mit einem Klick an deinen Downloadmanager übergibt. Der Knopf ruft immer Port 9666 auf dem Rechner auf, auf dem dein Browser läuft. Was du brauchst, hängt deshalb davon ab, wo KnightLoader läuft.

| KnightLoader läuft | Du brauchst |
|---|---|
| als Desktop-App auf demselben Rechner | [sonst nichts](#same-computer) |
| auf einem Server, einem NAS oder in einem Container | [die Browser-Erweiterung](#other-machine) oder die Bridge |
| irgendwo, und du surfst auf einem Android-Handy | [den Schalter in der Android-App](#phone) |

## Auf demselben Rechner {#same-computer}

1. Öffne **Einstellungen > Linksammler** und sieh nach, ob in der Karte **Linkeingang** der Schalter **Click'n'Load** an ist.
2. Klick auf der Webseite auf den Knopf. Die Links erscheinen im [Linksammler](link-collector.md).

![Die Karte Linkeingang mit eingeschaltetem Click'n'Load, das auf 127.0.0.1:9666 lauscht.](assets/screenshots/clicknload-switch.png)

Der Schalter gilt bis zum nächsten Neustart. Soll Click'n'Load dauerhaft aus bleiben, setz [`KL_CNL=0`](configuration.md).

## Auf einem anderen Rechner {#other-machine}

Port 9666 des Servers freizugeben hilft nicht, weil der Knopf deinen Server nie aufruft. Nimm die Browser-Erweiterung:

1. [Installiere und verbinde sie](browser-tools.md#extension).
2. Schalte auf ihrer Einstellungsseite **Click'n'Load-Knöpfe abfangen** ein und erlaub den Zugriff auf alle Webseiten. So ein Knopf kann auf jeder Seite sitzen.
3. Klick auf der Webseite auf den Knopf und wähl die Instanz.

Ohne Erweiterung erledigt das die Bridge. Starte KnightLoader auf dem Rechner mit dem Browser und gib ihm die Adresse deiner Instanz mit:

```sh
knightloader -bridge http://nas:8749
```

Hinter einem Proxy mit Pfad nimmst du die ganze Adresse:

```sh
knightloader -bridge https://example.com/kl
```

Die Bridge lädt selbst nichts herunter und läuft, bis du sie beendest. Hat deine Instanz ein Passwort, nimm die Erweiterung.

Ein Container im Host-Netzwerk kann mit `KL_CNL=9666` selbst lauschen. Das hilft aber nur einem Browser auf derselben Maschine wie der Container.

## Auf einem Android-Handy {#phone}

1. Öffne in der KnightLoader-App **Einstellungen > Downloads** und schalte in der Karte **Click'n'Load** den Schalter **Links von Webseiten annehmen** ein.
2. Tipp auf der Webseite auf den Knopf. Fragt der Browser, ob die Seite mit anderen Apps auf dem Gerät sprechen darf, erlaub es.
3. Tipp auf die Benachrichtigung und wähl die Instanz.

Nach einem Neustart des Handys öffnest du die App einmal, damit sie wieder lauscht.

Die App und die Browser-Erweiterung lassen Links in dein Heimnetz weg, etwa `http://192.168.1.5/file.zip`, außer die Webseite mit dem Knopf liegt auch in deinem Heimnetz.

## Von Hand prüfen {#check}

Führ das auf dem Rechner mit dem Browser aus, während KnightLoader oder die Bridge läuft. In der Windows PowerShell tippst du `curl.exe` statt `curl`.

```sh
curl http://127.0.0.1:9666/jdcheck.js
```

Die Antwort ist `jdownloader=true;`. Der nächste Befehl fügt einen Testlink hinzu und antwortet mit `success`:

```sh
curl -X POST http://127.0.0.1:9666/flash/add --data-urlencode "urls=https://example.com/file.bin" --data-urlencode "package=Test"
```

## Es klappt nicht {#problems}

| Was du siehst | Ursache | Lösung |
|---|---|---|
| Der Schalter ist ausgegraut | KnightLoader läuft in einem Container, dessen Port 9666 dein Browser nicht erreicht | Nimm [die Erweiterung](#other-machine) |
| Am Schalter steht, dass ein anderes Programm den Port belegt | Ein anderer Downloadmanager läuft | Beende ihn oder schalte dort Click'n'Load aus |
| Die Webseite zeigt keinen Knopf, und der erste Test schlägt fehl | Auf diesem Rechner lauscht nichts | Starte KnightLoader oder die Bridge, oder nimm die Erweiterung |
| Der Test klappt, aber der Knopf tut nichts | Der Browser lässt die Webseite nicht an deinen Rechner (Private Network Access) | Erlaub es, wenn der Browser fragt. In der Netzwerkansicht der Entwicklerwerkzeuge muss die `OPTIONS`-Anfrage mit `Access-Control-Allow-Private-Network: true` zurückkommen |
| Nur eine https-Seite schafft es nicht | Die Seite ruft einen Namen statt `127.0.0.1` auf. Browser erlauben einer https-Seite nur die Adresse selbst | Nimm die Erweiterung |
| Der Browser meldet einen Cross-Origin-Fehler | Auf Port 9666 antwortet ein anderes Programm. KnightLoader lässt dort jede Webseite zu | Beende dieses Programm |
| Die Erweiterung sagt, der Knopf nutzt ein altes verschlüsseltes Format | Die Erweiterung kann dieses Format nicht öffnen, die Desktop-App von der Download-Seite aber schon | Schalte Click'n'Load in der Erweiterung aus und klick auf den Knopf, während die Desktop-App läuft |

Der Port ist nur für deinen eigenen Rechner offen. Click'n'Load kennt kein Passwort, deshalb öffnet KnightLoader ihn nie zum Netzwerk.

## Zwei KnightLoader auf einem Rechner {#two}

Port 9666 kann nur ein Programm belegen, und wer zuerst startet, bekommt ihn. Öffne auf dem anderen **Einstellungen > Linksammler** und klick auf **Übernehmen**.

Das geht, wenn beide [gekoppelt](connecting.md#twelve-words) sind. Sonst schaltest du Click'n'Load erst auf dem einen aus und dann auf dem anderen ein.
