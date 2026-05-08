package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

// Minimal Gitea webhook payload types — only fields the bot uses.

type whUser struct {
	Login string `json:"login"`
}

type whRepo struct {
	FullName string `json:"full_name"`
	HTMLURL  string `json:"html_url"`
}

type pushPayload struct {
	Ref        string `json:"ref"`
	Pusher     whUser `json:"pusher"`
	Repository whRepo `json:"repository"`
	Commits    []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	} `json:"commits"`
}

type issuePayload struct {
	Action string `json:"action"`
	Issue  struct {
		Number  int64  `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		User    whUser `json:"user"`
	} `json:"issue"`
	Comment *struct {
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		User    whUser `json:"user"`
	} `json:"comment"`
	Repository whRepo `json:"repository"`
}

type prPayload struct {
	Action      string `json:"action"`
	Number      int64  `json:"number"`
	PullRequest struct {
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		User    whUser `json:"user"`
		Merged  bool   `json:"merged"`
	} `json:"pull_request"`
	Repository whRepo `json:"repository"`
}

func startWebhookServer(ctx context.Context, cfg *Config, bot *Bot) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook/gitea", bot.handleWebhook)

	srv := &http.Server{Addr: cfg.Webhook.ListenAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()

	log.Printf("webhook server listening on %s", cfg.Webhook.ListenAddr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func verifyHMAC(secret, signature string, body []byte) bool {
	if secret == "" {
		return true
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func (b *Bot) handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !verifyHMAC(b.cfg.Webhook.Secret, r.Header.Get("X-Gitea-Signature"), body) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	event := r.Header.Get("X-Gitea-Event")
	msg, err := formatEvent(event, body)
	if err != nil {
		log.Printf("webhook: failed to parse %s event: %v", event, err)
	}
	if msg != "" {
		if err := b.signal.SendMessage(r.Context(), b.cfg.Signal.Recipients, msg); err != nil {
			log.Printf("webhook: failed to send signal message: %v", err)
		}
	}
	w.WriteHeader(http.StatusOK)
}

func formatEvent(event string, body []byte) (string, error) {
	switch event {
	case "push":
		var p pushPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return "", err
		}
		if len(p.Commits) == 0 {
			return "", nil
		}
		branch := strings.TrimPrefix(p.Ref, "refs/heads/")
		msg := fmt.Sprintf("[%s] %s pushed %d commit(s) to %s",
			p.Repository.FullName, p.Pusher.Login, len(p.Commits), branch)
		for i, c := range p.Commits {
			if i >= 3 {
				msg += fmt.Sprintf("\n  … and %d more", len(p.Commits)-3)
				break
			}
			id := c.ID
			if len(id) > 7 {
				id = id[:7]
			}
			line := c.Message
			if nl := strings.IndexByte(line, '\n'); nl != -1 {
				line = line[:nl]
			}
			msg += fmt.Sprintf("\n  %s %s", id, line)
		}
		return msg, nil

	case "issues":
		var p issuePayload
		if err := json.Unmarshal(body, &p); err != nil {
			return "", err
		}
		switch p.Action {
		case "opened":
			return fmt.Sprintf("[%s] Issue #%d opened by %s: %s\n%s",
				p.Repository.FullName, p.Issue.Number, p.Issue.User.Login,
				p.Issue.Title, p.Issue.HTMLURL), nil
		case "closed":
			return fmt.Sprintf("[%s] Issue #%d closed: %s\n%s",
				p.Repository.FullName, p.Issue.Number,
				p.Issue.Title, p.Issue.HTMLURL), nil
		case "reopened":
			return fmt.Sprintf("[%s] Issue #%d reopened: %s\n%s",
				p.Repository.FullName, p.Issue.Number,
				p.Issue.Title, p.Issue.HTMLURL), nil
		}

	case "issue_comment":
		var p issuePayload
		if err := json.Unmarshal(body, &p); err != nil {
			return "", err
		}
		if p.Action == "created" && p.Comment != nil {
			preview := p.Comment.Body
			if len(preview) > 200 {
				preview = preview[:200] + "…"
			}
			return fmt.Sprintf("[%s] %s commented on Issue #%d (%s):\n%s\n%s",
				p.Repository.FullName, p.Comment.User.Login, p.Issue.Number,
				p.Issue.Title, preview, p.Comment.HTMLURL), nil
		}

	case "pull_request":
		var p prPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return "", err
		}
		switch p.Action {
		case "opened":
			return fmt.Sprintf("[%s] PR #%d opened by %s: %s\n%s",
				p.Repository.FullName, p.Number, p.PullRequest.User.Login,
				p.PullRequest.Title, p.PullRequest.HTMLURL), nil
		case "closed":
			if p.PullRequest.Merged {
				return fmt.Sprintf("[%s] PR #%d merged by %s: %s\n%s",
					p.Repository.FullName, p.Number, p.PullRequest.User.Login,
					p.PullRequest.Title, p.PullRequest.HTMLURL), nil
			}
			return fmt.Sprintf("[%s] PR #%d closed: %s\n%s",
				p.Repository.FullName, p.Number,
				p.PullRequest.Title, p.PullRequest.HTMLURL), nil
		}
	}
	return "", nil
}
