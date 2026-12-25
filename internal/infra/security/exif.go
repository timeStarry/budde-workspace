package security

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// StripEXIF removes EXIF/IPTC/XMP/comment metadata chunks losslessly for JPEG, PNG, and WebP.
// Unsupported MIME types are returned unchanged.
func StripEXIF(mime string, data []byte) []byte {
	switch mime {
	case "image/jpeg":
		return stripJPEGMetadata(data)
	case "image/png":
		return stripPNGMetadata(data)
	case "image/webp":
		return stripWebPMetadata(data)
	default:
		return data
	}
}

func stripJPEGMetadata(data []byte) []byte {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return data
	}
	var out bytes.Buffer
	out.Write(data[:2]) // SOI
	i := 2
	for i < len(data) {
		if data[i] != 0xff {
			out.Write(data[i:])
			break
		}
		// Skip fill 0xFF bytes.
		for i < len(data) && data[i] == 0xff {
			i++
		}
		if i >= len(data) {
			break
		}
		marker := data[i]
		i++
		// SOS (Start of Scan): copy remaining image stream verbatim.
		if marker == 0xda {
			out.Write([]byte{0xff, marker})
			out.Write(data[i:])
			break
		}
		// EOI or standalone restart markers.
		if marker == 0xd9 || (marker >= 0xd0 && marker <= 0xd7) || marker == 0x01 {
			out.Write([]byte{0xff, marker})
			continue
		}
		if i+2 > len(data) {
			return data
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return data
		}
		// Strip APP1 (EXIF/XMP), APP13 (IPTC/Photoshop), and COM (comment).
		if marker == 0xe1 || marker == 0xed || marker == 0xfe {
			i += segLen
			continue
		}
		out.Write([]byte{0xff, marker})
		out.Write(data[i : i+segLen])
		i += segLen
	}
	return out.Bytes()
}

var pngSig = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func stripPNGMetadata(data []byte) []byte {
	if !bytes.HasPrefix(data, pngSig) {
		return data
	}
	var out bytes.Buffer
	out.Write(pngSig)
	i := len(pngSig)
	for i+8 <= len(data) {
		chunkLen := int(binary.BigEndian.Uint32(data[i : i+4]))
		chunkType := string(data[i+4 : i+8])
		end := i + 12 + chunkLen
		if chunkLen < 0 || end > len(data) {
			return data
		}
		switch chunkType {
		case "eXIf", "tEXt", "iTXt", "zTXt":
			// Drop metadata chunk.
		default:
			out.Write(data[i:end])
		}
		i = end
		if chunkType == "IEND" {
			break
		}
	}
	_ = crc32.IEEE
	return out.Bytes()
}

func stripWebPMetadata(data []byte) []byte {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return data
	}
	var body bytes.Buffer
	body.WriteString("WEBP")
	i := 12
	for i+8 <= len(data) {
		fourCC := string(data[i : i+4])
		size := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		padded := size + (size % 2)
		end := i + 8 + padded
		if size < 0 || end > len(data) {
			return data
		}
		if fourCC == "EXIF" || fourCC == "XMP " {
			i = end
			continue
		}
		body.Write(data[i:end])
		i = end
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(body.Len()))
	out.Write(lenBuf[:])
	out.Write(body.Bytes())
	return out.Bytes()
}
