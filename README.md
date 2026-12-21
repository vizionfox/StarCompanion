<img src="assets/discord/logo.png" alt="" width="120">

# StarCompanion

[![Latest version](https://img.shields.io/github/v/release/vizionfox/StarCompanion?style=for-the-badge&labelColor=27343b&color=ffc552&label=version)](https://github.com/vizionfox/StarCompanion/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/vizionfox/StarCompanion/total?style=for-the-badge&labelColor=27343b&color=93cf8b)](https://github.com/vizionfox/StarCompanion/releases)
[![For Star Citizen Alpha 5.0](https://img.shields.io/badge/for_Star_Citizen-Alpha_5.0-6fc0dd?style=for-the-badge&labelColor=27343b)](#set-up)
[![Windows 10 and later](https://img.shields.io/badge/Windows-10_or_later-b9a2f2?style=for-the-badge&labelColor=27343b)](#limits)
[![Code under the MIT licence](https://img.shields.io/badge/code-MIT-e2a47e?style=for-the-badge&labelColor=27343b)](LICENSE)
[![Unofficial project](https://img.shields.io/badge/project-unofficial-f0828e?style=for-the-badge&labelColor=27343b)](#licence)

A free Windows companion app for Star Citizen. It reads the game's official
local telemetry and shows what you're doing, your ship's instruments and your
stats.

This project is unofficial and independent. It is neither endorsed nor
supported by Roberts Space Industries or Cloud Imperium Games.

## What it does

- Says what you're doing in plain words: flying, quantum travel, EVA, on foot,
  in a turret, downed.
- Shows your location, ship, speed, fuel, shields, hull and vital signs.
- Draws your session as a strip of activities, and adds up time per ship and
  place, quantum jumps, top speed, deaths and more.
- Shows a Discord card that you set up yourself, with a badge, two lines, a crew
  count and a live preview.
- Lists every live value the game sends, under **All live data**.

## Set up

1. Download the ZIP from
   [Releases](https://github.com/vizionfox/StarCompanion/releases), unpack it
   and start `StarCompanion.exe`. The program isn't code-signed, so Windows
   may warn you about an unknown publisher.
2. In Star Citizen, open **Options > Comms, FOIP, VR & Head Tracking** and
   scroll to the end.
3. Set **Game Telemetry** to **Yes**. Leave **Local Services Access** on
   **Local Only** and **Game Telemetry Actions** on **No**.
4. Click **Game Telemetry Passphrase** to copy it, and paste it into
   StarCompanion.

Closing the window ends the program.

### Discord

Set up your card in the **Discord** panel and tick **Show my card on Discord**.
It is off until you do. You need the Discord desktop app, and activity sharing
turned on in Discord's settings.

**Optional: a different name on your card.** The card says StarCompanion, and you
don't need to set up anything for that. To show another name:

1. Create an application with that name at
   [discord.com/developers](https://discord.com/developers/applications).
2. Copy its Application ID. It isn't a secret, but never share the client secret
   or a bot token.
3. Paste it under **Settings > Custom Discord application ID**.

Clear the box to go back to StarCompanion.

Your ship and location don't go to Discord. [Why](docs/discord.md).

## Limits

- Needs Star Citizen Alpha 5.0 and Windows 10 or later. A game patch can change
  the telemetry and break the app until it is updated.
- The game doesn't name the ship while you're a passenger, so neither can
  StarCompanion.
- The game doesn't say when you are down. StarCompanion goes by your health
  reaching 0, and by it coming back.
- StarCompanion only reads. It never triggers game actions, changes game files
  or touches the game's memory.

## Your data

| Data | Where it goes | How to delete it |
|---|---|---|
| Telemetry | Stays in memory on your PC | Close the app |
| Stats | `%AppData%\StarCompanion\stats.json` | **Settings > Delete all stats** |
| Passphrase | `%AppData%\StarCompanion\config.json`, encrypted for your Windows account | **Settings > Forget passphrase** |
| The Discord card you set up, and play time | The Discord app, if you turn it on; [Discord's privacy policy](https://discord.com/privacy) applies | Turn it off |

There is no server, account, analytics or update check. For support or privacy
questions, open an [issue](https://github.com/vizionfox/StarCompanion/issues).
Don't put your passphrase in one.

## Build

You need Go 1.24 or later. There are no other dependencies.

```
go test ./...
go build -ldflags "-H=windowsgui" -o dist/StarCompanion.exe .
```

To work without the game, run `python tools/mock_game.py` and use the
passphrase `test-passphrase`.

To release, run these in PowerShell with the new version number. The ZIP must
contain the licence files. The last command needs the
[GitHub CLI](https://cli.github.com).

```
go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=0.1.0" -o dist/StarCompanion.exe .
Compress-Archive -Force dist/StarCompanion.exe, README.md, LICENSE, licenses dist/StarCompanion-0.1.0-windows.zip
gh release create v0.1.0 dist/StarCompanion-0.1.0-windows.zip --title "StarCompanion 0.1.0" --notes "Unofficial and independent. Neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games."
```

After a game patch, replace the files in `proto/` with those of the matching
[SDK release](https://github.com/cig-oss/starcitizen-sdk/releases) and run
`python tools/gen_schema.py`.

## Licence

StarCompanion's code is under the [MIT licence](LICENSE). The telemetry schemas
belong to Cloud Imperium Games and have [their own terms](licenses/README.md).
The Discord badges use Material Design Icons by Pictogrammers, under Apache 2.0.
Star Citizen is a trademark of Cloud Imperium Games.
