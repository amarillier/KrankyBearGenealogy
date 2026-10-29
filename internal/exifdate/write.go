package exifdate

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// ErrNoDateTag means the photo has EXIF data but no date-taken tag. Adding one
// would mean rewriting the camera's data structures, which can break offsets in
// vendor-specific data, so it is not attempted.
var ErrNoDateTag = errors.New("the photo has EXIF data but no date-taken tag to update")

// SetDate returns a copy of the JPEG in data with its date taken set to date
// ("YYYY-MM-DD"). The image itself is never touched: only metadata bytes change.
//
//   - If the photo already has a DateTimeOriginal tag, its date is overwritten in
//     place and the time of day is kept (or set to 00:00:00 if it was blank or
//     invalid). Nothing else in the file moves.
//   - If the photo has no EXIF data at all (a scan, say), a minimal EXIF segment
//     holding just the date is inserted after the JFIF header.
//   - If it has EXIF data but no DateTimeOriginal, ErrNoDateTag is returned.
//
// DateTimeDigitized and DateTime are left alone; for a scan they describe when it
// was scanned and edited, not when the photograph was taken.
func SetDate(data []byte, date string) ([]byte, error) {
	exifStamp, err := toExifDate(date)
	if err != nil {
		return nil, err
	}
	start, end, insertAt, err := locateExif(data)
	if err != nil {
		return nil, err
	}

	var out []byte
	if start < 0 {
		out = insertExif(data, insertAt, exifStamp+" 00:00:00")
	} else {
		out, err = patchOriginal(data, start, end, exifStamp)
		if err != nil {
			return nil, err
		}
	}

	// Read it back: never hand out a file we cannot read the date from
	if got, ok := DateTaken(out); !ok || got != date {
		return nil, fmt.Errorf("could not verify the written date (read back %q)", got)
	}
	return out, nil
}

// toExifDate converts "YYYY-MM-DD" to EXIF's "YYYY:MM:DD", rejecting anything
// that is not a complete, real date.
func toExifDate(date string) (string, error) {
	if len(date) != 10 || date[4] != '-' || date[7] != '-' {
		return "", fmt.Errorf("EXIF needs a complete date in YYYY-MM-DD form, got %q", date)
	}
	stamp := strings.ReplaceAll(date, "-", ":")
	if _, ok := parseDate(stamp); !ok {
		return "", fmt.Errorf("%q is not a valid date", date)
	}
	return stamp, nil
}

// patchOriginal overwrites the date part of DateTimeOriginal inside the Exif
// payload data[start:end], keeping the file the same length.
func patchOriginal(data []byte, start, end int, exifStamp string) ([]byte, error) {
	tiff := data[start:end]
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, ErrNoDateTag
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return nil, ErrNoDateTag
	}
	ifd0 := readIFD(tiff, order, order.Uint32(tiff[4:8]))
	exifOff, ok := ifd0.pointers[tagExifIFD]
	if !ok {
		return nil, ErrNoDateTag
	}
	valueOff, count, ok := findASCIIValue(tiff, order, exifOff, tagDateTimeOriginal)
	if !ok || count < 19 {
		return nil, ErrNoDateTag
	}

	out := append([]byte(nil), data...)
	field := out[start+int(valueOff) : start+int(valueOff)+19]
	timePart := "00:00:00"
	if len(field) == 19 && validTime(string(field[11:19])) {
		timePart = string(field[11:19])
	}
	copy(field, exifStamp+" "+timePart)
	return out, nil
}

// findASCIIValue locates the out-of-line ASCII value of tag within one IFD and
// returns its offset and length, bounds-checked against the TIFF data.
func findASCIIValue(tiff []byte, order binary.ByteOrder, ifdOffset uint32, tag uint16) (offset, count uint32, ok bool) {
	if uint64(ifdOffset)+2 > uint64(len(tiff)) {
		return 0, 0, false
	}
	n := int(order.Uint16(tiff[ifdOffset:]))
	if n > maxIFDEntries {
		return 0, 0, false
	}
	for i := 0; i < n; i++ {
		entry := uint64(ifdOffset) + 2 + uint64(i)*12
		if entry+12 > uint64(len(tiff)) {
			return 0, 0, false
		}
		e := tiff[entry : entry+12]
		if order.Uint16(e[0:2]) != tag || order.Uint16(e[2:4]) != 2 {
			continue
		}
		count = order.Uint32(e[4:8])
		offset = order.Uint32(e[8:12])
		if count <= 4 || uint64(offset)+uint64(count) > uint64(len(tiff)) {
			return 0, 0, false
		}
		return offset, count, true
	}
	return 0, 0, false
}

// validTime reports whether s looks like "HH:MM:SS" with sensible values.
func validTime(s string) bool {
	if len(s) != 8 || s[2] != ':' || s[5] != ':' {
		return false
	}
	h, m, sec := atoi2(s[0:2]), atoi2(s[3:5]), atoi2(s[6:8])
	return h >= 0 && h < 24 && m >= 0 && m < 60 && sec >= 0 && sec < 60
}

func atoi2(s string) int {
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return -1
	}
	return int(s[0]-'0')*10 + int(s[1]-'0')
}

// insertExif returns data with a minimal Exif APP1 segment (big-endian TIFF:
// IFD0 pointing at an Exif IFD holding ExifVersion and DateTimeOriginal)
// inserted at offset at.
func insertExif(data []byte, at int, stamp string) []byte {
	be := binary.BigEndian
	const (
		ifd0Off    = 8
		exifIFDOff = ifd0Off + 2 + 12 + 4      // 26
		valueOff   = exifIFDOff + 2 + 12*2 + 4 // 56
		tiffLen    = valueOff + 20
	)
	tiff := make([]byte, tiffLen)
	copy(tiff, "MM")
	be.PutUint16(tiff[2:], 42)
	be.PutUint32(tiff[4:], ifd0Off)

	// IFD0: one entry, the pointer to the Exif IFD
	be.PutUint16(tiff[ifd0Off:], 1)
	e := tiff[ifd0Off+2:]
	be.PutUint16(e[0:], tagExifIFD)
	be.PutUint16(e[2:], 4) // LONG
	be.PutUint32(e[4:], 1)
	be.PutUint32(e[8:], exifIFDOff)

	// Exif IFD: ExifVersion 0230 (UNDEFINED, inline), DateTimeOriginal (ASCII, 20 bytes)
	be.PutUint16(tiff[exifIFDOff:], 2)
	e = tiff[exifIFDOff+2:]
	be.PutUint16(e[0:], 0x9000)
	be.PutUint16(e[2:], 7)
	be.PutUint32(e[4:], 4)
	copy(e[8:12], "0230")
	be.PutUint16(e[12:], tagDateTimeOriginal)
	be.PutUint16(e[14:], 2)
	be.PutUint32(e[16:], 20)
	be.PutUint32(e[20:], valueOff)
	copy(tiff[valueOff:], stamp) // the 20th byte stays 0, the ASCII terminator

	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 4, 4+len(payload))
	seg[0], seg[1] = 0xFF, 0xE1
	be.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)

	out := make([]byte, 0, len(data)+len(seg))
	out = append(out, data[:at]...)
	out = append(out, seg...)
	return append(out, data[at:]...)
}
