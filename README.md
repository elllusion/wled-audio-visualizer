# WLED Audio Visualizer (Go)

WLED Audio Visualizer is a lightweight, high-performance command-line tool written in Go that syncs your audio with your WLED smart lights. It analyzes audio data in real-time, extracts frequency bands using Fast Fourier Transform (FFT), and detects beats to dynamically control your WLED devices without overriding your favorite lighting effects!

## ✨ Features

- **Real-Time Audio Analysis**: Uses FFT to split audio into High, Mid, and Low frequency bands.
- **Dynamic Color Mapping**: Automatically maps frequencies to RGB channels (High -> Red, Mid -> Green, Low -> Blue).
- **Beat Detection**: Estimates BPM based on low-frequency energy spikes and maps it to the WLED effect speed (`sx`).
- **Auto Gain Control (AGC)**: Dynamically scales frequency bands according to the song's envelope so colors always bounce rhythmically and never clip or stay stuck at 1.0!
- **Automatic Noise Gate**: Implements a dynamic noise floor tracker and DC offset removal to strip out constant background electrical hums automatically. No configuration needed!
- **Effect Preservation**: When using WebSocket updates, it gracefully manipulates colors, brightness, and speed *without* changing your currently active WLED effect!
- **Multiple Input Sources**:
  - **Audio Files**: Supports parsing and playing `.mp3`, `.wav`, and `.ogg` files directly.
  - **Live Soundcard Capture**: Captures real-time playback audio straight from your Windows desktop or recording from your Microphone (via WASAPI, no CGO or virtual audio cables required!).
  - **Simulation Mode**: Generates random audio data for testing purposes.
- **Dual Protocols**:
  - **WebSocket (JSON API)**: Great for standard effect manipulation.
  - **DDP (Distributed Display Protocol)**: UDP-based, ultra-low latency pixel pushing for responsive, real-time audio bar effects.

## 🚀 Getting Started

### Prerequisites
- Go 1.18 or higher installed on your system.
- A WLED device connected to your local network (running firmware v0.10.2+).
- **Important**: To use the ultra-fast custom binary WebSocket protocol and avoid `1013` disconnects, you must compile and flash your WLED device with the provided `ws.cpp` patch. Otherwise, use the `-json` flag for standard firmware compatibility.

### Building from Source

Clone the repository and build the executable:

```bash
git clone https://github.com/yourusername/wled-audio-visualizer.git
cd wled-audio-visualizer
go build -o wled-audio.exe
```

## 🛠️ Usage

Run the executable via the command line.

### Command-Line Arguments

```text
  -ddp
        Use the high-speed DDP protocol instead of WebSocket.
  -device string
        Soundcard device type: 'playback' or 'record'. (default "playback")
  -file string
        Path to an audio file (.mp3, .wav, .ogg).
  -ip string
        The IP address of your WLED device. (default "192.168.1.43")
  -json
        Use standard JSON API instead of custom binary protocol. (default false)
  -port string
        DDP UDP port (only used with -ddp). (default "4048")
  -simulate
        Use simulated random audio data. (default true)
  -soundcard
        Capture live audio from the default Windows playback device.
```

### Examples

**1. Live Windows Desktop Audio (WASAPI Loopback) using WebSocket:**
Capture whatever is currently playing on your Windows PC and sync it to WLED.
```bash
.\wled-audio.exe -soundcard -simulate=false -ip 192.168.1.100
```

**2. Live Microphone/Recording Device Audio:**
Capture audio from your microphone or line-in (ambient noise is stripped automatically).
```bash
.\wled-audio.exe -soundcard -simulate=false -device record -ip 192.168.1.100
```

**3. Live Windows Desktop Audio using DDP:**
For an ultra-responsive, raw pixel audio-bar effect.
```bash
.\wled-audio.exe -soundcard -simulate=false -ip 192.168.1.100 -ddp
```

**4. Play an Audio File:**
Parse and visualize an MP3 file.
```bash
.\wled-audio.exe -file my_music.mp3 -simulate=false -ip 192.168.1.100
```

**4. Simulation Mode (Testing):**
Test your WLED connection without any audio playing.
```bash
.\wled-audio.exe -simulate=true -ip 192.168.1.100
```

## 🧠 How It Works

1. **Audio Ingestion**: The tool continuously reads 100ms chunks of audio.
2. **FFT Processing**: The `gonum.org/v1/gonum/dsp/fourier` library converts the PCM audio chunk into the frequency domain.
3. **Band Extraction**:
   - **Low** (20-250 Hz) ➔ Controls the **Blue** color channel and triggers Beat Detection.
   - **Mid** (250-4000 Hz) ➔ Controls the **Green** color channel.
   - **High** (4000-20000 Hz) ➔ Controls the **Red** color channel.
4. **Dynamic Scaling**: The Auto Gain Control (AGC) dynamically normalizes each band based on historical peaks (with a 3.5s half-life), ensuring constant visual movement regardless of overall volume.
5. **WLED Sync**: 
   - **Custom Binary WebSocket**: Sends a hyper-efficient 6-byte payload targeting `col` (colors), `bri` (brightness), and `sx` (speed) parameters. Requires patched WLED firmware.
   - **JSON API**: Enabled via `-json` flag. Standard WLED fallback.
   - **DDP**: Pushes an RGB buffer scaled by the master volume to the device.

## 📋 Note on Cross-Platform Support
Currently, real-time live soundcard capture (`-soundcard`) is implemented via **Windows WASAPI Loopback** exclusively. On macOS and Linux, the `-soundcard` flag will return an error, but you can still use the `-file` and `-simulate` modes seamlessly!