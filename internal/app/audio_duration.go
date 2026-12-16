package app

import (
	"encoding/binary"
	"path"
	"strings"

	"github.com/gitsang/aigw/internal/translate"
)

// fillASRDurationFromAudio backfills the response duration and usage from the
// request audio header when the upstream omitted them. Whisper-style JSON
// responses often carry only {"text": "..."}, which would otherwise bill zero
// seconds.
func fillASRDurationFromAudio(resp *translate.ASRResponse, req translate.ASRRequest) {
	if resp.Usage.AudioSeconds > 0 || len(req.Audio) == 0 {
		return
	}
	seconds := audioDurationSeconds(req.Audio, req.Filename)
	if seconds <= 0 {
		return
	}
	if resp.Duration == 0 {
		resp.Duration = seconds
	}
	resp.Usage.AudioSeconds = seconds
}

// audioDurationSeconds estimates the duration of an audio payload from its
// container header. It returns 0 when the format is unsupported or the header
// lacks the information needed to compute a duration.
func audioDurationSeconds(data []byte, filename string) float64 {
	if len(data) == 0 {
		return 0
	}
	// A recognized extension picks the parser first, so an unusual payload is
	// not misread by another container's sniffer.
	switch strings.ToLower(path.Ext(filename)) {
	case ".wav", ".wave":
		if d := wavDuration(data); d > 0 {
			return d
		}
	case ".flac":
		if d := flacDuration(data); d > 0 {
			return d
		}
	case ".ogg", ".oga", ".opus":
		if d := oggDuration(data); d > 0 {
			return d
		}
	case ".mp3":
		if d := mp3Duration(data); d > 0 {
			return d
		}
	}
	for _, parse := range []func([]byte) float64{wavDuration, flacDuration, oggDuration, mp3Duration} {
		if d := parse(data); d > 0 {
			return d
		}
	}
	return 0
}

// wavDuration reads the fmt and data chunks of a RIFF/WAVE payload.
func wavDuration(data []byte) float64 {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	var dataSize uint64
	hasFmt, hasData := false, false
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := uint64(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := off + 8
		if size > uint64(len(data)-body) && id != "data" {
			break
		}
		switch id {
		case "fmt ":
			if size >= 12 && body+12 <= len(data) {
				byteRate = binary.LittleEndian.Uint32(data[body+8 : body+12])
				hasFmt = true
			}
		case "data":
			dataSize = size
			hasData = true
			// Streaming WAV writers leave the size at 0 or 0xFFFFFFFF and stop
			// at EOF, so clamp to what the payload actually holds.
			if remaining := uint64(len(data) - body); dataSize == 0 || dataSize > remaining {
				dataSize = remaining
			}
		}
		if hasFmt && hasData {
			break
		}
		step := size + size&1
		if step == 0 || step > uint64(len(data)-body) {
			break
		}
		off = body + int(step)
	}
	if !hasFmt || !hasData || byteRate == 0 || dataSize == 0 {
		return 0
	}
	return float64(dataSize) / float64(byteRate)
}

// flacDuration reads the STREAMINFO metadata block of a native FLAC stream.
func flacDuration(data []byte) float64 {
	if len(data) < 42 || string(data[0:4]) != "fLaC" {
		return 0
	}
	if data[4]&0x7f != 0 {
		return 0
	}
	info := data[8:42]
	sampleRate := uint32(info[10])<<12 | uint32(info[11])<<4 | uint32(info[12])>>4
	totalSamples := uint64(info[13]&0x0f)<<32 | uint64(binary.BigEndian.Uint32(info[14:18]))
	if sampleRate == 0 || totalSamples == 0 {
		return 0
	}
	return float64(totalSamples) / float64(sampleRate)
}

// oggPage decodes one Ogg page at off, returning its granule position, payload
// and the offset of the next page.
func oggPage(data []byte, off int) (granule uint64, payload []byte, next int, ok bool) {
	if off+27 > len(data) || string(data[off:off+4]) != "OggS" {
		return 0, nil, 0, false
	}
	granule = binary.LittleEndian.Uint64(data[off+6 : off+14])
	segments := int(data[off+26])
	tableEnd := off + 27 + segments
	if tableEnd > len(data) {
		return 0, nil, 0, false
	}
	bodyLen := 0
	for i := 0; i < segments; i++ {
		bodyLen += int(data[off+27+i])
	}
	payloadEnd := tableEnd + bodyLen
	if payloadEnd > len(data) {
		payloadEnd = len(data)
	}
	return granule, data[tableEnd:payloadEnd], payloadEnd, true
}

// oggDuration handles Ogg Vorbis and Ogg Opus: the codec identifies the sample
// rate, the last page granule position gives the total samples.
func oggDuration(data []byte) float64 {
	_, firstPayload, _, ok := oggPage(data, 0)
	if !ok {
		return 0
	}
	var sampleRate float64
	var preSkip uint64
	switch {
	case len(firstPayload) >= 16 && string(firstPayload[0:8]) == "OpusHead":
		sampleRate = 48000
		preSkip = uint64(binary.LittleEndian.Uint16(firstPayload[10:12]))
	case len(firstPayload) >= 16 && string(firstPayload[0:7]) == "\x01vorbis":
		sampleRate = float64(binary.LittleEndian.Uint32(firstPayload[12:16]))
	default:
		return 0
	}
	if sampleRate == 0 {
		return 0
	}
	var lastGranule uint64
	found := false
	for off := 0; off+27 <= len(data); {
		granule, _, next, ok := oggPage(data, off)
		if !ok || next <= off {
			break
		}
		if granule != ^uint64(0) {
			lastGranule = granule
			found = true
		}
		off = next
	}
	if !found || lastGranule <= preSkip {
		return 0
	}
	return float64(lastGranule-preSkip) / sampleRate
}

// mp3Bitrates holds kbps tables indexed by [MPEG2/2.5?, layer] with layer 0 =
// Layer I, 1 = Layer II, 2 = Layer III.
var mp3Bitrates = [2][3][16]int{
	{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
	},
	{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
	},
}

var mp3SampleRates = [3][3]int{
	{44100, 48000, 32000}, // MPEG 1
	{22050, 24000, 16000}, // MPEG 2
	{11025, 12000, 8000},  // MPEG 2.5
}

type mp3FrameHeader struct {
	versionIndex int // 0 = MPEG 1, 1 = MPEG 2, 2 = MPEG 2.5
	layerIndex   int // 0 = Layer I, 1 = Layer II, 2 = Layer III
	bitrate      int // bits per second
	sampleRate   int
	channels     int
	samples      int // samples per frame
	frameSize    int // bytes
}

func parseMP3FrameHeader(data []byte, off int) (mp3FrameHeader, bool) {
	if off+4 > len(data) {
		return mp3FrameHeader{}, false
	}
	b1, b2, b3 := data[off+1], data[off+2], data[off+3]
	if data[off] != 0xFF || b1&0xE0 != 0xE0 {
		return mp3FrameHeader{}, false
	}
	versionBits := (b1 >> 3) & 0x03
	layerBits := (b1 >> 1) & 0x03
	if versionBits == 1 || layerBits == 0 {
		return mp3FrameHeader{}, false
	}
	var versionIndex int
	switch versionBits {
	case 3:
		versionIndex = 0
	case 2:
		versionIndex = 1
	default:
		versionIndex = 2
	}
	bitrateIndex := int((b2 >> 4) & 0x0f)
	sampleRateIndex := int((b2 >> 2) & 0x03)
	if bitrateIndex == 0 || bitrateIndex == 15 || sampleRateIndex == 3 {
		return mp3FrameHeader{}, false
	}
	padding := int((b2 >> 1) & 0x01)
	layerIndex := 3 - int(layerBits)
	table := 0
	if versionIndex != 0 {
		table = 1
	}
	bitrate := mp3Bitrates[table][layerIndex][bitrateIndex] * 1000
	sampleRate := mp3SampleRates[versionIndex][sampleRateIndex]
	if bitrate == 0 || sampleRate == 0 {
		return mp3FrameHeader{}, false
	}
	samples := 1152
	switch layerIndex {
	case 0:
		samples = 384
	case 1:
		samples = 1152
	default:
		if versionIndex != 0 {
			samples = 576
		}
	}
	frameSize := samples/8*bitrate/sampleRate + padding
	if layerIndex == 0 {
		frameSize += 3 * padding // Layer I slots are 4 bytes
	}
	if frameSize <= 4 {
		return mp3FrameHeader{}, false
	}
	channels := 2
	if b3>>6 == 3 {
		channels = 1
	}
	return mp3FrameHeader{
		versionIndex: versionIndex,
		layerIndex:   layerIndex,
		bitrate:      bitrate,
		sampleRate:   sampleRate,
		channels:     channels,
		samples:      samples,
		frameSize:    frameSize,
	}, true
}

// mp3Duration locates the first MPEG audio frame, prefers the Xing/Info frame
// count when present and otherwise estimates from the frame bitrate.
func mp3Duration(data []byte) float64 {
	start := 0
	if len(data) >= 10 && string(data[0:3]) == "ID3" {
		size := int(data[6]&0x7f)<<21 | int(data[7]&0x7f)<<14 | int(data[8]&0x7f)<<7 | int(data[9]&0x7f)
		start = 10 + size
		if data[5]&0x10 != 0 {
			start += 10 // footer
		}
	}
	if start < 0 || start+4 > len(data) {
		return 0
	}
	limit := len(data) - 4
	if limit > start+64*1024 {
		limit = start + 64*1024
	}
	for off := start; off <= limit; off++ {
		h, ok := parseMP3FrameHeader(data, off)
		if !ok {
			continue
		}
		// Confirm with the following frame so a sync word inside binary data
		// is not mistaken for audio.
		if off+h.frameSize+4 <= len(data) {
			if _, ok := parseMP3FrameHeader(data, off+h.frameSize); !ok {
				continue
			}
		}
		if h.layerIndex == 2 {
			if seconds, ok := mp3XingDuration(data, off, h); ok {
				return seconds
			}
		}
		audioBytes := len(data) - off
		if audioBytes >= 128 && string(data[len(data)-128:len(data)-125]) == "TAG" {
			audioBytes -= 128 // ID3v1 trailer
		}
		if frames := audioBytes / h.frameSize; frames > 0 {
			return float64(frames*h.samples) / float64(h.sampleRate)
		}
		return float64(h.samples) / float64(h.sampleRate)
	}
	return 0
}

// mp3XingDuration reads the frame count from a Xing/Info VBR header.
func mp3XingDuration(data []byte, off int, h mp3FrameHeader) (float64, bool) {
	sideInfo := 32
	if h.versionIndex != 0 {
		sideInfo = 17
	}
	if h.channels == 1 {
		sideInfo = 17
		if h.versionIndex != 0 {
			sideInfo = 9
		}
	}
	xing := off + 4 + sideInfo
	if xing+12 > len(data) {
		return 0, false
	}
	if string(data[xing:xing+4]) != "Xing" && string(data[xing:xing+4]) != "Info" {
		return 0, false
	}
	flags := binary.BigEndian.Uint32(data[xing+4 : xing+8])
	if flags&0x01 == 0 {
		return 0, false
	}
	frames := binary.BigEndian.Uint32(data[xing+8 : xing+12])
	if frames == 0 {
		return 0, false
	}
	return float64(uint64(frames)*uint64(h.samples)) / float64(h.sampleRate), true
}
