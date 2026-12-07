FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /rinha ./cmd/rinha

FROM scratch
COPY --from=build /rinha /rinha
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/rinha", "-data", "/data"]
