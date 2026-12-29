FROM debian:bookworm-slim AS css
ARG TAILWIND=v4.3.5
ARG DAISY=v5.8.3
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /src
RUN mkdir .bin \
 && curl -sSfL -o .bin/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND}/tailwindcss-linux-x64 \
 && chmod +x .bin/tailwindcss \
 && curl -sSfL -o .bin/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/${DAISY}/daisyui.mjs
COPY web web
COPY internal/painel/views internal/painel/views
RUN .bin/tailwindcss -i web/input.css -o app.css --minify

FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=css /src/app.css internal/painel/static/app.css
RUN CGO_ENABLED=0 go build -ldflags="-w -s" -o /nudge ./cmd/nudge

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /nudge /nudge
EXPOSE 8080
ENTRYPOINT ["/nudge"]
