package vertexai

import (
	"context"
	"errors"
	"os"
	"strings"

	"google.golang.org/genai"
)

const DefaultModel = "gemini-3.5-flash-lite"

type Client struct {
	genai *genai.Client
	model string
}

type Config struct {
	Project  string
	Location string
	Model    string
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Project) == "" {
		return nil, errors.New("vertexai: project is required")
	}
	loc := strings.TrimSpace(cfg.Location)
	if loc == "" {
		loc = "us"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = DefaultModel
	}
	clientConfig := &genai.ClientConfig{
		Project:  cfg.Project,
		Location: loc,
		Backend:  genai.BackendVertexAI,
	}
	if loc == "us" || loc == "eu" {
		clientConfig.HTTPOptions.BaseURL = "https://aiplatform." + loc + ".rep.googleapis.com/"
	}
	c, err := genai.NewClient(ctx, clientConfig)
	if err != nil {
		return nil, err
	}
	return &Client{genai: c, model: model}, nil
}

func NewFromEnv(ctx context.Context) (*Client, error) {
	project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if project == "" {
		return nil, nil
	}
	cfg := Config{
		Project:  project,
		Location: strings.TrimSpace(os.Getenv("VERTEX_GEMINI_LOCATION")),
		Model:    strings.TrimSpace(os.Getenv("VERTEX_GEMINI_MODEL")),
	}
	if cfg.Location == "" && cfg.Model != "" && cfg.Model != DefaultModel {
		cfg.Location = strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_LOCATION"))
		if cfg.Location == "" {
			cfg.Location = strings.TrimSpace(os.Getenv("GCP_REGION"))
		}
	}
	return New(ctx, cfg)
}

func (c *Client) GenerateText(ctx context.Context, prompt string) (string, error) {
	if c == nil || c.genai == nil {
		return "", errors.New("vertexai: client is nil")
	}
	if prompt == "" {
		return "", nil
	}
	contents := []*genai.Content{
		genai.NewContentFromText(prompt, genai.RoleUser),
	}
	resp, err := c.genai.Models.GenerateContent(ctx, c.model, contents, nil)
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", errors.New("vertexai: empty response")
	}
	out := resp.Text()
	return strings.TrimSpace(out), nil
}
