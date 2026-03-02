# Lava Lamp Terminal Key Generator 🌋

Generate secure **Ed25519 SSH keys** using true entropy from your webcam!

Inspired by Cloudflare's wall of lava lamps, this terminal utility captures a snapshot from your camera, mixes it with cryptographic randomness, and uses the chaos to seed an Ed25519 keypair.

## Features

- 📸 **Webcam Entropy:** Uses the unpredictable data from a camera snapshot as a seed.
- 🔑 **Ed25519 Keys:** Generates modern, secure, 256-bit Ed25519 SSH keys.
- 🖥️ **Terminal UI:** Beautiful TUI built with Bubble Tea.
- 🔓 **OpenSSH Format:** Outputs keys ready for `~/.ssh/id_ed25519` and `authorized_keys`.

## Dependencies

You need a working webcam and one of the following tools installed:

### macOS
- **imagesnap** (Recommended): `brew install imagesnap`
- OR **ffmpeg**: `brew install ffmpeg`

### Linux
- **fswebcam**: `sudo apt install fswebcam`
- OR **ffmpeg**: `sudo apt install ffmpeg`

## Installation

```bash
# Clone the repository
git clone https://github.com/kevinaaaquil/lava-lamp-term.git
cd lava-lamp-term

# Install Go dependencies
go mod download

# Build
go build -o lava-lamp
```

## Usage

Run the tool:

```bash
./lava-lamp
```

1. The tool will show a 3-second countdown.
2. Point your camera at something chaotic (a lava lamp, a busy street, or just your face).
3. 📸 Snap!
4. Your new **Ed25519** public and private keys will be displayed on screen.
5. Copy them to your SSH configuration.

### Dev mode

Run with `--dev` to save the captured image on the host instead of discarding it. Useful for debugging or inspecting the entropy source.

```bash
./lava-lamp --dev
```

The image is written to `/tmp` with a unique filename: `<uuid>_ssh_random_image.jpg` (e.g. `a3f2b1c0d4e5f678_ssh_random_image.jpg`). The file is not deleted after use.

## License

MIT
