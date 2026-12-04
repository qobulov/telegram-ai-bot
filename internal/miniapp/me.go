package miniapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"telegram-ai-bot/internal/devicename"
	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/places"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tgage"
	"telegram-ai-bot/internal/visits"
)

// peoplePage is how many people one page of the owners' list holds; the
// page asks for the next one as it is scrolled to its end.
const peoplePage = 50

// RatingsStore reads what everyone's profiles showed, for the ratings.
type RatingsStore interface {
	ShowcaseEveryone(ctx context.Context, limit int) ([]storage.ShowcaseMember, error)
}

// PeopleStore reads what the profile page shows.
type PeopleStore interface {
	UserDevice(ctx context.Context, userID int64) (storage.UserDevice, bool, error)
	People(ctx context.Context, q storage.PeopleQuery) ([]storage.Person, error)
	PersonLinks(ctx context.Context, userID int64) ([]storage.Person, error)
	PersonIPs(ctx context.Context, userID int64) ([]storage.IPVisit, error)
	PersonDevices(ctx context.Context, userID int64) ([]storage.DeviceVisit, error)
	SetBirthdate(ctx context.Context, userID int64, b storage.Birthdate) error
	Birthdate(ctx context.Context, userID int64) (storage.Birthdate, bool, error)
	SetUserLocation(ctx context.Context, userID int64, l storage.UserLocation) error
	UserLocation(ctx context.Context, userID int64) (storage.UserLocation, bool, error)
	SeeUserName(ctx context.Context, userID int64, n storage.UserName) error
	KeptUserName(ctx context.Context, userID int64) (storage.UserName, bool, error)
}

// MeOptions configures the handler of two Mini Apps: public/me shows
// anyone their own Telegram profile and phone, and public/people shows the
// owners everyone who opened the bot's apps, with every address, place,
// network and device the bot kept of them. Nothing a user is shown, nor
// the page they open, tells them that any of it is kept.
type MeOptions struct {
	BotToken string
	Store    PeopleStore
	// Telegram reads a person's profile for the owners; nil reads none.
	Telegram Telegram
	// Avatars downloads profile photos: one's own for anyone, anyone's for
	// the owners; nil shows none.
	Avatars Avatars
	// Emojis downloads custom emoji, for emoji statuses; nil shows none.
	Emojis CustomEmojis
	// Ratings keeps what everyone's profiles showed, for the page's
	// ratings; nil shows none.
	Ratings RatingsStore
	Owners  map[int64]bool
	Visits  *visits.Recorder
	Now     func() time.Time
	Logger  *slog.Logger
}

// Avatars downloads a user's profile photo, small; ok is false when they
// have none or hide it from the bot.
type Avatars interface {
	Avatar(ctx context.Context, userID, maxBytes int64) (data []byte, ok bool, err error)
}

// CustomEmojis downloads a custom emoji's picture; ok is false when there
// is no such emoji.
type CustomEmojis interface {
	CustomEmoji(ctx context.Context, id string, maxBytes int64) (data []byte, ok bool, err error)
}

// avatarBytes is the largest profile photo passed on.
const avatarBytes = 512 << 10

// photo is a profile photo, sent as an image rather than JSON; empty when
// there is none to show.
type photo []byte

type meHandler struct {
	opts MeOptions
}

// NewMeHandler returns the handler of the profile page's requests.
func NewMeHandler(opts MeOptions) (http.Handler, error) {
	if opts.BotToken == "" || opts.Store == nil {
		return nil, errors.New("miniapp: a bot token and a store are required")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &meHandler{opts: opts}, nil
}

// meRequest is what a page sends: its init data and, from the owners'
// page, that it lists people (what to look for) or whom to show.
type meRequest struct {
	InitData string `json:"init_data"`
	People   bool   `json:"people"`
	User     string `json:"user"`
	Query    string `json:"query"`
	// After is the cursor of the page before, as the answer's next gave it.
	After string `json:"after"`
	// Photo asks for the profile photo of this user ID.
	Photo string `json:"photo"`
	// Emoji asks for the picture of this custom emoji.
	Emoji string `json:"emoji"`
	// Location is where the viewer's phone says they are, sent when they
	// chose to share it and Telegram let them.
	Location *sharedPoint `json:"location"`
	// Ratings asks for the ratings of everyone the bot knows.
	Ratings bool `json:"ratings"`
}

// sharedPoint is a point a phone gave, with how sure it is in metres.
type sharedPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy"`
}

// valid reports a point on Earth with a sane accuracy.
func (p sharedPoint) valid() bool {
	return p.Latitude >= -90 && p.Latitude <= 90 && p.Longitude >= -180 && p.Longitude <= 180 &&
		p.Accuracy >= 0 && p.Accuracy < 1e7 && !(p.Latitude == 0 && p.Longitude == 0)
}

// place is the town, region and country of a shared location.
type place struct {
	City        string `json:"city,omitempty"`
	Region      string `json:"region,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
}

// locationRow is a shared location as the owners see it.
type locationRow struct {
	place
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy,omitempty"`
	Map       string  `json:"map"`
	At        string  `json:"at"`
}

// self is what anyone is shown of themselves: their Telegram profile and
// their phone.
type self struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	Language  string `json:"language,omitempty"`
	IsPremium bool   `json:"is_premium"`
	PhotoURL  string `json:"photo_url,omitempty"`
	Model     string `json:"model,omitempty"`
	// ModelName is the phone's recognisable name (e.g. "Galaxy A54 5G") when
	// known; the page shows it in place of the model code.
	ModelName string `json:"model_name,omitempty"`
	// AccountDate is the approximate day the account was registered
	// (YYYY-MM-DD), guessed from the user ID; empty when it cannot be guessed.
	// The page marks it as an estimate — Telegram gives no real registration date.
	AccountDate string `json:"account_date,omitempty"`
	// Birthday is the viewer's birthday when Telegram shows it to the bot
	// now; absent when they set none or hide it.
	Birthday *birthday `json:"birthday,omitempty"`
	// Place is the town and region of the location the viewer shared, when
	// they did.
	Place *place `json:"place,omitempty"`
	// Color is the viewer's colour in Telegram, their profile's or else
	// their name's, which the page mixes with the app's theme colour.
	Color string `json:"color,omitempty"`
	// EmojiStatus is the custom emoji beside the viewer's name, which the
	// page asks for as an image.
	EmojiStatus string `json:"emoji_status,omitempty"`
	// Owner, for one of the bot's owners alone, lets their page offer the
	// people page.
	Owner bool `json:"owner,omitempty"`
}

// personRow is one account as the list (and the linked-accounts list) shows
// it: name and when last seen, kept light. A user's place, devices and
// addresses are not here; they come only when one user is opened by ID.
type personRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
	LastSeen string `json:"last_seen"`
	// Linked is how many other accounts look like the same person.
	Linked int `json:"linked,omitempty"`
}

type ipRow struct {
	IP          string  `json:"ip"`
	City        string  `json:"city,omitempty"`
	Region      string  `json:"region,omitempty"`
	Country     string  `json:"country,omitempty"`
	CountryCode string  `json:"country_code,omitempty"`
	Continent   string  `json:"continent,omitempty"`
	Latitude    float64 `json:"latitude,omitempty"`
	Longitude   float64 `json:"longitude,omitempty"`
	Map         string  `json:"map,omitempty"`
	ASN         int64   `json:"asn,omitempty"`
	Provider    string  `json:"provider,omitempty"`
	ISP         string  `json:"isp,omitempty"`
	FirstSeen   string  `json:"first_seen"`
	LastSeen    string  `json:"last_seen"`
}

type deviceRow struct {
	Platform string `json:"platform,omitempty"`
	Model    string `json:"model,omitempty"`
	// Name is the phone's recognisable name; the owner sees it beside the
	// model code.
	Name      string `json:"name,omitempty"`
	OS        string `json:"os,omitempty"`
	FirstSeen string `json:"first_seen"`
	LastSeen  string `json:"last_seen"`
}

type profile struct {
	FirstName string    `json:"first_name,omitempty"`
	LastName  string    `json:"last_name,omitempty"`
	Username  string    `json:"username,omitempty"`
	Bio       string    `json:"bio,omitempty"`
	Birthday  *birthday `json:"birthday,omitempty"`
	// Kept marks a profile Telegram did not give, of the name the bot kept
	// when the person opened an app: no bio or birthday comes with it.
	Kept bool `json:"kept,omitempty"`
}

// birthday is a birthday as the pages show it; Year is 0 when not given.
type birthday struct {
	Day   int `json:"day"`
	Month int `json:"month"`
	Year  int `json:"year,omitempty"`
}

func birthdayOf(b storage.Birthdate) *birthday {
	if !b.Known() {
		return nil
	}
	return &birthday{Day: b.Day, Month: b.Month, Year: b.Year}
}

// birthdateOf is the birthday chat tells, unknown when it tells none.
func birthdateOf(chat telegram.Chat) storage.Birthdate {
	if chat.Birthdate == nil {
		return storage.Birthdate{}
	}
	return storage.Birthdate{Day: chat.Birthdate.Day, Month: chat.Birthdate.Month, Year: chat.Birthdate.Year}
}

type ownerView struct {
	Self   self        `json:"self"`
	Owner  bool        `json:"owner"`
	People []personRow `json:"people"`
	// Next is the cursor of the following page; empty on the last one.
	Next string `json:"next,omitempty"`
}

type personView struct {
	Owner   bool    `json:"owner"`
	ID      string  `json:"id"`
	Profile profile `json:"profile"`
	// Location is where the user shared they are; absent when they never did.
	Location *locationRow `json:"location,omitempty"`
	Links    []personRow  `json:"links"`
	IPs      []ipRow      `json:"ips"`
	Devices  []deviceRow  `json:"devices"`
}

func (h *meHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	result, fail := h.serve(r)
	if fail != (failure{}) {
		writeJSON(w, fail.status, map[string]string{"error": fail.code})
		return
	}
	if image, ok := result.(photo); ok {
		if len(image) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(image))
		_, _ = w.Write(image)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *meHandler) serve(r *http.Request) (any, failure) {
	if r.Method != http.MethodPost {
		return nil, errMethod
	}
	var req meRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(&req); err != nil {
		return nil, errBadRequest
	}
	opened, err := Validate(req.InitData, h.opts.BotToken, h.opts.Now(), initDataAge)
	switch {
	case errors.Is(err, ErrStale):
		return nil, errStale
	case err != nil:
		return nil, errForged
	}
	owner := h.opts.Owners[opened.User.ID]
	if req.Photo != "" {
		return h.photo(r.Context(), opened.User.ID, owner, req.Photo), failure{}
	}
	if req.Emoji != "" {
		return h.emoji(r.Context(), req.Emoji), failure{}
	}
	h.opts.Visits.See(r.Context(), opened.User.ID, r)
	h.opts.Visits.SeeName(r.Context(), opened.User.ID, opened.User.Name())
	if req.Ratings {
		return h.ratings(r.Context(), opened.User.ID)
	}
	if req.Location != nil {
		if !req.Location.valid() {
			return nil, errBadRequest
		}
		h.keepLocation(r.Context(), opened.User.ID, *req.Location)
	}
	me := h.self(r, opened.User)
	me.Owner = owner
	if !owner || (!req.People && req.User == "") {
		// Whoever asks for more than themselves gets only themselves, so
		// that no answer tells anyone there is more.
		return me, failure{}
	}
	if req.User != "" {
		userID, err := strconv.ParseInt(req.User, 10, 64)
		if err != nil || userID <= 0 {
			return nil, errBadRequest
		}
		return h.person(r.Context(), userID)
	}
	after, ok := cursorPerson(req.After)
	if !ok {
		return nil, errBadRequest
	}
	return h.people(r.Context(), me, storage.PeopleQuery{Text: req.Query, Limit: peoplePage, After: after})
}

// emoji is the picture of a custom emoji, such as an emoji status: public,
// as any sticker is; empty for an ID that is not one.
func (h *meHandler) emoji(ctx context.Context, id string) photo {
	if h.opts.Emojis == nil || len(id) > 24 || strings.Trim(id, "0123456789") != "" {
		return photo{}
	}
	data, ok, err := h.opts.Emojis.CustomEmoji(ctx, id, avatarBytes)
	if err != nil {
		h.opts.Logger.Warn("profile page could not download an emoji", "emoji", id, "error", err)
	}
	if !ok || err != nil {
		return photo{}
	}
	return photo(data)
}

// photo is the profile photo of the user asked for: the viewer's own, or
// for an owner anyone's; empty, as for someone without one, otherwise.
func (h *meHandler) photo(ctx context.Context, viewer int64, owner bool, asked string) photo {
	userID, err := strconv.ParseInt(asked, 10, 64)
	if err != nil || userID <= 0 || h.opts.Avatars == nil || (userID != viewer && !owner) {
		return photo{}
	}
	data, ok, err := h.opts.Avatars.Avatar(ctx, userID, avatarBytes)
	if err != nil {
		h.opts.Logger.Warn("profile page could not download a photo", "user_id", userID, "error", err)
	}
	if !ok || err != nil {
		return photo{}
	}
	return photo(data)
}

// self is the viewer's Telegram profile and the phone they are on: the one
// last recorded, or else the one this request came from.
func (h *meHandler) self(r *http.Request, user User) self {
	me := self{ID: user.ID, FirstName: user.FirstName, LastName: user.LastName, Username: user.Username,
		Language: user.Language, IsPremium: user.IsPremium, PhotoURL: user.PhotoURL}
	device, ok, err := h.opts.Store.UserDevice(r.Context(), user.ID)
	if err != nil {
		h.opts.Logger.Warn("profile page could not read a device", "user_id", user.ID, "error", err)
	}
	if !ok {
		device = visits.Device(r)
	}
	me.Model = device.Model
	me.ModelName = devicename.Name(device.Model)
	if me.Model == "" && me.ModelName == "" {
		// A computer tells no model, only its system: the page names that
		// instead of showing no device, as the owners found it did on a Mac.
		me.ModelName = device.OS
	}
	if at, ok := tgage.Estimate(user.ID); ok {
		me.AccountDate = at.Format("2006-01-02")
	}
	if chat, ok := h.chat(r.Context(), user.ID); ok {
		me.Birthday = birthdayOf(h.keepBirthdate(r.Context(), user.ID, chat))
		me.Color = colorOf(chat)
		me.EmojiStatus = emojiStatus(chat, h.opts.Now())
	}
	if l, ok, err := h.opts.Store.UserLocation(r.Context(), user.ID); err != nil {
		h.opts.Logger.Warn("profile page could not read a location", "user_id", user.ID, "error", err)
	} else if ok {
		me.Place = &place{City: l.City, Region: l.Region, CountryCode: l.CountryCode}
	}
	return me
}

// keepLocation keeps the point userID shared, with the town and region it
// is in, found on the server: no coordinates leave it.
func (h *meHandler) keepLocation(ctx context.Context, userID int64, p sharedPoint) {
	at, _ := places.Of(p.Latitude, p.Longitude)
	l := storage.UserLocation{Latitude: p.Latitude, Longitude: p.Longitude, Accuracy: p.Accuracy,
		City: at.City, Region: at.Region, CountryCode: at.CountryCode}
	if err := h.opts.Store.SetUserLocation(ctx, userID, l); err != nil {
		h.opts.Logger.Error("profile page could not keep a location", "user_id", userID, "error", err)
	}
}

// chat is userID's Telegram profile as the bot sees it now; ok is false
// when Telegram does not tell it.
func (h *meHandler) chat(ctx context.Context, userID int64) (telegram.Chat, bool) {
	if h.opts.Telegram == nil {
		return telegram.Chat{}, false
	}
	chat, err := h.opts.Telegram.GetChat(ctx, userID)
	return chat, err == nil
}

// nameColors are Telegram's colours red, orange, violet, green, cyan, blue,
// pink and gray; a colour of two or three shades is shown by its first.
var nameColors = [8]string{"#e17076", "#faa774", "#a695e7", "#7bc862", "#6ec9cb", "#65aadd", "#ee7aae", "#8e98a3"}

// colorOf is the colour chat shows its owner by: the profile's, when they
// chose one, or else the name's; "" with neither.
func colorOf(chat telegram.Chat) string {
	if id := chat.ProfileAccentColorID; id != nil && *id >= 0 && *id <= 15 {
		return nameColors[*id%8]
	}
	if id := chat.AccentColorID; id != nil && *id >= 0 && *id <= 20 {
		return nameColors[*id%7]
	}
	return ""
}

// emojiStatus is the custom emoji beside chat's name now; "" when there is
// none or it has run out.
func emojiStatus(chat telegram.Chat, now time.Time) string {
	if chat.EmojiStatusExpirationDate != 0 && now.Unix() >= chat.EmojiStatusExpirationDate {
		return ""
	}
	return chat.EmojiStatusCustomEmojiID
}

// keepBirthdate is the birthday chat tells, kept for the owners when it is
// there; unknown when Telegram shows none.
func (h *meHandler) keepBirthdate(ctx context.Context, userID int64, chat telegram.Chat) storage.Birthdate {
	b := birthdateOf(chat)
	if err := h.opts.Store.SetBirthdate(ctx, userID, b); err != nil {
		h.opts.Logger.Warn("profile page could not keep a birthday", "user_id", userID, "error", err)
	}
	return b
}

// people lists, for an owner, everyone who opened the bot's apps.
func (h *meHandler) people(ctx context.Context, me self, q storage.PeopleQuery) (any, failure) {
	people, err := h.opts.Store.People(ctx, q)
	if err != nil {
		h.opts.Logger.Error("profile page could not list people", "error", err)
		return nil, errUnavailable
	}
	view := ownerView{Self: me, Owner: true, People: []personRow{}}
	asked := 0
	for _, p := range people {
		if p.Name == "" && asked < namesAsked {
			asked++
			p = h.named(ctx, p)
		}
		view.People = append(view.People, personRowOf(p))
	}
	if len(people) == q.Limit {
		view.Next = cursorOf(people[len(people)-1])
	}
	return view, failure{}
}

// cursorOf marks where the list stopped: the last person's time, to the
// nanosecond, and ID.
func cursorOf(p storage.Person) string {
	return strconv.FormatInt(p.LastSeen.UnixNano(), 10) + "." + strconv.FormatInt(p.UserID, 10)
}

// cursorPerson reads a cursor back; "" is the start of the list, and ok is
// false for one that is not a cursor.
func cursorPerson(cursor string) (storage.Person, bool) {
	if cursor == "" {
		return storage.Person{}, true
	}
	nanos, id, found := strings.Cut(cursor, ".")
	seen, err1 := strconv.ParseInt(nanos, 10, 64)
	userID, err2 := strconv.ParseInt(id, 10, 64)
	if !found || err1 != nil || err2 != nil || userID <= 0 {
		return storage.Person{}, false
	}
	return storage.Person{UserID: userID, LastSeen: time.Unix(0, seen)}, true
}

// namesAsked bounds how many unnamed people one list asks Telegram about.
const namesAsked = 10

// named fills in the name of someone the bot kept none of, asking Telegram
// and keeping what it says; someone Telegram does not tell of stays unnamed.
func (h *meHandler) named(ctx context.Context, p storage.Person) storage.Person {
	if h.opts.Telegram == nil {
		return p
	}
	chat, err := h.opts.Telegram.GetChat(ctx, p.UserID)
	if err != nil {
		return p
	}
	h.keepName(ctx, p.UserID, chat)
	p.Name = strings.TrimSpace(chat.FirstName + " " + chat.LastName)
	if p.Username == "" {
		p.Username = chat.Username
	}
	return p
}

// keepName keeps the name Telegram gave of userID on their users row.
func (h *meHandler) keepName(ctx context.Context, userID int64, chat telegram.Chat) {
	n := storage.UserName{FirstName: chat.FirstName, LastName: chat.LastName, Username: chat.Username}
	if err := h.opts.Store.SeeUserName(ctx, userID, n); err != nil {
		h.opts.Logger.Warn("profile page could not keep a name", "user_id", userID, "error", err)
	}
}

// personRowOf is one person as a list row.
func personRowOf(p storage.Person) personRow {
	return personRow{
		ID: strconv.FormatInt(p.UserID, 10), Name: p.Name, Username: p.Username,
		LastSeen: stamp(p.LastSeen), Linked: p.Linked,
	}
}

// person is all that is kept of one user, for an owner.
func (h *meHandler) person(ctx context.Context, userID int64) (any, failure) {
	ips, err := h.opts.Store.PersonIPs(ctx, userID)
	if err != nil {
		h.opts.Logger.Error("profile page could not read addresses", "user_id", userID, "error", err)
		return nil, errUnavailable
	}
	devices, err := h.opts.Store.PersonDevices(ctx, userID)
	if err != nil {
		h.opts.Logger.Error("profile page could not read devices", "user_id", userID, "error", err)
		return nil, errUnavailable
	}
	links, err := h.opts.Store.PersonLinks(ctx, userID)
	if err != nil {
		h.opts.Logger.Error("profile page could not read linked accounts", "user_id", userID, "error", err)
		return nil, errUnavailable
	}
	view := personView{Owner: true, ID: strconv.FormatInt(userID, 10), Links: []personRow{}, IPs: []ipRow{}, Devices: []deviceRow{}}
	if l, ok, err := h.opts.Store.UserLocation(ctx, userID); err != nil {
		h.opts.Logger.Warn("profile page could not read a location", "user_id", userID, "error", err)
	} else if ok {
		view.Location = &locationRow{place: place{City: l.City, Region: l.Region, CountryCode: l.CountryCode},
			Latitude: l.Latitude, Longitude: l.Longitude, Accuracy: l.Accuracy, Map: mapLink(l.Latitude, l.Longitude), At: stamp(l.At)}
	}
	for _, p := range links {
		view.Links = append(view.Links, personRowOf(p))
	}
	if h.opts.Telegram != nil {
		// Telegram tells only of someone who wrote to the bot; a failure
		// leaves the profile empty.
		if chat, err := h.opts.Telegram.GetChat(ctx, userID); err == nil {
			view.Profile = profile{FirstName: chat.FirstName, LastName: chat.LastName, Username: chat.Username, Bio: chat.Bio}
			h.keepName(ctx, userID, chat)
			if b := birthdateOf(chat); b.Known() {
				view.Profile.Birthday = birthdayOf(b)
				if err := h.opts.Store.SetBirthdate(ctx, userID, b); err != nil {
					h.opts.Logger.Warn("profile page could not keep a birthday", "user_id", userID, "error", err)
				}
			}
		}
	}
	if view.Profile.FirstName == "" && view.Profile.Username == "" {
		if n, ok, err := h.opts.Store.KeptUserName(ctx, userID); err != nil {
			h.opts.Logger.Warn("profile page could not read a kept name", "user_id", userID, "error", err)
		} else if ok {
			view.Profile = profile{FirstName: n.FirstName, LastName: n.LastName, Username: n.Username, Kept: true}
		}
	}
	if view.Profile.Birthday == nil {
		// One hidden since, or Telegram unreachable: what was kept.
		if b, ok, err := h.opts.Store.Birthdate(ctx, userID); err == nil && ok {
			view.Profile.Birthday = birthdayOf(b)
		}
	}
	for _, v := range ips {
		row := ipRow{IP: v.IP, City: v.City, Region: v.Region, Country: v.Country, CountryCode: v.CountryCode,
			Continent: v.Continent, Latitude: v.Latitude, Longitude: v.Longitude, ASN: v.ASN, Provider: geoip.Provider(v.ASN), ISP: v.ISP,
			FirstSeen: stamp(v.FirstSeen), LastSeen: stamp(v.LastSeen)}
		if v.Latitude != 0 || v.Longitude != 0 {
			row.Map = mapLink(v.Latitude, v.Longitude)
		}
		view.IPs = append(view.IPs, row)
	}
	for _, v := range devices {
		view.Devices = append(view.Devices, deviceRow{Platform: v.Platform, Model: v.Model, Name: devicename.Name(v.Model), OS: v.OS,
			FirstSeen: stamp(v.FirstSeen), LastSeen: stamp(v.LastSeen)})
	}
	return view, failure{}
}

// mapLink opens the point on Google Maps.
func mapLink(lat, lon float64) string {
	return fmt.Sprintf("https://www.google.com/maps?q=%.5f,%.5f", lat, lon)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
