// Package webpage agent'ların ve denetçinin web sayfalarını metin olarak okumasını sağlar.
package webpage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

type Page struct {
	Title string
	Text  string
}

type cached struct {
	page Page
	err  error
	at   time.Time
}

type Reader struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]cached
}

const cacheFor = 20 * time.Minute

// New bir okuyucu oluşturur. allowPrivate için bkz. NewClient.
func New(allowPrivate bool) *Reader {
	return &Reader{cache: map[string]cached{}, client: NewClient(allowPrivate)}
}

// NewClient kullanıcının yazmadığı (modelin veya uzak sunucunun verdiği) adreslere gitmek içindir;
// bu yüzden iç ağdaki servislere bağlanmaz. allowPrivate yalnızca yerel deneme ve testler içindir.
func NewClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !allowPrivate {
		// Kontrol DNS çözümünden sonra, bağlanılacak gerçek IP üzerinde yapılır.
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !public(ap.Addr()) {
				return errors.New("iç ağ adresi")
			}
			return nil
		}
	}
	return &http.Client{
		Timeout:   25 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second, MaxIdleConns: 20, IdleConnTimeout: 30 * time.Second},
	}
}

var reserved = func() (list []netip.Prefix) {
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32"} {
		list = append(list, netip.MustParsePrefix(s))
	}
	return
}()

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (r *Reader) Read(ctx context.Context, address string) (Page, error) {
	r.mu.Lock()
	c, ok := r.cache[address]
	r.mu.Unlock()
	if ok && time.Since(c.at) < cacheFor {
		return c.page, c.err
	}
	page, err := r.fetch(ctx, address)
	if ctx.Err() != nil {
		return page, ctx.Err()
	}
	r.mu.Lock()
	for key, old := range r.cache {
		if time.Since(old.at) >= cacheFor {
			delete(r.cache, key)
		}
	}
	r.cache[address] = cached{page, err, time.Now()}
	r.mu.Unlock()
	return page, err
}

func (r *Reader) fetch(ctx context.Context, address string) (Page, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Page{}, errors.New("geçersiz adres")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return Page{}, errors.New("geçersiz adres")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; PageReader/1.0)")
	req.Header.Set("Accept", "text/html,text/plain,application/xhtml+xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "tr,en;q=0.8")
	res, err := r.client.Do(req)
	if err != nil {
		return Page{}, errors.New("sayfaya bağlanılamadı")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("sayfa %d döndürdü", res.StatusCode)
	}
	contentType := res.Header.Get("Content-Type")
	kind, _, _ := mime.ParseMediaType(contentType)
	body, err := charset.NewReader(io.LimitReader(res.Body, 4<<20), contentType)
	if err != nil {
		return Page{}, errors.New("sayfa okunamadı")
	}
	switch kind {
	case "text/html", "application/xhtml+xml", "":
		return parse(body)
	case "text/plain", "text/markdown", "text/csv", "application/json":
		b, err := io.ReadAll(body)
		return Page{Title: address, Text: string(b)}, err
	}
	return Page{}, fmt.Errorf("desteklenmeyen içerik türü: %s", kind)
}

var skipped = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Svg: true, atom.Nav: true,
	atom.Footer: true, atom.Form: true, atom.Iframe: true, atom.Template: true, atom.Button: true}
var blocks = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Li: true, atom.Br: true, atom.Tr: true, atom.Section: true,
	atom.Article: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.Pre: true, atom.Blockquote: true, atom.Table: true, atom.Ul: true, atom.Ol: true, atom.Dd: true, atom.Dt: true}

func parse(r io.Reader) (Page, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return Page{}, errors.New("sayfa okunamadı")
	}
	var page Page
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.DataAtom == atom.Title && page.Title == "" && n.FirstChild != nil {
				page.Title = strings.Join(strings.Fields(n.FirstChild.Data), " ")
			}
			if skipped[n.DataAtom] || n.DataAtom == atom.Head && page.Title != "" {
				return
			}
		}
		if n.Type == html.TextNode && n.Parent.DataAtom != atom.Title {
			text.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			if blocks[n.DataAtom] {
				text.WriteByte('\n')
			} else if n.DataAtom == atom.Td || n.DataAtom == atom.Th {
				text.WriteString(" | ")
			}
		}
	}
	walk(doc)

	var lines []string
	for line := range strings.Lines(text.String()) {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	page.Text = strings.Join(lines, "\n")
	if len(page.Text) < 80 {
		return page, errors.New("sayfada okunabilir metin yok")
	}
	return page, nil
}

// Relevant metnin query ile en çok ortak kelime içeren parçalarını, sayfadaki sırasıyla döndürür.
func Relevant(text, query string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	words := map[string]bool{}
	for _, w := range tokens(query) {
		words[w] = true
	}
	const size = 1200
	type part struct{ index, score int }
	var parts []part
	for i := 0; i*size < len(runes); i++ {
		seen := map[string]bool{}
		for _, w := range tokens(string(runes[i*size : min(len(runes), (i+1)*size+200)])) {
			if words[w] {
				seen[w] = true
			}
		}
		parts = append(parts, part{i, len(seen)})
	}
	slices.SortStableFunc(parts, func(a, b part) int { return cmp.Compare(b.score, a.score) })
	parts = parts[:min(len(parts), max(1, limit/size))]
	slices.SortFunc(parts, func(a, b part) int { return cmp.Compare(a.index, b.index) })
	var out strings.Builder
	last := -1
	for _, p := range parts {
		if last >= 0 && p.index != last+1 {
			out.WriteString("\n[…]\n")
		}
		out.WriteString(string(runes[p.index*size : min(len(runes), (p.index+1)*size)]))
		last = p.index
	}
	return out.String()
}

func tokens(s string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }),
		func(w string) bool { return len([]rune(w)) < 3 && !strings.ContainsFunc(w, unicode.IsDigit) })
}
