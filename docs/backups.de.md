# Sicherungen

Eine Sicherung ist eine Datei mit allem, was KnightLoader speichert: Einstellungen, Konten, Download-Liste, Verlauf, Regeln, Skripte und Kopplung. Deine heruntergeladenen Dateien sind nicht dabei.

## Von Hand sichern {#download}

1. Öffne **Einstellungen > Allgemein** und such die Karte **Automatische Sicherungen**.
2. Klick auf **Sicherung herunterladen**.

Hast du ein Passwort gesetzt, ist die Datei damit gesperrt. Ohne Passwort bleiben gespeicherte Passwörter, Schlüssel und die Kopplung draußen. Die Download-Liste ist immer dabei, und ihre Links können persönliche Schlüssel enthalten. Vergib deshalb ein Passwort, bevor du eine Sicherung herunterlädst.

## Nach Zeitplan sichern {#automatic}

1. Schalte auf derselben Karte **Automatisch sichern** ein.
2. Stell unter **Abstand** die Tage ein, dann die Uhrzeit und unter **Behalten** die Zahl der Sicherungen.
3. Wähl einen **Ordner**, am besten auf einer anderen Platte. Lässt du das Feld leer, ist es `backups` im Datenordner.

![Die Karte Automatische Sicherungen mit Abstand, Uhrzeit, Zahl der Sicherungen und Ordner.](assets/screenshots/backups-card.png)

KnightLoader löscht nur die ältesten Sicherungen, die es selbst angelegt hat, nie andere Dateien im Ordner. Ob Passwörter und Schlüssel mit in die Sicherungen kommen, legst du mit **Zugangsdaten** fest. Eine fehlgeschlagene Sicherung steht unter **Einstellungen > Zustand & Diagnose**, und KnightLoader versucht es eine Stunde später noch einmal.

## Eine Sicherung einspielen {#restore}

1. Öffne **Einstellungen > Allgemein** und klick auf **Sicherung hochladen**.
2. Wähl die Datei. Ist sie gesperrt, gib das Passwort ein, das beim Sichern galt.
3. Lies, was ersetzt wird, und bestätige.
4. Starte KnightLoader neu.

!!! warning "Achtung"
    Eine eingespielte Sicherung ersetzt alles, was diese Instanz hat. Das lässt sich nicht rückgängig machen.

## Gut zu wissen {#good-to-know}

- Eine Sicherung behält ihr Passwort, auch wenn du deins später änderst.
- Bei einer Sicherung ohne Passwörter behält diese Instanz ihre eigenen, soweit sie denselben Eintrag hat. Das Fenster listet auf, was du neu eingeben musst.
- Passkeys sind nie in einer Sicherung.
- Stammt die Sicherung von einer gekoppelten Instanz, nimmt die wiederhergestellte deren Platz in der Gruppe ein. Schalte die alte danach ab.
- Eine Datei mit der Endung `.zip.sealed` stammt von einer alten Version. Sie braucht den `KL_APP_KEY` der Instanz, die sie angelegt hat.
- Für den Umzug auf ein neues Gerät kannst du auch [den Datenordner kopieren](security.md#move).
