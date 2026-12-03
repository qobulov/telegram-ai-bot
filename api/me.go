package handler

import (
	"net/http"

	"telegram-ai-bot/serverless"
)

// Me answers the profile page, the Mini App in public/me. Vercel serves it
// at /api/me; each request is authenticated by the init data Telegram
// signs with the bot's token.
func Me(w http.ResponseWriter, r *http.Request) {
	serverless.Me(w, r)
}
