package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type modelRow struct {
	store.Model
	ProviderName string `json:"provider_name"`
}

type toolRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Ready       bool   `json:"ready"`
}

// catalog seçilebilecek her şeyi tutar. Araçlarda kimlik yerine ad da kullanılabilmesini sağlar.
type catalog struct {
	models    []modelRow
	tools     []toolRow
	servers   []store.McpServer
	templates []store.TeamTemplate
}

func (s *server) catalog(ctx context.Context) (*catalog, error) {
	c := &catalog{}
	return c, errors.Join(
		s.call(ctx, "GET", "/models", nil, &c.models),
		s.call(ctx, "GET", "/tools", nil, &c.tools),
		s.call(ctx, "GET", "/mcp", nil, &c.servers),
		s.call(ctx, "GET", "/team-templates", nil, &c.templates),
	)
}

// label modelin araçlarda kullanılan adıdır. Aynı model iki sağlayıcıda varsa sağlayıcı da yazılır.
func (c *catalog) label(ref *model.ModelRef) string {
	if ref.Empty() {
		return ""
	}
	n := 0
	for _, m := range c.models {
		if m.ModelID == ref.ModelID {
			n++
		}
	}
	if n == 1 {
		return ref.ModelID
	}
	return ref.ProviderID + ":" + ref.ModelID
}

func (c *catalog) model(name string) (*model.ModelRef, error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, nil
	}
	var found []*model.ModelRef
	for _, m := range c.models {
		if name == m.ProviderID+":"+m.ModelID {
			return &model.ModelRef{ProviderID: m.ProviderID, ModelID: m.ModelID}, nil
		}
		if name == m.ModelID {
			found = append(found, &model.ModelRef{ProviderID: m.ProviderID, ModelID: m.ModelID})
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("model bulunamadı: %s. list_models ile geçerli adlara bak", name)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("%s birden çok sağlayıcıda var. list_models'taki tam adı kullan", name)
}

// pick kimliği veya büyük-küçük harf ayırmadan adı eşleşen tek kaydı bulur.
func pick[T any](what, key string, list []T, id, name func(T) string) (T, error) {
	var zero T
	var found []T
	names := []string{}
	for _, x := range list {
		if id(x) == key {
			return x, nil
		}
		if strings.EqualFold(strings.TrimSpace(name(x)), strings.TrimSpace(key)) {
			found = append(found, x)
		}
		names = append(names, name(x))
	}
	switch len(found) {
	case 0:
		return zero, fmt.Errorf("%s bulunamadı: %q. Seçenekler: %s", what, key, strings.Join(names, ", "))
	case 1:
		return found[0], nil
	}
	return zero, fmt.Errorf("%q adında birden çok %s var; kimliğini kullan", key, what)
}

func (c *catalog) template(key string) (store.TeamTemplate, error) {
	return pick("takım şablonu", key, c.templates, func(t store.TeamTemplate) string { return t.ID }, func(t store.TeamTemplate) string { return t.Name })
}

type agentData struct {
	Name       string   `json:"name" jsonschema:"Rol adı"`
	Prompt     *string  `json:"prompt,omitempty" jsonschema:"Sistem prompt'u. Kullanılabilen değişkenler: {{konu}} {{baglam}} {{taraf}} {{tur}} {{rakip_raporlari}} {{juri_yorumlari}} {{kullanici_yorumu}}"`
	Model      *string  `json:"model,omitempty" jsonschema:"list_models'taki id. Boş metin: takımın veya münazaranın modelini kullan"`
	Tools      []string `json:"tools,omitempty" jsonschema:"get_overview'daki araç kimlikleri. Boş liste hepsini kaldırır"`
	MCPServers []string `json:"mcp_servers,omitempty" jsonschema:"get_overview'daki MCP sunucularının adı veya kimliği. Boş liste hepsini kaldırır"`
}

// agent verilen alanları old üzerine yazar; verilmeyenler korunur.
func (c *catalog) agent(old model.Agent, in agentData) (model.Agent, error) {
	old.Name = in.Name
	if in.Prompt != nil {
		old.Prompt = *in.Prompt
	}
	if in.Model != nil {
		ref, err := c.model(*in.Model)
		if err != nil {
			return old, err
		}
		old.Model = ref
	}
	if in.Tools != nil {
		old.Tools = []string{}
		for _, key := range in.Tools {
			t, err := pick("araç", key, c.tools, func(t toolRow) string { return t.ID }, func(t toolRow) string { return t.Name })
			if err != nil {
				return old, err
			}
			old.Tools = append(old.Tools, t.ID)
		}
	}
	if in.MCPServers != nil {
		old.MCP = []model.MCPRef{}
		for _, key := range in.MCPServers {
			srv, err := pick("MCP sunucusu", key, c.servers, func(m store.McpServer) string { return m.ID }, func(m store.McpServer) string { return m.Name })
			if err != nil {
				return old, err
			}
			old.MCP = append(old.MCP, model.MCPRef{ID: srv.ID})
		}
	}
	return old, nil
}

func (c *catalog) showAgent(a model.Agent) agentData {
	label := c.label(a.Model)
	out := agentData{Name: a.Name, Prompt: &a.Prompt, Model: &label, Tools: a.Tools}
	for _, s := range c.servers {
		if slices.ContainsFunc(a.MCP, func(ref model.MCPRef) bool { return ref.ID == s.ID }) {
			out.MCPServers = append(out.MCPServers, s.Name)
		}
	}
	return out
}

type jurorData struct {
	Name   string  `json:"name" jsonschema:"Jüri üyesinin adı"`
	Kind   *string `json:"kind,omitempty" jsonschema:"chat (yazılı yorum da yapar) veya decision (yalnızca puan veren karar modeli)"`
	Model  *string `json:"model,omitempty" jsonschema:"list_models'taki id; türü kind ile aynı olmalı"`
	Prompt *string `json:"prompt,omitempty" jsonschema:"Değerlendirme talimatı"`
}

type auditorData struct {
	Kind        *string  `json:"kind,omitempty" jsonschema:"chat veya decision"`
	Model       *string  `json:"model,omitempty" jsonschema:"list_models'taki id; türü kind ile aynı olmalı"`
	Prompt      *string  `json:"prompt,omitempty" jsonschema:"Denetim talimatı"`
	AcceptLimit *float64 `json:"accept_limit,omitempty" jsonschema:"İddianın kabul edilmesi için gereken en düşük destek olasılığı, 1-100"`
}

type juryData struct {
	Members []jurorData  `json:"members,omitempty" jsonschema:"Jürinin tam listesi. Listede olmayan üye çıkarılır; aynı adlı üyenin verilmeyen alanları korunur. En az bir üye chat olmalı"`
	Auditor *auditorData `json:"auditor,omitempty" jsonschema:"Kaynak denetçisi; verilmeyen alanlar korunur"`
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

func (c *catalog) jury(old model.Jury, in juryData) (model.Jury, error) {
	if in.Members != nil {
		members := []model.Juror{}
		for _, m := range in.Members {
			j := model.Juror{Kind: model.KindChat}
			if i := slices.IndexFunc(old.Members, func(o model.Juror) bool { return o.Name == m.Name }); i >= 0 {
				j = old.Members[i]
			}
			j.Name = m.Name
			set(&j.Kind, m.Kind)
			set(&j.Prompt, m.Prompt)
			if m.Model != nil {
				ref, err := c.model(*m.Model)
				if err != nil {
					return old, err
				}
				j.Model = ref
			}
			members = append(members, j)
		}
		old.Members = members
	}
	if a := in.Auditor; a != nil {
		set(&old.Auditor.Kind, a.Kind)
		set(&old.Auditor.Prompt, a.Prompt)
		set(&old.Auditor.AcceptLimit, a.AcceptLimit)
		if a.Model != nil {
			ref, err := c.model(*a.Model)
			if err != nil {
				return old, err
			}
			old.Auditor.Model = ref
		}
	}
	return old, nil
}

func (c *catalog) showJury(j model.Jury) juryData {
	label := c.label(j.Auditor.Model)
	out := juryData{Members: []jurorData{}, Auditor: &auditorData{&j.Auditor.Kind, &label, &j.Auditor.Prompt, &j.Auditor.AcceptLimit}}
	for _, m := range j.Members {
		label := c.label(m.Model)
		out.Members = append(out.Members, jurorData{m.Name, &m.Kind, &label, &m.Prompt})
	}
	return out
}
