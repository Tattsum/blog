package vertexai

import "google.golang.org/genai"

func NewClientWithGenAI(g *genai.Client) *Client {
	return &Client{genai: g, model: DefaultModel}
}
