# Passwort und Verschlüsselung

Ein einziges Passwort schützt KnightLoader. Du brauchst es bei der Anmeldung, es verschlüsselt, was KnightLoader speichert, und es sperrt die Sicherungen.

## Das Passwort setzen oder ändern {#password}

1. Öffne **Einstellungen > Sicherheit**.
2. Klick auf der Karte **Passwort** auf **Passwort setzen** oder **Ändern**.
3. Gib es ein und klick auf **Passwort speichern**.

Jede Länge geht, ab 12 Zeichen ist es schwer zu erraten. Mit **Passwort entfernen** nimmst du es wieder weg. Dann ist alles lesbar, was KnightLoader speichert, und deine Wiederherstellungscodes sind ungültig.

**Anmeldung verlangen** legt fest, ob Besucher das Passwort eingeben müssen. Ist das aus, kann jeder KnightLoader benutzen, der es erreicht. Die Daten bleiben trotzdem verschlüsselt.

## Was verschlüsselt ist {#encryption}

| Verschlüsselt | Lesbar |
|---|---|
| Einstellungen, gespeicherte Zugangsdaten und Schlüssel | die Dateien, die du herunterlädst |
| Verlauf, Datenbanken und Logs | die Liste der Torrents in qBittorrent |
| | das Profil des Browsers für Anmeldungen |
| | die Symbole der Hoster |

Kopiert jemand den Datenordner, etwa über eine Sicherung, kann er die linke Spalte nicht lesen.

Startet KnightLoader auf demselben Gerät neu, öffnet es seine Daten selbst. Meldet die Karte **Verschlüsselung** „Der Schlüssel liegt offen“, hat das Gerät nichts, womit sich der Schlüssel sperren lässt. Eine Kopie des Ordners ist dann lesbar.

## Wiederherstellungscodes {#recovery-codes}

Ein Wiederherstellungscode öffnet die Daten, wenn das Passwort weg ist.

1. Öffne **Einstellungen > Sicherheit** und such die Karte **Verschlüsselung**.
2. Klick auf **Codes erstellen**. Du bekommst fünf.
3. Speicher sie in deinem Passwortmanager oder schreib sie auf Papier. Du siehst sie nur dieses eine Mal.

Jeder Code gilt einmal, und neue Codes ersetzen die alten.

!!! warning "Achtung"
    Ohne Passwort und ohne Code kann niemand die Daten auf einem anderen Gerät öffnen.

Die Zwei-Faktor-Authentifizierung hat eigene Codes. Sie ersetzen bei der Anmeldung deine Authenticator-App und öffnen keine Daten.

## Zwei-Faktor-Codes und Passkeys {#two-factor}

Beides findest du unter **Einstellungen > Sicherheit**, sobald ein Passwort gesetzt ist.

- Die **Zwei-Faktor-Authentifizierung** fragt nach dem Passwort noch nach einem sechsstelligen Code aus einer Authenticator-App. Dazu gehören eigene Wiederherstellungscodes für den Tag, an dem das Handy weg ist.
- Über **Passkey hinzufügen** meldest du dich mit Fingerabdruck, Gesicht oder einem Sicherheitsschlüssel an. Passkeys brauchen einen Hostnamen mit HTTPS und funktionieren nicht mit einer IP-Adresse.

## Passwort vergessen {#forgotten}

1. Klick auf der Anmeldeseite auf **Passwort vergessen?**. KnightLoader schreibt einen Code an eine Stelle, die nur der Besitzer des Geräts lesen kann:

    | Installation | Wo der Code steht |
    |---|---|
    | Container | im Log des Containers, zum Beispiel mit `docker logs knightloader` |
    | Unraid | Tab **Docker**, KnightLoader-Symbol, **Logs** |
    | Dienst unter Linux | `journalctl -u knightloader` |
    | Desktop-App | `password-reset-code.txt` im Datenordner |

2. Gib den Code und ein neues Passwort ein. Der Code gilt 10 Minuten.

Das Zurücksetzen meldet alle ab und entfernt die Zwei-Faktor-Authentifizierung, alle Passkeys und alle API-Tokens. Diese Instanz bekommt außerdem neue Wörter für die Verbindung, also [verbinde dein Handy und deine anderen Geräte](connecting.md) neu. Was entfernt wurde, listet die Seite danach auf.

!!! warning "Achtung"
    Wer das Log des Containers lesen kann, kann auf diesem Weg die Instanz übernehmen. Das gilt auch für Log-Anzeigen wie Dozzle und für alles, was auf den Docker-Socket zugreift.

Deine Skripte und Ereignisprogramme bleiben, wie sie sind. Hatte vielleicht jemand anderes Zugriff, sieh sie durch.

## Auf ein anderes Gerät umziehen {#move}

1. Stopp KnightLoader und kopier den Datenordner auf das neue Gerät.
2. Starte KnightLoader dort.
3. Gib einmal das Passwort oder einen Wiederherstellungscode ein.

Bis dahin warten die Downloads. Auch ein neues Mainboard zählt als neues Gerät, ebenso ein Container, bei dem du `--user` hinzufügst oder weglässt. Der Code von **Passwort vergessen?** hilft hier nicht.

## Die Desktop-App sperren {#desktop-lock}

Klick unter **Fenstersperre** auf **Jetzt sperren** oder überlass es **Sperren bei Untätigkeit**. Downloads laufen weiter, solange das Fenster gesperrt ist. Die Handy-App und die Browser-Erweiterung warten, bis du am Computer entsperrst.

## Hinter einem Reverse-Proxy {#trusted-proxies}

Nach ein paar falschen Passwörtern lässt KnightLoader die Adresse warten, von der sie kamen. Hinter einem Reverse-Proxy haben alle Besucher dieselbe Adresse. Rät einer, müssen also alle warten.

1. Öffne **Einstellungen > Sicherheit** über den Proxy. Dann erscheint das Feld **Vorgeschaltete Proxys**.
2. Gib die Adresse deines Proxys ein, eine pro Zeile, zum Beispiel `172.18.0.5` oder `10.10.0.0/28`.

Trag nur Proxys ein, die du selbst betreibst. Ein Bereich darf höchstens sechzehn Adressen haben, das ist `/28` bei IPv4 und `/124` bei IPv6. Ist der Port von KnightLoader auch direkt freigegeben, lass das Gateway seines Docker-Netzwerks weg.

## Eine verschlüsselte Datei lesen {#unseal}

`knightloader unseal` gibt eine Datei aus dem Datenordner als lesbaren Text aus und ändert nichts:

```sh
docker exec knightloader knightloader unseal /data/settings.json
```

Auf einem Gerät, das die Daten nicht von selbst öffnet, setzt du `-it` hinter `docker exec` und gibst das Passwort oder einen Wiederherstellungscode ein.

## Zurück zu einer alten Version {#downgrade}

Versionen bis 3.2.0 können verschlüsselte Daten nicht lesen. Entfern das Passwort, bevor du eine davon installierst.
