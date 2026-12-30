package adapters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

func decodeText(data []byte, maxBytes int64) (string, string, error) {
	if int64(len(data)) > maxBytes {
		return "", "", ErrInputTooLarge
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}):
		data = data[3:]
		if !utf8.Valid(data) {
			return "", "", fmt.Errorf("%w: invalid UTF-8 after BOM", ErrInvalidInput)
		}
		return string(data), "utf-8", nil
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		text, err := decodeUTF16(data[2:], binary.LittleEndian)
		if err != nil {
			return "", "", err
		}
		return text, "utf-16le", nil
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		text, err := decodeUTF16(data[2:], binary.BigEndian)
		if err != nil {
			return "", "", err
		}
		return text, "utf-16be", nil
	default:
		if !utf8.Valid(data) {
			return "", "", fmt.Errorf("%w: unsupported or invalid text encoding", ErrUnsupportedFormat)
		}
		return string(data), "utf-8", nil
	}
}

func decodeUTF16(data []byte, order binary.ByteOrder) (string, error) {
	if len(data)%2 != 0 {
		return "", fmt.Errorf("%w: odd UTF-16 byte length", ErrInvalidInput)
	}
	units := make([]uint16, 0, len(data)/2)
	for index := 0; index < len(data); index += 2 {
		units = append(units, order.Uint16(data[index:index+2]))
	}
	return string(utf16.Decode(units)), nil
}
