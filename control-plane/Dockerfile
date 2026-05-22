FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/control-plane ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/control-plane /control-plane
EXPOSE 8080 9000
USER nonroot
ENTRYPOINT ["/control-plane"]
