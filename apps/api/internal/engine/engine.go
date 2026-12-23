// Package engine münazaraları yürütür. Her adımın sonucu veritabanına yazılır; sunucu yeniden
// başlarsa süren münazaralar kaldıkları adımdan devam eder.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kolegyum/internal/llm"
	"kolegyum/internal/mcp"
	"kolegyum/internal/model"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
	"kolegyum/internal/tools"
	"kolegyum/internal/webpage"
)

type Engine struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	box   secret.Box
	pages *webpage.Reader
	kit   tools.Set
	mcp   *mcp.Manager
	hub   *Hub
	slots chan struct{} // aynı anda açık model çağrısı sayısını sınırlar

	mu      sync.Mutex
	running map[string]context.CancelFunc
	wake    chan struct{}
}

const (
	parallelCalls = 16
	pollEvery     = 3 * time.Second
	// leaderLock, dağıtım sırasında iki sunucu birlikte ayaktayken aynı münazarayı ikisinin de
	// yürütmesini önleyen Postgres kilididir.
	leaderLock = 7_301_946_112
)

func New(pool *pgxpool.Pool, box secret.Box, pages *webpage.Reader, kit tools.Set, servers *mcp.Manager, hub *Hub) *Engine {
	return &Engine{pool: pool, q: store.New(pool), box: box, pages: pages, kit: kit, mcp: servers, hub: hub,
		slots: make(chan struct{}, parallelCalls), running: map[string]context.CancelFunc{}, wake: make(chan struct{}, 1)}
}

// Wake yeni veya yeniden başlatılan bir münazaranın hemen ele alınmasını sağlar.
func (e *Engine) Wake() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// Cancel münazaranın süren çağrılarını keser. Durum önceden veritabanına yazılmış olmalıdır.
func (e *Engine) Cancel(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cancel := e.running[id]; cancel != nil {
		cancel()
	}
}

// Run ctx kapanana kadar süren münazaraları yürütür.
func (e *Engine) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := e.lead(ctx); err != nil && ctx.Err() == nil {
			slog.Error("motor duraksadı, yeniden denenecek", "error", err)
		}
		pause(ctx, pollEvery)
	}
}

// lead kilidi alır ve bağlantı yaşadığı sürece münazaraları yürütür.
func (e *Engine) lead(ctx context.Context) error {
	conn, err := pgx.ConnectConfig(ctx, e.pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", int64(leaderLock)).Scan(&locked); err != nil || !locked {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait() // kilit bırakılmadan önce tüm işler durmuş olmalı
	defer cancel()
	for {
		debates, err := e.q.ListRunningDebates(ctx)
		if err != nil {
			return err
		}
		active := map[string]bool{}
		for _, d := range debates {
			active[d.ID] = true
			e.start(ctx, &wg, d)
		}
		e.stopOthers(active)

		select {
		case <-ctx.Done():
			return nil
		case <-e.wake:
		case <-time.After(pollEvery):
		}
		if err := conn.Ping(ctx); err != nil {
			return fmt.Errorf("kilit bağlantısı koptu: %w", err)
		}
	}
}

func (e *Engine) start(ctx context.Context, wg *sync.WaitGroup, d store.Debate) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running[d.ID] != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	e.running[d.ID] = cancel
	wg.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("münazara beklenmedik biçimde durdu", "debate", d.ID, "panic", r)
				e.fail(d.ID, errors.New("beklenmeyen bir hata oluştu"))
			}
			cancel()
			e.mu.Lock()
			delete(e.running, d.ID)
			e.mu.Unlock()
		}()
		err := newDebate(e, d).run(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("münazara durdu", "debate", d.ID, "error", err)
			e.fail(d.ID, err)
		}
		e.closeUnfinished(d.ID)
	})
}

// closeUnfinished münazara artık sürmüyorsa yarım kalan işleri kapatır. Sunucu kapanıyorsa durum
// hâlâ "running" olduğu için dokunmaz; yeni sunucu bu işleri yeniden yapar.
func (e *Engine) closeUnfinished(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if state, err := e.q.GetDebateState(ctx, id); err == nil && (state.Status == "stopped" || state.Status == "error") {
		_ = e.q.AbortRuns(ctx, id)
		_ = e.q.AbortEvaluations(ctx, id)
	}
	e.hub.Notify(id)
}

// stopOthers başka bir sunucudan durdurulan veya silinen münazaraları keser.
func (e *Engine) stopOthers(active map[string]bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, cancel := range e.running {
		if !active[id] {
			cancel()
		}
	}
}

func (e *Engine) fail(id string, cause error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	message := cause.Error()
	if err := e.q.FailDebate(ctx, store.FailDebateParams{ID: id, Error: &message}); err != nil {
		slog.Error("hata kaydedilemedi", "debate", id, "error", err)
	}
	e.hub.Notify(id)
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// target bir model çağrısı için gereken her şeydir.
type target struct {
	endpoint llm.Endpoint
	info     store.GetModelRow
}

// Resolve modeli ve sağlayıcısını bulur, token'ı çözer.
func Resolve(ctx context.Context, q *store.Queries, box secret.Box, userID string, ref *model.ModelRef) (target, error) {
	if ref.Empty() {
		return target{}, errors.New("model seçilmemiş")
	}
	info, err := q.GetModel(ctx, store.GetModelParams{ProviderID: ref.ProviderID, ModelID: ref.ModelID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return target{}, fmt.Errorf("%s modeli veya sağlayıcısı artık yok", ref.ModelID)
	}
	if err != nil {
		return target{}, err
	}
	p, err := q.GetProvider(ctx, store.GetProviderParams{ID: ref.ProviderID, UserID: userID})
	if err != nil {
		return target{}, err
	}
	token, err := box.Open(p.TokenEnc)
	return target{llm.Endpoint{BaseURL: p.BaseURL, Token: token}, info}, err
}

func isTrue(b *bool) bool { return b != nil && *b }

// costOf çağrının ücretini döndürür; sağlayıcı bildirmediyse liste fiyatından hesaplar.
func costOf(u llm.Usage, m store.GetModelRow) (cost float64, known bool) {
	if u.Cost != nil {
		return *u.Cost, true
	}
	if m.PriceIn != nil && m.PriceOut != nil {
		return float64(u.In)**m.PriceIn + float64(u.Out)**m.PriceOut, true
	}
	return 0, false
}

// AskJSON modelden schema'ya uyan bir JSON ister ve out'a okur. Cevap geçersizse bir kez düzelttirir.
func (t target) AskJSON(ctx context.Context, system, user string, schema map[string]any, check func(text string) error) (llm.Usage, error) {
	req := llm.ChatRequest{Model: t.info.ModelID, Messages: []any{llm.System(system), llm.User(user)}}
	if isTrue(t.info.SupportsStructured) {
		req.ResponseFormat = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "cevap", "strict": true, "schema": schema}}
	}
	var total llm.Usage
	var last error
	for range 3 {
		res, err := llm.Chat(ctx, t.endpoint, req)
		total = addUsage(total, res.Usage)
		if err != nil {
			return total, err
		}
		if last = check(res.Content); last == nil {
			return total, nil
		}
		req.Messages = append(req.Messages[:2:2], map[string]string{"role": "assistant", "content": res.Content},
			llm.User("Cevabın kullanılamadı: "+last.Error()+"\nYalnızca istenen biçimde geçerli bir JSON nesnesi döndür."))
	}
	return total, fmt.Errorf("model geçerli bir cevap veremedi: %w", last)
}

func addUsage(a, b llm.Usage) llm.Usage {
	sum := llm.Usage{In: a.In + b.In, Out: a.Out + b.Out}
	switch {
	case a.Cost != nil && b.Cost != nil:
		c := *a.Cost + *b.Cost
		sum.Cost = &c
	case a.In+a.Out == 0:
		sum.Cost = b.Cost
	case b.In+b.Out == 0:
		sum.Cost = a.Cost
	}
	return sum
}
