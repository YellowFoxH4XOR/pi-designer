package terminal

import "testing"

func TestTypedRequestsAreToldApartFromAnswers(t *testing.T) {
	for _, c := range []struct {
		name  string
		input []string
		want  int
	}{
		{"typed key by key", []string{"m", "a", "k", "e", " ", "i", "t", " ", "b", "l", "u", "e", "\r"}, 1},
		{"short words", []string{"go\r", "मोटा\r"}, 2},
		{"enter, digit and y answer a question", []string{"\r", "1", "\r", "y\r"}, 0},
		{"arrow keys and enter pick from a menu", []string{"\x1b[B\x1b[B\x1bOA\r"}, 0},
		{"a pasted prompt with line breaks is one request", []string{"\x1b[200~first\rsecond\r", "third\x1b[201~", "\r"}, 1},
		{"focus, mouse and query replies are not typing", []string{"\x1b[I\x1b[<0;12;30M\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[?1;2c\x1b]11;rgb:ffff\x07\r"}, 0},
		{"a cleared line", []string{"never mind\x03\r", "nope\x15\r", "abc\x7f\x7f\r"}, 0},
		{"the Esc key before a word", []string{"\x1b", "P", "lease\r", "\x1b", "[a] first\r"}, 2},
		{"alt-enter adds a line", []string{"one\x1b\rtwo\r"}, 1},
	} {
		var r requestReader
		got := 0
		for _, in := range c.input {
			got += r.read([]byte(in))
		}
		if got != c.want {
			t.Errorf("%s: %d requests, want %d", c.name, got, c.want)
		}
	}
}
