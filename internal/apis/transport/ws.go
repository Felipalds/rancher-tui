package transport

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// wsHandshakeTimeout bounds the websocket upgrade handshake (not the stream).
const wsHandshakeTimeout = 45 * time.Second

// Dial opens a websocket to the server at path?query, authenticating with the
// bearer token and reusing the Doer's TLS settings. It is used by the Steve watch
// (/v1/subscribe). The caller owns the returned connection and must Close it.
func (d *Doer) Dial(ctx context.Context, path string, query url.Values) (*websocket.Conn, error) {
	endpoint := toWebsocketScheme(d.URL(path, query))

	dialer := &websocket.Dialer{
		TLSClientConfig:  d.TLS,
		HandshakeTimeout: wsHandshakeTimeout,
	}
	h := http.Header{}
	if d.Token != "" {
		h.Set("Authorization", "Bearer "+d.Token)
	}

	conn, resp, err := dialer.DialContext(ctx, endpoint, h)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	return conn, err
}

// toWebsocketScheme rewrites an http(s) URL to its ws(s) equivalent.
func toWebsocketScheme(u string) string {
	switch {
	case strings.HasPrefix(u, "https://"):
		return "wss://" + strings.TrimPrefix(u, "https://")
	case strings.HasPrefix(u, "http://"):
		return "ws://" + strings.TrimPrefix(u, "http://")
	default:
		return u
	}
}
