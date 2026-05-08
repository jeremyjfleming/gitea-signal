package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
)

type Bot struct {
	cfg    *Config
	signal *SignalClient
	gitea  *GiteaClient
}

func newBot(cfg *Config, sc *SignalClient, gc *GiteaClient) *Bot {
	return &Bot{cfg: cfg, signal: sc, gitea: gc}
}

func (b *Bot) isAuthorized(source string) bool {
	for _, r := range b.cfg.Signal.Recipients {
		if r == source {
			return true
		}
	}
	return false
}

func (b *Bot) receiveMessages(ctx context.Context) {
	ch := make(chan IncomingMessage, 16)
	go b.signal.Receive(ctx, ch)
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			if !b.isAuthorized(msg.Source) {
				log.Printf("ignoring message from unauthorized number: %s", msg.Source)
				continue
			}
			log.Printf("command from %s: %s", msg.Source, msg.Message)
			reply, err := b.handleCommand(ctx, msg.Message)
			if err != nil {
				reply = fmt.Sprintf("Error: %v", err)
			}
			if reply == "" {
				continue
			}
			if err := b.signal.SendMessage(ctx, []string{msg.Source}, reply); err != nil {
				log.Printf("failed to send reply: %v", err)
			}
		}
	}
}

const helpText = `Commands:
  !help                        — show this help
  !repos                       — list your repositories
  !issues <owner/repo>         — list open issues
  !prs    <owner/repo>         — list open pull requests
  !issue  <owner/repo> <n>     — show issue details
  !comment <owner/repo> <n> <text> — add a comment`

func (b *Bot) handleCommand(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "!") {
		return "", nil
	}
	parts := strings.Fields(text)
	switch strings.ToLower(parts[0]) {
	case "!help":
		return helpText, nil

	case "!repos":
		return b.gitea.ListRepos()

	case "!issues":
		if len(parts) < 2 {
			return "Usage: !issues <owner/repo>", nil
		}
		owner, repo, ok := splitRepo(parts[1])
		if !ok {
			return "Usage: !issues <owner/repo>", nil
		}
		return b.gitea.ListIssues(owner, repo)

	case "!prs":
		if len(parts) < 2 {
			return "Usage: !prs <owner/repo>", nil
		}
		owner, repo, ok := splitRepo(parts[1])
		if !ok {
			return "Usage: !prs <owner/repo>", nil
		}
		return b.gitea.ListPRs(owner, repo)

	case "!issue":
		if len(parts) < 3 {
			return "Usage: !issue <owner/repo> <number>", nil
		}
		owner, repo, ok := splitRepo(parts[1])
		if !ok {
			return "Usage: !issue <owner/repo> <number>", nil
		}
		n, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return "Issue number must be an integer.", nil
		}
		return b.gitea.GetIssue(owner, repo, n)

	case "!comment":
		if len(parts) < 4 {
			return "Usage: !comment <owner/repo> <number> <text>", nil
		}
		owner, repo, ok := splitRepo(parts[1])
		if !ok {
			return "Usage: !comment <owner/repo> <number> <text>", nil
		}
		n, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return "Issue number must be an integer.", nil
		}
		return b.gitea.AddComment(owner, repo, n, strings.Join(parts[3:], " "))

	default:
		return fmt.Sprintf("Unknown command: %s\nType !help for available commands.", parts[0]), nil
	}
}

func splitRepo(s string) (owner, repo string, ok bool) {
	parts := strings.SplitN(s, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}
