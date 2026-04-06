package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"

	"github.com/gorilla/websocket"
)

// WLEDClient is a WebSocket client for WLED
type WLEDClient struct {
	conn    *websocket.Conn
	useJson bool
}

// NewWLEDClient creates a new WLED WebSocket client
func NewWLEDClient(ip string, useJson bool) (*WLEDClient, error) {
	u := url.URL{Scheme: "ws", Host: ip, Path: "/ws"}
	log.Printf("Connecting to WLED WebSocket at %s", u.String())

	c, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("dial error: %v", err)
	}

	client := &WLEDClient{conn: c, useJson: useJson}
	
	// Start a read loop to discard incoming messages and handle pings/pongs
	// This is required by gorilla/websocket to prevent connection closure.
	go func() {
		for {
			_, _, err := c.ReadMessage()
			if err != nil {
				// Connection closed or error
				break
			}
		}
	}()

	return client, nil
}

// SendUpdate maps the AudioFeatures to WLED state and sends it
func (w *WLEDClient) SendUpdate(features AudioFeatures) error {
	// Map volume to brightness (0-255)
	bri := int(features.Volume * 255.0)
	if bri > 255 {
		bri = 255
	}

	// Map High/Mid/Low to RGB Color
	r := int(features.High * 255.0)
	g := int(features.Mid * 255.0)
	b := int(features.Low * 255.0)

	// Map BPM to effect speed
	// Normal WLED speed is 0-255. Let's map 60 BPM to ~50, 180 BPM to 255
	sx := int((features.BPM - 60) * 2.0)
	if sx < 0 {
		sx = 0
	} else if sx > 255 {
		sx = 255
	}

	if w.useJson {
		// Construct WLED JSON API payload (heavy but compatible)
		payload := map[string]any{
			"v":   false, // Don't need state back
			"bri": bri,
			"seg": []map[string]any{
				{
					"col": [][]int{{r, g, b}},
					"sx":  sx,
				},
			},
		}

		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		return w.conn.WriteMessage(websocket.TextMessage, data)
	}

	// Construct custom binary audio payload (6 bytes)
	// Byte 0: Protocol ID (3 = BINARY_PROTOCOL_AUDIO)
	// Byte 1: Brightness
	// Byte 2: Red
	// Byte 3: Green
	// Byte 4: Blue
	// Byte 5: Speed
	payload := []byte{
		3,
		byte(bri),
		byte(r),
		byte(g),
		byte(b),
		byte(sx),
	}

	return w.conn.WriteMessage(websocket.BinaryMessage, payload)
}

// Close closes the WebSocket connection
func (w *WLEDClient) Close() error {
	if w.conn != nil {
		// Send normal closure message
		w.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		return w.conn.Close()
	}
	return nil
}
