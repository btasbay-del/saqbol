// Command api is the single Lambda function behind API Gateway (HTTP API v2).
// A check is one Gemini call (~1–3 s), so the API answers synchronously.
// It also serves the Telegram webhook (POST /v1/telegram).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/akzhol/saqbol/internal/app"
	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/llm"
	"github.com/akzhol/saqbol/internal/ratelimit"
	"github.com/akzhol/saqbol/internal/store"
)

func main() {
	ctx := context.Background()
	env := app.LoadEnv()
	log := app.Logger()

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		panic(err)
	}
	ddb := dynamodb.NewFromConfig(cfg)

	det := &detector.Detector{AIWait: env.AIWait}
	// The Gemini key lives in SSM Parameter Store (SecureString). If it is
	// missing the service still works in rules-only mode.
	ssmClient := ssm.NewFromConfig(cfg)
	key, err := secret(ctx, ssmClient, env.GeminiKeyParam)
	if err != nil {
		log.Warn("gemini key unavailable, running rules-only", "err", err.Error())
	} else {
		g, err := llm.NewGemini(llm.GeminiConfig{
			APIKey: key, Model: env.GeminiModel,
			ThinkingLevel: env.ThinkingLevel, ThinkingBudget: env.ThinkingBudget,
			Limiter: ratelimit.NewDynamo(ddb, env.Table, env.Limits),
		})
		if err != nil {
			panic(err)
		}
		det.Model = g
	}

	h := &app.Handler{Det: det, Store: &store.Store{DB: ddb, Table: env.Table}, Model: env.GeminiModel, Stage: env.Stage, Log: log}
	if env.TelegramSecretParam != "" {
		if sec, err := secret(ctx, ssmClient, env.TelegramSecretParam); err != nil {
			log.Warn("telegram webhook disabled", "err", err.Error())
		} else {
			h.TelegramSecret = sec
		}
	}

	if sec, err := secret(ctx, ssmClient, env.PhonePepperParam); err != nil {
		log.Warn("phone check disabled", "err", err.Error())
	} else {
		h.PhonePepper = sec
	}

	lambda.Start(func(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
		if req.Headers == nil {
			req.Headers = map[string]string{}
		}
		req.Headers[app.ClientIPHeader] = clientIP(req)
		r := h.Route(ctx, req.RequestContext.HTTP.Method, req.RawPath, req.Body, req.Headers)
		b, _ := json.Marshal(r.Body)
		return events.APIGatewayV2HTTPResponse{
			StatusCode: r.Status, Body: string(b),
			Headers: map[string]string{
				"Content-Type":           "application/json; charset=utf-8",
				"Cache-Control":          "no-store",
				"X-Content-Type-Options": "nosniff",
			},
		}, nil
	})
}

func secret(ctx context.Context, c *ssm.Client, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("SSM parameter name not set")
	}
	out, err := c.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name), WithDecryption: aws.Bool(true)})
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(aws.ToString(out.Parameter.Value))
	if v == "" || strings.HasPrefix(v, "CHANGE_ME") {
		return "", fmt.Errorf("parameter %s is still the placeholder (run scripts/set-secrets.sh)", name)
	}
	return v, nil
}

// clientIP is the viewer's address. Behind CloudFront the caller of API
// Gateway is a CloudFront edge server, so the viewer's IP comes from the
// CloudFront-Viewer-Address header ("ip:port"), which CloudFront sets
// itself and the client cannot forge.
func clientIP(req events.APIGatewayV2HTTPRequest) string {
	if v := req.Headers["cloudfront-viewer-address"]; v != "" {
		if i := strings.LastIndex(v, ":"); i > 0 {
			return v[:i]
		}
		return v
	}
	return req.RequestContext.HTTP.SourceIP
}
