# Discord and telemetry

StarCompanion turns telemetry into a short status, such as "Flying a Drake
Cutlass Black" and "Daymar, Crusader". Today it shows that status only in its
own window.

Section 5 of the Star Citizen Developer Terms keeps telemetry on the player's
device unless CIG's documentation expressly permits a specific transfer and
the player enables it. The documentation doesn't mention Discord. Telemetry
put into other words still tells Discord the player's ship and place, so
StarCompanion treats it the same way.

What Discord gets for now:

- the card that you set up: badge, two lines, hover text, crew count and short
  status
- the time since StarCompanion saw the game start

Discord loads the logo and badges in `assets/discord` from this repository. Don't
rename or remove them, because released versions point to them.

`internal/discord` accepts only text from the player, and `App.presence` never
reads a telemetry frame. If CIG permits the transfer, the place to connect
`activity.Now` is `App.presence`. It must be off by default, and the player
must choose which parts to share. Please don't open a pull request for it
before CIG has given permission in writing.
