# Link collector

Every link you add waits here first. KnightLoader looks up its name, size and whether it is still online, and nothing downloads until you start it.

## Check your links {#check}

1. Open **Link collector**, paste your links into the box, one per line, and click **Add links**. The other ways are in [Getting links in](getting-links-in.md).
2. Watch the **Status** column fill in. A link that nothing can download stays in the list with the reason.
3. To see only some states, open the filter arrow in the **Status** header and pick **Online**, **Offline** or **Could not be checked**.
4. To remove all links from one site, click the small arrow beside the column title **Host**. A window opens with every site in your list. At the end of the site's row, click **Select the links from …**, then right-click a selected link and choose **Remove**. To see only that site's links, click its name in the window. **Clear** in the same window shows all links again.

![The link collector with the box for new links, two packages of links and the button Start all.](assets/screenshots/link-collector-list.png)

Right-click a link and choose **Recheck** to ask again. **Check all**, in the menu of the empty space under the list, asks for every link. **Clean up > Remove offline** in the same menu throws the dead ones out.

## Change the folder or the package {#change}

For new links, click **Options** before **Add links**. There you set the package, destination, category, priority and passwords for the whole batch.

For links already in the list, right-click them or their package:

| You want to | Choose |
|---|---|
| Save them somewhere else | **Set download folder** |
| Unpack them somewhere else | **Set extraction folder** |
| Put them in a category | **Category** |
| Collect them in one package | **Move to a package** |
| Give the package or file another name | **Rename** |
| Leave one out | **Disable** |

[Rules](rules.md) do the same for you each time.

## Start the downloads {#start}

Click **Start all**. To start only some, select them, right-click and choose **Start**.

If some links are offline or already in your list, a window asks what to do with them. The others start either way.

![The window Which links should start?, with a choice for offline links and one for links that are already there.](assets/screenshots/link-collector-start-question.png)

Tick **Do not ask again** to keep your answer. You change it later under **Settings > Link collector**, with **Offline links when starting** and **Duplicate links when starting**.

## Start links by themselves {#auto-start}

1. Open **Settings > Link collector** and switch on **Start added links immediately**.
2. Set **Wait before confirming automatically**. This is your time to look a batch over. At 0 it starts at once.

Each batch counts down at the top right. **Stop the countdown** keeps its links in the link collector. Offline and duplicate links stay behind too, unless you chose another answer for them.

## Pick the quality of a video {#quality}

A video link becomes up to five rows: video, audio, thumbnail, subtitles and description. Disable or remove the rows you do not need.

1. Wait until the **Variant** column has read the qualities.
2. Pick a format and a quality on the video row, for example **MP4 (H.264)** and **1080p**.
3. On the audio row, pick a format and a bitrate. Formats under **Convert to** are not offered by the site, so KnightLoader converts the audio.

![A video in the link collector with its rows, and the format and quality menus in the Variant column.](assets/screenshots/link-collector-quality.png)

To set the same choice for every link from a site, click the gear on the package. It opens **Variant defaults** for that site.

## Duplicates and mirrors {#duplicates}

The same link twice is always refused, and a note says so. A different link to the same file is a mirror. The card **Copies of the same file** under **Settings > Link collector** decides about mirrors:

| Setting | What it does |
|---|---|
| **When two links count as the same file** | **Same name and same size** unless you change it. **Never** switches the check off. |
| **Keep the copy instead of dropping it** | Mirrors stay in the list, disabled, as spare copies. |
| **Switch to the copy when the download dies** | A spare copy takes over when the first link has failed for good. |
| **Reject links already downloaded** | Also compares new links with your download history. Downloads you removed from the list do not count. |

Spare copies can also [speed up a download](downloads.md#sources).

## Get a rejected link back {#rejected}

A link is rejected by the [link filter](rules.md#filter), by the list of banned trackers or because you already downloaded it. It is not lost: a notice above the list shows each one with its reason.

![The notice about rejected links, each with its reason and a button to restore it.](assets/screenshots/link-collector-rejected.png)

- **Restore** puts a link into the list after all. For one you already downloaded, the button says **Download anyway**.
- **Restore all** brings every one back.
- **Clear** deletes them from the notice.
