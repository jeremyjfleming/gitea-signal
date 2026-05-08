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
	apiURL  string
	number  string
	groupID string
}

func newSignalClient(cfg *Config) *SignalClient {
	return &SignalClient{
		apiURL:  cfg.Signal.APIURL,
		number:  cfg.Signal.Number,
		groupID: cfg.Signal.GroupID,
	}
}

type sendRequest struct {
	Message    string   `json:"message"`
	Number     string   `json:"number"`
	Recipients []string `json:"recipients,omitempty"`
	GroupID    string   `json:"groupId,omitempty"`
}

// SendMessage sends to the configured group.
func (c *SignalClient) SendMessage(ctx context.Context, message string) error {
	req := sendRequest{Message: message, Number: c.number, GroupID: c.groupID}
	payload, _ := json.Marshal(req)
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/v2/send", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(hreq)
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
	GroupID string
	Message string
}

type wsEnvelope struct {
	Source      string `json:"source"`
	DataMessage *struct {
		Message   string `json:"message"`
		GroupInfo *struct {
			GroupID string `json:"groupId"`
		} `json:"groupInfo"`
	} `json:"dataMessage"`
}

type wsPayload struct {
	Envelope wsEnvelope `json:"envelope"`
}

// Receive connects to the signal-cli REST API websocket and forwards incoming
// data messages to ch. Reconnects automatically on error.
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
		dm := msg.Envelope.DataMessage
		if dm == nil || dm.Message == "" {
			continue
		}
		in := IncomingMessage{
			Source:  msg.Envelope.Source,
			Message: dm.Message,
		}
		if dm.GroupInfo != nil {
			in.GroupID = dm.GroupInfo.GroupID
		}
		ch <- in
	}
}
