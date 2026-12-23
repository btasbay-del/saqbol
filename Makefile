# SaqBol — build, test, deploy.
ENV   ?= dev
BUILD := build

.PHONY: all test vet build run bot eval plan deploy destroy clean fmt

all: vet test build

fmt:
	gofmt -w ./cmd ./internal
	terraform -chdir=terraform fmt -recursive

vet:
	go vet ./...

test:
	go test -race -count=1 ./...

# Lambda runtime provided.al2023 on arm64 (Graviton); the binary must be named "bootstrap".
build: $(BUILD)/api.zip

$(BUILD)/api.zip: $(shell find cmd/api internal -name '*.go') go.mod go.sum
	@mkdir -p $(BUILD)/api
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -tags lambda.norpc -ldflags "-s -w" -o $(BUILD)/api/bootstrap ./cmd/api
	cd $(BUILD)/api && rm -f ../api.zip && zip -q -X ../api.zip bootstrap
	@ls -lh $(BUILD)/api.zip

# Local: UI + API on http://localhost:8080 (demo model unless GEMINI_API_KEY is set)
run:
	go run ./cmd/devserver

# Telegram bot on this computer (long polling; needs TELEGRAM_BOT_TOKEN)
bot:
	go run ./cmd/telegrambot

# Quality on data/testset.jsonl: rules only vs rules + AI
eval:
	go run ./cmd/eval

plan: build
	terraform -chdir=terraform init -backend-config=environments/$(ENV).backend.hcl
	terraform -chdir=terraform plan -var-file=environments/$(ENV).tfvars

deploy:
	./scripts/deploy.sh $(ENV)

destroy:
	terraform -chdir=terraform destroy -var-file=environments/$(ENV).tfvars

clean:
	rm -rf $(BUILD)
