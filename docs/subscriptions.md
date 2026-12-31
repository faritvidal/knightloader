# Subscriptions

A subscription checks a feed, a channel or a search by itself and puts what is new into the link collector. You find them under **Settings > Downloads** in the **Subscriptions** card, and in the phone app under **Settings > Subscriptions**.

## Add a subscription {#add}

1. Click **Add subscription** and paste a link:

    | Link | What you get |
    |---|---|
    | RSS or Atom feed | New entries |
    | Web page, such as a blog or podcast | The feed it names, or a choice if it names several |
    | YouTube channel, `@handle` or playlist | **New videos only** or **Older videos too** |
    | Channel on another site yt-dlp can list | New videos, and older ones if you want |
    | Search on [MediathekViewWeb](https://mediathekviewweb.de/), copied from the address bar | New programmes from German, Austrian and Swiss broadcasters |

2. Click **Test** to see the first ten entries and why any would be skipped. Nothing is added.
3. Set the filters and folders you want.

![The Subscriptions card with a feed, a channel and a Mediathek search.](assets/screenshots/subscriptions-card.png)

The first check adds nothing and marks everything that is there as seen. For a channel, **Older videos** can bring in all of them, the last few, or those of the last days. Only the first check reads that setting.

## Choose what gets added {#filter}

| Setting | What it does |
|---|---|
| **Title filter** | Regular expression a title has to match, such as `(?i)interview` |
| **Exclude filter** | Regular expression that leaves a title out, such as `(?i)trailer` |
| **Shortest**, **Longest** | Length in minutes, 0 for no limit |
| **What to fetch** | Video, audio, subtitles and quality, or **Audio only** |
| **Also take what was downloaded before** | Takes repeats too. Otherwise they go to the rejected links. |
| **Starts on its own** | Downloads at once instead of waiting in the link collector |

!!! warning "Only for feeds you trust"
    With **Starts on its own**, whoever writes the feed can start downloads on your machine.

## Sort the files {#folders}

- **Package name**: **Entry title** gives every entry its own package. **Channel or show** puts everything into one package and folder, named after the subscription.
- **Library layout**: **Series** sorts videos for Jellyfin and Plex, with a season per year and an NFO file for each episode. It works for videos yt-dlp downloads, not for a Mediathek search.

```text
Show/Season 2026/Show - S2026E112701 - Title.mkv
```

The episode number is the month, the day and a counter for that day.

## Skip sponsor spots {#sponsorblock}

For YouTube videos, [SponsorBlock](https://sponsor.ajay.app/) knows where sponsor spots and intros are. KnightLoader can cut them out or mark them as chapters. Set the default in the **SponsorBlock** card of the yt-dlp settings, or choose **Own choice** in a subscription.

## Change how often it checks {#interval}

Set **Check every** in the subscription, 15 minutes by default. Every subscription is also checked when KnightLoader starts. **Status** shows the last check and what went wrong.

To pause a subscription without deleting it, turn off the switch in its row. Once you turn it on again, KnightLoader also picks up what appeared in the meantime, as long as the feed still lists it.

## Move feeds from another app {#opml}

**Import** adds the feeds of an OPML file from a feed reader or podcast app and skips those you already follow. **Export** saves yours. Mediathek searches and channels outside YouTube have no feed address and are left out. The phone app also leaves out private feeds, so export those from the web interface.

## When a video is blocked where you are {#blocked}

**Blocked here** means the broadcaster does not serve the video in your country. A connection from the right country helps:

1. Add a VPN under **Settings > Integrations**.
2. Under **What goes through the VPN**, switch on **yt-dlp and streams**. For a Mediathek search, switch on **Hosters and direct links**.

Without a VPN, a proxy works too. Files of a Mediathek search use the one under **Outbound connections** on the **Network** page. For yt-dlp, set `HTTP_PROXY` and `HTTPS_PROXY` in the server's environment.
