package hewntest

import (
	"encoding/json"
	"testing"
)

// LinkMovement previews linking movement id to a library entry (nil
// unlinks), commits it, and checks that the commit echoes the record,
// effects and warnings the preview showed and that list_movements now shows
// the link. It returns link_movement's result.
func (u *User) LinkMovement(tb testing.TB, id string, libraryID *string) Result {
	tb.Helper()
	args := map[string]any{"movement_id": id, "library_id": libraryID}
	pre := u.Preview(tb, "link_movement", args)
	if pre.IsError {
		tb.Fatalf("hewntest: preview link_movement: %s", pre.Text)
	}
	res := u.Call(tb, "link_movement", args)
	if res.IsError {
		tb.Fatalf("hewntest: link_movement: %s", res.Text)
	}
	var preview, committed struct {
		Mode     string          `json:"mode"`
		Record   json.RawMessage `json:"record"`
		Effects  []string        `json:"effects"`
		Warnings []string        `json:"warnings"`
	}
	var record struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(pre.Structured, &preview); err != nil || preview.Mode != "preview" {
		tb.Fatalf("hewntest: preview output %s: %v", pre.Structured, err)
	}
	if err := json.Unmarshal(res.Structured, &committed); err != nil || committed.Mode != "committed" {
		tb.Fatalf("hewntest: link_movement output %s: %v", res.Structured, err)
	}
	if string(preview.Record) != string(committed.Record) || mustJSON(tb, preview.Effects) != mustJSON(tb, committed.Effects) ||
		mustJSON(tb, preview.Warnings) != mustJSON(tb, committed.Warnings) {
		tb.Fatalf("hewntest: link_movement echoed %s %q %q, but the preview showed %s %q %q",
			committed.Record, committed.Effects, committed.Warnings, preview.Record, preview.Effects, preview.Warnings)
	}
	if err := json.Unmarshal(committed.Record, &record); err != nil {
		tb.Fatalf("hewntest: link_movement record %s: %v", committed.Record, err)
	}
	var list struct {
		Movements []struct {
			ID      string `json:"id"`
			Library *struct {
				ID string `json:"id"`
			} `json:"library"`
		} `json:"movements"`
	}
	// By its name: a list without a query holds only the first movements.
	u.Decode(tb, "list_movements", map[string]any{"query": record.Name, "limit": 100}, &list)
	for _, m := range list.Movements {
		if m.ID != id {
			continue
		}
		if (m.Library == nil) != (libraryID == nil) || m.Library != nil && m.Library.ID != *libraryID {
			tb.Fatalf("hewntest: after link_movement, list_movements shows %s linked to %+v, want %v", id, m.Library, libraryID)
		}
		return res
	}
	tb.Fatalf("hewntest: after link_movement, list_movements does not show %s", id)
	return res
}
