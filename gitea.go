package main

import (
	"fmt"
	"strings"

	sdk "code.gitea.io/sdk/gitea"
)

type GiteaClient struct {
	c *sdk.Client
}

func newGiteaClient(cfg *Config) (*GiteaClient, error) {
	client, err := sdk.NewClient(cfg.Gitea.URL, sdk.SetToken(cfg.Gitea.Token))
	if err != nil {
		return nil, err
	}
	return &GiteaClient{c: client}, nil
}

func (g *GiteaClient) ListRepos() (string, error) {
	repos, _, err := g.c.ListMyRepos(sdk.ListReposOptions{})
	if err != nil {
		return "", err
	}
	if len(repos) == 0 {
		return "No repositories found.", nil
	}
	var sb strings.Builder
	sb.WriteString("Repositories:\n")
	for _, r := range repos {
		sb.WriteString(fmt.Sprintf("  • %s\n    %s\n", r.FullName, r.HTMLURL))
	}
	return sb.String(), nil
}

func (g *GiteaClient) ListIssues(owner, repo string) (string, error) {
	issues, _, err := g.c.ListRepoIssues(owner, repo, sdk.ListIssueOption{
		State: sdk.StateOpen,
		Type:  sdk.IssueTypeIssue,
	})
	if err != nil {
		return "", err
	}
	if len(issues) == 0 {
		return fmt.Sprintf("No open issues in %s/%s.", owner, repo), nil
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Open issues in %s/%s:\n", owner, repo))
	for _, i := range issues {
		sb.WriteString(fmt.Sprintf("  #%d %s\n", i.Index, i.Title))
	}
	return sb.String(), nil
}

func (g *GiteaClient) ListPRs(owner, repo string) (string, error) {
	prs, _, err := g.c.ListRepoPullRequests(owner, repo, sdk.ListPullRequestsOptions{
		State: sdk.StateOpen,
	})
	if err != nil {
		return "", err
	}
	if len(prs) == 0 {
		return fmt.Sprintf("No open pull requests in %s/%s.", owner, repo), nil
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Open pull requests in %s/%s:\n", owner, repo))
	for _, p := range prs {
		sb.WriteString(fmt.Sprintf("  #%d %s (by %s)\n", p.Index, p.Title, p.Poster.UserName))
	}
	return sb.String(), nil
}

func (g *GiteaClient) GetIssue(owner, repo string, index int64) (string, error) {
	issue, _, err := g.c.GetIssue(owner, repo, index)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Issue #%d: %s\nBy: %s | State: %s\n%s\n\n%s",
		issue.Index, issue.Title,
		issue.Poster.UserName, issue.State,
		issue.HTMLURL, issue.Body,
	), nil
}

func (g *GiteaClient) AddComment(owner, repo string, index int64, body string) (string, error) {
	comment, _, err := g.c.CreateIssueComment(owner, repo, index, sdk.CreateIssueCommentOption{
		Body: body,
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Comment posted: %s", comment.HTMLURL), nil
}
