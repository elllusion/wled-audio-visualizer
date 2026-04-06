package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/cmplx"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
	"gonum.org/v1/gonum/dsp/fourier"
)

type AudioFeatures struct {
	Volume float64
	Low    float64 // 20 - 250 Hz
	Mid    float64 // 250 - 4000 Hz
	High   float64 // 4000 - 20000 Hz
	BPM    float64 // Estimated BPM / Beat strength
}

// AudioSource provides a stream of audio features
type AudioSource interface {
	ReadFeatures() (AudioFeatures, error)
	Close() error
}

// SimulatedAudio simulates a sound card input by generating random features
type SimulatedAudio struct{}

func NewSimulatedAudio() *SimulatedAudio {
	return &SimulatedAudio{}
}

func (s *SimulatedAudio) ReadFeatures() (AudioFeatures, error) {

	vol := rand.Float64()
	return AudioFeatures{
		Volume: vol,
		Low:    rand.Float64(),
		Mid:    rand.Float64(),
		High:   rand.Float64(),
		BPM:    60 + rand.Float64()*60, // 60 to 120 bpm
	}, nil
}

func (s *SimulatedAudio) Close() error {
	return nil
}

// FeatureProcessor handles FFT and BPM calculation
type FeatureProcessor struct {
	sampleRate int
	energyHist []float64
	lastBeat   time.Time
	bpm        float64
	noiseFloor float64
	maxLow     float64
	maxMid     float64
	maxHigh    float64
	maxVol     float64
}

func NewFeatureProcessor(sampleRate int) *FeatureProcessor {
	return &FeatureProcessor{
		sampleRate:  sampleRate,
		energyHist:  make([]float64, 0, 43), // ~4.3 seconds at 100ms
		bpm:         120.0,
		noiseFloor:  1.0, // start high, will adapt downwards
	}
}

func (p *FeatureProcessor) Compute(samples []float64) (AudioFeatures, error) {
	n := len(samples)
	if n == 0 {
		return AudioFeatures{}, io.EOF
	}

	// 1. Remove DC Offset (background electrical static bias)
	var sum float64
	for _, s := range samples {
		sum += s
	}
	dcOffset := sum / float64(n)
	
	// 2. Calculate overall volume (RMS) without DC offset
	var sumSquares float64
	for i := range samples {
		s := samples[i] - dcOffset // zero-center the sample
		samples[i] = s             // update for FFT
		sumSquares += s * s
	}
	rms := math.Sqrt(sumSquares / float64(n))

	// 3. Dynamic Noise Floor Tracking
	// If current volume is lower than recorded noise floor, adapt instantly.
	// We add a tiny margin so it slowly forgets a temporary zero-drop and adapts to continuous new noise floors.
	if rms < p.noiseFloor {
		p.noiseFloor = rms
	} else {
		// Slowly drift up to track varying noise conditions over time
		p.noiseFloor += 0.00001
	}

	// Subtract noise floor with a small padding
	effectiveRMS := rms - (p.noiseFloor * 1.5)
	if effectiveRMS < 0 {
		effectiveRMS = 0
	}
	
	// Apply Auto Gain Control to volume
	p.maxVol *= 0.98
	if effectiveRMS > p.maxVol {
		p.maxVol = effectiveRMS
	}
	if p.maxVol < 0.01 {
		p.maxVol = 0.01
	}

	vol := math.Min(effectiveRMS/p.maxVol, 1.0)

	// If no effective volume, just return 0 to avoid flashing lights on pure static
	if vol == 0 {
		return AudioFeatures{
			Volume: 0,
			Low:    0,
			Mid:    0,
			High:   0,
			BPM:    p.bpm,
		}, nil
	}

	// FFT Processing
	fft := fourier.NewFFT(n)
	coeffs := fft.Coefficients(nil, samples)

	var lowEnergy, midEnergy, highEnergy float64
	freqResolution := float64(p.sampleRate) / float64(n)

	for i, c := range coeffs {
		freq := float64(i) * freqResolution
		mag := cmplx.Abs(c)
		energy := mag * mag

		if freq >= 20 && freq <= 250 {
			lowEnergy += energy
		} else if freq > 250 && freq <= 4000 {
			midEnergy += energy
		} else if freq > 4000 && freq <= 20000 {
			highEnergy += energy
		}
	}

	// Apply Automatic Gain Control (AGC) with decaying max values
	// Decay max values by 2% every 100ms (half-life of ~3.5 seconds)
	p.maxLow *= 0.98
	p.maxMid *= 0.98
	p.maxHigh *= 0.98

	sqrtLow := math.Sqrt(lowEnergy)
	sqrtMid := math.Sqrt(midEnergy)
	sqrtHigh := math.Sqrt(highEnergy)

	// Update max peaks
	if sqrtLow > p.maxLow { p.maxLow = sqrtLow }
	if sqrtMid > p.maxMid { p.maxMid = sqrtMid }
	if sqrtHigh > p.maxHigh { p.maxHigh = sqrtHigh }

	// Minimum threshold to prevent division by near-zero during silence
	minThreshold := 10.0
	if p.maxLow < minThreshold { p.maxLow = minThreshold }
	if p.maxMid < minThreshold { p.maxMid = minThreshold }
	if p.maxHigh < minThreshold { p.maxHigh = minThreshold }

	// Normalize energies relative to their dynamic peaks (0.0 to 1.0)
	low := sqrtLow / p.maxLow
	mid := sqrtMid / p.maxMid
	high := sqrtHigh / p.maxHigh

	// Beat Detection
	p.energyHist = append(p.energyHist, lowEnergy)
	if len(p.energyHist) > 43 {
		p.energyHist = p.energyHist[1:]
	}

	var histSum float64
	for _, e := range p.energyHist {
		histSum += e
	}
	avgEnergy := histSum / float64(len(p.energyHist))

	// Simple beat trigger on low energy spike
	if len(p.energyHist) > 10 && lowEnergy > 1.4*avgEnergy && time.Since(p.lastBeat) > 300*time.Millisecond {
		// It's a beat
		if !p.lastBeat.IsZero() {
			timeDiff := time.Since(p.lastBeat).Seconds()
			instBPM := 60.0 / timeDiff
			if instBPM > 60 && instBPM < 200 {
				p.bpm = p.bpm*0.8 + instBPM*0.2 // smooth
			}
		}
		p.lastBeat = time.Now()
	}

	if vol == 0 {
		low = 0
		mid = 0
		high = 0
	}

	return AudioFeatures{
		Volume: vol,
		Low:    low,
		Mid:    mid,
		High:   high,
		BPM:    p.bpm,
	}, nil
}

// FileAudio streams audio data from a file
type FileAudio struct {
	file         *os.File
	readChunk    func() ([]float64, error)
	closeDecoder func() error
	processor    *FeatureProcessor
}

func NewFileAudio(path string) (*FileAudio, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	ext := strings.ToLower(filepath.Ext(path))
	var readChunk func() ([]float64, error)
	var closeDecoder func() error
	var sampleRate int

	switch ext {
	case ".mp3":
		readChunk, closeDecoder, sampleRate, err = initMP3(file)
	case ".wav":
		readChunk, closeDecoder, sampleRate, err = initWAV(file)
	case ".ogg":
		readChunk, closeDecoder, sampleRate, err = initOGG(file)
	default:
		file.Close()
		return nil, fmt.Errorf("unsupported format: %s", ext)
	}

	if err != nil {
		file.Close()
		return nil, err
	}

	return &FileAudio{
		file:         file,
		readChunk:    readChunk,
		closeDecoder: closeDecoder,
		processor:    NewFeatureProcessor(sampleRate),
	}, nil
}

func (f *FileAudio) ReadFeatures() (AudioFeatures, error) {
	samples, err := f.readChunk()
	if err != nil {
		return AudioFeatures{}, err
	}

	return f.processor.Compute(samples)
}

func (f *FileAudio) Close() error {
	if f.closeDecoder != nil {
		f.closeDecoder()
	}
	return f.file.Close()
}

// Decoders for various formats

func initMP3(r io.Reader) (func() ([]float64, error), func() error, int, error) {
	decoder, err := mp3.NewDecoder(r)
	if err != nil {
		return nil, nil, 0, err
	}

	sampleRate := decoder.SampleRate()
	samplesPerChunk := sampleRate / 10
	bytesPerChunk := samplesPerChunk * 4 // 2 channels * 2 bytes
	buf := make([]byte, bytesPerChunk)

	readChunk := func() ([]float64, error) {
		n, err := io.ReadFull(decoder, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		if n == 0 {
			return nil, io.EOF
		}

		samples := n / 2
		out := make([]float64, samples)
		for i := 0; i < n; i += 2 {
			sample := int16(buf[i]) | (int16(buf[i+1]) << 8)
			out[i/2] = float64(sample) / 32768.0
		}
		return out, nil
	}

	return readChunk, nil, sampleRate, nil
}

func initWAV(r io.ReadSeeker) (func() ([]float64, error), func() error, int, error) {
	decoder := wav.NewDecoder(r)
	if !decoder.IsValidFile() {
		return nil, nil, 0, errors.New("invalid wav file")
	}

	format := decoder.Format()
	if format == nil {
		return nil, nil, 0, errors.New("could not get wav format")
	}

	samplesPerChunk := format.SampleRate / 10
	buf := &audio.IntBuffer{
		Format:         format,
		Data:           make([]int, samplesPerChunk*format.NumChannels),
		SourceBitDepth: int(decoder.BitDepth),
	}

	readChunk := func() ([]float64, error) {
		n, err := decoder.PCMBuffer(buf)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.EOF
		}

		maxVal := float64(int(1)<<(decoder.BitDepth-1) - 1)
		out := make([]float64, n)
		for i := 0; i < n; i++ {
			out[i] = float64(buf.Data[i]) / maxVal
		}
		return out, nil
	}

	return readChunk, nil, format.SampleRate, nil
}

func initOGG(r io.Reader) (func() ([]float64, error), func() error, int, error) {
	decoder, err := oggvorbis.NewReader(r)
	if err != nil {
		return nil, nil, 0, err
	}

	sampleRate := decoder.SampleRate()
	channels := decoder.Channels()
	samplesPerChunk := sampleRate / 10
	buf := make([]float32, samplesPerChunk*channels)

	readChunk := func() ([]float64, error) {
		n, err := decoder.Read(buf)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if n == 0 {
			return nil, io.EOF
		}

		out := make([]float64, n)
		for i := 0; i < n; i++ {
			out[i] = float64(buf[i])
		}
		return out, nil
	}

	return readChunk, nil, sampleRate, nil
}
