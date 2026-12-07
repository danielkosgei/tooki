package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/danielkosgei/tooki/internal/speech"
)

// Engines the TTS service understands (see tts/engines.py). Edge falls back
// to Piper on the service side when it fails.
var Engines = []string{"edge", "piper"}

// Voices users can choose (edge only; Piper has one voice per language).
var Voices = []string{"male", "female"}

// ValidVoice reports whether name is a known voice.
func ValidVoice(name string) bool {
	for _, v := range Voices {
		if v == name {
			return true
		}
	}
	return false
}

// Valid reports whether name is a known engine.
func Valid(name string) bool {
	for _, e := range Engines {
		if e == name {
			return true
		}
	}
	return false
}

// Client calls the TTS gateway service.
type Client struct {
	baseURL string
	engine  string
	http    *http.Client
}

// New creates a TTS client using engine as the default.
func New(baseURL, engine string) *Client {
	return &Client{
		baseURL: baseURL,
		engine:  engine,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

// Request is one message to speak. Only Text is required.
type Request struct {
	Text        string              `json:"text"`
	Engine      string              `json:"engine,omitempty"`
	Lang        string              `json:"lang,omitempty"`     // auto | sw | en
	Voice       string              `json:"voice,omitempty"`    // male | female
	Speaker     string              `json:"speaker,omitempty"`  // adds "Danny said,"
	ReplyTo     string              `json:"reply_to,omitempty"` // "Danny replied to Brian,"
	Attachments []speech.Attachment `json:"attachments,omitempty"`
}

// Result is synthesized audio plus which engine actually produced it.
type Result struct {
	Audio    []byte
	Engine   string // engine that produced the audio
	Fallback string // why the requested engine failed, if a fallback was used
}

// Synthesize returns audio (WAV or MP3) for a message. An empty engine uses
// the default.
func (c *Client) Synthesize(req Request) (Result, error) {
	if req.Engine == "" {
		req.Engine = c.engine
	}
	engine := req.Engine
	body, err := json.Marshal(req)
	if err != nil {
		return Result{}, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.http.Post(c.baseURL+"/tts", "application/json", bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(errBody, &e) == nil && e.Error != "" {
			return Result{}, fmt.Errorf("%s", e.Error)
		}
		return Result{}, fmt.Errorf("tts service %d: %s", resp.StatusCode, errBody)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Result{}, fmt.Errorf("read response: %w", err)
	}

	used := resp.Header.Get("X-TTS-Engine")
	if used == "" {
		used = engine
	}
	return Result{Audio: data, Engine: used, Fallback: resp.Header.Get("X-TTS-Fallback")}, nil
}

// Engine returns the default engine name.
func (c *Client) Engine() string {
	return c.engine
}

// EngineStatus is one engine's entry from GET /health.
type EngineStatus struct {
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
}

// Health returns per-engine availability from the TTS service.
func (c *Client) Health() (map[string]EngineStatus, error) {
	hc := &http.Client{Timeout: 5 * time.Second}
	resp, err := hc.Get(c.baseURL + "/health")
	if err != nil {
		return nil, fmt.Errorf("health: %w", err)
	}
	defer resp.Body.Close()

	var h struct {
		Engines map[string]EngineStatus `json:"engines"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return nil, fmt.Errorf("decode health: %w", err)
	}
	return h.Engines, nil
}
