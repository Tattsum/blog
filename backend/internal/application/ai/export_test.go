package ai

import "github.com/anthropics/anthropic-sdk-go"

func NewVertexClaudeWithClient(client anthropic.Client) *VertexClaude {
	return &VertexClaude{client: client, model: defaultClaudeModel}
}
