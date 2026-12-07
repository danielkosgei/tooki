package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Engines the TTS service understands (see tts/engines.py). Edge falls back
// to Piper on the service side when it fails.
var Engines = []string{"edge", "piper"}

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

type request struct {
	Text   string `json:"text"`
	Engine string `json:"engine,omitempty"`
	Lang   string `json:"lang,omitempty"`
}

// Result is synthesized audio plus which engine actually produced it.
type Result struct {
	Audio    []byte
	Engine   string // engine that produced the audio
	Fallback string // why the requested engine failed, if a fallback was used
}

// Synthesize returns audio (WAV or MP3) for the given text. An empty engine
// uses the default; lang is "auto", "sw" or "en".
func (c *Client) Synthesize(text, engine, lang string) (Result, error) {
	if engine == "" {
		engine = c.engine
	}
	body, err := json.Marshal(request{Text: text, Engine: engine, Lang: lang})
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
