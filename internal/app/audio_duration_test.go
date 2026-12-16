package app

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/gitsang/aigw/internal/translate"
)

func buildWAV(byteRate uint32, dataBytes int) []byte {
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(&buf, binary.LittleEndian, uint32(8000))
	_ = binary.Write(&buf, binary.LittleEndian, byteRate)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(8))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dataBytes))
	buf.Write(make([]byte, dataBytes))
	return buf.Bytes()
}

func buildFLAC(sampleRate uint32, totalSamples uint64) []byte {
	info := make([]byte, 34)
	info[10] = byte(sampleRate >> 12)
	info[11] = byte(sampleRate >> 4)
	info[12] = byte((sampleRate&0x0f)<<4 | 1<<1 | (16 >> 4))
	info[13] = byte((16&0x0f)<<4) | byte((totalSamples>>32)&0x0f)
	binary.BigEndian.PutUint32(info[14:18], uint32(totalSamples))
	out := []byte("fLaC")
	out = append(out, 0x00, 0x00, 0x00, 34)
	out = append(out, info...)
	return out
}

func buildOggPage(granule uint64, payload []byte) []byte {
	page := make([]byte, 27+1+len(payload))
	copy(page[0:4], "OggS")
	binary.LittleEndian.PutUint64(page[6:14], granule)
	page[26] = 1
	page[27] = byte(len(payload))
	copy(page[28:], payload)
	return page
}

func buildOggVorbis(sampleRate uint32, totalSamples uint64) []byte {
	payload := make([]byte, 16)
	copy(payload, "\x01vorbis")
	payload[11] = 1
	binary.LittleEndian.PutUint32(payload[12:16], sampleRate)
	first := buildOggPage(0, payload)
	last := buildOggPage(totalSamples, []byte{0x00})
	return append(first, last...)
}

func buildMP3Frames(frames int) []byte {
	frame := make([]byte, 417) // MPEG1 Layer III, 128 kbps, 44100 Hz, stereo
	frame[0], frame[1], frame[2], frame[3] = 0xFF, 0xFB, 0x90, 0x00
	var out []byte
	for i := 0; i < frames; i++ {
		out = append(out, frame...)
	}
	return out
}

func buildMP3WithXing(xingFrames uint32) []byte {
	data := buildMP3Frames(2)
	copy(data[36:40], "Xing")
	binary.BigEndian.PutUint32(data[40:44], 0x01)
	binary.BigEndian.PutUint32(data[44:48], xingFrames)
	return data
}

func TestAudioDurationSeconds(t *testing.T) {
	cases := []struct {
		name     string
		file     string
		data     []byte
		want     float64
		wantZero bool
	}{
		{name: "wav", file: "a.wav", data: buildWAV(16000, 16000), want: 1.0},
		{name: "wav sniffed", data: buildWAV(8000, 4000), want: 0.5},
		{name: "flac", file: "a.flac", data: buildFLAC(44100, 88200), want: 2.0},
		{name: "ogg vorbis", file: "a.ogg", data: buildOggVorbis(48000, 96000), want: 2.0},
		{name: "mp3 xing", file: "a.mp3", data: buildMP3WithXing(1000), want: 1000.0 * 1152.0 / 44100.0},
		{name: "mp3 cbr", file: "a.mp3", data: buildMP3Frames(38), want: 38.0 * 1152.0 / 44100.0},
		{name: "mp3 id3", file: "a.mp3", data: append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a0123456789"), buildMP3Frames(38)...), want: 38.0 * 1152.0 / 44100.0},
		{name: "empty", file: "a.wav", wantZero: true},
		{name: "garbage", file: "a.mp3", data: []byte("not audio at all"), wantZero: true},
	}
	for _, c := range cases {
		got := audioDurationSeconds(c.data, c.file)
		if c.wantZero {
			if got != 0 {
				t.Errorf("%s: duration = %v, want 0", c.name, got)
			}
			continue
		}
		if math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s: duration = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFillASRDurationFromAudio(t *testing.T) {
	req := translate.ASRRequest{Audio: buildWAV(16000, 16000), Filename: "a.wav"}
	resp := translate.ASRResponse{Text: "hello"}
	fillASRDurationFromAudio(&resp, req)
	if math.Abs(resp.Duration-1.0) > 1e-9 || math.Abs(resp.Usage.AudioSeconds-1.0) > 1e-9 {
		t.Fatalf("backfilled duration = %v, usage seconds = %v, want 1.0", resp.Duration, resp.Usage.AudioSeconds)
	}

	// Upstream-reported duration wins over the local estimate.
	reported := translate.ASRResponse{Duration: 3, Usage: translate.Usage{AudioSeconds: 3}}
	fillASRDurationFromAudio(&reported, translate.ASRRequest{Audio: buildWAV(16000, 16000)})
	if reported.Usage.AudioSeconds != 3 || reported.Duration != 3 {
		t.Errorf("reported duration overwritten: %+v", reported)
	}

	// Unknown audio leaves the response untouched.
	unknown := translate.ASRResponse{Text: "x"}
	fillASRDurationFromAudio(&unknown, translate.ASRRequest{Audio: []byte("junk")})
	if unknown.Usage.AudioSeconds != 0 || unknown.Duration != 0 {
		t.Errorf("unknown audio produced duration: %+v", unknown)
	}
}
