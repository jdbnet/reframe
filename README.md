# Reframe

Reframe converts images, audio, and video in one queue. Open a file or a folder for a one-off job, or add a watch folder that picks up new files on its own. It replaces GoImage and GoEncode.

The desktop build opens a window. `reframe serve` is the headless server and the Docker entrypoint.

Releases use conventional commits.

## Desktop

Debian and Ubuntu:

```bash
curl -fsSL https://apt.jdbnet.co.uk/install/stable.sh | sudo bash
sudo apt update
sudo apt install reframe
```

Arch Linux:

```bash
curl -fsSL https://pacman.jdbnet.co.uk/install/jdbnet.sh | sudo bash
sudo pacman -S reframe
```

The package installs `/usr/bin/reframe`. It needs ffmpeg, GTK 3, and WebKitGTK 4.1.

## Docker Compose

`reframe serve` listens on `0.0.0.0:8080` unless `REFRAME_LISTEN_ADDR` or `REFRAME_PORT` says otherwise. Set `REFRAME_AUTH_USER` and `REFRAME_AUTH_PASS` before that port is reachable from another machine. The path browser and accepted paths are limited to `REFRAME_BROWSE_ROOTS`. An empty list disables them.

The container runs as `puid`:`pgid` from `reframe.yaml`, or `PUID` and `PGID` in the environment. The default is `1000:1000`. Startup chowns `/data` to that user and does not change `/media`, so `./media` must already be writable by that user. That lets the id match the account that owns the files on a NAS.

```bash
docker compose up
```

The example uses SQLite and needs no database password. Optional MariaDB is the `mariadb` profile in `docker-compose.yml`, with the password placeholder `change-me`.
