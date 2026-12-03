package telegram

import (
	"encoding/json"
	"testing"
)

// Both kinds of gift come under "gift"; Kind tells them apart.
func TestOwnedGiftKind(t *testing.T) {
	var page OwnedGifts
	raw := `{"total_count":2,"gifts":[
		{"type":"regular","gift":{"id":"1","star_count":50},"send_date":1},
		{"type":"unique","gift":{"gift_id":"1","base_name":"Plush Pepe","name":"PlushPepe-812","number":812,
			"model":{"name":"Gold","rarity_per_mille":5}},"send_date":2}]}`
	if err := json.Unmarshal([]byte(raw), &page); err != nil || page.TotalCount != 2 || len(page.Gifts) != 2 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	if regular, _ := page.Gifts[0].Kind(); regular == nil || regular.StarCount != 50 {
		t.Errorf("regular = %+v", regular)
	}
	if _, unique := page.Gifts[1].Kind(); unique == nil || unique.BaseName != "Plush Pepe" || unique.Number != 812 || unique.Model.RarityPerMille != 5 {
		t.Errorf("unique = %+v", unique)
	}
}
