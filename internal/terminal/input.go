package terminal

// requestReader counts the requests a user types: Enter after at least two
// characters. A bare Enter, "y" or a menu digit answers the program's own
// question and is not a new request. Counting a request too many only saves an
// extra version, while missing one would let new work replace the last version,
// so anything longer counts.
type requestReader struct {
	pasting bool
	typed   int
}

// read consumes keystrokes and returns how many requests they submitted. The
// page sends every key sequence whole, so a trailing ESC is the Esc key itself.
func (r *requestReader) read(b []byte) (requests int) {
	var state byte // 0 text, or the sequence being read: ESC, '[' CSI, 'O' SS3, ']' string
	params := ""
	for _, c := range b {
		switch state {
		case 0:
			switch {
			case c == 0x1b:
				state = c
			case c == '\r' && !r.pasting:
				if r.typed >= 2 {
					requests++
				}
				r.typed = 0
			case c == 0x03 || c == 0x15: // Ctrl-C and Ctrl-U clear the line
				r.typed = 0
			case c == 0x7f || c == 0x08:
				r.typed = max(0, r.typed-1)
			case c >= 0x20 && c&0xc0 != 0x80: // the first byte of each character
				r.typed++
			}
		case 0x1b:
			switch c {
			case '[', 'O':
				state, params = c, ""
			case ']', 'P', '_', '^':
				state = ']'
			case 0x1b:
			default: // Alt-key, Alt-Enter, or the end of a string
				state = 0
			}
		case '[':
			if c < 0x40 || c > 0x7e {
				if len(params) < 16 {
					params += string(rune(c))
				}
				continue
			}
			if c == '~' && params == "200" {
				r.pasting = true
			} else if c == '~' && params == "201" {
				r.pasting = false
			}
			state = 0
		case 'O':
			state = 0
		case ']': // replies to the program's queries
			if c == 0x07 {
				state = 0
			} else if c == 0x1b {
				state = c
			}
		}
	}
	return requests
}
