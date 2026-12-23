# wmux

A terminal multiplexer for weather. Each pane is a live, animated window onto a
different city, with the sun and moon at their actual position in that city's
sky and the moon in its actual phase.

![Four wmux panes showing a thunderstorm, a clear night, snow and fog](assets/weather.gif)

Move every pane through the forecast at once, or press `p` to play it as a
time-lapse:

![Time-lapse of 24 hours in Reykjavik, Nairobi, Tokyo and New York](assets/timelapse.gif)

The first recording uses `--demo` weather; the second uses a live forecast.

## Run

Requires Go and a truecolor terminal.

```sh
go build -o wmux .
./wmux                              # restore the last session
./wmux Tokyo "Paris, Texas" Oslo    # open these cities, without saving
./wmux --demo                       # made-up weather, no network
```

Flags: `--units f|c`, `--calm` (no lightning flashes), `--snapshot 120x40`
(print one frame and exit).

## Keys

| Key | Action |
|---|---|
| `%` or <code>&#124;</code> | Split right |
| `"` or `-` | Split down |
| `e` | Change this pane's city |
| `x` | Close pane |
| `z` | Zoom pane |
| arrows, `hjkl`, `tab` | Move focus |
| `[` `]` | Back or forward 1 hour, in every pane |
| `{` `}` | Back or forward 6 hours |
| `p` | Play a time-lapse |
| `0` | Return to now |
| `u` | Switch units |
| `c` | Turn lightning flashes on or off |
| `r` | Refresh |
| `q` | Quit |

The `ctrl+b` prefix is optional: wmux ignores it, so tmux habits work.

To pick between cities with the same name, add a state, province or country:
`Portland, Maine`. Spell state names out.

## Data

Forecasts and city search come from [Open-Meteo](https://open-meteo.com), which
needs no API key. wmux sends it only the cities you open or search for; it does
not detect your location. Forecasts refresh every 15 minutes and cover the last
24 hours through the next 72.

The layout is saved in `wmux/session.json` in your user configuration
directory (`~/Library/Application Support` on macOS).

## Code

| File | Contents |
|---|---|
| `model.go` | Bubble Tea model: keys, prompts, status bar |
| `layout.go` | Split tree and saved session |
| `scene.go` | Draws one pane |
| `canvas.go` | Half-block pixel canvas and ANSI output |
| `astro.go` | Sun and moon positions |
| `weather.go` | Open-Meteo client and demo data |
