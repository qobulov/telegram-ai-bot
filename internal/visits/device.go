package visits

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"telegram-ai-bot/internal/storage"
)

// The headers the apps' pages send beside their requests: Telegram's
// platform and version (Telegram.WebApp.platform and .version) and the
// browser's time zone. Games opened through Telegram's game button have no
// WebApp, so theirs lack the first two.
const (
	headerPlatform = "X-TG-Platform"
	headerVersion  = "X-TG-Version"
	headerTimeZone = "X-Time-Zone"
)

var (
	// Telegram for Android names the phone in its WebView's agent:
	// "Telegram-Android/11.5.3 (Samsung SM-A546E; Android 14; SDK 34; AVERAGE)".
	telegramAndroid = regexp.MustCompile(`Telegram-Android/([\d.]+) \(([^;()]+); Android ([\d.]+)`)
	android         = regexp.MustCompile(`Android ([\d.]+)(?:; ([^;)]+?))?(?: Build/[^;)]*)?\)`)
	iosVersion      = regexp.MustCompile(`(?:iPhone )?OS (\d+(?:_\d+)*) like Mac OS X`)
	timeZone        = regexp.MustCompile(`^[A-Za-z]+(?:/[A-Za-z0-9_+\-]+){0,2}$`)
)

// device is what req tells of the device it came from; empty when nothing.
func device(req *http.Request) storage.UserDevice {
	d := storage.UserDevice{
		Platform:   clean(strings.ToLower(req.Header.Get(headerPlatform))),
		AppVersion: clean(req.Header.Get(headerVersion)),
	}
	if tz := strings.TrimSpace(req.Header.Get(headerTimeZone)); len(tz) <= 40 && timeZone.MatchString(tz) {
		d.TimeZone = tz
	}
	d.OS, d.Model = system(req.UserAgent())
	if m := telegramAndroid.FindStringSubmatch(req.UserAgent()); m != nil {
		if d.Platform == "" {
			d.Platform = "android"
		}
		if d.AppVersion == "" {
			d.AppVersion = m[1]
		}
		d.Model, d.OS = clean(m[2]), "Android "+m[3]
	}
	return d
}

// system is the operating system and, where the agent tells it, the model.
func system(agent string) (os, model string) {
	switch {
	case strings.Contains(agent, "iPad"):
		return ios(agent), "iPad"
	case strings.Contains(agent, "iPhone"):
		return ios(agent), "iPhone"
	case strings.Contains(agent, "Android"):
		m := android.FindStringSubmatch(agent)
		if m == nil {
			return "Android", ""
		}
		// Chrome's reduced agent hides the model behind "K".
		if model = clean(m[2]); model == "K" || model == "wv" {
			model = ""
		}
		return "Android " + m[1], model
	case strings.Contains(agent, "Windows"):
		return "Windows", ""
	case strings.Contains(agent, "Mac OS X"):
		return "macOS", ""
	case strings.Contains(agent, "Linux"):
		return "Linux", ""
	}
	return "", ""
}

func ios(agent string) string {
	if m := iosVersion.FindStringSubmatch(agent); m != nil {
		return "iOS " + strings.ReplaceAll(m[1], "_", ".")
	}
	return "iOS"
}

// clean keeps a short, printable value: what a page sends is not trusted.
func clean(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 40 || strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return ""
	}
	return s
}
