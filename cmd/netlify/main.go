// Command netlify is the bot's one Netlify function, api: it serves the
// webhook and the Mini Apps' endpoints of serverless.Routes, as Vercel's
// functions and Render's bot web did. netlify.toml builds it.
package main

import (
	"github.com/aws/aws-lambda-go/lambda"

	"telegram-ai-bot/serverless"
)

func main() { lambda.Start(serverless.Lambda) }
