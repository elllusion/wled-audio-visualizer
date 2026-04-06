package main

import (
	"flag"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// WLEDUpdater is the interface for sending updates to WLED
type WLEDUpdater interface {
	SendUpdate(features AudioFeatures) error
	Close() error
}

func main() {
	useDDP := flag.Bool("ddp", false, "Use DDP protocol (default is WebSocket)")
	filePath := flag.String("file", "", "Audio file path")
	ip := flag.String("ip", "192.168.1.43", "WLED device IP address")
	port := flag.String("port", "4048", "DDP port (only used with DDP protocol)")
	simulate := flag.Bool("simulate", true, "Use simulated audio data (default true)")
	soundcard := flag.Bool("soundcard", false, "Use soundcard input (instead of audio file)")
	deviceType := flag.String("device", "playback", "Soundcard device type: 'playback' or 'record'")
	useJson := flag.Bool("json", false, "Use standard JSON API instead of custom binary protocol")

	flag.Parse()

	// Initialize Audio Source
	var audioSource AudioSource
	var err error

	if *soundcard {
		if *simulate {
			log.Println("Initializing simulated soundcard...")
			audioSource = NewSimulatedAudio()
		} else {
			log.Printf("Initializing real soundcard (WASAPI %s)...", *deviceType)
			audioSource, err = NewSoundcardAudio(*deviceType)
			if err != nil {
				log.Fatalf("Failed to initialize soundcard: %v", err)
			}
		}
	} else {
		if *filePath == "" {
			log.Fatal("Please specify an audio file using -file, or use -soundcard")
		}
		log.Printf("Opening audio file: %s", *filePath)
		audioSource, err = NewFileAudio(*filePath)
		if err != nil {
			log.Fatalf("Failed to open audio file: %v", err)
		}
	}
	defer audioSource.Close()

	// Initialize WLED Client
	var wledClient WLEDUpdater
	if *useDDP {
		log.Println("Initializing DDP protocol...")
		wledClient, err = NewDDPClient(*ip, *port)
		if err != nil {
			log.Fatalf("Failed to initialize DDP client: %v", err)
		}
	} else {
		log.Printf("Initializing WebSocket protocol (JSON: %v)...", *useJson)
		wledClient, err = NewWLEDClient(*ip, *useJson)
		if err != nil {
			log.Fatalf("Failed to initialize WebSocket client: %v", err)
		}
	}
	defer wledClient.Close()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Main processing loop
	updateInterval := 100 * time.Millisecond
	ticker := time.NewTicker(updateInterval)
	defer ticker.Stop()

	log.Println("Starting audio processing... Press Ctrl+C to stop.")

	for {
		select {
		case <-sigChan:
			log.Println("\nReceived interrupt signal. Shutting down...")
			return
		case <-ticker.C:
			features, err := audioSource.ReadFeatures()
			if err != nil {
				if err == io.EOF {
					log.Println("End of audio stream reached.")
					return
				}
				log.Printf("Error reading audio: %v", err)
				continue
			}

			// Format volume and features for logging
			log.Printf("Vol: %.0f%% | R(H): %.2f G(M): %.2f B(L): %.2f | BPM: %.0f", 
				features.Volume*100, features.High, features.Mid, features.Low, features.BPM)

			err = wledClient.SendUpdate(features)
			if err != nil {
				log.Printf("Error updating WLED: %v", err)
			}
		}
	}
}
