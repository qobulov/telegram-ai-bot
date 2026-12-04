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
	// ID is a regular gift's; GiftID is, of a unique gift, the ID of the
	// regular gift it was upgraded from.
	ID     string `json:"id"`
	GiftID string `json:"gift_id"`
	// StarCount is what a regular gift costs, UpgradeStarCount what making
	// it unique costs (0 when Telegram does not say).
	StarCount        int             `json:"star_count"`
	UpgradeStarCount int             `json:"upgrade_star_count"`
	BaseName         string          `json:"base_name"`
	Number           int             `json:"number"`
	Model            *UniqueGiftPart `json:"model"`
}

// RegularGift is a gift that was not upgraded.
type RegularGift struct {
	ID                          string
	StarCount, UpgradeStarCount int
}

// UniqueGift is an upgraded gift: its name, number and model.
type UniqueGift struct {
	// GiftID is the regular gift it was upgraded from.
	GiftID   string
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
		u := &UniqueGift{GiftID: g.Gift.GiftID, BaseName: g.Gift.BaseName, Number: g.Gift.Number}
		if g.Gift.Model != nil {
			u.Model = *g.Gift.Model
		}
		return nil, u
	}
	return &RegularGift{ID: g.Gift.ID, StarCount: g.Gift.StarCount, UpgradeStarCount: g.Gift.UpgradeStarCount}, nil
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
