package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"kolegyum/internal/model"
)

type ModelInfo struct {
	ID, Name, Kind    string
	Context           *int32
	PriceIn, PriceOut *float64
	Tools, Structured *bool
}

// Bağlantı testinin sonuçları.
const (
	StatusOK          = "ok"
	StatusBadToken    = "bad_token"
	StatusUnreachable = "unreachable"
	StatusUnsupported = "unsupported"
)

// ListModels sağlayıcının modellerini getirir. kind, sağlayıcının kaydedilen türüdür.
func ListModels(ctx context.Context, ep Endpoint, kind string) ([]ModelInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// OpenRouter model listesini hatalı token'la da verir; token ayrıca denenir.
	if ep.openRouter() {
		var ignored json.RawMessage
		if err := call(ctx, ep, "GET", "/key", nil, &ignored); err != nil {
			return nil, err
		}
	}
	paths := []string{"/models"}
	if ep.openRouter() {
		paths = nil
		if kind != model.KindDecision {
			paths = append(paths, "/models")
		}
		if kind != model.KindChat {
			paths = append(paths, "/models?output_modalities=decisions")
		}
	}
	models := []ModelInfo{}
	for _, path := range paths {
		var out struct {
			Data   []rawModel       `json:"data"`
			Models []systemOneModel `json:"models"`
		}
		if err := call(ctx, ep, "GET", path, nil, &out); err != nil {
			return nil, err
		}
		for _, m := range out.Models {
			if m.Name != "" && m.ReleaseDate != "" {
				models = append(models, ModelInfo{ID: m.Name, Name: m.Name, Kind: model.KindDecision})
			}
		}
		if out.Data == nil && len(models) == 0 {
			return nil, &Error{Status: http.StatusUnsupportedMediaType, Message: "model listesi bulunamadı"}
		}
		for _, m := range out.Data {
			if info, ok := m.info(kind); ok {
				models = append(models, info)
			}
		}
	}
	return models, nil
}

// Diagnose bir hatayı bağlantı durumuna çevirir.
func Diagnose(err error) (status, message string) {
	if err == nil {
		return StatusOK, ""
	}
	var e *Error
	if !errors.As(err, &e) {
		return StatusUnreachable, "Sunucu bu adrese ulaşamadı. Adresi kontrol et; localhost, bilgisayarını değil sunucuyu gösterir."
	}
	switch {
	case e.Status == 401 || e.Status == 403:
		return StatusBadToken, "Sağlayıcı token'ı kabul etmedi."
	case e.Status >= 500 || e.Status == 429 || e.Status == 402:
		return StatusUnreachable, e.Error()
	}
	return StatusUnsupported, "Adres cevap verdi ama desteklenen bir model listesi döndürmedi. Base URL'yi kontrol et (çoğu zaman /v1 ile biter) veya modelleri elle ekle."
}

// systemOneModel TypeSafe'in liste biçimidir: {"models": [{"name", "description", "release_date"}]}.
// Bu listede yalnızca karar modelleri bulunur.
type systemOneModel struct {
	Name        string `json:"name"`
	ReleaseDate string `json:"release_date"`
}

type rawModel struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Context      *int32 `json:"context_length"`
	Architecture struct {
		Output []string `json:"output_modalities"`
	} `json:"architecture"`
	Pricing    map[string]any `json:"pricing"`
	Parameters []string       `json:"supported_parameters"`
	Endpoints  []string       `json:"endpoints"`
}

func (m rawModel) info(kind string) (ModelInfo, bool) {
	if m.ID == "" {
		return ModelInfo{}, false
	}
	out := m.Architecture.Output
	decision := slices.Contains(out, "decisions")
	if len(out) == 0 { // Sağlayıcı bildirmiyorsa kaydedilen türe güvenilir.
		decision = kind == model.KindDecision || kind == model.KindBoth && strings.Contains(strings.ToLower(m.ID), "jev")
	} else if !decision && !slices.Contains(out, "text") {
		return ModelInfo{}, false
	}
	if decision && len(m.Endpoints) > 0 && !slices.ContainsFunc(m.Endpoints, func(e string) bool { return strings.HasSuffix(e, "/decisions") }) {
		return ModelInfo{}, false // yalnızca başka bir API'den sunuluyor
	}
	info := ModelInfo{ID: m.ID, Name: m.Name, Kind: model.KindChat, Context: m.Context,
		PriceIn: price(m.Pricing["prompt"]), PriceOut: price(m.Pricing["completion"])}
	if info.Name == "" {
		info.Name = m.ID
	}
	if decision {
		info.Kind = model.KindDecision
	} else if m.Parameters != nil {
		tools, structured := slices.Contains(m.Parameters, "tools"), slices.Contains(m.Parameters, "structured_outputs")
		info.Tools, info.Structured = &tools, &structured
	}
	return info, true
}

// price fiyatı okur. Eksi değer "değişken fiyat" demektir ve bilinmiyor sayılır.
func price(v any) *float64 {
	var f float64
	switch v := v.(type) {
	case float64:
		f = v
	case string:
		var err error
		if f, err = strconv.ParseFloat(v, 64); err != nil {
			return nil
		}
	default:
		return nil
	}
	if f < 0 {
		return nil
	}
	return &f
}
