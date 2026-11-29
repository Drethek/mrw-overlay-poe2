package speedrun

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"time"
)

// Read reads what the log at path added since the book last read it. The
// first read goes through the whole log (it may be hundreds of MB): first
// for the names of the other players, then for the runs. A log read before
// up to a point that is no longer there (cleared, or another file) is read
// again from its start, leaving out what the book already has. It tells
// whether anything was read.
func (b *Book) Read(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	size := info.Size()
	if b.Pos.Path != path || b.Pos.Offset > size {
		if !b.Pos.Last.IsZero() {
			b.Skip = b.Pos.Last
		}
		b.Pos = Pos{Path: path, Last: b.Pos.Last}
		b.Slice = Slice{}
		if err := b.readOthers(f, size); err != nil {
			return false, err
		}
	}
	if b.Pos.Offset == size {
		return false, nil
	}
	r := bufio.NewReaderSize(io.NewSectionReader(f, b.Pos.Offset, size-b.Pos.Offset), 256<<10)
	// The time of the line before, read only when a line needs it (the
	// game's start ends the time of its last line).
	var prevRaw [19]byte
	havePrev := false
	prevTime := func() time.Time {
		if havePrev {
			if t, ok := logTime(string(prevRaw[:])); ok {
				return t
			}
		}
		return b.Pos.Last
	}
	read := false
	for {
		raw, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			// A very long line (no line read here is): skip it whole.
			n := int64(len(raw))
			for err == bufio.ErrBufferFull {
				raw, err = r.ReadSlice('\n')
				n += int64(len(raw))
			}
			if err != nil {
				break
			}
			b.Pos.Offset += n
			continue
		}
		if err != nil {
			break // the rest is not a whole line yet: read next time
		}
		b.Pos.Offset += int64(len(raw))
		read = true
		if quick(raw) {
			if l, ok := parseLine(string(bytes.TrimRight(raw, "\r\n"))); ok {
				b.feed(l, prevTime())
			}
		}
		if len(raw) >= 19 && raw[0] >= '0' && raw[0] <= '9' {
			copy(prevRaw[:], raw[:19])
			havePrev = true
		}
	}
	if t := prevTime(); t.After(b.Pos.Last) {
		b.Pos.Last = t
	}
	if !b.Skip.IsZero() && b.Pos.Last.After(b.Skip) {
		b.Skip = time.Time{}
	}
	return read, nil
}

// readOthers takes the names of the other players from the whole log, so
// that a level of a party member is not taken for the player's even before
// the log shows them joining.
func (b *Book) readOthers(f *os.File, size int64) error {
	r := bufio.NewReaderSize(io.NewSectionReader(f, 0, size), 256<<10)
	mark := []byte(" the area.")
	for {
		raw, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if bytes.Contains(raw, mark) {
			if l, ok := parseLine(string(bytes.TrimRight(raw, "\r\n"))); ok && l.kind == lineOther {
				b.addOther(l.name)
			}
		}
	}
}
