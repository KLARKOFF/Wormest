package store

import (
	"slices"
	"testing"
)

func TestMergeOverlappingChunksAndModes(t *testing.T) {
	r := SearchResult{counts: map[string]int{}}
	p := passage{sections: []int32{0, 7}, text: []rune("🌊 Реки Реки")}
	r.literal(p, "реки")
	r.forms(p, "🌊 ___WS___Реки___WE___ ___WS___Реки___WE___")
	r.literal(passage{sections: p.sections, text: []rune("Реки"), start: 7}, "реки")
	r.add(p, "semantic", 0, len(p.text))
	if len(r.Hits) != 3 || r.Hits[0].Offset != 2 || r.Hits[1].Page != 2 || r.Hits[1].Offset != 0 ||
		!slices.Equal(r.Hits[1].Modes, []string{"literal", "fulltext", "semantic"}) || r.Hits[2].Text != "🌊 Реки" {
		t.Fatalf("%+v", r.Hits)
	}
}
