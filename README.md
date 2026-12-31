<div align="center">
  <img src="packaging/reframe.svg" alt="Reframe" width="128" />

  # Reframe

  Convert images, audio and video in one queue, on your desktop or a server.

</div>

---

Reframe brings GoImage and GoEncode together. Pick files for a one-off conversion, or point it at a folder and let it convert whatever arrives. It runs as a Linux desktop app, or as a web app in Docker.

<p align="center">
  <img src="img/screenshots/queue.png" alt="The queue, with one video converting and two files waiting" />
</p>

## What it does

- **Images**: JPEG, PNG, WebP, HEIC, AVIF, GIF, BMP and ICO, with resizing. Photo orientation, details, colour profile and GIF animation are kept.
- **Audio**: MP3, AAC, Opus, Vorbis, FLAC and WAV, with cover art and optional loudness levelling.
- **Video**: H.265, H.264, AV1 or a straight remux, with a resolution cap, track picking by language, HDR handling, trimming and cropping.
- **Graphics card encoding** with NVIDIA, Intel or AMD hardware.
- **Target quality**: ask for a visual quality score and Reframe finds the setting that reaches it.
- **Test encodes**: convert a short sample and compare it before committing to the whole file.
- **Presets**, built in or saved from your own settings.
- **Watch folders**, set up step by step, that wait for a file to stop changing before touching it, and a **library scan** that estimates what a folder could save.
- **Queue controls**: a lane each for video, audio and images, pause, a daily time window, move to the front, cancel and retry.
- **A CPU limit**: choose how many cores encoding may use.
- **Remote workers** that take jobs from another machine, and a **command line client**.
- **Progress in the browser tab**, so a long encode can be watched from elsewhere.
- **History, reports and live logs**, including the ffmpeg command for each job.
- **Uploads and downloads** in the browser.
- **Notifications** to Gotify, ntfy, Discord or a webhook.

Originals are only replaced when you ask for it and confirm, and only once the new file is complete.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/convert.png"><img src="img/screenshots/convert.png" alt="Choosing files to convert" /></a>
      <br /><sub>Convert</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/wizard.png"><img src="img/screenshots/wizard.png" alt="Setting up a watch folder, one step at a time" /></a>
      <br /><sub>New watch folder</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/folders.png"><img src="img/screenshots/folders.png" alt="Watch folders" /></a>
      <br /><sub>Watch folders</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/reports.png"><img src="img/screenshots/reports.png" alt="Reports of space saved" /></a>
      <br /><sub>Reports</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/settings.png"><img src="img/screenshots/settings.png" alt="Settings" /></a>
      <br /><sub>Settings</sub>
    </td>
  </tr>
</table>

## Docker

```bash
echo 'ADMIN_PASSWORD=choose-a-long-one' > .env
mkdir media
docker compose up -d
```

Then open <http://localhost:8080> and sign in as `admin`.

Put your files under `/media`, or upload them in the browser. The container runs as user 1000. To match the account that owns your files, change `user:` in `compose.yaml` and give the data volume to the same id.

Put it behind a reverse proxy with HTTPS before exposing it beyond your own network, and set `TRUST_PROXY=true`.

### Graphics card encoding

`compose.yaml` has the lines to uncomment. For Intel or AMD, pass `/dev/dri` through and add the group that owns it. For NVIDIA, install the NVIDIA Container Toolkit, set `gpus: all` and `NVIDIA_DRIVER_CAPABILITIES: compute,video,utility`. Settings lists the encoders Reframe could actually use.

The container's ffmpeg has no VMAF support, so target quality there is measured with SSIM instead, which is a rougher guide.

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

The packages need ffmpeg, GTK 3 and WebKitGTK 4.1, and libheif for HEIC and AVIF. There is no sign-in on the desktop: the app only listens on your own machine and rejects anything without the window's one-time token. Data is kept in `~/.local/share/reframe`, and converted files go to `~/Reframe` unless you choose otherwise.

## Other machines and scripts

Create an API key under **Settings, Other machines and scripts**. A key is shown once. There are two kinds, and each can only do its own job. Use HTTPS, as the key and your files travel over this connection.

### Remote workers

A worker fetches a file, converts it and sends it back, so a faster machine can help a small server. It needs ffmpeg and the server build of `reframe` (the container image, or `make build`), but no access to the server's files or database. The desktop app does not take these commands.

```bash
export REFRAME_WORKER_KEY=rfm_...
reframe worker --server https://reframe.example.com
```

`--kinds video` limits what it takes and `--cores 8` limits the CPU it uses. `FFMPEG_PATH` and `TEMP_DIR` are honoured; the working folder needs room for a copy of the file and its result. A worker takes one job at a time. If it stops part way, the job is queued again after about two minutes. To leave all work to workers, set the server's "files at once" numbers to 0.

In Docker, run the same image with `worker --server https://reframe.example.com` as the command, and disable the health check, as a worker serves no web page.

### Command line

```bash
export REFRAME_API_KEY=rfm_...
reframe status  --server https://reframe.example.com
reframe presets --server https://reframe.example.com
reframe queue   --server https://reframe.example.com --output /media/converted /media/film.mkv
reframe queue   --server https://reframe.example.com --output /media/converted --upload clip.mov
```

A client key can also be used by other apps, such as a dashboard. It can read the queue (`GET /api/v1/jobs`), history, presets and the totals on the Reports page (`GET /api/v1/reports?days=N`, where `0` means all time), and can queue and upload files. It cannot read or change settings.

Flags come before file names. Without `--upload`, files are paths on the server. `--preset` picks a preset by name or ID (see `reframe presets`) and can be repeated to combine types. Without it the suggested preset for each type applies.

## Configuration

The server is configured with environment variables. A `.env` file in the working directory is read too.

| Variable | Default | What it sets |
|---|---|---|
| `ADMIN_USERNAME` | `admin` | Sign-in name |
| `ADMIN_PASSWORD` | none, required | Sign-in password |
| `AUTH_DISABLED` | `false` | Run with no sign-in at all |
| `ALLOWED_HOSTS` | none | Host names accepted when there is no sign-in (IP addresses and `localhost` always work) |
| `TRUST_PROXY` | `false` | Take client addresses from a reverse proxy |
| `PORT` | `8080` | HTTP port |
| `MEDIA_ROOTS` | none (`/media` in Docker) | Comma-separated folders Reframe may read and write, besides its own uploads and output |
| `DATA_DIR` | `./data` (`/data` in Docker) | Database, uploads and converted files |
| `TEMP_DIR` | `DATA_DIR/tmp` | Working files while converting |
| `FFMPEG_PATH` | `ffmpeg` | ffmpeg binary |
| `MAX_UPLOAD_MB` | `4096` | Largest upload |
| `DB_DRIVER` | `sqlite` | `sqlite` or `mariadb` |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | `127.0.0.1`, `3306`, `reframe`, none, `reframe` | MariaDB connection |
| `TZ` | `Europe/London` in Docker | Time zone for the queue's time window |

Files at once, CPU cores, free disk space and notifications are set on the Settings page.

Notification addresses and tokens are encrypted with `DATA_DIR/secret.key`. Back that file up with the database.

## Development

You need Go, Node and ffmpeg (versions in `mise.toml`), and a C compiler for WebP.

```bash
make setup    # install UI packages and create .env
make dev      # API on :8080, UI on http://localhost:4200
make test     # every check the release workflow runs
make build    # the server binary
make desktop  # the desktop binary (GTK 3 and WebKitGTK 4.1 headers)
make docker   # the container image
```

Releases use conventional commits.

## Licence

[GPL-3.0-or-later](LICENSE)
