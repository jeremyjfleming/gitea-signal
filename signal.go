package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

type SignalClient struct {
	apiURL string
	number string
}

func newSignalClient(cfg *Config) *SignalClient {
	return &SignalClient{
		apiURL: cfg.Signal.APIURL,
		number: cfg.Signal.Number,
	}
}

type sendRequest struct {
	Message    string   `json:"message"`
	Number     string   `json:"number"`
	Recipients []string `json:"recipients"`
}

func (c *SignalClient) SendMessage(ctx context.Context, recipients []string, message string) error {
	payload, _ := json.Marshal(sendRequest{
		Message:    message,
		Number:     c.number,
		Recipients: recipients,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/v2/send", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("signal API returned %s", resp.Status)
	}
	return nil
}

type IncomingMessage struct {
	Source  string
	Message string
}

type wsEnvelope struct {
	Source      string `json:"source"`
	DataMessage *struct {
		Message string `json:"message"`
	} `json:"dataMessage"`
}

type wsPayload struct {
	Envelope wsEnvelope `json:"envelope"`
}

// Receive connects to the signal-cli REST API websocket and forwards incoming
// data messages to ch. It reconnects automatically on error.
func (c *SignalClient) Receive(ctx context.Context, ch chan<- IncomingMessage) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if err := c.receiveOnce(ctx, ch); err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				log.Printf("signal receive error: %v — reconnecting in 5s", err)
				time.Sleep(5 * time.Second)
			}
		}
	}
}

func (c *SignalClient) receiveOnce(ctx context.Context, ch chan<- IncomingMessage) error {
	u, err := url.Parse(c.apiURL)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = "/v1/receive/" + url.PathEscape(c.number)

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, u.String(), nil)
	if err != nil {
		return fmt.Errorf("websocket dial: %w", err)
	}
	defer conn.Close()

	// Close the connection when context is cancelled so ReadMessage unblocks.
	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	log.Println("connected to signal-cli websocket")
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return fmt.Errorf("websocket read: %w", err)
			}
		}
		var msg wsPayload
		if err := json.Unmarshal(data, &msg); err != nil {
			log.Printf("signal: failed to parse message: %v", err)
			continue
		}
		if msg.Envelope.DataMessage != nil && msg.Envelope.DataMessage.Message != "" {
			ch <- IncomingMessage{
				Source:  msg.Envelope.Source,
				Message: msg.Envelope.DataMessage.Message,
			}
		}
	}
}
