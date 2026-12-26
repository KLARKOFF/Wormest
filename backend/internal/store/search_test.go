package store

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"wormest/internal/db"
	"wormest/internal/embedding"
)

// Использовать отдельную тестовую базу: в ней применяются миграции.
func TestSearchModes(t *testing.T) {
	url := os.Getenv("WORMEST_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("WORMEST_TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	s := New(pool)
	var user, other string
	for _, id := range []*string{&user, &other} {
		err = pool.QueryRow(ctx, `INSERT INTO users(email,display_name,password_hash)
			VALUES(gen_random_uuid()::text,'test','test') RETURNING id`).Scan(id)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, *id)
	}
	v := make([]float32, 1024)
	v[0] = 1
	vec, _ := json.Marshal(v)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{v}})
	}))
	defer model.Close()
	s.EnableSemantic(model.URL)
	for _, owner := range []string{user, other} {
		var id string
		err = pool.QueryRow(ctx, `INSERT INTO documents(owner_id,title,kind,file_path,file_size,sha256,status,section_starts)
			VALUES($1,'Книга','pdf','test',1,'a','ready',ARRAY[0,$2::integer]) RETURNING id`, owner, embedding.ChunkStep).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO chunks(document_id,position,content,embedding)
			VALUES($1,0,'Река у берега реки',NULL),($1,1,'Водный поток',$2::text::vector)`, id, string(vec))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.CreateNote(ctx, owner, NoteInput{Title: "Запись", Body: "О реке", Tags: []string{"daily"}}); err != nil {
			t.Fatal(err)
		}
	}
	for mask := 1; mask <= 7; mask++ {
		m := SearchModes{mask&1 != 0, mask&2 != 0, mask&4 != 0}
		got, err := s.Search(ctx, user, "река", "", "", m)
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if m.Fulltext {
			want++
		}
		if len(got.Items) != want || got.SemanticUnavailable || got.Indexing != m.Semantic {
			t.Fatalf("%d: %+v", mask, got)
		}
		for _, item := range got.Items {
			if item.Kind == "note" {
				continue
			}
			var modes []string
			for _, hit := range item.Hits {
				modes = append(modes, hit.Modes...)
				if slices.Contains(hit.Modes, "semantic") && hit.Page != 2 {
					t.Fatalf("wrong page %+v", hit)
				}
			}
			actual := SearchModes{slices.Contains(modes, "literal"), slices.Contains(modes, "fulltext"), slices.Contains(modes, "semantic")}
			if actual != m {
				t.Fatalf("%d: %+v", mask, item)
			}
		}
	}
	s.embed = nil
	got, err := s.Search(ctx, user, "река", "notes", "daily", SearchModes{Fulltext: true, Semantic: true})
	if err != nil || !got.SemanticUnavailable || len(got.Items) != 1 || got.Items[0].Hits[0].Text != "реке" {
		t.Fatalf("fallback: %+v, %v", got, err)
	}
}
