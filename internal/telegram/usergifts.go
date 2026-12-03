package telegram

import "context"

// OwnedGifts is a page of the gifts a user shows on their profile.
type OwnedGifts struct {
	TotalCount int         `json:"total_count"`
	Gifts      []OwnedGift `json:"gifts"`
	NextOffset string      `json:"next_offset"`
}

// OwnedGift is one gift: "regular", with Gift, or "unique", with Unique.
type OwnedGift struct {
	Type string `json:"type"`
	// Gift is the gift itself: Telegram names it gift for both kinds, so
	// Kind tells them apart.
	Gift GiftFields `json:"gift"`
}

// GiftFields holds the fields of both kinds of gift, as Telegram sends
// them under one name.
type GiftFields struct {
	StarCount int             `json:"star_count"`
	BaseName  string          `json:"base_name"`
	Number    int             `json:"number"`
	Model     *UniqueGiftPart `json:"model"`
}

// RegularGift is a gift that was not upgraded.
type RegularGift struct {
	StarCount int
}

// UniqueGift is an upgraded gift: its name, number and model.
type UniqueGift struct {
	BaseName string
	Number   int
	Model    UniqueGiftPart
}

// UniqueGiftPart is a model of a unique gift, and how many of every
// thousand upgrades get it (0 for crafted ones).
type UniqueGiftPart struct {
	Name           string `json:"name"`
	RarityPerMille int    `json:"rarity_per_mille"`
}

// Kind splits a gift by its type.
func (g OwnedGift) Kind() (regular *RegularGift, unique *UniqueGift) {
	if g.Type == "unique" {
		u := &UniqueGift{BaseName: g.Gift.BaseName, Number: g.Gift.Number}
		if g.Gift.Model != nil {
			u.Model = *g.Gift.Model
		}
		return nil, u
	}
	return &RegularGift{StarCount: g.Gift.StarCount}, nil
}

type userGiftsParams struct {
	UserID int64  `json:"user_id"`
	Offset string `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// UserGifts reads a page of the gifts userID shows on their profile, from
// offset ("" for the first).
func (c *Client) UserGifts(ctx context.Context, userID int64, offset string) (OwnedGifts, error) {
	var gifts OwnedGifts
	if err := c.call(ctx, "getUserGifts", userGiftsParams{UserID: userID, Offset: offset, Limit: 100}, &gifts); err != nil {
		return OwnedGifts{}, err
	}
	return gifts, nil
}
