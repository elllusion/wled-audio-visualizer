# WLED Audio Visualizer (Go)

WLED Audio Visualizer is a lightweight, high-performance command-line tool written in Go that syncs your audio with your WLED smart lights. It analyzes audio data in real-time, extracts frequency bands using Fast Fourier Transform (FFT), and detects beats to dynamically control your WLED devices without overriding your favorite lighting effects!

## ✨ Features

- **Real-Time Audio Analysis**: Uses FFT to split audio into High, Mid, and Low frequency bands.
- **Dynamic Color Mapping**: Automatically maps frequencies to RGB channels (High -> Red, Mid -> Green, Low -> Blue).
- **Beat Detection**: Estimates BPM based on low-frequency energy spikes and maps it to the WLED effect speed (`sx`).
- **Effect Preservation**: When using the WebSocket JSON API, it gracefully manipulates colors, brightness, and speed *without* changing your currently active WLED effect!
- **Multiple Input Sources**:
  - **Audio Files**: Supports parsing and playing `.mp3`, `.wav`, and `.ogg` files directly.
  - **Live Soundcard Capture**: Captures real-time playback audio straight from your Windows desktop (via WASAPI Loopback, no CGO or virtual audio cables required!).
  - **Simulation Mode**: Generates random audio data for testing purposes.
- **Dual Protocols**:
  - **WebSocket (JSON API)**: Great for standard effect manipulation.
  - **DDP (Distributed Display Protocol)**: UDP-based, ultra-low latency pixel pushing for responsive, real-time audio bar effects.

## 🚀 Getting Started

### Prerequisites
- Go 1.18 or higher installed on your system.
- A WLED device connected to your local network (running firmware v0.10.2+).

### Building from Source

Clone the repository and build the executable:

```bash
git clone https://github.com/elllusion/wled-audio-visualizer.git
cd wled-audio-visualizer
go build -o wled-audio.exe
```

## 🛠️ Usage

Run the executable via the command line.

### Command-Line Arguments

```text
  -ddp
        Use the high-speed DDP protocol instead of WebSocket.
  -file string
        Path to an audio file (.mp3, .wav, .ogg).
  -ip string
        The IP address of your WLED device. (default "192.168.1.43")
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

**2. Live Windows Desktop Audio using DDP:**
For an ultra-responsive, raw pixel audio-bar effect.
```bash
.\wled-audio.exe -soundcard -simulate=false -ip 192.168.1.100 -ddp
```

**3. Play an Audio File:**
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
4. **BPM Calculation**: Time between heavy low-frequency energy spikes is measured to estimate a rolling BPM.
5. **WLED Sync**: 
   - **JSON API**: Sends a payload targeting the `col` (colors), `bri` (brightness), and `sx` (speed) parameters.
   - **DDP**: Pushes an RGB buffer scaled by the master volume to the device.

## 📋 Note on Cross-Platform Support
Currently, real-time live soundcard capture (`-soundcard`) is implemented via **Windows WASAPI Loopback** exclusively. On macOS and Linux, the `-soundcard` flag will return an error, but you can still use the `-file` and `-simulate` modes seamlessly!