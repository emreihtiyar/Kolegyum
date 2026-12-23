// Package tools agent'lara verilebilen, kod içinde tanımlı araçları tutar.
//
// Yeni araç eklemek için Tool arayüzünü uygulayan bir tip yaz ve New içindeki listeye ekle.
// Ayar ekranı, şablondaki seçim, çağrı sınırı, canlı durum ve kaynak kaydı Spec'ten türetilir;
// motorda, API'de veya arayüzde başka bir değişiklik gerekmez.
package tools

import (
	"context"
	"slices"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/webpage"
)

type Tool interface {
	Spec() Spec
	// Run aracı bir kez çalıştırır. args, Spec.Parameters şemasına göre modelden gelir ve
	// doğrulanmamıştır; yalnızca Subject alanının dolu bir metin olduğu garantidir.
	Run(ctx context.Context, env Env, args map[string]any) (Result, error)
}

type Spec struct {
	ID          string `json:"id"` // şablonlarda saklanır ve modele işlev adı olarak verilir; değiştirme
	Name        string `json:"name"`
	Description string `json:"description"` // kullanıcıya
	Limit       int    `json:"limit"`       // bir agent'ın tek işteki çağrı sınırı

	Key         *Key     `json:"key"`          // nil: anahtar gerekmez
	Options     []Option `json:"options"`      // nil: ayarı yok
	SearchModel bool     `json:"search_model"` // Ayarlar'daki web araması modeliyle çalışır

	Prompt     string         `json:"-"` // modele: aracın ne yaptığı
	Guide      string         `json:"-"` // modele: ne zaman kullanılacağı
	Parameters map[string]any `json:"-"` // JSON şeması
	Subject    string         `json:"-"` // çağrının konusunu taşıyan zorunlu metin parametresi
	Activity   string         `json:"-"` // canlı ekranda konunun önüne yazılır: "Web'de arıyor"
	Search     bool           `json:"-"` // konu, raporun arama listesine eklenir
	Sample     string         `json:"-"` // ayar ekranındaki deneme için konu
}

// Key aracın bağlandığı servisin API anahtarıdır; şifreli saklanır.
type Key struct {
	Label string `json:"label"`
	Hint  string `json:"hint"`
	URL   string `json:"url"` // anahtarın alındığı sayfa
}

// Option kullanıcının listeden seçtiği bir ayardır.
type Option struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Hint    string   `json:"hint"`
	Default string   `json:"-"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Env aracın çalışırken kullanabildikleridir.
type Env struct {
	Secret  string
	Options map[string]string // Spec.Values'tan geçer; her ayarın geçerli bir değeri vardır
	// Ask web araması modeline sorar; maliyeti münazaraya yazılır. Spec.SearchModel yoksa nil'dir.
	Ask func(ctx context.Context, req llm.ChatRequest) (llm.ChatResponse, error)
}

type Result struct {
	Text    string // modele verilir
	Sources []model.Source
}

const (
	StatusUnknown  = "unknown"
	StatusOK       = "ok"
	StatusBadKey   = "bad_key"
	StatusNoCredit = "no_credit"
	StatusError    = "error"
)

// Error aracın kullanıcı düzeltene kadar çalışmayacağını bildirir ve ayar ekranında gösterilir.
// Geçici sorunlar için sıradan bir hata döndürülür.
type Error struct{ Status, Message string }

func (e *Error) Error() string { return e.Message }

// Values kayıtlı ayarları tamamlar: eksik veya artık geçersiz olanlar varsayılana döner.
func (s Spec) Values(saved map[string]string) map[string]string {
	out := map[string]string{}
	for _, o := range s.Options {
		out[o.ID] = o.Default
		if v, ok := saved[o.ID]; ok && o.Has(v) {
			out[o.ID] = v
		}
	}
	return out
}

func (o Option) Has(value string) bool {
	return slices.ContainsFunc(o.Choices, func(c Choice) bool { return c.Value == value })
}

// Set kullanılabilir araçlardır; sırası arayüzde korunur.
type Set []Tool

// New tüm araçları kurar. jinaURL yalnızca yerel deneme ve testler içindir; boşsa gerçek servis kullanılır.
func New(pages *webpage.Reader, jinaURL string) Set {
	return Set{webSearch{}, readPage{pages}, newJina(jinaURL)}
}

func (s Set) Get(id string) (Tool, bool) {
	i := slices.IndexFunc(s, func(t Tool) bool { return t.Spec().ID == id })
	if i < 0 {
		return nil, false
	}
	return s[i], true
}

// textParam tek zorunlu metin parametresi olan bir şema üretir.
func textParam(name, description string) map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{name: map[string]any{"type": "string", "description": description}},
		"required": []string{name}, "additionalProperties": false}
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "\n[… kısaltıldı]"
	}
	return s
}
