# Navidap Guide

[Back to README](../README.md)

## Build

Requires Go 1.25 or later.

```sh
make build
```

## Configure

Create a private starter config with `./navidap --init`. On Linux this creates `$XDG_CONFIG_HOME/navidap/config.json`, or `~/.config/navidap/config.json` when that variable is unset. On other platforms it uses Go's user config directory. Use `--config /path/config.json` to choose another file. An explicitly selected config must exist. The init command never overwrites an existing file.

Edit the config to set your username and the existing SD-card folder:

```json
{
  "server": "https://music.example.com",
  "username": "your-user",
  "destination": "/media/you/ECHO/Navidap",
  "playlist": "DAP",
  "filename_format": "{song_name}"
}
```

The optional `password` field can store your password, but `NAVIDROME_PASSWORD` keeps it out of the file. On Unix, all config files must be private: `chmod 600 /path/config.json`. Config files must contain one JSON object with known fields. Do not commit real config files or credentials. The app does not load `.env` files.

Settings follow this order, highest priority first: command-line flags, environment variables, config file, defaults. Supported variables are `NAVIDROME_URL`, `NAVIDROME_USERNAME`, `NAVIDROME_PASSWORD`, `NAVIDAP_DEST`, and `NAVIDAP_FILENAME_FORMAT`. An explicitly set empty variable also overrides config. There is no password command-line flag. Use HTTPS unless you deliberately use a trusted local network. Token authentication does not make plain HTTP secure.

```sh
export NAVIDROME_URL='https://music.example.com'
export NAVIDROME_USERNAME='your-user'
# Set NAVIDROME_PASSWORD through your shell or password manager.
# Bash example that avoids putting the password in shell history:
read -r -s -p 'Navidrome password: ' NAVIDROME_PASSWORD
printf '\n'
export NAVIDROME_PASSWORD
```

The URL must be the Navidrome base URL, including any installation subpath, but not `/rest`. Redirects are refused; use the final server URL. Your account needs access to the playlist and permission to download files.

## First Sync

Mount the SD card, confirm the mount path, and create a dedicated folder on it. Navidap requires this folder to exist and does not mount, format, or eject cards. Check that the card is actually mounted before each run; an existing directory alone is not proof that the card is present.

```sh
mkdir -p /media/you/ECHO/Navidap

# Preview only. Does not download audio or write files.
./navidap sync --dest /media/you/ECHO/Navidap

# Download additions, then remove songs that left the playlist.
./navidap sync --dest /media/you/ECHO/Navidap --apply
```

The first sync downloads all playlist songs into this folder. Navidap does not identify or adopt files from an earlier manual export. Keep the old export separate until you have checked playback and the new folder; remove old copies yourself when ready. Later syncs download only new, missing, or size-changed songs. Duplicate occurrences of the same track use one file.

## Interactive Selection

```sh
./navidap
# Or override the configured card folder:
./navidap --dest /media/you/ECHO/Navidap
```

The terminal interface opens before contacting Navidrome or checking the card. Press Enter to load the playlist, review changes, then press Enter and `y` to apply. Additions and renames start selected; removals start unchecked. Navidap never edits the Navidrome playlist.

### Card Picker

Press `c` on home to find likely card mounts. On Linux, this reads mounted paths under `/media`, `/run/media`, and `/mnt`; on macOS, it lists folders under `/Volumes`. Other platforms use manual path entry. Detection is a convenience, not proof that a path is an SD card, writable, or still mounted. Check the path before syncing.

Use Up/Down to move, Enter or Right to open a folder, and `s` to use the current folder for this run. An existing real `Navidap` folder is opened first when you enter a volume. Backspace or Left goes up (at the volume root, back to the mount list). `r` refreshes the mount list, `d` switches to manual entry, and Escape returns home without changing the destination. Symlink folders and hidden folders are not offered. No mounting, formatting, folder creation, configuration save, or card writes occur while browsing. The usual sync review and confirmation still follow.

### Controls

| Key | Action |
| --- | --- |
| `c` on home | Find a card and browse folders |
| `d` on home | Edit the destination for this run |
| Up/Down or `j`/`k` | Move one song |
| Left/Right or Page Up/Down | Jump up/down a screen |
| Home/End | First/last change |
| Space | Toggle the focused change |
| `a` / `n` | Select all / none |
| `s` | Cycle artist-, album-, and year-first sorting |
| Enter, then `y` | Review confirmation, then apply |
| `n` during confirmation | Return to selection |
| Escape | Back; during an operation, cancel and wait, then return home |
| `q`, Ctrl+C | Quit; during an operation, cancel and wait for a safe stop |

In the destination editor, Enter accepts the path, Escape discards the edit, Ctrl+U clears, and Backspace deletes. The edit affects only this run, not saved configuration. Paths are literal: `~` and environment variables are not expanded. The folder must already exist; the editor does not create it. `q` is normal text inside the editor; Ctrl+C quits.

Songs initially sort by artist, year, album, disc, and track number. Missing metadata sorts last. Sorting affects only the display and preserves the focused song and selected changes. Removal rows without music metadata stay at the end. Left/Right also page through duplicate versions.

The table shows song, artist, album, and year when space permits; wide screens add focused metadata. Long names are clipped by display width, including Japanese titles. Windows smaller than 40 columns or 14 rows pause selection and confirmation until resized; quit remains available. Syncing has a status screen but no per-file download progress.

Only one configured playlist is supported. This selects proposed sync changes, not arbitrary music on the card. `./navidap sync` offers a read-only command-line preview; `./navidap sync --apply` applies all proposed changes without interactive selection. `--apply` is only accepted by `sync`.

Selections apply to this run only. Unchecked removals stay managed on the card and appear again next time. Unchecked additions are offered again next time. An empty playlist still requires `--allow-empty` before the removal screen can open. Do not modify the destination while reviewing; the app checks it again before applying selected changes.

## Filenames And Renaming

`filename_format` defaults to `{song_name}`. The original audio extension is added automatically, so `My Song` becomes `My Song.flac`. There is no added track number or hash prefix. The title comes from Navidrome metadata; a number that is part of the actual title is not stripped.

Supported placeholders are `{song_name}`, `{artist}`, `{album}`, and `{id}`. For example, use `{artist} - {song_name}` or `{song_name} - {id}`. Override config for one run with `--filename-format '{artist} - {song_name}'`.

Preview shows renames for songs previously downloaded with hash filenames or another format. Apply them with `navidap sync --apply` or select them in the TUI. Renames reuse the existing audio without downloading it again. Missing or changed-size audio still needs downloading. An unchecked rename keeps the old name.

Unsafe filename characters are replaced with underscores; long names are shortened. Subdirectories are not supported. If two playlist songs produce the same filename, including differences in letter case alone, the TUI first asks you to choose one version, showing artist, album, and ID. No suffix or number is added. Choices apply to the current run and do not edit Navidrome; you choose again next run. The normal sync confirmation still follows. CLI `sync` refuses unresolved collisions; use the TUI or add `{artist}`, `{album}`, or `{id}` to distinguish filenames. Existing files and filenames owned by other tracks also block a rename or download. If a different version already owns the chosen filename on the card, this release refuses to replace it; retain that version or explicitly remove the old managed version in a separate sync before switching. Case-only renames need an intermediate format, such as `{song_name} temp`, followed by the final format.

## Monthly Use

1. Update the `DAP` playlist in Navidrome.
2. Mount the card and check the preview.
3. Run `navidap sync --apply`, or select and confirm changes in the TUI.
4. Safely eject the card through your operating system.

```sh
./navidap sync --dest /media/you/ECHO/Navidap
./navidap sync --dest /media/you/ECHO/Navidap --apply
```

Use `--playlist 'Another name'` for another playlist, or `--playlist-id ID` if several playlists share a name. Each server, account, and playlist needs its own destination folder. An empty playlist cannot remove existing songs unless you also pass `--allow-empty`.

## Safety And Limits

- A `.navidap.json` manifest records which files Navidap owns. Do not edit or delete it. Only manifest-listed audio files can be removed. Other files remain untouched.
- Filename templates change only filenames, not embedded tags. Artist, album, and title remain in the original audio. Player tag browsing is not yet tested on a real Snowsky Echo. No M3U playlist is generated. Old version-1 hash manifests are accepted and upgraded to version 2 on apply; older versions of Navidap cannot read the upgraded manifest.
- Downloads go into temporary files, are checked against the server's size when available, and are renamed after completion. Each completed song is saved to the manifest, so most interrupted runs can resume without another full copy. Additions finish before removals begin. A failed sync is not an all-or-nothing transaction.
- A power loss or manifest write failure between an audio rename and its manifest checkpoint can leave an untracked audio file. Navidap refuses to overwrite it. Inspect and move that file out of the folder before retrying. A crash can also leave `.navidap-*.tmp` files; remove these only when no sync is running. A crash between a rename and its manifest checkpoint can leave the manifest pointing to the old name; inspect and restore the old name before retrying. These operations are not a power-loss-proof transaction.
- An apply run creates `.navidap.lock`. Concurrent cooperating syncs are blocked. After a crash, remove that directory only after confirming no sync process is active. Do not edit the destination while syncing.
- File existence and size determine whether a song needs downloading. Changes that keep the same track ID and size are not detected. Full audio hashing would require reading every song each time. A changed file extension for the same ID requires a new destination.
- This is a manual tool, not a scheduler. The TUI selects proposed sync changes; it is not a browser for arbitrary untracked music or a saved per-song playlist filter.

## Development

```sh
make test
go vet ./...
go build ./...
```

Tests use temporary directories and a local fake Subsonic server. They check previews, incremental downloads, removals, empty-playlist protection, source binding, invalid manifests, symlink rejection, failed downloads, token authentication, and the full command-line flow. They do not contact a real Navidrome server or an SD card.

API references: [getPlaylists](https://opensubsonic.netlify.app/docs/endpoints/getplaylists/), [getPlaylist](https://opensubsonic.netlify.app/docs/endpoints/getplaylist/), and [download](https://opensubsonic.netlify.app/docs/endpoints/download/).
