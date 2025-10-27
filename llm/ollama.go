package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ClassifyOut struct {
	Category string `json:"category"`
	Priority string `json:"priority"`
}

type Client interface {
	Classify(ctx context.Context, desc string) (ClassifyOut, error)
	DraftReply(ctx context.Context, desc string, cls ClassifyOut) (string, error)
}

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

type ollamaClient struct {
	base  string
	model string
	http  *http.Client
}

func NewOllamaClient(base, model string) Client {
	return &ollamaClient{
		base:  base,
		model: model,
		http:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *ollamaClient) Classify(ctx context.Context, desc string) (ClassifyOut, error) {
	prompt := fmt.Sprintf(`You are a support ticket triage assistant.
					Please respond ONLY with a valid JSON object containing two keys:
					"category" and "priority".
					
					The "category" must be ONE of ["Network", "Account", "Billing", "Security", "Others"].
					The "priority" must be ONE of ["LOW", "MEDIUM", "HIGH", "URGENT"].
					
					Do not include any explanations, comments, or extra text.
					Ticket description: %s`, desc)
	body := map[string]any{"model": c.model, "prompt": prompt}
	bs, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", c.base+"/api/generate", bytes.NewReader(bs))
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return ClassifyOut{}, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ClassifyOut{}, fmt.Errorf("generate http %d", res.StatusCode)
	}

	type chunkT struct {
		Response string `json:"response"`
	}
	dec := json.NewDecoder(res.Body)
	var all string
	for {
		var ch chunkT
		if err := dec.Decode(&ch); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return ClassifyOut{}, err
		}
		all += ch.Response
	}

	var out ClassifyOut
	_ = json.Unmarshal([]byte(firstJSON(all)), &out)
	return out, nil
}

func (c *ollamaClient) DraftReply(ctx context.Context, desc string, cls ClassifyOut) (string, error) {
	sys := "You are a professional customer support assistant. Please write a short, polite, and helpful response in English within 100 words. Your reply should include clear and actionable troubleshooting steps."
	user := fmt.Sprintf("Category=%s, Priority=%s. Description: %s",
		cls.Category, cls.Priority, desc)
	body := map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": user},
		},
		"stream": false,
	}
	bs, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", c.base+"/v1/chat/completions", bytes.NewReader(bs))
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	_ = json.NewDecoder(res.Body).Decode(&r)
	if len(r.Choices) > 0 {
		return r.Choices[0].Message.Content, nil
	}
	return "", nil
}

type ollamaEmbedder struct {
	base   string
	model  string
	client *http.Client
}

func NewOllamaEmbedder(base, model string) Embedder {
	return &ollamaEmbedder{
		base: base, model: model,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (e *ollamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body := map[string]any{"model": e.model, "prompt": text} // 一定用 prompt
	bs, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", e.base+"/api/embeddings", bytes.NewReader(bs))
	req.Header.Set("Content-Type", "application/json")

	res, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("embeddings http %d", res.StatusCode)
	}

	var r struct {
		Embedding  []float32   `json:"embedding"`
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return nil, err
	}
	if len(r.Embedding) > 0 {
		return r.Embedding, nil
	}
	if len(r.Embeddings) > 0 {
		return r.Embeddings[0], nil
	}
	return nil, fmt.Errorf("empty embedding")
}

func firstJSON(s string) string {
	start, end, depth := -1, -1, 0
	for i, ch := range s {
		if ch == '{' {
			start = i
			break
		}
	}
	if start < 0 {
		return "{}"
	}
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i
				break
			}
		}
	}
	if end < 0 {
		return "{}"
	}
	return s[start : end+1]
}
