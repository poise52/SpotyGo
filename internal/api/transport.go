package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

const (
	requestTimeout   = 12 * time.Second
	readAttempts     = 3
	readRetryDelay   = 400 * time.Millisecond
	responseMaxBytes = 4 << 20
	idlePingInterval = 5 * time.Second
	pingTimeout      = 4 * time.Second
)

var sharedTransport = newTransport()

func newTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 8
	transport.TLSHandshakeTimeout = 6 * time.Second
	transport.HTTP2 = &http.HTTP2Config{SendPingTimeout: idlePingInterval, PingTimeout: pingTimeout}
	return transport
}

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: requestTimeout, Transport: sharedTransport}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *Client) send(ctx context.Context, method, endpoint string, header http.Header, body []byte) (response, error) {
	attempts := 1
	if method == http.MethodGet {
		attempts = readAttempts
	}
	for attempt := 1; ; attempt++ {
		resp, err := c.sendOnce(ctx, method, endpoint, header, body)
		transient := err != nil || resp.status >= http.StatusInternalServerError
		if !transient || attempt >= attempts || ctx.Err() != nil {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return resp, ctx.Err()
		case <-time.After(readRetryDelay << (attempt - 1)):
		}
	}
}

func (c *Client) sendOnce(ctx context.Context, method, endpoint string, header http.Header, body []byte) (response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return response{}, err
	}
	req.Header = header.Clone()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, responseMaxBytes))
	if err != nil {
		return response{}, err
	}
	return response{status: resp.StatusCode, header: resp.Header, body: data}, nil
}
