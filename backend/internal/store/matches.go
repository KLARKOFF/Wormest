package store

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type SearchModes struct {
	Literal, Fulltext, Semantic bool
}

type SearchHit struct {
	Modes   []string `json:"modes"`
	InTitle bool     `json:"inTitle,omitempty"`
	Page    int      `json:"page,omitempty"`
	Offset  int      `json:"offset"` // символы от начала страницы, главы или заметки
	Before  string   `json:"before,omitempty"`
	Text    string   `json:"text"`
	After   string   `json:"after,omitempty"`
}

type SearchResult struct {
	ID        string      `json:"id"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	Hits      []SearchHit `json:"hits"`
	Truncated bool        `json:"truncated,omitempty"`
	counts    map[string]int
}

type passage struct {
	title    bool
	start    int
	sections []int32
	text     []rune
}

// Ограничение отдельное для каждого режима: частое слово не вытесняет
// смысловое совпадение в другой части той же книги.
const maxPerMode = 50

func (r *SearchResult) add(p passage, mode string, from, to int) {
	for from < to {
		if r.counts[mode] >= maxPerMode {
			r.Truncated = true
			return
		}
		pos := p.start + from
		page := sort.Search(len(p.sections), func(i int) bool { return int(p.sections[i]) > pos })
		end, offset := to, pos
		if page > 0 {
			offset -= int(p.sections[page-1])
			if page < len(p.sections) {
				end = min(end, int(p.sections[page])-p.start)
			}
		}
		text := strings.TrimSpace(string(p.text[from:end]))
		if text != "" {
			hit := SearchHit{InTitle: p.title, Page: page, Offset: offset, Text: text,
				Before: string(p.text[max(0, from-65):from]), After: string(p.text[end:min(len(p.text), end+105)])}
			r.merge(hit, mode)
		}
		from = end
	}
}

func (r *SearchResult) merge(hit SearchHit, mode string) {
	for i := range r.Hits {
		h := &r.Hits[i]
		if h.InTitle == hit.InTitle && h.Page == hit.Page && h.Offset == hit.Offset && h.Text == hit.Text {
			if !slices.Contains(h.Modes, mode) {
				h.Modes = append(h.Modes, mode)
				r.counts[mode]++
			}
			return
		}
	}
	hit.Modes = []string{mode}
	r.Hits = append(r.Hits, hit)
	r.counts[mode]++
}

func (r *SearchResult) literal(p passage, query string) {
	rest, q := strings.ToLower(string(p.text)), strings.ToLower(query)
	pos, size := 0, utf8.RuneCountInString(q)
	for {
		i := strings.Index(rest, q)
		if i < 0 {
			return
		}
		pos += utf8.RuneCountInString(rest[:i])
		r.add(p, "literal", pos, pos+size)
		if r.counts["literal"] >= maxPerMode {
			r.Truncated = true
			return
		}
		rest = rest[i+len(q):]
		pos += size
	}
}

// Разметку ts_headline никогда не передаём браузеру. Берём диапазоны из
// HighlightAll и проверяем их по исходному тексту (в т.ч. для Markdown).
func (r *SearchResult) forms(p passage, marked string) {
	pos := 0
	for {
		before, tail, found := strings.Cut(marked, "___WS___")
		if !found {
			return
		}
		word, rest, ok := strings.Cut(tail, "___WE___")
		if !ok {
			return
		}
		pos += utf8.RuneCountInString(before)
		end := pos + utf8.RuneCountInString(word)
		if end <= len(p.text) && string(p.text[pos:end]) == word {
			r.add(p, "fulltext", pos, end)
		}
		if r.counts["fulltext"] >= maxPerMode {
			r.Truncated = true
			return
		}
		pos, marked = end, rest
	}
}
