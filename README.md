# Navidap

Sync a Navidrome playlist to an SD card. Copy what changed, not your whole library.

Built for a simple routine: update your `DAP` playlist, plug in your card, review the changes, and sync.

- **Incremental.** Download new, missing, or size-changed songs. Reuse audio when renaming files.
- **Review first.** Select additions, renames, and removals before confirming. Removals start unchecked.
- **Music-focused.** Sort by artist, album, or year. Choose between versions with the same song name.
- **Original files.** Keep source audio and tags, with song-name filenames and no added hash or number.

## Quick Start

Requires Go 1.25+, a Navidrome account with download permission, and a mounted SD card.

```sh
make build
./navidap --init
```

Edit the generated config. On Linux, the default is `~/.config/navidap/config.json` (or `$XDG_CONFIG_HOME/navidap/config.json`):

```json
{
  "server": "https://music.example.com",
  "username": "your-user",
  "destination": "/media/you/ECHO/Navidap",
  "playlist": "DAP",
  "filename_format": "{song_name}"
}
```

Provide the password through `NAVIDROME_PASSWORD`, or the optional `password` config field. Keep the config private (`chmod 600` on Unix). See [configuration](docs/guide.md#configure) for password setup and other platforms.

Make sure the card is mounted and the dedicated destination folder exists, then launch:

```sh
./navidap
```

Press Enter to load the playlist. Select changes, press Enter to review the confirmation, then `y` to sync. Safely eject the card through your operating system when finished.

**Before your first sync:** use a separate folder from any manual export. Navidap does not adopt existing audio. Only files recorded in its manifest can be removed; other files stay untouched. Original audio must be supported by your player. No transcoding or M3U generation is included.

## Controls

| Key | Action |
| --- | --- |
| `c` on home | Find a mounted card and browse its folders |
| `d` on home | Type a destination for this run |
| Up/Down or `j`/`k` | Move one song |
| Left/Right | Jump up/down one screen |
| Space | Toggle a change |
| `s` | Cycle artist, album, and year sorting |
| Enter, then `y` | Review and confirm sync |
| Escape | Go back; safely stop active work and return home |
| `q` / Ctrl+C | Quit, waiting for active work to stop |

In the card picker, Enter opens a folder and `s` uses the current folder. An existing `Navidap` folder is opened first when available. Detection suggests mount locations, not a guarantee that a device is an SD card. Nothing is mounted, created, or written while browsing. Destination edits are not saved. In the editor, Enter accepts, Escape discards, and Ctrl+U clears. Use a terminal of at least 40 columns by 14 rows. [All controls and selection behavior](docs/guide.md#interactive-selection).

## Command Line

```sh
./navidap sync          # Read-only preview
./navidap sync --apply  # Apply all proposed changes
```

Use `--dest /path/to/folder` to override the destination. Use `--playlist 'Name'` or `--playlist-id ID` to choose another playlist; each server, account, and playlist needs its own destination folder.

## Documentation

- [Configuration and credentials](docs/guide.md#configure)
- [First sync and existing exports](docs/guide.md#first-sync)
- [Filenames, renames, and duplicate versions](docs/guide.md#filenames-and-renaming)
- [Safety, interruption recovery, and limits](docs/guide.md#safety-and-limits)

A sync is not an all-or-nothing transaction: completed changes remain after cancellation. Keep the card connected until the operation stops. Do not edit the destination or its `.navidap.json` manifest while syncing.

## Development

```sh
make build
make test
make check
```

Tests use temporary folders and a local fake server, not your Navidrome library or SD card. [Test coverage and API references](docs/guide.md#development).

## License

[MIT](LICENSE).
