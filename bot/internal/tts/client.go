package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client calls the Piper TTS HTTP service.
type Client struct {
	baseURL string
	voice   string
	http    *http.Client
}

// New creates a TTS client with a 30s timeout.
func New(baseURL, voice string) *Client {
	return &Client{
		baseURL: baseURL,
		voice:   voice,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

type request struct {
	Text  string `json:"text"`
	Voice string `json:"voice"`
}

// Synthesize returns WAV audio for the given text.
func (c *Client) Synthesize(text string) ([]byte, error) {
	body, err := json.Marshal(request{Text: text, Voice: c.voice})
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.http.Post(c.baseURL+"/tts", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tts service %d: %s", resp.StatusCode, errBody)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return data, nil
}

// Voice returns the configured Piper model name.
func (c *Client) Voice() string {
	return c.voice
}
