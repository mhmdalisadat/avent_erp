FROM golang:1.26.5-bookworm AS builder

WORKDIR /src

ENV GOPROXY=https://package-mirror.liara.ir/repository/go/,direct

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/erp ./cmd/api

FROM golang:1.26.5-bookworm

WORKDIR /app
COPY --from=builder /out/erp .

RUN groupadd --system appuser && useradd --system --gid appuser --home-dir /app --no-create-home appuser \
	&& chown appuser:appuser /app/erp
USER appuser

EXPOSE 3369

ENTRYPOINT ["/app/erp"]
