//go:build !windows
// +build !windows

package main

import (
	"errors"
)

func NewSoundcardAudio(deviceType string) (AudioSource, error) {
	return nil, errors.New("real soundcard capture is only implemented for Windows WASAPI loopback right now")
}