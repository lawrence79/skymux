# skymux

A terminal multiplexer for weather. Each pane is a live window onto a different
city, with the sun and moon at their actual position in that city's sky.

![Four skymux panes showing a thunderstorm, a clear night, snow and fog](assets/weather.gif)

Someone is at a desk in front of each window. The light on their face is the
forecast:

| Light | Meaning |
|---|---|
| Blue | Nothing to prepare for |
| Amber | Rain, snow or a cold front within 12 hours, or a freeze within 24 |
| Red | Severe weather within 12 hours: thunderstorms, heavy rain or snow, freezing rain, damaging wind |

The headline says the same thing in words, such as `rain in 3h`. These signals
come from skymux's own thresholds. They are not official warnings, so do not rely
on them for safety.

Larger panes show more. Zoom one with `z` in a window of at least 100x31 to add
a five-day forecast and a precipitation map, then press `p` to play it as a
time-lapse:

![Time-lapse of 24 hours in Seattle, with a five-day forecast and precipitation map](assets/timelapse.gif)

On the map, rain runs from blue to red, snow from violet to white, and freezing
rain is pink. Thunderstorms flicker. The map is modeled at points about 60 km
apart, so the line between rain and snow is approximate.

The first recording uses `--demo` weather; the second uses a live forecast.

## Run

Requires Go and a truecolor terminal.

```sh
go build -o skymux .
./skymux                              # restore the last session
./skymux Tokyo "Paris, Texas" Oslo    # open these cities, without saving
./skymux --demo                       # made-up weather, no network
```

Flags: `--units f|c`, `--calm` (no lightning flashes or
screen pulse), `--snapshot 120x40`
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
| `c` | Turn lightning flashes and the screen pulse on or off |
| `r` | Refresh |
| `q` | Quit |

The `ctrl+b` prefix is optional: skymux ignores it, so tmux habits work.

To pick between cities with the same name, add a state, province or country:
`Portland, Maine`. Spell state names out.

## Data

Forecasts and city search come from [Open-Meteo](https://open-meteo.com), which
needs no API key. skymux sends it only the cities you open or search for; it does
not detect your location. Forecasts refresh every 15 minutes and cover the last
24 hours through the next 72. The map is a model forecast, not radar. It
loads only for the focused pane, at most four a minute, and refreshes every 30
minutes.

Weather data is by Open-Meteo.com, licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Its free service is
for non-commercial use. Map outlines are from
[Natural Earth](https://www.naturalearthdata.com), in the public domain.

The layout is saved in `skymux/session.json` in your user configuration
directory (`~/Library/Application Support` on macOS).

## Code

| File | Contents |
|---|---|
| `model.go` | Bubble Tea model: keys, prompts, status bar |
| `layout.go` | Split tree and saved session |
| `scene.go` | Sky, weather, skyline and text |
| `room.go` | The desk and the person at it |
| `outlook.go` | Picks the headline and signal color |
| `panel.go` | Five-day forecast |
| `rainmap.go`, `coast.go` | Precipitation map and its outlines |
| `tools/coast` | Rebuilds the embedded outlines |
| `canvas.go` | Half-block pixel canvas and ANSI output |
| `astro.go` | Sun and moon positions |
| `weather.go` | Open-Meteo client and demo data |

## License

[MIT](LICENSE). The weather data and map outlines have their own terms; see
[Data](#data).
