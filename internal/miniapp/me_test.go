package miniapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

type fakePeople struct{}

func (fakePeople) UserDevice(_ context.Context, userID int64) (storage.UserDevice, bool, error) {
	return storage.UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}, userID == member, nil
}

// fakePeople lists two people; a page that goes on past the first has the
// second alone.
func (fakePeople) People(_ context.Context, q storage.PeopleQuery) ([]storage.Person, error) {
	people := []storage.Person{{UserID: member, Name: "Bek", Username: "bek", LastSeen: testNow, Linked: 1},
		{UserID: 71, LastSeen: testNow}}
	if q.After.UserID == member && q.After.LastSeen.Equal(testNow) {
		people = people[1:]
	}
	return people[:min(len(people), q.Limit)], nil
}

// fakePeople keeps the names Telegram tells of.
var keptNames = map[int64]storage.UserName{}

// fakePeople kept the name of user 72 alone, from an app they opened.
func (fakePeople) KeptUserName(_ context.Context, userID int64) (storage.UserName, bool, error) {
	return storage.UserName{FirstName: "Asadbek"}, userID == 72, nil
}

func (fakePeople) SeeUserName(_ context.Context, userID int64, n storage.UserName) error {
	keptNames[userID] = n
	return nil
}

func (fakePeople) PersonLinks(context.Context, int64) ([]storage.Person, error) {
	return []storage.Person{{UserID: 70, Name: "Bek (2)", Username: "bek2", LastSeen: testNow}}, nil
}

func (fakePeople) PersonIPs(context.Context, int64) ([]storage.IPVisit, error) {
	return []storage.IPVisit{{UserIP: storage.UserIP{IP: "213.230.64.1", City: "Tashkent", Country: "Uzbekistan", CountryCode: "UZ",
		Latitude: 41.26, Longitude: 69.21, ASN: 8193, ISP: "Uzbektelekom"}, FirstSeen: testNow, LastSeen: testNow}}, nil
}

func (fakePeople) PersonDevices(context.Context, int64) ([]storage.DeviceVisit, error) {
	return []storage.DeviceVisit{{UserDevice: storage.UserDevice{Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}, LastSeen: testNow}}, nil
}

// fakePeople keeps the birthday of user 42 alone, one they hid since.
func (fakePeople) SetBirthdate(context.Context, int64, storage.Birthdate) error { return nil }

func (fakePeople) Birthdate(_ context.Context, userID int64) (storage.Birthdate, bool, error) {
	return storage.Birthdate{Day: 9, Month: 5, Year: 1990}, userID == 42, nil
}

// fakePeople keeps the location the member shares, and has one of user 70.
var sharedLocations = map[int64]storage.UserLocation{}

func (fakePeople) SetUserLocation(_ context.Context, userID int64, l storage.UserLocation) error {
	sharedLocations[userID] = l
	return nil
}

func (fakePeople) UserLocation(_ context.Context, userID int64) (storage.UserLocation, bool, error) {
	if userID == 70 {
		return storage.UserLocation{Latitude: 39.6542, Longitude: 66.9597, Accuracy: 15, City: "Samarkand", Region: "Samarqand viloyati", CountryCode: "UZ", At: testNow}, true, nil
	}
	l, ok := sharedLocations[userID]
	return l, ok, nil
}

type profileTelegram struct{}

// GetChat shows the member's birthday alone: everyone else hides theirs.
func (profileTelegram) GetChat(_ context.Context, chatID int64) (telegram.Chat, error) {
	if chatID == 72 {
		return telegram.Chat{}, errors.New("Bad Request: chat not found")
	}
	chat := telegram.Chat{ID: chatID, FirstName: "Bek", LastName: "Karimov", Username: "bek", Bio: "salom"}
	if chatID == member {
		chat.Birthdate = &telegram.Birthdate{Day: 14, Month: 3}
		name, profile := 10, 12 // a two-colour green name on a two-colour cyan profile
		chat.AccentColorID, chat.ProfileAccentColorID = &name, &profile
		chat.EmojiStatusCustomEmojiID = "5368324170671202286"
	} else {
		chat.EmojiStatusCustomEmojiID, chat.EmojiStatusExpirationDate = "5368324170671202286", testNow.Unix()-1
	}
	return chat, nil
}

func postMe(t *testing.T, body meRequest) (int, string, map[string]any) {
	t.Helper()
	h, err := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Telegram: profileTelegram{},
		Owners: map[int64]bool{owner: true}, Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/me", strings.NewReader(string(raw))))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response %q: %v", rec.Body.String(), err)
	}
	return rec.Code, rec.Body.String(), got
}

// Anyone else is shown only their own profile and phone, whatever they ask
// for, and nothing in the answer names an address, a place or a network.
func TestMeShowsOthersOnlyThemselves(t *testing.T) {
	for _, req := range []meRequest{
		{InitData: openedBy(member, testNow, "")},
		{InitData: openedBy(member, testNow, ""), People: true},
		{InitData: openedBy(member, testNow, ""), User: "42"},
	} {
		status, body, got := postMe(t, req)
		if status != http.StatusOK || got["first_name"] != "Ali" || got["model"] != "Samsung SM-A546E" || got["model_name"] != "Galaxy A54 5G" || len(fmt.Sprint(got["account_date"])) != 10 || got["os"] != nil || got["owner"] != nil {
			t.Errorf("%+v: %d %s", req, status, body)
		}
		for _, word := range []string{"213.230", "Tashkent", "ip", "isp", "people", "map"} {
			if strings.Contains(body, `"`+word) || strings.Contains(body, word+`"`) {
				t.Errorf("%+v: the answer carries %q: %s", req, word, body)
			}
		}
	}
}

// An owner lists everyone and sees one person's every address, with its
// network and a map link, and every device.
func TestMeShowsOwnersEveryone(t *testing.T) {
	_, body, got := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true})
	people, _ := got["people"].([]any)
	if got["owner"] != true || len(people) != 2 || !strings.Contains(body, `"name":"Bek"`) || !strings.Contains(body, `"linked":1`) {
		t.Fatalf("list = %s", body)
	}
	// Someone the bot kept no name of is named by Telegram, and the name kept.
	if !strings.Contains(body, `"id":"71","name":"Bek Karimov"`) || keptNames[71].LastName != "Karimov" {
		t.Errorf("an unnamed person = %s, kept %+v", body, keptNames[71])
	}
	// The list stays light: a person's place and device are not in it.
	if strings.Contains(body, `"place"`) || strings.Contains(body, `"device"`) {
		t.Errorf("the list carries place or device: %s", body)
	}
	_, body, got = postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), User: "9"})
	for _, want := range []string{`"ip":"213.230.64.1"`, `"provider":"Uztelecom"`, `"isp":"Uzbektelekom"`, `"asn":8193`, `"map":"https://www.google.com/maps?q=41.26000,69.21000"`,
		`"model":"Samsung SM-A546E"`, `"name":"Galaxy A54 5G"`, `"bio":"salom"`, `"last_name":"Karimov"`,
		`"links":[`, `"id":"70"`, `"name":"Bek (2)"`} {
		if !strings.Contains(body, want) {
			t.Errorf("person lacks %s: %s", want, body)
		}
	}
	if status, _, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), User: "x"}); status != http.StatusBadRequest {
		t.Errorf("a bad user = %d", status)
	}
	// Without asking for people an owner sees their own profile, as anyone.
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, "")}); strings.Contains(body, "people") {
		t.Errorf("own profile = %s", body)
	}
}

type fakeAvatars struct{}

func (fakeAvatars) Avatar(_ context.Context, userID, _ int64) ([]byte, bool, error) {
	return []byte("\xff\xd8\xff\xe0photo-of-" + strconv.FormatInt(userID, 10)), true, nil
}

func postPhoto(t *testing.T, viewer int64, asked string) (int, string) {
	t.Helper()
	h, err := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Avatars: fakeAvatars{},
		Owners: map[int64]bool{owner: true}, Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(meRequest{InitData: openedBy(viewer, testNow, ""), Photo: asked})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/me", strings.NewReader(string(raw))))
	return rec.Code, rec.Body.String()
}

// Anyone gets their own photo; only an owner gets anyone else's, and anyone
// else asking is answered as if that person had none.
func TestMePhotos(t *testing.T) {
	self := strconv.FormatInt(member, 10)
	if status, body := postPhoto(t, member, self); status != http.StatusOK || !strings.HasSuffix(body, "photo-of-"+self) {
		t.Errorf("own photo = %d %q", status, body)
	}
	if status, body := postPhoto(t, member, "42"); status != http.StatusNoContent || body != "" {
		t.Errorf("someone else's photo = %d %q", status, body)
	}
	if status, body := postPhoto(t, owner, "42"); status != http.StatusOK || !strings.HasSuffix(body, "photo-of-42") {
		t.Errorf("owner's look = %d %q", status, body)
	}
	if status, _ := postPhoto(t, member, "x"); status != http.StatusNoContent {
		t.Errorf("a bad ID = %d", status)
	}
}

// An owner's own profile says they are one, so their page can offer the
// people page; nobody else's does.
func TestMeTellsOwnersTheyAre(t *testing.T) {
	if _, body, got := postMe(t, meRequest{InitData: openedBy(owner, testNow, "")}); got["owner"] != true {
		t.Errorf("owner's profile = %s", body)
	}
}

// A viewer sees their birthday only while Telegram shows it to the bot;
// the owners see a kept one even after it was hidden.
func TestMeBirthday(t *testing.T) {
	_, _, got := postMe(t, meRequest{InitData: openedBy(member, testNow, "")})
	if b, _ := got["birthday"].(map[string]any); b["day"] != 14.0 || b["month"] != 3.0 || b["year"] != nil {
		t.Errorf("member's birthday = %v", got["birthday"])
	}
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, "")}); strings.Contains(body, "birthday") {
		t.Errorf("a hidden birthday is shown: %s", body)
	}
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), User: "42"}); !strings.Contains(body, `"birthday":{"day":9,"month":5,"year":1990}`) {
		t.Errorf("the owners miss a kept birthday: %s", body)
	}
}

// A shared location is placed on the server and kept; the viewer is shown
// its town and region, the owners the point too, and a point off Earth is
// refused.
func TestMeLocation(t *testing.T) {
	status, _, got := postMe(t, meRequest{InitData: openedBy(member, testNow, ""), Location: &sharedPoint{Latitude: 41.3111, Longitude: 69.2797, Accuracy: 20}})
	p, _ := got["place"].(map[string]any)
	if status != http.StatusOK || p["city"] != "Tashkent" || p["region"] != "Toshkent shahri" || p["country_code"] != "UZ" {
		t.Errorf("status = %d, place = %v", status, got["place"])
	}
	if l := sharedLocations[member]; l.City != "Tashkent" || l.Latitude != 41.3111 || l.Accuracy != 20 {
		t.Errorf("kept = %+v", l)
	}
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(member, testNow, "")}); strings.Contains(body, "41.31") || strings.Contains(body, "latitude") {
		t.Errorf("the viewer is shown coordinates: %s", body)
	}
	if status, _, _ := postMe(t, meRequest{InitData: openedBy(member, testNow, ""), Location: &sharedPoint{Latitude: 95, Longitude: 10}}); status != http.StatusBadRequest {
		t.Errorf("a point off Earth: status %d", status)
	}
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), User: "70"}); !strings.Contains(body, `"city":"Samarkand"`) || !strings.Contains(body, `"map":"https://www.google.com/maps?q=39.65420,66.95970"`) {
		t.Errorf("the owners miss a shared location: %s", body)
	}
}

type fakeEmojis struct{}

func (fakeEmojis) CustomEmoji(_ context.Context, id string, _ int64) ([]byte, bool, error) {
	return []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), id == "5368324170671202286", nil
}

// The viewer's live emoji status comes with their profile,
// an expired status does not, and the status's picture is served.
func TestMeColorAndEmojiStatus(t *testing.T) {
	_, _, got := postMe(t, meRequest{InitData: openedBy(member, testNow, "")})
	if got["emoji_status"] != "5368324170671202286" || got["color"] != "#6ec9cb" || got["os"] != nil {
		t.Errorf("emoji status = %v, color = %v, os = %v", got["emoji_status"], got["color"], got["os"])
	}
	if _, body, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, "")}); strings.Contains(body, "emoji_status") {
		t.Errorf("an expired status is shown: %s", body)
	}
	h, _ := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Emojis: fakeEmojis{},
		Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for id, want := range map[string]int{"5368324170671202286": http.StatusOK, "1": http.StatusNoContent, "../x": http.StatusNoContent} {
		raw, _ := json.Marshal(meRequest{InitData: openedBy(member, testNow, ""), Emoji: id})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/me", strings.NewReader(string(raw))))
		if rec.Code != want {
			t.Errorf("emoji %q: status %d, want %d", id, rec.Code, want)
		}
	}
}

// The owners' list comes a page at a time: a page that is not full has no
// next cursor, the cursor of the last person goes on past them, and a cursor
// that is not one is refused.
func TestMePeoplePages(t *testing.T) {
	_, _, first := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true})
	if _, ok := first["next"]; ok {
		t.Errorf("a page that is not full has a next cursor: %v", first)
	}
	after := cursorOf(storage.Person{UserID: member, LastSeen: testNow})
	_, _, second := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true, After: after})
	if people, _ := second["people"].([]any); len(people) != 1 {
		t.Errorf("the page after the first person = %v", second)
	}
	if status, _, _ := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true, After: "x.1"}); status != http.StatusBadRequest {
		t.Errorf("a bad cursor got %d", status)
	}
	if p, ok := cursorPerson(after); !ok || p.UserID != member || !p.LastSeen.Equal(testNow) {
		t.Errorf("cursor read back = %+v, %v", p, ok)
	}
}

// The page's colour is the profile's, else the name's, else none.
func TestColorOf(t *testing.T) {
	green, gray, pink := 10, 15, 6
	for _, c := range []struct {
		name, profile *int
		want          string
	}{
		{&green, &gray, "#8e98a3"},
		{&green, nil, "#7bc862"},
		{&pink, nil, "#ee7aae"},
		{nil, nil, ""},
	} {
		if got := colorOf(telegram.Chat{AccentColorID: c.name, ProfileAccentColorID: c.profile}); got != c.want {
			t.Errorf("colorOf(%v, %v) = %q, want %q", c.name, c.profile, got, c.want)
		}
	}
}

// Someone Telegram tells nothing of, who never wrote to the bot, is shown by
// the name kept when they opened an app, marked as such.
func TestMePersonKeptName(t *testing.T) {
	_, _, got := postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true, User: "72"})
	p, _ := got["profile"].(map[string]any)
	if p["first_name"] != "Asadbek" || p["kept"] != true || p["bio"] != nil {
		t.Errorf("profile = %v", got["profile"])
	}
	_, _, got = postMe(t, meRequest{InitData: openedBy(owner, testNow, ""), People: true, User: "70"})
	if p, _ := got["profile"].(map[string]any); p["first_name"] != "Bek" || p["kept"] != nil {
		t.Errorf("a profile Telegram gave = %v", got["profile"])
	}
}

// A computer tells no model, so the page names its system instead of
// showing no device at all.
func TestMeNamesAComputerBySystem(t *testing.T) {
	h, err := NewMeHandler(MeOptions{BotToken: testToken, Store: fakePeople{}, Telegram: profileTelegram{},
		Owners: map[int64]bool{owner: true}, Now: func() time.Time { return testNow }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(meRequest{InitData: openedBy(owner, testNow, "")})
	req := httptest.NewRequest(http.MethodPost, "/api/me", strings.NewReader(string(raw)))
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got["model_name"] != "macOS" || got["model"] != nil {
		t.Errorf("answer %s: want model_name macOS and no model", rec.Body.String())
	}
}
