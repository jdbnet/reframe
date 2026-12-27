<div align="center">
  <img src="packaging/reframe.svg" alt="Reframe" width="128" />

  # Reframe

  Convert images, audio, and video in one queue, on the desktop or a server.

</div>

---

Reframe converts images, audio, and video in one queue. Open a file or a folder for a one-off job, or add a watch folder that picks up new files on its own. It replaces GoImage and GoEncode.

The desktop build opens a window. `reframe serve` is the headless server and the Docker entrypoint.

<p align="center">
  <img src="img/screenshots/tour.webp" alt="A tour of Reframe: the queue, a one-off job, watch folders and settings" />
</p>

## Screenshots

Click any screenshot to see it full size. All data shown is made up.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/queue.png"><img src="img/screenshots/queue.png" alt="Queue" /></a>
      <br /><sub>Queue</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/job.png"><img src="img/screenshots/job.png" alt="New video job" /></a>
      <br /><sub>New video job</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/watch-edit.png"><img src="img/screenshots/watch-edit.png" alt="Watch folder" /></a>
      <br /><sub>Watch folder</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/settings.png"><img src="img/screenshots/settings.png" alt="Settings" /></a>
      <br /><sub>Settings</sub>
    </td>
  </tr>
</table>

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

## Configuration

`reframe serve` reads `reframe.yaml` from the working directory, or the file given with `--config`. Environment variables win over the file. The image does not include a config file; its entrypoint looks at `/etc/reframe/config.yaml` for `puid` and `pgid`.

| Variable | Default | What it sets |
|---|---|---|
| `REFRAME_PORT` | `8080` | HTTP port |
| `REFRAME_LISTEN_ADDR` | `0.0.0.0` | Listen address |
| `REFRAME_AUTH_USER`, `REFRAME_AUTH_PASS` | | Sign-in for the web interface |
| `REFRAME_BROWSE_ROOTS` | | Comma-separated directories the server may read and write |
| `REFRAME_DB_DRIVER` | `sqlite` | `sqlite` or `mysql` |
| `REFRAME_DB_PATH` | `reframe.db` | SQLite file |
| `REFRAME_DB_HOST`, `REFRAME_DB_PORT`, `REFRAME_DB_USER`, `REFRAME_DB_PASS`, `REFRAME_DB_NAME` | port `3306` | MariaDB or MySQL |
| `REFRAME_FFMPEG_PATH` | `ffmpeg` on `PATH` | ffmpeg binary |
| `REFRAME_ENCODER_TEMP` | `/tmp/reframe` | Temporary files |
| `REFRAME_ENCODER_WORKERS` | `1` | Jobs run at once (up to 16) |
| `REFRAME_ENCODER_THREADS` | `0` | Threads per job; `0` leaves it to ffmpeg |
| `REFRAME_ENCODER_MIN_FREE_GB` | `5` | Free disk space to keep |
| `REFRAME_WEBHOOK_URL`, `REFRAME_DISCORD_WEBHOOK_URL` | | Notification webhooks |
| `REFRAME_NTFY_URL`, `REFRAME_NTFY_TOKEN` | | ntfy notifications |
| `REFRAME_GOTIFY_URL`, `REFRAME_GOTIFY_TOKEN` | | Gotify notifications |
| `REFRAME_NOTIFY_EVENTS` | `success,skip,failed` | Which results send a notification |
| `TZ` | | Time zone for the queue's time window |

## Development

The web interface is built into `internal/httpapi/dist`, which the binary embeds. The server build uses the `server` build tag and needs CGO.

```bash
cd frontend && npm ci && npm run build && cd ..
go run -tags server ./cmd/reframe serve
go test -tags server ./...
```

## License

[GPL-3.0-or-later](LICENSE)
