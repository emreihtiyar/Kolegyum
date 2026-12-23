package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"kolegyum/internal/llm"
	"kolegyum/internal/mcp"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
	"kolegyum/internal/tools"
)

// Bir agent'ın tek işteki araç sınırları.
const (
	maxCalls    = 10 // MCP araçları toplamı; diğer araçların sınırı tools.Spec'tedir
	maxSteps    = 14
	resultLimit = 12000 // MCP sonucu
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

// toolbox agent'a verilmiş araçları hazırlar. Model araç kullanamıyorsa kutu boştur.
func (r *round) toolbox(ctx context.Context, w *worker, a model.Agent) *toolbox {
	b := &toolbox{tools: map[string]tool{}}
	if supports := w.target.info.SupportsTools; supports != nil && !*supports {
		return b
	}
	for _, id := range a.Tools {
		r.addTool(ctx, w, b, id)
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

// addTool kod içinde tanımlı bir aracı ekler. Ayarı eksikse araç verilmez; kullanıcı bunu
// münazarayı başlatmadan önce görür.
func (r *round) addTool(ctx context.Context, w *worker, b *toolbox, id string) {
	t, ok := r.kit.Get(id)
	if !ok {
		return
	}
	spec := t.Spec()
	if _, added := b.tools[id]; added {
		return
	}
	var env tools.Env
	var saved store.ToolSetting
	if spec.Key != nil || len(spec.Options) > 0 {
		var err error
		if saved, err = r.q.GetToolSettings(ctx, store.GetToolSettingsParams{UserID: r.d.UserID, Tool: id}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("araç ayarı okunamadı", "tool", id, "error", err)
			return
		}
		env.Options = spec.Values(saved.Options)
	}
	if spec.Key != nil {
		var err error
		if env.Secret, err = r.box.Open(saved.SecretEnc); err != nil || env.Secret == "" {
			return
		}
	}
	if spec.SearchModel {
		search, err := Resolve(ctx, r.q, r.box, r.d.UserID, r.setup.SearchModel)
		if err != nil {
			return
		}
		env.Ask = func(ctx context.Context, req llm.ChatRequest) (llm.ChatResponse, error) {
			return r.chat(ctx, search, req)
		}
	}

	count := 0
	b.access = append(b.access, strings.TrimSpace(fmt.Sprintf("%s (%s): en fazla %d kez. %s", spec.Name, id, spec.Limit, spec.Guide)))
	b.add(id, tool{function(id, spec.Prompt, spec.Parameters), func(ctx context.Context, arguments string) string {
		var args map[string]any
		_ = json.Unmarshal([]byte(arguments), &args)
		subject, _ := args[spec.Subject].(string)
		if strings.TrimSpace(subject) == "" {
			return "Geçersiz araç çağrısı: " + spec.Subject + " gerekli."
		}
		if count++; count > spec.Limit {
			return spec.Name + " hakkın doldu. Elindeki bilgilerle devam et."
		}
		if spec.Search {
			w.searches = append(w.searches, subject)
		}
		w.activity(ctx, spec.Activity+": "+subject)
		result, err := t.Run(ctx, env, args)
		if spec.Key != nil && ctx.Err() == nil {
			r.noteStatus(ctx, &saved, err)
		}
		if err != nil {
			return spec.Name + " başarısız oldu: " + err.Error()
		}
		for _, s := range result.Sources {
			w.source(s.URL, s.Title, s.Read)
		}
		return result.Text
	}})
}

// noteStatus anahtarın artık çalışmadığını (veya yeniden çalıştığını) ayar ekranına yansıtır.
func (r *round) noteStatus(ctx context.Context, saved *store.ToolSetting, err error) {
	status, message := tools.StatusOK, ""
	if err != nil {
		var e *tools.Error
		if !errors.As(err, &e) {
			return // geçici sorun
		}
		status, message = e.Status, e.Message
	}
	if status == saved.Status {
		return
	}
	saved.Status = status
	err = r.q.SetToolStatus(ctx, store.SetToolStatusParams{UserID: saved.UserID, Tool: saved.Tool, Status: status, StatusMessage: message, SecretEnc: saved.SecretEnc})
	if err != nil {
		slog.Error("araç durumu kaydedilemedi", "tool", saved.Tool, "error", err)
	}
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
	if result = clip(result, resultLimit); strings.TrimSpace(result) == "" {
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
