FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY configs/ configs/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -o /unmatched-deck-analyzer ./cmd/umatch

FROM alpine:3.23
RUN apk add --no-cache ca-certificates \
    && adduser -D -H app \
    && mkdir -p /app/logs /app/out \
    && chown app:app /app/logs /app/out
WORKDIR /app
COPY --from=build /unmatched-deck-analyzer /usr/local/bin/unmatched-deck-analyzer
COPY migrations/ migrations/
COPY configs/ configs/
COPY data/official/ data/official/
USER app
EXPOSE 8080
ENTRYPOINT ["unmatched-deck-analyzer"]
CMD ["serve", "--addr", ":8080"]
