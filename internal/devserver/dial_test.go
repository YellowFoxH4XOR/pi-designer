package devserver

import (
	"net"
	"net/url"
	"time"
)

func dial(rawURL string) (net.Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("tcp", u.Host, 200*time.Millisecond)
}
