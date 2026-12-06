# Strategy needs the docker CLI to launch the python sandbox, so it cannot use distroless.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/strategy

FROM alpine:3.22
RUN apk add --no-cache docker-cli ca-certificates
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
