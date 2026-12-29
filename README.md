# Whipcrack

Whipcrack plays your Apple Music library in a classic skinned window. It runs on macOS, Linux and Windows.

![The player, equalizer and playlist windows](screenshot.png)

- Play albums, favorite albums and playlists from your library
- Load classic Winamp 2 skins (`.wsz`)
- Use a 10-band equalizer with presets, and a spectrum analyzer
- Dock the windows to each other

## Install

You need Google Chrome and an Apple Music subscription.

On macOS, use Homebrew:

```sh
brew install --cask leandrorosa/tap/whipcrack
```

On Linux and Windows, download the archive from the [releases](https://github.com/leandrorosa/whipcrack/releases). These two builds are new and need testing.

The macOS app has no Apple signature. The cask removes the quarantine flag, so macOS does not check the app when it opens. If you download the zip instead, run this after you unpack it:

```sh
xattr -dr com.apple.quarantine Whipcrack.app
```

## Use

At the first start, sign in to Apple Music in the Chrome window that opens. Whipcrack then moves that window off screen and plays through it.

Right-click a window for the menu. Drop a `.wsz` file on a window to load a skin.

| Key | Action |
|---|---|
| `Z` `X` `C` `V` `B` | Previous, play, pause, stop, next |
| `S` / `R` | Shuffle / repeat |
| `L` / `A` / `P` | Favorite albums / all albums / playlists |
| `J` | Find a track in the queue |
| `E` | Equalizer window |
| Left, right | Seek 5 seconds |
| Up, down | Volume, or move in the playlist |

Set `WHIPCRACK_CHROME` to the path of Chrome if Whipcrack does not find it.

## Build

You need Go. The app uses no cgo.

```sh
cd desktop
go run .
go test .
node --test page.test.mjs
```

## License

MIT. See [LICENSE](LICENSE). The libraries inside the app have [their own licenses](THIRD_PARTY_LICENSES).

## Disclaimer

Whipcrack is not affiliated with Apple or Winamp. Apple Music is a trademark of Apple Inc.
