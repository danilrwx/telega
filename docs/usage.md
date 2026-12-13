# Using Telega

[Install Telega](../README.md#install) and run `~/.local/bin/telega --demo` to try the keyboard controls offline.

## Chats and search

| Keys | Action |
| --- | --- |
| `F1` | The keys for where you are: among the chats, in a chat, or writing. Any key closes the list |
| `j` / `k`, `l` / `h` | Move, open, and go back |
| `R` in the chat list | Refresh |
| `Ctrl+N` / `Ctrl+P` | Switch chats |
| `f` in the chat list | Filter unread chats |
| `Tab` / `Shift+Tab` in the chat list | Move between Chats, Archive, and Telegram folders |
| `L` | Open a Telegram username or paste a `t.me` chat or invite link |
| `Ctrl+K` | Find a chat by its display name or `@username`, including archived chats |
| `?` / `Ctrl+F` | Search this chat or topic / all chats |
| `Tab`, `Shift+Tab` in search | Change the scope or cycle through messages, photos, files, links, and voice messages |
| `Enter`, `PgDn` in search | Search or open a result, then load more results as needed |

Press `Enter` with an empty query in a media filter to browse its results. History loads in pages in chats, forum topics, and channel comments.

Press `x` on a chat to pin or unpin it, toggle its notifications, or copy its public link if it has one. Inside a chat, the same menu lists pinned messages and lets you pin or unpin the selected message. Choose a pin with `Enter` to jump to it.

To join a chat opened by its public link, press `j`, then confirm with `y`. Private invites ask for confirmation directly. Looking up or opening a chat does not join it.

### Open `tg://` links from a browser on Linux

On Linux with `xdg-mime` (from `xdg-utils`), the installer automatically makes Telega the default `tg://` handler.

```sh
curl -fsSL https://raw.githubusercontent.com/danilrwx/telega/main/scripts/install.sh | sh
```

For a local build, install the desktop entry from the repository, then set Telega as the default handler for `tg://`. The desktop session must be able to find `telega` on its `PATH`. If it cannot, replace `telega` in the `Exec=` line with the absolute path to your binary before setting the default.

```sh
install -Dm644 contrib/telega.desktop "${XDG_DATA_HOME:-$HOME/.local/share}/applications/telega.desktop"
xdg-mime default telega.desktop x-scheme-handler/tg
xdg-mime query default x-scheme-handler/tg
```

The browser launches a new terminal session. Telega supports `tg://resolve?domain=USERNAME` and `tg://join?invite=TOKEN`; joining still requires confirmation. You can also run `telega --open 'tg://resolve?domain=USERNAME'` directly. This does not route regular `https://t.me` links from the browser into Telega.

## Compose and attach

| Keys | Action |
| --- | --- |
| `i`, `Esc` | Start writing or leave the composer and keep the draft |
| `Ctrl+J`, `Enter` | Add a line or send |
| `Ctrl+A` / `Ctrl+E` | Move to the start / end of the current line |
| `Ctrl+W` | Delete the word to the left without joining lines |
| `Ctrl+G` | Remove the reply target without clearing the draft |
| `Ctrl+X` | Open the draft in `$VISUAL`, `$EDITOR`, or Vim |
| `Ctrl+V` | Paste text or a desktop screenshot |
| `a` / `Alt+A` | Pick a file from the chat or composer |
| `Alt+T` / `Ctrl+T` in the picker | Create a text attachment in your editor |
| `Ctrl+O` in the composer | Open the draft’s attachments |

Drafts stay on this computer and reopen with their chat or topic. The composer grows up to half the window.

In the file picker, choose with the arrows, complete paths with `Tab`, and open a folder or attach a file with `Enter`. For text attachments, enter a filename with an extension so your editor can detect its type. `Enter` accepts the default `message.txt`.

In the draft attachment list, use `a` to add, `e` to edit a copy, `d` to remove, or `Enter` to open.

![The file picker showing completion results and a selected Markdown file](demo-file-picker.png)

## Channel comments

Select a channel post marked `[c] Comments` and press `c` to open its discussion. Press `i` to write a comment on the post, or select a comment and press `r` to reply to it. Press `Enter` to send. Replies to comments appear indented, and `J` jumps to the message they reply to. Press `h` or `Esc` outside the composer to return to the post.

## Polls

Select a poll and press `Enter` to view options and results. Use `Space` to select answers in multiple-choice polls and `Enter` to vote. Use `r` to refresh results and `x` to retract your vote when Telegram allows it.

## Media and reactions

- **Gallery** — `V` opens the chat’s full media history. `Tab` switches between media, files, links, music, and voice messages. Move with the arrows or `hjkl`, load older items with `PgDn`, open with `Enter`, or jump to the message with `g`.
- **Copy** — `y` copies the text of the selected message and `Y` the link to it, where its chat gives messages links: channels and the groups built on them.
- **Photos and attachments** — `o` opens the selected attachment. For an image preview, press `o` again to open the system viewer or `Esc` to close it. Video details appear when Telegram provides them. Downloads are cached under `${XDG_CACHE_HOME:-$HOME/.cache}/telega/attachments`.
- **Reactions** — `z` opens quick reactions, `←` / `→` browse reactions already on the message, and `Tab` opens the catalog. Choose with `Enter` and choose again to remove. `Shift+Z` shows who reacted when Telegram provides the list. `Ctrl+O` previews an available custom emoji in the catalog.

Kitty and Sixel terminals can show inline attachments, gallery thumbnails, avatars, and custom reactions. Telega detects graphics in Kitty and Foot. Use `TUI_GRAPHICS=sixel` to select Sixel explicitly or `TUI_GRAPHICS=off` to disable graphics. Sixel in tmux requires support from both tmux and the outer terminal. In Foot, enabling `set -g allow-passthrough on` and `set -g focus-events on` in tmux lets inline images bypass its small Sixel cache. Telega repaints them when the pane regains focus.

## Voice messages

| Keys | Action |
| --- | --- |
| `Alt+S` in a chat | Attach a picture of a part of the screen (Wayland) |
| `Alt+V` | Record from the default microphone |
| `Enter` / `Alt+V`, `Esc` while recording | Keep the recording as a draft or discard it |
| `o` in chat or `Enter` in the gallery or draft | Play a voice recording |
| `Alt+P`, `Alt+Shift+P` | Pause or resume, or stop |
| `Alt+R` | Open Telegram’s transcript of a sent voice message |

Press `Enter` again after recording to send. To listen first, open draft attachments with `Ctrl+O`. During the current session, completed transcripts also appear below the voice message. Telegram generates the text subject to the account’s transcription limits. Scroll long transcripts with `j` / `k` or `PgUp` / `PgDn`.

Recording and playback need FFmpeg with PulseAudio support, including PipeWire’s PulseAudio service. Recording also needs FFmpeg’s libopus encoder.

## Settings and tmux

Open settings with `S`, move with `j` / `k` or the arrows, and change the selected setting with `Enter`. You can choose a full-width chat, show or hide names and avatars in direct messages, and right-align outgoing messages. Choices persist between sessions. Press `h` to return to the chat list.

Interface colors come from the terminal’s ANSI palette and follow changes to that palette immediately, without restarting Telega. Selection uses reverse video. A text console, seen directly or through tmux, gets text reaction labels; `TELEGA_REACTIONS=emoji` or `text` chooses by hand. Desktop integration supports clipboard images, system openers, and notifications where available. With bell monitoring enabled, tmux can highlight windows with new Telegram alerts.

Set `TUI_CHAT_STATUS_FILE` to a path in an existing directory to publish `unread mentions` for a status bar. The counts cover the loaded dialog page, regardless of filters, and include chats marked unread manually. Telega updates the file while running, including when tmux is detached, and removes it when status is unavailable or on normal exit. With status publishing enabled inside tmux, Telega marks messages read automatically only when its pane is active in an attached session.

`Ctrl+C` once is a step back, as `Esc` is; twice in a row it quits. Set `TUI_QUIT_COMMAND` for a client kept running behind a terminal multiplexer: `q` and `Esc` in the chat list then run that command in place of quitting. With `TUI_QUIT_COMMAND='tmux detach-client'` they close the tmux popup Telega is shown in, and it goes on receiving messages and counting what is unread.

## Proxy

Open **Settings → Proxy** with `S`, or press `F2` before signing in. Choose **SOCKS5** or **MTProto**, then enter the server, port, and credentials (optional for SOCKS5). Alternatively, choose **Import Telegram proxy link** and paste a `tg://socks`, `tg://proxy`, `https://t.me/socks`, or `https://t.me/proxy` link. Opening a supported proxy link in Telega also lets you review it before saving.

Turn **Use proxy** on and select **Save**. Telega reconnects without restarting. To go back to a direct connection, turn **Use proxy** off and save; Telega keeps the proxy details. When the proxy is on, Telega does not fall back to a direct Telegram connection if the proxy fails. The proxy does not route update checks or links opened in a browser.

Proxy credentials are masked in the editor and stored unencrypted in an owner-only file at `${XDG_CONFIG_HOME:-$HOME/.config}/telega-proxy/settings.json`.

## Account and data

Telega connects to Telegram over MTProto through [gotd](https://github.com/gotd/td). It stores credentials and the reusable session in private files under `${XDG_DATA_HOME:-$HOME/.local/share}/telega`. Notifications can show the sender or chat but omit the message text.

See [CONTRIBUTING.md](../CONTRIBUTING.md) to build or cross-compile for the Pomera DM250. Telega is licensed under [Apache 2.0](../LICENSE).

## Updates

Release builds check for a newer version in the background at startup. The update dialog offers **Install update**, **Later**, and **Don't show again**. Later asks again on the next launch; Don't show again disables automatic prompts. Development builds and the offline demo do not check for updates.

Installation verifies the release archive's SHA-256 checksum and the downloaded binary's version before replacing the executable. Restart the client after installation. A failed update keeps the previous binary.

Manual checks and installation remain available even after disabling prompts:

```sh
telega --check-update
telega --update
```
