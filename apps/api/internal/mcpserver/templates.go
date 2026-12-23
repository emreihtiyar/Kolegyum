package mcpserver

import (
	"context"
	"errors"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type none struct{}

type idInput struct {
	ID string `json:"id" jsonschema:"Kimlik"`
}

type named struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type teamData struct {
	Name         string `json:"name" jsonschema:"Takım adı"`
	Side         string `json:"side" jsonschema:"Takımın savunacağı görüş"`
	TeamTemplate string `json:"team_template" jsonschema:"Takım şablonunun adı veya kimliği"`
	Model        string `json:"model,omitempty" jsonschema:"Bu takımın modeli; boşsa münazaranın ortak modeli"`
}

type setupData struct {
	Topic     *string    `json:"topic,omitempty" jsonschema:"Münazara konusu, en fazla 500 karakter"`
	Context   *string    `json:"context,omitempty" jsonschema:"Takımlara verilecek ek bilgi ve kısıtlar"`
	Model     *string    `json:"model,omitempty" jsonschema:"Takımların ortak modeli: list_models'taki id, türü chat"`
	Teams     []teamData `json:"teams,omitempty" jsonschema:"Takımların tam listesi, en az 2"`
	Jury      *juryData  `json:"jury,omitempty" jsonschema:"Yalnızca bu kurulum için jüri değişikliği. Verilmezse kayıtlı jüri kullanılır"`
	MinRounds *int       `json:"min_rounds,omitempty" jsonschema:"En az tur sayısı (2 veya fazla)"`
	MaxRounds *int       `json:"max_rounds,omitempty" jsonschema:"En fazla tur sayısı"`
	Threshold *float64   `json:"threshold,omitempty" jsonschema:"Kazanma eşiği, yüzde. 0 veya boş: takım sayısına göre ayarlardaki eşik"`
}

func (c *catalog) setup(old model.Setup, in setupData) (model.Setup, error) {
	set(&old.Topic, in.Topic)
	set(&old.Context, in.Context)
	set(&old.Rules.MinRounds, in.MinRounds)
	set(&old.Rules.MaxRounds, in.MaxRounds)
	if in.Threshold != nil {
		old.Rules.Threshold, old.Rules.ThresholdCustom = *in.Threshold, *in.Threshold != 0
	}
	if in.Model != nil {
		ref, err := c.model(*in.Model)
		if err != nil {
			return old, err
		}
		old.Model = ref
	}
	if in.Teams != nil {
		old.Teams = []model.TeamSetup{}
		for _, t := range in.Teams {
			tpl, err := c.template(t.TeamTemplate)
			if err != nil {
				return old, err
			}
			ref, err := c.model(t.Model)
			if err != nil {
				return old, err
			}
			old.Teams = append(old.Teams, model.TeamSetup{Name: t.Name, Side: t.Side, TemplateID: tpl.ID, Model: ref})
		}
	}
	if in.Jury != nil {
		jury, err := c.jury(model.Jury{Members: old.Jury, Auditor: old.Auditor}, *in.Jury)
		if err != nil {
			return old, err
		}
		old.Jury, old.Auditor = jury.Members, jury.Auditor
	}
	return old, nil
}

func (c *catalog) showSetup(s model.Setup) setupData {
	label, jury := c.label(s.Model), c.showJury(model.Jury{Members: s.Jury, Auditor: s.Auditor})
	threshold := 0.0
	if s.Rules.ThresholdCustom {
		threshold = s.Rules.Threshold
	}
	out := setupData{Topic: &s.Topic, Context: &s.Context, Model: &label, Teams: []teamData{}, Jury: &jury,
		MinRounds: &s.Rules.MinRounds, MaxRounds: &s.Rules.MaxRounds, Threshold: &threshold}
	for _, t := range s.Teams {
		out.Teams = append(out.Teams, teamData{t.Name, t.Side, t.TemplateID, c.label(t.Model)})
	}
	return out
}

func (s *server) settings(ctx context.Context) (model.Settings, error) {
	var out struct{ Settings model.Settings }
	err := s.call(ctx, "GET", "/settings", nil, &out)
	return out.Settings, err
}

// complete kurulumda belirtilmeyen jüri ve tur sayılarını kayıtlı ayarlardan doldurur.
func (s *server) complete(ctx context.Context, setup model.Setup) (model.Setup, error) {
	settings, err := s.settings(ctx)
	if err != nil {
		return setup, err
	}
	if setup.Rules.MinRounds == 0 {
		setup.Rules.MinRounds = settings.MinRounds
	}
	if setup.Rules.MaxRounds == 0 {
		setup.Rules.MaxRounds = settings.MaxRounds
	}
	if len(setup.Jury) == 0 || setup.Auditor.Kind == "" {
		var jury model.Jury
		if err := s.call(ctx, "GET", "/jury", nil, &jury); err != nil {
			return setup, err
		}
		if len(setup.Jury) == 0 {
			setup.Jury = jury.Members
		}
		if setup.Auditor.Kind == "" {
			setup.Auditor = jury.Auditor
		}
	}
	return setup, nil
}

func (s *server) debateTemplate(ctx context.Context, id string) (store.DebateTemplate, error) {
	var list []store.DebateTemplate
	if err := s.call(ctx, "GET", "/debate-templates", nil, &list); err != nil {
		return store.DebateTemplate{}, err
	}
	return pick("münazara şablonu", id, list, func(t store.DebateTemplate) string { return t.ID }, func(t store.DebateTemplate) string { return t.Name })
}

func (s *server) addTemplateTools(m *sdk.Server) {
	add(m, "get_overview", "Genel bakış", "Takım ve münazara şablonlarını, agent'lara verilebilecek araçları, MCP sunucularını ve varsayılan kuralları listeler. İşe bununla başla.", reads,
		func(ctx context.Context, _ none) (any, error) {
			type tool struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Description string `json:"description"`
				Ready       bool   `json:"ready"`
			}
			type mcpServer struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				Status    string `json:"status"`
				OpenTools int    `json:"open_tools"`
			}
			out := struct {
				TeamTemplates   []named         `json:"team_templates"`
				DebateTemplates []named         `json:"debate_templates"`
				Tools           []tool          `json:"tools"`
				MCPServers      []mcpServer     `json:"mcp_servers"`
				MinRounds       int             `json:"default_min_rounds"`
				MaxRounds       int             `json:"default_max_rounds"`
				MaxTeams        int             `json:"max_teams"`
				Thresholds      map[int]float64 `json:"thresholds_by_team_count"`
			}{TeamTemplates: []named{}, DebateTemplates: []named{}, Tools: []tool{}, MCPServers: []mcpServer{}}
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			var debates []store.DebateTemplate
			settings, e1 := s.settings(ctx)
			if err := errors.Join(e1, s.call(ctx, "GET", "/debate-templates", nil, &debates)); err != nil {
				return nil, err
			}
			for _, t := range c.templates {
				out.TeamTemplates = append(out.TeamTemplates, named{t.ID, t.Name, t.Description})
			}
			for _, t := range debates {
				out.DebateTemplates = append(out.DebateTemplates, named{t.ID, t.Name, t.Description})
			}
			for _, t := range c.tools {
				out.Tools = append(out.Tools, tool(t))
			}
			for _, srv := range c.servers {
				item := mcpServer{srv.ID, srv.Name, srv.Status, 0}
				for _, t := range srv.Tools {
					if t.Enabled {
						item.OpenTools++
					}
				}
				out.MCPServers = append(out.MCPServers, item)
			}
			out.MinRounds, out.MaxRounds, out.MaxTeams, out.Thresholds = settings.MinRounds, settings.MaxRounds, settings.MaxTeams, settings.Thresholds
			return out, nil
		})

	add(m, "list_models", "Modelleri listele", "Seçilebilecek modelleri listeler. Lider, alt agent ve takımlar chat türünde model ister; jüri ve denetçi chat veya decision olabilir. Fiyatlar token başına dolardır.", reads,
		func(ctx context.Context, in struct {
			Search string `json:"search,omitempty" jsonschema:"Ad, kimlik veya sağlayıcıda aranacak metin"`
			Kind   string `json:"kind,omitempty" jsonschema:"chat veya decision; boşsa ikisi de"`
		}) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			type item struct {
				ID       string   `json:"id"`
				Name     string   `json:"name"`
				Provider string   `json:"provider"`
				Kind     string   `json:"kind"`
				Context  *int32   `json:"context_length,omitempty"`
				PriceIn  *float64 `json:"price_in,omitempty"`
				PriceOut *float64 `json:"price_out,omitempty"`
				Tools    *bool    `json:"supports_tools,omitempty"`
			}
			const limit = 60
			list, total := []item{}, 0
			for _, x := range c.models {
				if in.Kind != "" && x.Kind != in.Kind || !contains(x.ModelID+" "+x.Name+" "+x.ProviderName, in.Search) {
					continue
				}
				if total++; len(list) < limit {
					list = append(list, item{c.label(&model.ModelRef{ProviderID: x.ProviderID, ModelID: x.ModelID}), x.Name, x.ProviderName, x.Kind, x.ContextLength, x.PriceIn, x.PriceOut, x.SupportsTools})
				}
			}
			return map[string]any{"models": list, "total": total, "note": more(total, limit)}, nil
		})

	type teamTemplate struct {
		ID          string      `json:"id,omitempty" jsonschema:"Düzenlenecek şablonun kimliği. Boşsa yeni şablon oluşturulur"`
		Name        *string     `json:"name,omitempty" jsonschema:"Şablon adı"`
		Description *string     `json:"description,omitempty" jsonschema:"Kısa açıklama"`
		Model       *string     `json:"model,omitempty" jsonschema:"Takımın varsayılan modeli (list_models'taki id). Boş metin: münazaranın modeli"`
		Leader      *agentData  `json:"leader,omitempty" jsonschema:"Takım lideri; verilmeyen alanlar korunur"`
		Agents      []agentData `json:"agents,omitempty" jsonschema:"Alt agent'ların tam listesi (1-10). Listede olmayan çıkarılır; aynı adlı agent'ın verilmeyen alanları korunur"`
	}
	show := func(c *catalog, t store.TeamTemplate) teamTemplate {
		label, leader := c.label(t.Model), c.showAgent(t.Leader)
		out := teamTemplate{ID: t.ID, Name: &t.Name, Description: &t.Description, Model: &label, Leader: &leader}
		for _, a := range t.Agents {
			out.Agents = append(out.Agents, c.showAgent(a))
		}
		return out
	}
	add(m, "get_team_template", "Takım şablonunu göster", "Bir takım şablonunun liderini ve alt agent'larını prompt, model ve araçlarıyla gösterir.", reads,
		func(ctx context.Context, in idInput) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			t, err := c.template(in.ID)
			if err != nil {
				return nil, err
			}
			return show(c, t), nil
		})
	add(m, "save_team_template", "Takım şablonunu kaydet", "Yeni takım (agent) şablonu ekler veya var olanı düzenler. Düzenlerken yalnızca değişecek alanları gönder. Süren münazaralar etkilenmez.", changes,
		func(ctx context.Context, in teamTemplate) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			method, path := "POST", "/team-templates"
			var t store.TeamTemplate
			if in.ID != "" {
				if t, err = c.template(in.ID); err != nil {
					return nil, err
				}
				method, path = "PUT", "/team-templates/"+t.ID
			}
			set(&t.Name, in.Name)
			set(&t.Description, in.Description)
			if in.Model != nil {
				if t.Model, err = c.model(*in.Model); err != nil {
					return nil, err
				}
			}
			if in.Leader != nil {
				if t.Leader, err = c.agent(t.Leader, *in.Leader); err != nil {
					return nil, err
				}
			}
			if in.Agents != nil {
				agents := []model.Agent{}
				for _, a := range in.Agents {
					var old model.Agent
					if i := slices.IndexFunc(t.Agents, func(o model.Agent) bool { return o.Name == a.Name }); i >= 0 {
						old = t.Agents[i]
					}
					agent, err := c.agent(old, a)
					if err != nil {
						return nil, err
					}
					agents = append(agents, agent)
				}
				t.Agents = agents
			}
			var saved store.TeamTemplate
			if err := s.call(ctx, method, path, t, &saved); err != nil {
				return nil, err
			}
			return show(c, saved), nil
		})

	add(m, "get_jury", "Jüriyi göster", "Kayıtlı jüri üyelerini ve kaynak denetçisini gösterir. Yeni münazaralar bu jüriyi kullanır.", reads,
		func(ctx context.Context, _ none) (any, error) {
			var jury model.Jury
			c, err := s.catalog(ctx)
			if err := errors.Join(err, s.call(ctx, "GET", "/jury", nil, &jury)); err != nil {
				return nil, err
			}
			return c.showJury(jury), nil
		})
	add(m, "save_jury", "Jüriyi kaydet", "Kayıtlı jüriyi ve denetçiyi düzenler. Yalnızca değişecek alanları gönder. Süren münazaralar etkilenmez.", changes,
		func(ctx context.Context, in juryData) (any, error) {
			var jury, saved model.Jury
			c, err := s.catalog(ctx)
			if err := errors.Join(err, s.call(ctx, "GET", "/jury", nil, &jury)); err != nil {
				return nil, err
			}
			if jury, err = c.jury(jury, in); err != nil {
				return nil, err
			}
			if err := s.call(ctx, "PUT", "/jury", jury, &saved); err != nil {
				return nil, err
			}
			return c.showJury(saved), nil
		})

	type debateTemplate struct {
		ID          string  `json:"id,omitempty" jsonschema:"Düzenlenecek şablonun kimliği. Boşsa yeni şablon oluşturulur"`
		Name        *string `json:"name,omitempty" jsonschema:"Şablon adı"`
		Description *string `json:"description,omitempty" jsonschema:"Kısa açıklama"`
		setupData
	}
	add(m, "get_debate_template", "Münazara şablonunu göster", "Bir münazara şablonunun konusunu, takımlarını, jürisini ve kurallarını gösterir.", reads,
		func(ctx context.Context, in idInput) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			t, err := s.debateTemplate(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return debateTemplate{t.ID, &t.Name, &t.Description, c.showSetup(t.Setup)}, nil
		})
	add(m, "save_debate_template", "Münazara şablonunu kaydet", "Yeni münazara şablonu ekler veya var olanı düzenler. Düzenlerken yalnızca değişecek alanları gönder. Konu gibi alanlar boş bırakılabilir; münazara başlatılırken tamamlanır.", changes,
		func(ctx context.Context, in debateTemplate) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			method, path := "POST", "/debate-templates"
			var t, saved store.DebateTemplate
			if in.ID != "" {
				if t, err = s.debateTemplate(ctx, in.ID); err != nil {
					return nil, err
				}
				method, path = "PUT", "/debate-templates/"+t.ID
			}
			set(&t.Name, in.Name)
			set(&t.Description, in.Description)
			if t.Setup, err = s.complete(ctx, t.Setup); err != nil {
				return nil, err
			}
			if t.Setup, err = c.setup(t.Setup, in.setupData); err != nil {
				return nil, err
			}
			if err := s.call(ctx, method, path, t, &saved); err != nil {
				return nil, err
			}
			return debateTemplate{saved.ID, &saved.Name, &saved.Description, c.showSetup(saved.Setup)}, nil
		})
}
