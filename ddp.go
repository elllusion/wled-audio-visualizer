package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"net"
)

const (
	DDP_PORT = 4048
	NUM_LEDS = 100
)

// DDPClient represents a UDP client for sending DDP packets
type DDPClient struct {
	conn     *net.UDPConn
	sequence byte
}

// NewDDPClient creates a new DDP client
func NewDDPClient(ip string, port string) (*DDPClient, error) {
	if port == "" {
		port = fmt.Sprintf("%d", DDP_PORT)
	}
	serverAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%s", ip, port))
	if err != nil {
		return nil, err
	}

	conn, err := net.DialUDP("udp", nil, serverAddr)
	if err != nil {
		return nil, err
	}

	log.Printf("DDP client initialized for %s:%s", ip, port)
	return &DDPClient{
		conn:     conn,
		sequence: 1,
	}, nil
}

// SendUpdate maps the AudioFeatures to a DDP pixel packet and sends it
func (d *DDPClient) SendUpdate(features AudioFeatures) error {
	// For DDP, we push raw pixels. Since we can't change WLED effects via DDP,
	// we just fill the strip with the requested color and brightness.
	litLeds := int(features.Volume * float64(NUM_LEDS))
	if litLeds > NUM_LEDS {
		litLeds = NUM_LEDS
	}

	// 3 bytes per LED (RGB)
	dataLen := NUM_LEDS * 3
	packet := make([]byte, 10+dataLen)

	// DDP Header
	packet[0] = 0x41 // Flags (ver=1, push=1)
	packet[1] = d.sequence
	packet[2] = 0x01 // Data type: RGB
	packet[3] = 0x01 // Destination ID
	// Offset is 0 (bytes 4-7)
	binary.BigEndian.PutUint32(packet[4:8], 0)
	// Data length (bytes 8-9)
	binary.BigEndian.PutUint16(packet[8:10], uint16(dataLen))

	// Base color from frequencies
	baseR := features.High * 255.0
	baseG := features.Mid * 255.0
	baseB := features.Low * 255.0

	// Payload
	for i := 0; i < NUM_LEDS; i++ {
		offset := 10 + (i * 3)
		if i < litLeds {
			// Scale by volume a bit for overall brightness
			brightness := 0.2 + (features.Volume * 0.8)
			packet[offset] = byte(baseR * brightness)
			packet[offset+1] = byte(baseG * brightness)
			packet[offset+2] = byte(baseB * brightness)
		} else {
			// Off
			packet[offset] = 0
			packet[offset+1] = 0
			packet[offset+2] = 0
		}
	}

	d.sequence++
	if d.sequence == 0 {
		d.sequence = 1 // sequence 0 is not recommended
	}

	_, err := d.conn.Write(packet)
	return err
}

// Close closes the UDP connection
func (d *DDPClient) Close() error {
	if d.conn != nil {
		return d.conn.Close()
	}
	return nil
}
