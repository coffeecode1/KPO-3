FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod .
COPY internal ./internal
COPY cmd/analyze ./cmd/analyze
RUN CGO_ENABLED=0 go build -o /service ./cmd/analyze

FROM alpine:3.23
COPY --from=build /service /service
ENTRYPOINT ["/service"]
