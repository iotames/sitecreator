package capture

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
)

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpMessage struct {
	ID        int             `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpError       `json:"error,omitempty"`
}

// cdpClient 是面向本机 Chromium DevTools Protocol 的最小 JSON-RPC 客户端。
type cdpClient struct {
	conn      net.Conn
	br        *bufio.Reader
	writeMu   sync.Mutex
	mu        sync.Mutex
	nextID    int
	pending   map[int]chan cdpMessage
	handlerMu sync.RWMutex
	handler   func(cdpMessage)
	done      chan struct{}
	closeErr  error
	closeOnce sync.Once
}

func dialCDP(ctx context.Context, rawURL string) (*cdpClient, error) {
	conn, br, err := dialWebSocket(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	client := &cdpClient{
		conn:    conn,
		br:      br,
		pending: make(map[int]chan cdpMessage),
		done:    make(chan struct{}),
	}
	go client.readLoop()
	return client, nil
}

func (c *cdpClient) setHandler(handler func(cdpMessage)) {
	c.handlerMu.Lock()
	c.handler = handler
	c.handlerMu.Unlock()
}

func (c *cdpClient) readLoop() {
	defer close(c.done)
	var (
		fragment []byte
		fragOp   byte
	)
	for {
		fin, opcode, payload, err := readWSFrame(c.br)
		if err != nil {
			c.fail(err)
			return
		}
		switch opcode {
		case wsOpPing:
			c.writeMu.Lock()
			_ = writeWSFrame(c.conn, wsOpPong, payload)
			c.writeMu.Unlock()
		case wsOpPong:
			continue
		case wsOpClose:
			c.writeMu.Lock()
			_ = writeWSFrame(c.conn, wsOpClose, nil)
			c.writeMu.Unlock()
			c.fail(io.EOF)
			return
		case wsOpText, wsOpBinary:
			fragment = append(fragment[:0], payload...)
			fragOp = opcode
		case wsOpContinuation:
			fragment = append(fragment, payload...)
		default:
			continue
		}
		if !fin {
			continue
		}
		if fragOp == wsOpText {
			c.dispatch(fragment)
		}
		fragment = fragment[:0]
	}
}

func (c *cdpClient) dispatch(payload []byte) {
	var msg cdpMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		return
	}
	if msg.ID != 0 {
		c.mu.Lock()
		ch := c.pending[msg.ID]
		c.mu.Unlock()
		if ch != nil {
			select {
			case ch <- msg:
			default:
			}
		}
		return
	}
	c.handlerMu.RLock()
	handler := c.handler
	c.handlerMu.RUnlock()
	if handler != nil {
		handler(msg)
	}
}

func (c *cdpClient) fail(err error) {
	c.mu.Lock()
	if c.closeErr == nil {
		c.closeErr = err
	}
	c.mu.Unlock()
}

func (c *cdpClient) closeError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeErr != nil {
		return c.closeErr
	}
	return io.EOF
}

func (c *cdpClient) close() {
	c.closeOnce.Do(func() {
		_ = c.conn.Close()
	})
	<-c.done
}

func (c *cdpClient) call(ctx context.Context, sessionID, method string, params, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	if c.closeErr != nil {
		err := c.closeErr
		c.mu.Unlock()
		return err
	}
	c.nextID++
	id := c.nextID
	responseCh := make(chan cdpMessage, 1)
	c.pending[id] = responseCh
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	request := map[string]any{"id": id, "method": method}
	if sessionID != "" {
		request["sessionId"] = sessionID
	}
	if params != nil {
		request["params"] = params
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("cdp: encode %s: %w", method, err)
	}
	c.writeMu.Lock()
	err = writeWSFrame(c.conn, wsOpText, payload)
	c.writeMu.Unlock()
	if err != nil {
		c.fail(err)
		return fmt.Errorf("cdp: write %s: %w", method, err)
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.closeError()
	case msg := <-responseCh:
		if msg.Error != nil {
			return fmt.Errorf("cdp %s: %s", method, msg.Error.Message)
		}
		if result != nil && len(msg.Result) > 0 {
			if err := json.Unmarshal(msg.Result, result); err != nil {
				return fmt.Errorf("cdp %s: decode result: %w", method, err)
			}
		}
		return nil
	}
}
