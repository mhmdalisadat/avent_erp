FROM registry.aventco.ir/go:v1 AS builder

WORKDIR /src

ENV GOPROXY=https://package-mirror.liara.ir/repository/go/,direct

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/erp ./cmd/api

FROM registry.aventco.ir/go:v1

WORKDIR /app
COPY --from=builder /out/erp .

USER appuser

EXPOSE 3369

ENTRYPOINT ["/app/erp"]
