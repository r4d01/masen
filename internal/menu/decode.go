package menu

// Key is a decoded key press. The zero value is no key.
type Key int

// The keys the menu understands.
const (
	keyNone Key = iota
	KeyUp
	KeyDown
	KeySpace  // toggle the cursor row
	KeyEnter  // confirm
	KeyEsc    // a lone Esc: cancel
	KeyCancel // Ctrl-C, Ctrl-\ or Ctrl-D: cancel
)

type decState int

const (
	stGround decState = iota
	stEsc             // after ESC
	stSeq             // after ESC [ or ESC O, until the final byte
)

// Decoder is a small state machine that turns input bytes into keys. It has
// no clock and does no I/O: the caller feeds bytes and, when no byte arrives
// within 100 ms while Pending is true, calls Timeout.
type Decoder struct {
	state  decState
	params bool // a parameter byte was seen in the current ESC [ sequence
}

// Pending reports whether the decoder holds a lone ESC, so the caller must
// wait only 100 ms for the next byte.
func (d *Decoder) Pending() bool { return d.state == stEsc }

// Feed gives the decoder one byte. It returns (key, true) when a key is
// complete and (0, false) otherwise.
//
// A control byte (below 0x20) always counts as a key: inside a sequence, or
// after ESC, it drops the pending sequence and is decoded from the ground
// state. Only ESC after ESC keeps its own rule (Esc, second ESC pending).
func (d *Decoder) Feed(b byte) (Key, bool) {
	if d.state != stGround && b < 0x20 && !(d.state == stEsc && b == 0x1b) {
		d.state, d.params = stGround, false
	}
	switch d.state {
	case stEsc:
		switch b {
		case 0x1b:
			// Esc, and the second ESC stays pending.
			return KeyEsc, true
		case '[', 'O':
			d.state, d.params = stSeq, false
		default:
			d.state = stGround // ESC and one other byte: ignored
		}
		return keyNone, false
	case stSeq:
		switch {
		case b >= 0x40 && b <= 0x7e: // final byte
			plain := !d.params
			d.state = stGround
			if plain && b == 'A' {
				return KeyUp, true
			}
			if plain && b == 'B' {
				return KeyDown, true
			}
		case b >= 0x20 && b <= 0x3f: // parameter or intermediate byte
			d.params = true
		default: // not part of a sequence: give up on it
			d.state = stGround
		}
		return keyNone, false
	}
	switch b {
	case 0x1b:
		d.state = stEsc
	case ' ':
		return KeySpace, true
	case 0x0d, 0x0a:
		return KeyEnter, true
	case 0x03, 0x1c, 0x04:
		return KeyCancel, true
	}
	return keyNone, false
}

// Timeout tells the decoder that no byte followed. After a lone ESC it
// returns KeyEsc; in any other state it returns (0, false).
func (d *Decoder) Timeout() (Key, bool) {
	if d.state == stEsc {
		d.state = stGround
		return KeyEsc, true
	}
	return keyNone, false
}
