// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
)

// Metadata is what re-encoding the pixels would otherwise throw away.
type Metadata struct {
	Exif []byte // the TIFF block, without any container header
	ICC  []byte // the colour profile
}

func (m Metadata) Empty() bool { return len(m.Exif) == 0 && len(m.ICC) == 0 }

const (
	exifHeader = "Exif\x00\x00"
	iccHeader  = "ICC_PROFILE\x00"
	pngMagic   = "\x89PNG\r\n\x1a\n"
	maxMeta    = 8 << 20
)

// ReadMetadata takes what it can from a JPEG, PNG or WebP. A damaged file simply yields less.
func ReadMetadata(path string) Metadata {
	f, err := os.Open(path)
	if err != nil {
		return Metadata{}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return Metadata{}
	}
	var m Metadata
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8}):
		var icc [256][]byte
		eachSegment(data, func(marker byte, body []byte) {
			switch {
			case marker == 0xe1 && bytes.HasPrefix(body, []byte(exifHeader)) && m.Exif == nil:
				m.Exif = bytes.Clone(body[len(exifHeader):])
			case marker == 0xe2 && bytes.HasPrefix(body, []byte(iccHeader)) && len(body) > 14:
				icc[body[12]] = body[14:]
			}
		})
		for _, part := range icc {
			m.ICC = append(m.ICC, part...)
		}
	case bytes.HasPrefix(data, []byte(pngMagic)):
		eachChunk(data, func(kind string, body []byte) {
			switch kind {
			case "eXIf":
				m.Exif = bytes.Clone(body)
			case "iCCP":
				if _, rest, ok := bytes.Cut(body, []byte{0}); ok && len(rest) > 1 {
					if r, err := zlib.NewReader(bytes.NewReader(rest[1:])); err == nil {
						if profile, err := io.ReadAll(io.LimitReader(r, maxMeta)); err == nil {
							m.ICC = profile
						}
					}
				}
			}
		})
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		eachRIFF(data[12:], func(kind string, body []byte) {
			switch kind {
			case "EXIF":
				m.Exif = bytes.Clone(bytes.TrimPrefix(body, []byte(exifHeader)))
			case "ICCP":
				m.ICC = bytes.Clone(body)
			}
		})
	}
	return m
}

func eachSegment(data []byte, fn func(marker byte, body []byte)) {
	for i := 2; i+4 <= len(data) && data[i] == 0xff; {
		marker := data[i+1]
		if marker == 0xda || marker == 0xd9 { // the picture itself
			return
		}
		n := int(binary.BigEndian.Uint16(data[i+2:]))
		if n < 2 || i+2+n > len(data) {
			return
		}
		fn(marker, data[i+4:i+2+n])
		i += 2 + n
	}
}

func eachChunk(data []byte, fn func(kind string, body []byte)) {
	for i := len(pngMagic); i+12 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[i:]))
		if n < 0 || n > len(data)-i-12 {
			return
		}
		fn(string(data[i+4:i+8]), data[i+8:i+8+n])
		i += 12 + n
	}
}

func eachRIFF(data []byte, fn func(kind string, body []byte)) {
	for i := 0; i+8 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[i+4:]))
		if n < 0 || n > len(data)-i-8 {
			return
		}
		fn(string(data[i:i+4]), data[i+8:i+8+n])
		i += 8 + n + n%2
	}
}

// WriteMetadata puts the metadata into an encoded file. It returns false for a format that
// cannot hold it.
func WriteMetadata(path string, format Format, m Metadata) (bool, error) {
	if m.Empty() {
		return true, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var out []byte
	switch format {
	case FormatJPEG:
		out = jpegWith(data, m)
	case FormatPNG:
		out = pngWith(data, m)
	case FormatWebP:
		out = webpWith(data, m)
	}
	if out == nil {
		return false, nil
	}
	return true, os.WriteFile(path, out, 0o600)
}

func jpegWith(data []byte, m Metadata) []byte {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return nil
	}
	out := bytes.Clone(data[:2])
	segment := func(marker byte, body []byte) {
		out = append(out, 0xff, marker)
		out = binary.BigEndian.AppendUint16(out, uint16(len(body)+2))
		out = append(out, body...)
	}
	if len(m.Exif) > 0 && len(m.Exif) <= 0xffff-2-len(exifHeader) {
		segment(0xe1, append([]byte(exifHeader), m.Exif...))
	}
	const part = 0xffff - 2 - 14
	if count := (len(m.ICC) + part - 1) / part; count > 0 && count < 256 {
		for i := range count {
			body := append([]byte(iccHeader), byte(i+1), byte(count))
			segment(0xe2, append(body, m.ICC[i*part:min((i+1)*part, len(m.ICC))]...))
		}
	}
	return append(out, data[2:]...)
}

func pngWith(data []byte, m Metadata) []byte {
	// The signature and the header chunk, which must stay first.
	const head = 8 + 25
	if len(data) < head || !bytes.HasPrefix(data, []byte(pngMagic)) {
		return nil
	}
	out := bytes.Clone(data[:head])
	chunk := func(kind string, body []byte) {
		out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
		start := len(out)
		out = append(out, kind...)
		out = append(out, body...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
	}
	if len(m.ICC) > 0 {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		_, _ = w.Write(m.ICC)
		_ = w.Close()
		chunk("iCCP", append([]byte("icc\x00\x00"), z.Bytes()...))
	}
	if len(m.Exif) > 0 {
		chunk("eXIf", m.Exif)
	}
	return append(out, data[head:]...)
}

func webpWith(data []byte, m Metadata) []byte {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil
	}
	var width, height int
	var flags byte
	var picture []byte
	chunk := func(out []byte, kind string, body []byte) []byte {
		out = append(out, kind...)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
		out = append(out, body...)
		if len(body)%2 == 1 {
			out = append(out, 0)
		}
		return out
	}
	eachRIFF(data[12:], func(kind string, body []byte) {
		switch kind {
		case "VP8 ":
			if len(body) >= 10 {
				width = int(binary.LittleEndian.Uint16(body[6:]) & 0x3fff)
				height = int(binary.LittleEndian.Uint16(body[8:]) & 0x3fff)
			}
		case "VP8L":
			if len(body) >= 5 {
				bits := binary.LittleEndian.Uint32(body[1:])
				width, height = int(bits&0x3fff)+1, int(bits>>14&0x3fff)+1
				if bits>>28&1 == 1 {
					flags |= 0x10
				}
			}
		case "VP8X":
			if len(body) >= 10 {
				flags |= body[0] & 0x12
				width = 1 + int(body[4]) | int(body[5])<<8 | int(body[6])<<16
				height = 1 + int(body[7]) | int(body[8])<<8 | int(body[9])<<16
			}
			return
		case "ICCP", "EXIF":
			return
		}
		picture = chunk(picture, kind, body)
	})
	if width == 0 || height == 0 {
		return nil
	}
	if len(m.ICC) > 0 {
		flags |= 0x20
	}
	if len(m.Exif) > 0 {
		flags |= 0x08
	}
	w, h := width-1, height-1
	body := chunk([]byte("WEBP"), "VP8X", []byte{flags, 0, 0, 0, byte(w), byte(w >> 8), byte(w >> 16), byte(h), byte(h >> 8), byte(h >> 16)})
	if len(m.ICC) > 0 {
		body = chunk(body, "ICCP", m.ICC)
	}
	body = append(body, picture...)
	if len(m.Exif) > 0 {
		body = chunk(body, "EXIF", m.Exif)
	}
	out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
	return append(out, body...)
}

// EditExif sets the orientation to "normal", because the pixels have been turned already, and
// can blank out where the photo was taken. It returns nil if the block cannot be trusted, since
// a location must never be kept by mistake.
func EditExif(exif []byte, removeLocation bool) []byte {
	if len(exif) < 8 {
		return nil
	}
	data := bytes.Clone(exif)
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil
	}
	ifd := int(order.Uint32(data[4:]))
	if ifd < 8 || ifd+2 > len(data) {
		return nil
	}
	count := int(order.Uint16(data[ifd:]))
	end := ifd + 2 + count*12 + 4
	if end > len(data) {
		return nil
	}
	for i := 0; i < count; i++ {
		entry := data[ifd+2+i*12:]
		switch order.Uint16(entry) {
		case 0x0112:
			order.PutUint16(entry[8:], 1)
		case 0x8825:
			if !removeLocation {
				continue
			}
			if !blankIFD(data, order, int(order.Uint32(entry[8:]))) {
				return nil
			}
			// Close the gap the pointer leaves.
			at := ifd + 2 + i*12
			copy(data[at:end], data[at+12:end])
			clear(data[end-12 : end])
			count--
			order.PutUint16(data[ifd:], uint16(count))
			end -= 12
			i--
		}
	}
	return data
}

// blankIFD zeroes a directory and every value it points to.
func blankIFD(data []byte, order binary.ByteOrder, at int) bool {
	if at < 8 || at+2 > len(data) {
		return false
	}
	count := int(order.Uint16(data[at:]))
	if at+2+count*12 > len(data) {
		return false
	}
	sizes := map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 7: 1, 9: 4, 10: 8}
	for i := range count {
		entry := data[at+2+i*12:]
		n := int(order.Uint32(entry[4:])) * sizes[order.Uint16(entry[2:])]
		if n > 4 {
			offset := int(order.Uint32(entry[8:]))
			if offset < 8 || n > len(data)-offset {
				return false
			}
			clear(data[offset : offset+n])
		}
	}
	clear(data[at : at+2+count*12])
	return true
}
