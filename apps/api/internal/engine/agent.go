package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type job struct {
	team  int
	kind  string // plan | research | presentation
	index int
	agent model.Agent
	task  string
}

type output struct {
	report, summary string
	plan            *model.Plan
}

// worker çalışan bir agent'ın canlı durumunu veritabanına yazar.
type worker struct {
	r        *round
	id       string
	target   target
	task     string
	searches []string
	sources  []model.Source
}

func (w *worker) activity(ctx context.Context, text string) {
	_ = w.r.q.SetActivity(ctx, store.SetActivityParams{ID: w.id, Activity: text, Searches: orEmpty(w.searches), Sources: orEmpty(w.sources)})
	w.r.hub.Notify(w.r.d.ID)
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// source bir sayfayı kaynak listesine ekler; okunduysa işaretler.
func (w *worker) source(url, title string, read bool) {
	for i := range w.sources {
		if w.sources[i].URL == url {
			w.sources[i].Read = w.sources[i].Read || read
			if w.sources[i].Title == "" || w.sources[i].Title == url {
				w.sources[i].Title = title
			}
			return
		}
	}
	w.sources = append(w.sources, model.Source{URL: url, Title: title, Read: read})
}

func (r *round) create(ctx context.Context, j job) error {
	name := ""
	if !j.agent.Model.Empty() {
		name = j.agent.Model.ModelID
	}
	return r.q.CreateRun(ctx, store.CreateRunParams{DebateID: r.d.ID, Round: int32(r.n), TeamIdx: int32(j.team),
		Kind: j.kind, AgentIdx: int32(j.index), Role: j.agent.Name, Model: name, Task: j.task})
}

// ensure işi yalnızca daha önce tamamlanmadıysa yapar. Yeniden başlatılan sunucu bu sayede
// biten adımları tekrarlamaz.
func (r *round) ensure(ctx context.Context, j job, work func(context.Context, *worker) (output, error)) (store.AgentRun, error) {
	if err := r.create(ctx, j); err != nil {
		return store.AgentRun{}, err
	}
	get := func(ctx context.Context) (store.AgentRun, error) {
		return r.q.GetRun(ctx, store.GetRunParams{DebateID: r.d.ID, Round: int32(r.n), TeamIdx: int32(j.team), Kind: j.kind, AgentIdx: int32(j.index)})
	}
	run, err := get(ctx)
	if err != nil || run.Status == "done" {
		return run, err
	}
	if err := r.q.StartRun(ctx, store.StartRunParams{ID: run.ID, Activity: "Başlıyor"}); err != nil {
		return run, err
	}
	r.hub.Notify(r.d.ID)

	t, err := Resolve(ctx, r.q, r.box, r.d.UserID, j.agent.Model)
	var out output
	if err == nil {
		out, err = work(ctx, &worker{r: r, id: run.ID, target: t, task: run.Task})
	}
	if ctx.Err() != nil {
		return run, ctx.Err() // durduruldu veya sunucu kapanıyor; kayıt olduğu gibi kalır
	}
	if err != nil {
		_ = r.q.FailRun(ctx, store.FailRunParams{ID: run.ID, Error: err.Error()})
		r.hub.Notify(r.d.ID)
		run, getErr := get(ctx)
		return run, errors.Join(err, getErr)
	}
	if err := r.q.FinishRun(ctx, store.FinishRunParams{ID: run.ID, Summary: out.summary, Report: out.report, Plan: out.plan}); err != nil {
		return run, err
	}
	r.hub.Notify(r.d.ID)
	return get(ctx)
}

// ---- Model çağrıları

func (r *round) slot(ctx context.Context) (release func(), err error) {
	select {
	case r.slots <- struct{}{}:
		return func() { <-r.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *round) spend(ctx context.Context, u llm.Usage, t target) {
	if u.In+u.Out == 0 && u.Cost == nil {
		return
	}
	cost, known := costOf(u, t.info)
	_ = r.q.AddCost(context.WithoutCancel(ctx), store.AddCostParams{DebateID: r.d.ID, Round: int32(r.n), Cost: cost, Partial: !known})
}

func (r *round) chat(ctx context.Context, t target, req llm.ChatRequest) (llm.ChatResponse, error) {
	release, err := r.slot(ctx)
	if err != nil {
		return llm.ChatResponse{}, err
	}
	defer release()
	req.Model = t.info.ModelID
	res, err := llm.Chat(ctx, t.endpoint, req)
	r.spend(ctx, res.Usage, t)
	return res, err
}

func (r *round) ask(ctx context.Context, t target, system, user string) (string, error) {
	res, err := r.chat(ctx, t, llm.ChatRequest{Messages: []any{llm.System(system), llm.User(user)}})
	if err == nil && res.Content == "" {
		err = errors.New("model boş cevap döndürdü")
	}
	return res.Content, err
}

func (r *round) askJSON(ctx context.Context, t target, system, user string, schema map[string]any, check func(string) error) error {
	release, err := r.slot(ctx)
	if err != nil {
		return err
	}
	defer release()
	usage, err := t.AskJSON(ctx, system, user, schema, check)
	r.spend(ctx, usage, t)
	return err
}

func (r *round) askDecision(ctx context.Context, t target, state any, questions map[string]llm.Question) (map[string]llm.Answer, error) {
	release, err := r.slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	answers, usage, err := llm.Decide(ctx, t.endpoint, t.info.ModelID, state, questions)
	r.spend(ctx, usage, t)
	return answers, err
}

// ---- Araştırma

const (
	maxSearches = 6
	maxReads    = 8
	maxSteps    = 12
	pageLimit   = 12000
)

func function(name, description, param, paramDescription string) any {
	return map[string]any{"type": "function", "function": map[string]any{"name": name, "description": description,
		"parameters": obj(map[string]any{param: map[string]any{"type": "string", "description": paramDescription}})}}
}

func (r *round) research(ctx context.Context, w *worker, team int, a model.Agent, plan *model.Plan) (output, error) {
	var tools []any
	var names []string
	var search target // boşsa arama yapılamaz
	if w.target.info.SupportsTools == nil || *w.target.info.SupportsTools {
		for _, tool := range a.Tools {
			switch tool {
			case model.ToolSearch:
				var err error
				if search, err = Resolve(ctx, r.q, r.box, r.d.UserID, r.setup.SearchModel); err != nil {
					continue
				}
				tools = append(tools, function(model.ToolSearch, "Web'de arama yapar; başlık, adres ve alıntı döndürür.", "query", "Arama sorgusu"))
				names = append(names, fmt.Sprintf("web araması (en fazla %d)", maxSearches))
			case model.ToolRead:
				tools = append(tools, function(model.ToolRead, "Bir web sayfasının metnini getirir.", "url", "Sayfanın tam adresi"))
				names = append(names, fmt.Sprintf("web sayfası okuma (en fazla %d)", maxReads))
			}
		}
	}
	access := "Bu turda web erişimin yok. Yalnızca bildiklerine ve sana verilen bilgilere dayan; doğrulanmamış bilgiyi kesin gibi yazma ve kaynak uydurma."
	if len(tools) > 0 {
		access = "Kullanabileceğin araçlar: " + strings.Join(names, ", ") + ". Rapora koyacağın önemli iddiaların sayfasını açıp doğrula."
	}
	leader := r.setup.Teams[team].Leader.Name
	messages := []any{llm.System(r.system(team, a)),
		llm.User(r.briefing(team) + "\n" + fmt.Sprintf(researchTask, leader, plan.Briefing, w.task, access))}

	searches, reads := 0, 0
	for step := range maxSteps {
		req := llm.ChatRequest{Messages: messages, Tools: tools}
		if len(tools) > 0 && step == maxSteps-1 {
			req.ToolChoice = "none"
		}
		w.activity(ctx, map[bool]string{true: "Düşünüyor", false: "Bulguları değerlendiriyor"}[step == 0])
		res, err := r.chat(ctx, w.target, req)
		if err != nil {
			return output{}, err
		}
		if len(res.ToolCalls) == 0 {
			if res.Content == "" {
				return output{}, errors.New("model boş rapor döndürdü")
			}
			w.activity(ctx, "Rapor hazır")
			return output{report: res.Content, summary: summaryOf(res.Content)}, nil
		}
		messages = append(messages, echo(res.Raw))
		for _, call := range res.ToolCalls {
			var args struct{ Query, URL string }
			_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
			var result string
			switch {
			case call.Function.Name == model.ToolSearch && args.Query != "" && search.info.ModelID != "":
				if searches++; searches > maxSearches {
					result = "Arama hakkın doldu. Elindeki bilgilerle raporu yaz."
					break
				}
				w.searches = append(w.searches, args.Query)
				w.activity(ctx, "Web'de arıyor: "+args.Query)
				result = r.search(ctx, search, w, args.Query)
			case call.Function.Name == model.ToolRead && args.URL != "":
				if reads++; reads > maxReads {
					result = "Sayfa okuma hakkın doldu. Elindeki bilgilerle raporu yaz."
					break
				}
				w.activity(ctx, "Sayfa okuyor: "+args.URL)
				page, err := r.pages.Read(ctx, args.URL)
				if err != nil {
					result = "Sayfa okunamadı: " + err.Error()
					break
				}
				w.source(args.URL, page.Title, true)
				result = page.Title + "\n\n" + clip(page.Text, pageLimit)
			default:
				result = "Geçersiz araç çağrısı."
			}
			if ctx.Err() != nil {
				return output{}, ctx.Err()
			}
			messages = append(messages, llm.ToolResult(call.ID, result))
		}
	}
	return output{}, errors.New("model araştırmayı bitirip rapor yazmadı")
}

// echo sağlayıcının mesajını araç döngüsünde geri göndermek için hazırlar. Düşünme alanları
// korunur (bazı modeller ister), isteklerde kabul edilmeyen boş alanlar atılır.
func echo(raw json.RawMessage) any {
	var msg map[string]any
	if json.Unmarshal(raw, &msg) != nil {
		return raw
	}
	for key, v := range msg {
		if v == nil && key != "content" || key == "annotations" {
			delete(msg, key)
		}
	}
	return msg
}

func (r *round) search(ctx context.Context, t target, w *worker, query string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := r.chat(ctx, t, llm.ChatRequest{
		Messages: []any{llm.User("Web'de tam olarak şunu ara ve bulduğun sonuçları kaynaklarıyla kısaca listele: " + query)},
		Tools:    []any{map[string]any{"type": "openrouter:web_search", "parameters": map[string]any{"max_results": 6, "max_total_results": 8}}},
	})
	if err != nil {
		return "Arama başarısız oldu: " + err.Error()
	}
	var out strings.Builder
	for _, a := range res.Annotations {
		c := a.Citation
		if a.Type != "url_citation" || c.URL == "" || strings.Contains(out.String(), c.URL+"\n") {
			continue
		}
		w.source(c.URL, c.Title, false)
		fmt.Fprintf(&out, "## %s\n%s\n%s\n\n", c.Title, c.URL, clip(c.Content, 1500))
	}
	if out.Len() == 0 {
		return "Kaynaklı sonuç bulunamadı. Arama modelinin notu: " + clip(res.Content, 2000)
	}
	return out.String()
}
