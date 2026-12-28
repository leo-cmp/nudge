TAILWIND=v4.3.5
DAISY=v5.8.3

.bin/tailwindcss:
	mkdir -p .bin
	curl -sSfL -o .bin/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND)/tailwindcss-linux-x64
	chmod +x .bin/tailwindcss
	curl -sSfL -o .bin/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISY)/daisyui.mjs

css: .bin/tailwindcss
	.bin/tailwindcss -i web/input.css -o internal/painel/static/app.css --minify

test:
	go test ./...

run: css
	set -a; . ./.env; set +a; go run ./cmd/nudge
