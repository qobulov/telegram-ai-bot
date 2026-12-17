package service

import (
	"strings"

	"telegram-ai-bot/internal/telegram"
)

// globeStart is the /start payload a group's /globus button sends to open
// the globe in a private chat, where Telegram lets a Mini App open.
const globeStart = "globus"

// globeCommand answers /globus, and "/start globus", with the button that
// opens the After Hours globe: itself in a private chat, in a group a link
// to the private chat, as a group's buttons cannot open a Mini App.
func (s *Service) globeCommand(in incoming) outcome {
	switch {
	case s.opts.GlobeURL == "":
		return say(textUnknown.to(in))
	case !in.group:
		button := telegram.Button{Text: textGlobeButton.to(in), WebApp: &telegram.WebAppInfo{URL: s.opts.GlobeURL}}
		return outcome{text: textGlobe.to(in), buttons: [][]telegram.Button{{button}}}
	case s.opts.Bot.Username != "":
		button := telegram.Button{Text: textGlobeButton.to(in), URL: "https://t.me/" + s.opts.Bot.Username + "?start=" + globeStart}
		return outcome{text: textGlobe.to(in), buttons: [][]telegram.Button{{button}}}
	}
	return say(textUnknown.to(in))
}

// isGlobe reports /globus, or the /start a group's globe button sends.
func isGlobe(in incoming) bool {
	switch commandName(in.text) {
	case "/globus":
		return true
	case "/start":
		return !in.group && strings.TrimSpace(strings.TrimPrefix(in.text, commandName(in.text))) == globeStart
	}
	return false
}

var (
	textGlobe = localText{
		uz: "🌍 «Men seni sevaman» 189 tilda, har biri o'z davlatida. Aylantiring, yaqinlashtiring.",
		ru: "🌍 «Я тебя люблю» на 189 языках, каждый на своей стране. Крутите и приближайте.",
		en: "🌍 \"I love you\" in 189 languages, each on its own country. Spin it and zoom in.",
	}
	textGlobeButton = localText{uz: "🌍 Globusni ochish", ru: "🌍 Открыть глобус", en: "🌍 Open the globe"}
)
