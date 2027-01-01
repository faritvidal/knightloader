# Backups

A backup is one file with everything KnightLoader holds: settings, accounts, the download list, the history, rules, scripts and the pairing. Your downloaded files are not in it.

## Back up by hand {#download}

1. Open **Settings > General** and find the **Automatic backups** card.
2. Click **Download backup**.

With a password set, the file is locked with it. Without one, stored passwords, keys and the pairing stay out. The download list goes in either way, and its links can contain personal keys, so set a password before you download a backup.

## Back up by schedule {#automatic}

1. On the same card, switch on **Back up automatically**.
2. Set the **Interval** in days, the time and how many backups to **Keep**.
3. Pick a **Folder**, best on another disk. Left empty, it is `backups` in the data folder.

![The Automatic backups card with the interval, the time, the number to keep and the folder.](assets/screenshots/backups-card.png)

KnightLoader deletes only the oldest backups it made itself, never other files in the folder. **Sign-ins** decides whether passwords and keys are part of the backups. A backup that failed shows under **Settings > Health & diagnostics** and is tried again an hour later.

## Restore a backup {#restore}

1. Open **Settings > General** and click **Upload backup**.
2. Pick the file. For a locked one, enter the password that was set when it was made.
3. Read what the restore replaces and confirm.
4. Restart KnightLoader.

!!! warning
    A restore replaces everything this instance holds and cannot be undone.

## Good to know {#good-to-know}

- A backup keeps its password, even when you change yours later.
- A backup without passwords leaves the passwords of this instance alone where it has the same entry. The window lists what you have to enter again.
- Passkeys are never part of a backup.
- If the backup comes from a paired instance, the restored one takes its place in the group. Switch the old one off afterwards.
- A file ending in `.zip.sealed` comes from an old version. It needs the `KL_APP_KEY` of the instance that made it.
- To move to a new machine, you can also [copy the data folder](security.md#move).
