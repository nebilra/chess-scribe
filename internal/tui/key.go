package tui

import (
	"bufio"
	"io"
)

// KeyCode identifies a non-text key. Text keys carry their rune instead.
type KeyCode int

const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyBackspace
	KeyTab
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyPageUp
	KeyPageDown
	KeyHome
	KeyEnd
	KeyCtrlC
	KeyCtrlD
	KeyCtrlU
)

// Key is one decoded key press. Code is KeyRune for printable input.
type Key struct {
	Code KeyCode
	Rune rune
}

// decodeKeys turns raw terminal bytes into keys. It understands the CSI
// sequences sent for arrows and paging, which the command layer needs.
func decodeKeys(r io.Reader, ch chan<- Key) {
	defer close(ch)
	reader := bufio.NewReader(r)

	const (
		none = iota
		escape
		sequence
	)
	state := none
	var seq []byte

	emit := func(k Key) { ch <- k }

	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}

		if state == escape {
			switch b {
			case '[':
				state = sequence
				seq = seq[:0]
				continue
			case 'O':
				state = sequence
				seq = seq[:0]
				continue
			}
			// A bare Escape key: the following byte is treated as part of the
			// key chord and dropped, which matches typical terminal handling.
			emit(Key{Code: KeyEsc})
			state = none
			continue
		}

		if state == sequence {
			seq = append(seq, b)
			if b < 0x40 || b > 0x7e {
				continue
			}
			if k, ok := sequenceKey(string(seq)); ok {
				emit(k)
			}
			state = none
			seq = seq[:0]
			continue
		}

		switch b {
		case 27:
			state = escape
		case 3:
			emit(Key{Code: KeyCtrlC})
		case 4:
			emit(Key{Code: KeyCtrlD})
		case 21:
			emit(Key{Code: KeyCtrlU})
		case 9:
			emit(Key{Code: KeyTab})
		case 10, 13:
			emit(Key{Code: KeyEnter})
		case 8, 127:
			emit(Key{Code: KeyBackspace})
		default:
			if b >= 32 && b <= 126 {
				emit(Key{Code: KeyRune, Rune: rune(b)})
			}
		}
	}
}

func sequenceKey(seq string) (Key, bool) {
	switch seq {
	case "A":
		return Key{Code: KeyUp}, true
	case "B":
		return Key{Code: KeyDown}, true
	case "C":
		return Key{Code: KeyRight}, true
	case "D":
		return Key{Code: KeyLeft}, true
	case "H", "1~", "7~":
		return Key{Code: KeyHome}, true
	case "F", "4~", "8~":
		return Key{Code: KeyEnd}, true
	case "5~":
		return Key{Code: KeyPageUp}, true
	case "6~":
		return Key{Code: KeyPageDown}, true
	}
	return Key{}, false
}
