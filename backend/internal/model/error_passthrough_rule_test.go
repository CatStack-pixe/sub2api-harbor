package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAllPlatformsIncludesEveryConcretePlatform(t *testing.T) {
	require.ElementsMatch(t, []string{
		"anthropic", "openai", "gemini", "antigravity", "grok", "agnes",
		"deepseek", "nvidia", "tokenrhythm", "kimi", "zhipu", "chatanywhere",
		"glm", "modelscope", "dashscope", "minimax", "volcengine", "sensenova", "senseaudio", "opencode_go", "tierflow", "typesafe",
		"command_code", "cline", "ollama_cloud",
	}, AllPlatforms())
}
