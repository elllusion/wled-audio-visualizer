//go:build windows
// +build windows

package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

// SoundcardAudio captures audio from the default Windows playback device (Loopback)
type SoundcardAudio struct {
	processor *FeatureProcessor
	ac        *wca.IAudioClient
	acc       *wca.IAudioCaptureClient
	wfx       *wca.WAVEFORMATEX
	quit      chan struct{}
	buffer    *bytes.Buffer
}

func NewSoundcardAudio(deviceType string) (*SoundcardAudio, error) {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		return nil, err
	}

	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
		ole.CoUninitialize()
		return nil, err
	}
	defer mmde.Release()

	var mmd *wca.IMMDevice
	dataFlow := wca.ERender
	if deviceType == "record" {
		dataFlow = wca.ECapture
	}
	if err := mmde.GetDefaultAudioEndpoint(uint32(dataFlow), wca.EConsole, &mmd); err != nil {
		ole.CoUninitialize()
		return nil, err
	}
	defer mmd.Release()

	var ac *wca.IAudioClient
	if err := mmd.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &ac); err != nil {
		ole.CoUninitialize()
		return nil, err
	}

	var wfx *wca.WAVEFORMATEX
	if err := ac.GetMixFormat(&wfx); err != nil {
		ac.Release()
		ole.CoUninitialize()
		return nil, err
	}

	// Initialize AudioClient
	streamFlags := uint32(wca.AUDCLNT_STREAMFLAGS_LOOPBACK)
	if deviceType == "record" {
		streamFlags = 0 // No loopback for actual recording devices
	}

	if err := ac.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, streamFlags, 10000000, 0, wfx, nil); err != nil {
		ac.Release()
		ole.CoUninitialize()
		return nil, err
	}

	var acc *wca.IAudioCaptureClient
	if err := ac.GetService(wca.IID_IAudioCaptureClient, &acc); err != nil {
		ac.Release()
		ole.CoUninitialize()
		return nil, err
	}

	if err := ac.Start(); err != nil {
		acc.Release()
		ac.Release()
		ole.CoUninitialize()
		return nil, err
	}

	s := &SoundcardAudio{
		processor: NewFeatureProcessor(int(wfx.NSamplesPerSec)),
		ac:        ac,
		acc:       acc,
		wfx:       wfx,
		quit:      make(chan struct{}),
		buffer:    new(bytes.Buffer),
	}

	go s.captureLoop()

	return s, nil
}

func (s *SoundcardAudio) captureLoop() {
	var numFramesAvailable uint32
	for {
		select {
		case <-s.quit:
			return
		default:
			if err := s.acc.GetNextPacketSize(&numFramesAvailable); err != nil {
				continue
			}

			if numFramesAvailable == 0 {
				continue
			}

			var data *byte
			var numFramesToRead uint32
			var flags uint32
			var devicePosition uint64
			var qpcPosition uint64

			if err := s.acc.GetBuffer(&data, &numFramesToRead, &flags, &devicePosition, &qpcPosition); err != nil {
				continue
			}

			if numFramesToRead > 0 {
				length := int(numFramesToRead) * int(s.wfx.NBlockAlign)
				slice := unsafe.Slice(data, length)
				s.buffer.Write(slice)
			}

			s.acc.ReleaseBuffer(numFramesToRead)
		}
	}
}

func (s *SoundcardAudio) ReadFeatures() (AudioFeatures, error) {
	// We need 100ms of data.
	samplesNeeded := int(s.wfx.NSamplesPerSec) / 10
	bytesNeeded := samplesNeeded * int(s.wfx.NBlockAlign)

	if s.buffer.Len() < bytesNeeded {
		return AudioFeatures{}, nil // Not enough data yet, return empty but no error
	}

	buf := make([]byte, bytesNeeded)
	s.buffer.Read(buf)

	out := make([]float64, samplesNeeded)

	// WASAPI Loopback usually gives IEEE_FLOAT (32-bit float) or 16-bit PCM
	channels := int(s.wfx.NChannels)
	if s.wfx.WBitsPerSample == 32 {
		for i := 0; i < samplesNeeded; i++ {
			sum := 0.0
			for c := 0; c < channels; c++ {
				offset := (i*channels + c) * 4
				if offset+4 <= len(buf) {
					bits := binary.LittleEndian.Uint32(buf[offset : offset+4])
					f := math.Float32frombits(bits)
					sum += float64(f)
				}
			}
			out[i] = sum / float64(channels)
		}
	} else if s.wfx.WBitsPerSample == 16 {
		for i := 0; i < samplesNeeded; i++ {
			sum := 0.0
			for c := 0; c < channels; c++ {
				offset := (i*channels + c) * 2
				if offset+2 <= len(buf) {
					sample := int16(binary.LittleEndian.Uint16(buf[offset : offset+2]))
					sum += float64(sample) / 32768.0
				}
			}
			out[i] = sum / float64(channels)
		}
	}

	return s.processor.Compute(out)
}

func (s *SoundcardAudio) Close() error {
	close(s.quit)
	s.ac.Stop()
	s.acc.Release()
	s.ac.Release()
	ole.CoTaskMemFree(uintptr(unsafe.Pointer(s.wfx)))
	ole.CoUninitialize()
	return nil
}