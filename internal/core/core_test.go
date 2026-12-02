package core

import "testing"

func TestFilterAndEmbedText(t *testing.T) {
	c := Chunk{Title: "T", Text: "body"}
	if c.EmbedText() != "T\n\nbody" {
		t.Fatal(c.EmbedText())
	}
	c.Title = ""
	if c.EmbedText() != "body" {
		t.Fatal(c.EmbedText())
	}
	f := Filter{"a": "1"}
	if !f.Match(map[string]string{"a": "1", "b": "2"}) || f.Match(map[string]string{"a": "2"}) || f.Match(nil) {
		t.Fatal("filter mismatch")
	}
	if !(Filter(nil)).Match(nil) {
		t.Fatal("nil filter should match")
	}
}
