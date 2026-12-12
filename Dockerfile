FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /neardate ./cmd/neardate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /neardate /neardate
EXPOSE 8080
ENTRYPOINT ["/neardate", "serve", "-addr", ":8080"]
