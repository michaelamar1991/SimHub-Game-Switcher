# SimHub Game Switcher

<img src="icon.png" width="72" height="72" alt="SimHub Game Switcher icon">

A portable Windows tray app that selects the right game in SimHub when you start racing. SimHub still opens and positions your **native dashboard**. No dashboard URL, browser window, or installer required.

**[Download SimHubGameSwitcher.exe](https://github.com/michaelamar1991/SimHub-Game-Switcher/releases/latest)** from the release's Assets section. Windows 10 or 11 (x64) and an existing SimHub installation are required. The executable is unsigned.

| Game | When it switches |
| --- | --- |
| Assetto Corsa | When the actual game starts, not when you open Content Manager |
| Assetto Corsa EVO | When the game process starts |
| Automobilista 2 | When the game process starts |

## Get started

1. Save the EXE in a permanent folder and run it. Look for the teal-and-white arrows in the notification area, including under the **^** overflow. The helper starts SimHub if it's not running.
2. In SimHub, keep your existing Dash Studio saved monitor location and enable its dashboard auto-start for game start or connection, as available in your setup. To use a different dashboard per game, configure the game assignments in SimHub.
3. Start a solo session in one supported game and confirm SimHub selects the right title and shows it as connected. The right-click tray menu has **Status**, **Start SimHub now**, manual switch tests, and **Exit**.

**Start at sign-in (optional):** Press Win+R, enter `shell:startup`, and place a shortcut to the EXE in that folder. Remove the shortcut to opt out. If you're replacing an earlier Game Switcher build, quit it from the tray first; keep the same path and filename to reuse your shortcut.

## Troubleshooting

- **Can't find SimHub?** Start it once while the helper is running, or create `SimHubPath.txt` beside the switcher with the full path to `SimHubWPF.exe` on one line. Don't just paste the containing folder.
- **Game selected, dashboard didn't open?** Check SimHub's auto-start setting, saved monitor location, and assignment for that game. “Sent” means the command was launched; it does not confirm SimHub accepted it or is receiving telemetry.
- **Dashboard opens twice?** Quit the older Auto Dash helper if it's running alongside this app. Test with only one racing game open.

## Build from source

The app uses Go 1.22+ and the Windows API, with no third-party Go modules. From the repository root in PowerShell:

```powershell
go test ./...
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-H windowsgui -s -w" -o SimHubGameSwitcher.exe .
```

The checked-in Windows resource embeds the icon in the executable. The helper checks processes locally and calls SimHub's [documented command-line interface](https://github.com/SHWotever/SimHub/wiki/Command-line-interface). It doesn't send telemetry or control your dashboards directly. This is an independent utility and is not affiliated with SimHub.

To regenerate the icon resource after editing `icon.ico`:

```powershell
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico icon.ico -o icon_windows_amd64.syso
```
