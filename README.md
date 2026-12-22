# speedtest

CLI speed test based on [Pishgaman Speed Test](https://speedtest.pishgaman.net) using [OpenSpeedTest](https://github.com/openspeedtest) protocol.

![speedtest](docs/screenshot.png)

## Install

```bash
GOPROXY=direct go install github.com/ogpourya/speedtest@latest
```

## Usage

### Default (download + upload)

```bash
speedtest
```

### Download only

```bash
speedtest --dl
```

### Upload only

```bash
speedtest --up
```

### Custom server

```bash
speedtest --server https://custom-server.com
```

### Connection mode

```bash
speedtest --single          # single connection
speedtest --threads 12      # 12 concurrent connections (default: 6)
```

### Help

```bash
speedtest --help
```
