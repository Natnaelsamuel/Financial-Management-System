FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server

FROM alpine:3.24
WORKDIR /app
RUN apk add --no-cache ca-certificates
COPY --from=build /out/server ./server
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/server"]
