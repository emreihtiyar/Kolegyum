// Package llm OpenAI uyumlu sohbet API'leri ve Decision API ile konuşur.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Endpoint struct {
	BaseURL string
	Token   string
}

func (e Endpoint) openRouter() bool {
	u, err := url.Parse(e.BaseURL)
	return err == nil && (u.Hostname() == "openrouter.ai" || strings.HasSuffix(u.Hostname(), ".openrouter.ai"))
}

// Error sağlayıcının döndürdüğü hatadır.
type Error struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	switch e.Status {
	case 401, 403:
		return "Sağlayıcı isteği reddetti, token hatalı veya yetkisiz: " + e.Message
	case 402:
		return "Sağlayıcı hesabında yeterli bakiye yok: " + e.Message
	case 404:
		return "Sağlayıcı bu modeli veya adresi bulamadı: " + e.Message
	case 429:
		return "Sağlayıcının istek sınırına ulaşıldı: " + e.Message
	}
	return fmt.Sprintf("Sağlayıcı hatası (%d): %s", e.Status, e.Message)
}

type Usage struct {
	In, Out int
	Cost    *float64 // sağlayıcı bildirmediyse nil
}

func (u *Usage) UnmarshalJSON(b []byte) error {
	var raw struct {
		Prompt     int      `json:"prompt_tokens"`
		Completion int      `json:"completion_tokens"`
		Input      int      `json:"input_tokens"`
		Output     int      `json:"output_tokens"`
		Cost       *float64 `json:"cost"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*u = Usage{raw.Prompt + raw.Input, raw.Completion + raw.Output, raw.Cost}
	return nil
}

type ToolCall struct {
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Annotation struct {
	Type     string `json:"type"`
	Citation struct {
		URL     string `json:"url"`
		Title   string `json:"title"`
		Content string `json:"content"`
	} `json:"url_citation"`
}

type ChatRequest struct {
	Model          string `json:"model"`
	Messages       []any  `json:"messages"`
	Tools          []any  `json:"tools,omitempty"`
	ToolChoice     string `json:"tool_choice,omitempty"`
	ResponseFormat any    `json:"response_format,omitempty"`
}

type ChatResponse struct {
	Content     string
	ToolCalls   []ToolCall
	Annotations []Annotation
	// Raw mesajın sağlayıcıdan gelen hâlidir; araç döngüsünde aynen geri gönderilir.
	Raw   json.RawMessage
	Usage Usage
}

func System(text string) any { return map[string]string{"role": "system", "content": text} }
func User(text string) any   { return map[string]string{"role": "user", "content": text} }
func ToolResult(id, text string) any {
	return map[string]string{"role": "tool", "tool_call_id": id, "content": text}
}

var client = &http.Client{}

const callTimeout = 10 * time.Minute

func Chat(ctx context.Context, ep Endpoint, req ChatRequest) (ChatResponse, error) {
	var out struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
			Error   *apiError       `json:"error"`
		} `json:"choices"`
		Usage Usage `json:"usage"`
	}
	err := retry(ctx, func() error { return call(ctx, ep, "POST", "/chat/completions", req, &out) })
	if err != nil {
		return ChatResponse{}, err
	}
	if len(out.Choices) == 0 {
		return ChatResponse{Usage: out.Usage}, errors.New("model boş cevap döndürdü")
	}
	if e := out.Choices[0].Error; e != nil {
		return ChatResponse{Usage: out.Usage}, &Error{Status: 502, Message: e.Message}
	}
	var msg struct {
		Content     any          `json:"content"`
		ToolCalls   []ToolCall   `json:"tool_calls"`
		Annotations []Annotation `json:"annotations"`
	}
	if err := json.Unmarshal(out.Choices[0].Message, &msg); err != nil {
		return ChatResponse{Usage: out.Usage}, fmt.Errorf("model cevabı okunamadı: %w", err)
	}
	content, _ := msg.Content.(string)
	return ChatResponse{strings.TrimSpace(content), msg.ToolCalls, msg.Annotations, out.Choices[0].Message, out.Usage}, nil
}

type Question struct {
	Type         string `json:"type"` // noul | score
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria,omitempty"`
}

type Answer struct {
	Type  string  `json:"type"`
	Noul  float64 `json:"noul"`  // 0-1
	Score float64 `json:"score"` // 0 ile ölçüt sayısı-1 arası
}

func Decide(ctx context.Context, ep Endpoint, model string, state any, questions map[string]Question) (map[string]Answer, Usage, error) {
	body := map[string]any{"model": model, "state": state, "questions": questions}
	var out struct {
		Answers map[string]Answer `json:"answers"`
		Usage   Usage             `json:"usage"`
	}
	err := retry(ctx, func() error {
		err := call(ctx, ep, "POST", "/decisions", body, &out)
		// Aynı sözleşmeyi bazı sağlayıcılar /systemone adresinde sunuyor.
		if e := (*Error)(nil); errors.As(err, &e) && e.Status == 404 && !ep.openRouter() {
			return call(ctx, ep, "POST", "/systemone", body, &out)
		}
		return err
	})
	if err != nil {
		return nil, Usage{}, err
	}
	for name, q := range questions {
		if a, ok := out.Answers[name]; !ok || a.Type != q.Type {
			return nil, out.Usage, errors.New("karar modeli soruyu yanıtlamadı")
		}
	}
	return out.Answers, out.Usage, nil
}

type apiError struct {
	Message string `json:"message"`
}

func (e *apiError) UnmarshalJSON(b []byte) error {
	var text string
	if json.Unmarshal(b, &text) == nil {
		e.Message = text
		return nil
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &obj) == nil {
		e.Message = obj.Message
		return nil
	}
	var list []struct { // doğrulama hataları
		Message string `json:"msg"`
	}
	if json.Unmarshal(b, &list) == nil && len(list) > 0 {
		e.Message = list[0].Message
	}
	return nil
}

func call(ctx context.Context, ep Endpoint, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(ep.BaseURL, "/")+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.Token != "" {
		req.Header.Set("Authorization", "Bearer "+ep.Token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		Error  *apiError `json:"error"`
		Detail *apiError `json:"detail"` // TypeSafe hatayı burada bildirir
	}
	jsonErr := json.Unmarshal(raw, &envelope)
	if res.StatusCode >= 300 || envelope.Error != nil {
		status := res.StatusCode
		if status < 300 {
			status = http.StatusBadGateway // 200 ile gelen hata gövdesi
		}
		msg := http.StatusText(status)
		if envelope.Error != nil && envelope.Error.Message != "" {
			msg = envelope.Error.Message
		} else if envelope.Detail != nil && envelope.Detail.Message != "" {
			msg = envelope.Detail.Message
		}
		after, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return &Error{status, truncate(msg, 300), time.Duration(after) * time.Second}
	}
	if jsonErr == nil {
		jsonErr = json.Unmarshal(raw, out)
	}
	if jsonErr != nil {
		return &Error{Status: http.StatusUnsupportedMediaType, Message: "cevap beklenen JSON biçiminde değil"}
	}
	return nil
}

var retryDelays = []time.Duration{2 * time.Second, 6 * time.Second, 15 * time.Second}

// retry geçici hatalarda (ağ, 408, 429, 5xx) yeniden dener.
func retry(ctx context.Context, f func() error) error {
	for _, delay := range retryDelays {
		err := f()
		if err == nil || !temporary(err) || ctx.Err() != nil {
			return err
		}
		if e := (*Error)(nil); errors.As(err, &e) && e.RetryAfter > delay {
			delay = min(e.RetryAfter, time.Minute)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return f()
}

func temporary(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return true // ağ hatası
	}
	return e.Status == 408 || e.Status == 429 || e.Status >= 500
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
