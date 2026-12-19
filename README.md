# cake-stats

**cake-stats** is a web interface that shows live statistics of *Common Applications Kept Enhanced* (CAKE), the queueing discipline that Linux and OpenWrt use for *smart queue management* (SQM). It reads the output of the `tc` utility, keeps a short history in memory, and sends every update to the browser. The program is a single static binary without runtime dependencies, so it can run on the router itself.

<p align="center">
  <img src="img/how-it-looks-like-desktop-001.png" alt="Statistics of one CAKE instance with four tins" width="800">
  <br>
  <em>Statistics of one CAKE instance with four tins</em>
</p>

## Contents

- [Features](#features)
- [Requirements](#requirements)
- [Installation](#installation)
  - [OpenWrt](#openwrt)
  - [Linux with systemd](#linux-with-systemd)
  - [Removal](#removal)
- [Usage](#usage)
  - [Options](#options)
  - [Web interface](#web-interface)
  - [HTTP API](#http-api)
- [Design](#design)
  - [Interface names](#interface-names)
  - [Multi-queue CAKE](#multi-queue-cake)
  - [Direction](#direction)
- [Development](#development)
- [Limitations](#limitations)
- [See also](#see-also)
- [License](#license)

## Features

- Every CAKE instance is found automatically, whatever its interface is called and however many other queueing disciplines exist.
- All fields that `tc -s qdisc` prints for CAKE are shown, both in total and per *tin*, the name that CAKE gives to a priority class.
- Throughput, latency and drops are drawn as graphs. The server keeps the history, so it survives a reload of the page.
- The page contains its own scripts, styles and font. It works without Internet access, and under any path of a reverse proxy.

## Requirements

- Linux with the `sch_cake` module, which is packaged as `kmod-sched-cake` on OpenWrt
- The `tc` utility from iproute2
- A web browser released in 2023 or later

## Installation

The installer downloads the latest release for the processor of the device, and sets up a service that starts at boot. Binaries can also be downloaded from the [releases page](https://github.com/galpt/cake-stats/releases).

### OpenWrt

```sh
git clone https://github.com/galpt/cake-stats
cd cake-stats
sh install.sh
```

The port and the time between polls can be chosen during installation:

```sh
sh install.sh --port 8080 --interval 500ms
```

The default `git` package of some OpenWrt versions does not support HTTPS. The `git-http` and `ca-bundle` packages add it:

```sh
opkg update
opkg install git-http ca-bundle
```

The installation can be checked at any time, for example after a reboot:

```sh
sh verify-openwrt-install.sh
```

### Linux with systemd

```sh
sudo sh install.sh
```

On a system with neither procd nor systemd, only the binary is installed.

### Removal

```sh
sh uninstall.sh
```

The `--force` option skips the confirmation.

## Usage

The web interface is at `http://<device-ip>:11112` by default.

### Options

| Option | Default | Description |
|--------|---------|-------------|
| `-host` | `0.0.0.0` | Address to listen on. The value `::` accepts IPv6 as well as IPv4. |
| `-port` | `11112` | TCP port to listen on |
| `-interval` | `100ms` | Time between polls, at least 10 ms. The installer sets it to one second. |
| `-history` | `300` | Number of samples to keep per CAKE instance |
| `-version` | | Print the version and exit |

The history covers the interval multiplied by the number of samples. It is 30 seconds long with the default options, and five minutes long at an interval of one second.

### Web interface

Each CAKE instance has a card with three small graphs, its configuration, its totals and a table of its tins. Selecting the graphs opens the full history.

<p align="center">
  <img src="img/how-it-looks-like-desktop-002.png" alt="History of throughput, latency and dropped packets" width="800">
  <br>
  <em>History of throughput, latency and dropped packets</em>
</p>

<p align="center">
  <img src="img/how-it-looks-like-mobile-001.png" alt="Statistics on a small screen" width="280">
  <img src="img/how-it-looks-like-mobile-002.png" alt="History on a small screen" width="280">
  <br>
  <em>Statistics and history on a small screen</em>
</p>

The latency graph shows the highest delay of any tin. If `tc` fails, the page displays the reason and keeps the last known values.

### HTTP API

| Endpoint | Description |
|----------|-------------|
| `GET /` | Web interface |
| `GET /api/stats` | Latest statistics in JSON |
| `GET /api/history` | Samples of every CAKE instance in JSON, by `id` |
| `GET /events` | Stream of server-sent events, each with the content of `/api/stats` |

The `id` of an instance is the name of its interface. If CAKE is attached to a class of another queueing discipline, the class follows after a space, as in `eth0 1:10`.

## Design

The program consists of small packages that depend on each other through interfaces:

- `pkg/collector` – runs `tc`;
- `pkg/parser` – converts the output to data;
- `pkg/link` – asks the kernel which interfaces carry redirected ingress traffic;
- `pkg/history` – derives rates and keeps the samples;
- `pkg/monitor` – polls the collector and publishes the results;
- `pkg/server` – answers HTTP requests and streams events;
- `pkg/web` – builds the page;
- `pkg/types` and `pkg/units` – define the data and convert quantities.

### Interface names

The kernel allows up to 15 bytes in the name of an interface, and rejects only `/`, `:`, white space, `.` and `..`. A name such as `parent`, `ingress` or `<b>` is therefore valid. The parser identifies the name by its position, so a name cannot be mistaken for a keyword. Names with invalid UTF-8 or invisible characters are shown with escape sequences, e.g., `\xff`.

### Multi-queue CAKE

The `cake_mq` queueing discipline runs one CAKE instance per hardware queue. These are merged into a single card: counters and memory are added, while the longest delay and the largest packet are kept.

### Direction

CAKE can only shape the traffic that leaves an interface. Incoming traffic is usually redirected to an *intermediate functional block* (IFB), a virtual interface with a CAKE instance of its own. An instance is labelled as ingress if it has the `ingress` option, or if the kernel reports that its interface is an IFB.

## Development

Go 1.26 or later is required to build the program, and Node.js to test the scripts of the web interface.

```sh
go build ./cmd/cake-stats
go vet ./...
go test ./...
node --test pkg/web/tests/*.test.js
```

A binary for a router can be built on any computer:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -ldflags "-s -w" ./cmd/cake-stats
```

The file `pkg/types/types_easyjson.go` is generated. It has to be updated after a change to `pkg/types/types.go`:

```sh
go install github.com/mailru/easyjson/easyjson@latest
go generate ./...
```

The program uses [Fiber](https://gofiber.io/) as its HTTP framework, [zerolog](https://github.com/rs/zerolog) for logging, and [easyjson](https://github.com/mailru/easyjson) for JSON. The web interface includes [uPlot](https://github.com/leeoniya/uPlot) and the [JetBrains Mono](https://www.jetbrains.com/lp/mono/) font, whose licenses are in `pkg/web/assets/vendor`. Contributions should not add further dependencies without need.

## Limitations

- There is no authentication or encryption. The port should be reachable only from a trusted network, or through a reverse proxy that provides both.
- Statistics are available only on Linux. The binaries for Windows and FreeBSD start, but cannot collect any data.
- The history is kept in memory, and is lost when the program stops.

## See also

- [CAKE](https://www.bufferbloat.net/projects/codel/wiki/Cake/) at the Bufferbloat project
- [SQM](https://openwrt.org/docs/guide-user/network/traffic-shaping/sqm) in the OpenWrt documentation
- [tc-cake(8)](https://man7.org/linux/man-pages/man8/tc-cake.8.html), the manual page of CAKE

## License

cake-stats is available under the [MIT License](LICENSE).
