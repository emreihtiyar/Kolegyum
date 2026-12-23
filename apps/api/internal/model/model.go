// Package model, veritabanında JSON olarak saklanan ve API'de kullanılan ortak tipleri tutar.
package model

import "strings"

type ModelRef struct {
	ProviderID   string `json:"provider_id"`
	ModelID      string `json:"model_id"`
	ProviderName string `json:"provider_name,omitempty"` // yalnızca münazara kopyasında dolar
}

func (m *ModelRef) Empty() bool { return m == nil || m.ProviderID == "" || m.ModelID == "" }

const (
	ToolSearch = "web_search"
	ToolRead   = "read_page"
)

type Agent struct {
	Name   string    `json:"name"`
	Prompt string    `json:"prompt"`
	Model  *ModelRef `json:"model"`
	Tools  []string  `json:"tools"`
	MCP    []MCPRef  `json:"mcp,omitempty"` // agent'ın kullanabileceği MCP sunucuları
}

type MCPRef struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"` // yalnızca münazara kopyasında dolar
}

// MCPTool bir MCP sunucusunun sunduğu araçtır. Yalnızca Enabled olanlar agent'lara verilir.
type MCPTool struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Schema      any    `json:"schema"`
	ReadOnly    bool   `json:"read_only"` // sunucunun beyanı: veri değiştirmez
	Enabled     bool   `json:"enabled"`
}

const (
	KindChat     = "chat"
	KindDecision = "decision"
	KindBoth     = "both"
)

type Juror struct {
	Name   string    `json:"name"`
	Kind   string    `json:"kind"` // chat | decision
	Model  *ModelRef `json:"model"`
	Prompt string    `json:"prompt"`
}

type Auditor struct {
	Kind        string    `json:"kind"` // chat | decision
	Model       *ModelRef `json:"model"`
	Prompt      string    `json:"prompt"`
	AcceptLimit float64   `json:"accept_limit"` // 0-100
}

type Jury struct {
	Members []Juror `json:"members"`
	Auditor Auditor `json:"auditor"`
}

type Settings struct {
	MinRounds        int             `json:"min_rounds"`
	MaxRounds        int             `json:"max_rounds"`
	MaxTeams         int             `json:"max_teams"`
	Thresholds       map[int]float64 `json:"thresholds"` // takım sayısı -> yüzde
	Stagnation       bool            `json:"stagnation"`
	StagnationPoints float64         `json:"stagnation_points"`
	SuggestModel     *ModelRef       `json:"suggest_model"`
	SearchModel      *ModelRef       `json:"search_model"`
}

type Rules struct {
	Threshold        float64         `json:"threshold"`
	ThresholdCustom  bool            `json:"threshold_custom"`
	Thresholds       map[int]float64 `json:"thresholds,omitempty"`
	MinRounds        int             `json:"min_rounds"`
	MaxRounds        int             `json:"max_rounds"`
	Stagnation       bool            `json:"stagnation"`
	StagnationPoints float64         `json:"stagnation_points"`
}

// TeamSetup bir takımın kurulumudur. TemplateName, Leader ve Agents münazara başlarken
// şablondan kopyalanır; şablon sonradan değişse de münazara etkilenmez.
type TeamSetup struct {
	Name         string    `json:"name"`
	Side         string    `json:"side"`
	TemplateID   string    `json:"template_id"`
	Model        *ModelRef `json:"model"`
	TemplateName string    `json:"template_name,omitempty"`
	Leader       *Agent    `json:"leader,omitempty"`
	Agents       []Agent   `json:"agents,omitempty"`
}

type Setup struct {
	Topic       string      `json:"topic"`
	Context     string      `json:"context"`
	Model       *ModelRef   `json:"model"` // takımların ortak modeli
	Teams       []TeamSetup `json:"teams"`
	Jury        []Juror     `json:"jury"`
	Auditor     Auditor     `json:"auditor"`
	Rules       Rules       `json:"rules"`
	SearchModel *ModelRef   `json:"search_model,omitempty"`
}

type Task struct {
	Agent int    `json:"agent"` // 1'den başlar
	Task  string `json:"task"`
}

type Plan struct {
	Decision string `json:"decision"` // continue | revise | withdraw
	Position string `json:"position"` // savunulan görüşün güncel hâli
	Reason   string `json:"reason"`
	Briefing string `json:"briefing"`
	Tasks    []Task `json:"tasks"`
}

type Source struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Read  bool   `json:"read"` // sayfa açılıp okundu
}

type Score struct {
	Team       int      `json:"team"`
	Argument   float64  `json:"argument"`
	Evidence   float64  `json:"evidence"`
	Rebuttal   *float64 `json:"rebuttal"` // 1. turda null
	Gaps       *float64 `json:"gaps"`
	Total      float64  `json:"total"`
	Percent    float64  `json:"percent"`
	Strengths  string   `json:"strengths"`
	Weaknesses string   `json:"weaknesses"`
}

type TeamVerdict struct {
	Team       int    `json:"team"`
	Strongest  string `json:"strongest"`
	Weaknesses string `json:"weaknesses"`
}

type Verdict struct {
	Why           string        `json:"why"`
	Decisive      []string      `json:"decisive"`
	Teams         []TeamVerdict `json:"teams"`
	Disagreements string        `json:"disagreements"`
}

// Expand prompt içindeki {{degisken}} alanlarını doldurur.
func Expand(prompt string, vars map[string]string) string {
	pairs := make([]string, 0, len(vars)*2)
	for name, value := range vars {
		pairs = append(pairs, "{{"+name+"}}", value)
	}
	return strings.NewReplacer(pairs...).Replace(prompt)
}
