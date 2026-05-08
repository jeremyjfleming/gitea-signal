package main

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Signal struct {
		APIURL     string   `yaml:"api_url"`
		Number     string   `yaml:"number"`
		Recipients []string `yaml:"recipients"`
	} `yaml:"signal"`
	Gitea struct {
		URL   string `yaml:"url"`
		Token string `yaml:"token"`
	} `yaml:"gitea"`
	Webhook struct {
		ListenAddr string `yaml:"listen_addr"`
		Secret     string `yaml:"secret"`
	} `yaml:"webhook"`
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.Webhook.ListenAddr == "" {
		cfg.Webhook.ListenAddr = ":8080"
	}
	return &cfg, nil
}
