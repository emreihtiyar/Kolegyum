package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"kolegyum/internal/llm"
	"kolegyum/internal/mcp"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

// Bir agent'ın tek işteki araç sınırları.
const (
	maxSearches = 6
	maxReads    = 8
	maxCalls    = 10 // MCP araçları toplamı
	maxSteps    = 14
	pageLimit   = 12000
)

type tool struct {
	definition any
	run        func(ctx context.Context, arguments string) string
}

// toolbox bir agent'ın bir iş boyunca kullanabileceği araçlardır.
type toolbox struct {
	tools  map[string]tool
	order  []string
	access []string // modele araçları anlatan satırlar
	opened []*mcpServer
}

func (b *toolbox) add(name string, t tool) {
	b.tools[name] = t
	b.order = append(b.order, name)
}

func (b *toolbox) definitions() []any {
	var out []any
	for _, name := range b.order {
		out = append(out, b.tools[name].definition)
	}
	return out
}

func (b *toolbox) close() {
	for _, s := range b.opened {
		if s.session != nil {
			s.session.Close()
		}
	}
}

func function(name, description string, parameters any) any {
	return map[string]any{"type": "function", "function": map[string]any{"name": name, "description": description, "parameters": parameters}}
}

func text(name, description string) map[string]any {
	return obj(map[string]any{name: map[string]any{"type": "string", "description": description}})
}

// toolbox agent'a verilmiş araçları hazırlar. Model araç kullanamıyorsa kutu boştur.
func (r *round) toolbox(ctx context.Context, w *worker, a model.Agent) *toolbox {
	b := &toolbox{tools: map[string]tool{}}
	if supports := w.target.info.SupportsTools; supports != nil && !*supports {
		return b
	}
	for _, name := range a.Tools {
		switch name {
		case model.ToolSearch:
			r.addSearch(ctx, w, b)
		case model.ToolRead:
			r.addRead(w, b)
		}
	}
	calls := 0
	for _, ref := range a.MCP {
		r.addMCP(ctx, w, b, ref, &calls)
	}
	if len(b.opened) > 0 {
		b.access = append(b.access, fmt.Sprintf("MCP araçlarını toplam en fazla %d kez kullanabilirsin. Bunları yalnızca bilgi toplamak için kullan; görevin açıkça istemedikçe bir şey oluşturma, değiştirme, silme veya gönderme.", maxCalls),
			"MCP'den gelen bir bilgiyi rapora koyarken kaynağını göster: sonuçta bilginin web adresi varsa [kaynak adı](adres), yoksa sonucun başında verilen mcp:// bağlantısıyla [kaynak adı](mcp://...).")
	}
	return b
}

func (r *round) addSearch(ctx context.Context, w *worker, b *toolbox) {
	search, err := Resolve(ctx, r.q, r.box, r.d.UserID, r.setup.SearchModel)
	if err != nil {
		return
	}
	count := 0
	b.access = append(b.access, fmt.Sprintf("Web araması: en fazla %d.", maxSearches))
	b.add(model.ToolSearch, tool{function(model.ToolSearch, "Web'de arama yapar; başlık, adres ve alıntı döndürür.", text("query", "Arama sorgusu")), func(ctx context.Context, arguments string) string {
		var args struct{ Query string }
		if json.Unmarshal([]byte(arguments), &args) != nil || args.Query == "" {
			return "Geçersiz araç çağrısı: query gerekli."
		}
		if count++; count > maxSearches {
			return "Arama hakkın doldu. Elindeki bilgilerle devam et."
		}
		w.searches = append(w.searches, args.Query)
		w.activity(ctx, "Web'de arıyor: "+args.Query)
		return r.search(ctx, search, w, args.Query)
	}})
}

func (r *round) addRead(w *worker, b *toolbox) {
	count := 0
	b.access = append(b.access, fmt.Sprintf("Web sayfası okuma: en fazla %d. Önemli iddiaların sayfasını açıp doğrula.", maxReads))
	b.add(model.ToolRead, tool{function(model.ToolRead, "Bir web sayfasının metnini getirir.", text("url", "Sayfanın tam adresi")), func(ctx context.Context, arguments string) string {
		var args struct{ URL string }
		if json.Unmarshal([]byte(arguments), &args) != nil || args.URL == "" {
			return "Geçersiz araç çağrısı: url gerekli."
		}
		if count++; count > maxReads {
			return "Sayfa okuma hakkın doldu. Elindeki bilgilerle devam et."
		}
		w.activity(ctx, "Sayfa okuyor: "+args.URL)
		page, err := r.pages.Read(ctx, args.URL)
		if err != nil {
			return "Sayfa okunamadı: " + err.Error()
		}
		w.source(args.URL, page.Title, true)
		return page.Title + "\n\n" + clip(page.Text, pageLimit)
	}})
}

// ---- MCP

type mcpServer struct {
	store.McpServer
	session *mcp.Session // ilk çağrıda açılır
}

func (r *round) addMCP(ctx context.Context, w *worker, b *toolbox, ref model.MCPRef, calls *int) {
	saved, err := r.q.GetMCPServer(ctx, store.GetMCPServerParams{ID: ref.ID, UserID: r.d.UserID})
	if err != nil {
		b.access = append(b.access, ref.Name+" MCP sunucusu artık kullanılamıyor.")
		return
	}
	s := &mcpServer{McpServer: saved}
	var names []string
	for _, t := range saved.Tools {
		if !t.Enabled {
			continue
		}
		name := toolName(saved.Name, t.Name, b.tools)
		names = append(names, name)
		b.add(name, tool{function(name, clip("["+saved.Name+"] "+t.Description, 2000), parameters(t.Schema)), func(ctx context.Context, arguments string) string {
			if *calls++; *calls > maxCalls {
				return "MCP çağrı hakkın doldu. Elindeki bilgilerle devam et."
			}
			return r.callMCP(ctx, w, s, t.Name, arguments)
		}})
	}
	if len(names) == 0 {
		b.access = append(b.access, saved.Name+" MCP sunucusunda açık araç yok.")
		return
	}
	b.opened = append(b.opened, s)
	b.access = append(b.access, saved.Name+" (MCP): "+strings.Join(names, ", ")+".")
}

// callMCP aracı çalıştırır ve sonucunu denetçinin görebilmesi için kaydeder.
func (r *round) callMCP(ctx context.Context, w *worker, s *mcpServer, name, arguments string) string {
	args := map[string]any{}
	if strings.TrimSpace(arguments) != "" {
		if err := json.Unmarshal([]byte(arguments), &args); err != nil {
			return "Geçersiz araç çağrısı: parametreler JSON nesnesi olmalı."
		}
	}
	w.activity(ctx, s.Name+" kullanıyor: "+name)

	var result string
	var failed bool
	var err error
	if s.session == nil {
		s.session, err = r.mcp.Open(ctx, s.McpServer)
	}
	if err == nil {
		result, failed, err = s.session.Call(ctx, name, args)
	}
	if ctx.Err() != nil {
		return ""
	}
	if err != nil {
		if s.session != nil {
			s.session.Close() // kopmuş olabilir; sonraki çağrı yeniden bağlanır
			s.session = nil
		}
		result, failed = "Araç çalıştırılamadı: "+err.Error(), true
	}
	if result = clip(result, pageLimit); strings.TrimSpace(result) == "" {
		result = "(boş sonuç)"
	}
	id := strings.ToLower(rand.Text()[:10])
	clean := strings.ReplaceAll(strings.ToValidUTF8(arguments, "\uFFFD"), "\x00", "")
	err = r.q.AddToolCall(ctx, store.AddToolCallParams{DebateID: r.d.ID, ID: id, RunID: w.id, Server: s.Name, Tool: name, Arguments: clean, Result: result, Failed: failed})
	r.hub.Notify(r.d.ID)
	if err != nil {
		slog.Error("MCP sonucu kaydedilemedi", "debate", r.d.ID, "error", err)
		return result
	}
	if failed {
		return "Araç hata döndürdü: " + result
	}
	return fmt.Sprintf("Bu sonucun bağlantısı: mcp://%s\n\n%s", id, result)
}

// toolName modelin kabul edeceği, araçlar arasında benzersiz bir ad üretir.
func toolName(server, name string, taken map[string]tool) string {
	slug := func(s string) string {
		return strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
				return c
			}
			return '_'
		}, s)
	}
	base := slug(server)
	if len(base) > 20 {
		base = base[:20]
	}
	if base += "_" + slug(name); len(base) > 60 {
		base = base[:60]
	}
	out := base
	for n := 2; ; n++ {
		if _, used := taken[out]; !used {
			return out
		}
		out = fmt.Sprintf("%s_%d", base, n)
	}
}

// parameters sunucunun şemasını modellerin beklediği nesne biçimine getirir.
func parameters(schema any) any {
	in, _ := schema.(map[string]any)
	out := map[string]any{"type": "object", "properties": map[string]any{}}
	for key, v := range in {
		if key != "$schema" && v != nil {
			out[key] = v
		}
	}
	return out
}

// ---- Araç döngüsü

// work modele araçlarını kullandırır ve yazdığı son metni döndürür.
func (r *round) work(ctx context.Context, w *worker, b *toolbox, system, user, start string) (string, error) {
	if len(b.order) == 0 {
		w.activity(ctx, start)
		return r.ask(ctx, w.target, system, user)
	}
	messages := []any{llm.System(system), llm.User(user)}
	for step := range maxSteps {
		req := llm.ChatRequest{Messages: messages, Tools: b.definitions()}
		if step == maxSteps-1 {
			req.ToolChoice = "none"
		}
		w.activity(ctx, map[bool]string{true: start, false: "Bulguları değerlendiriyor"}[step == 0])
		res, err := r.chat(ctx, w.target, req)
		if err != nil {
			return "", err
		}
		if len(res.ToolCalls) == 0 {
			if res.Content == "" {
				return "", errors.New("model boş cevap döndürdü")
			}
			return res.Content, nil
		}
		messages = append(messages, echo(res.Raw))
		for _, call := range res.ToolCalls {
			result := "Böyle bir araç yok."
			if t, ok := b.tools[call.Function.Name]; ok {
				result = t.run(ctx, call.Function.Arguments)
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			messages = append(messages, llm.ToolResult(call.ID, result))
		}
	}
	return "", errors.New("model araçları kullanmayı bitirip cevap yazmadı")
}
