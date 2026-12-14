FROM golang:1.23-alpine AS build
WORKDIR /src
# go.sum is optional here: `go mod tidy` below fills in any missing checksums.
COPY go.mod go.sum* ./
COPY *.go *.lua ./
RUN go mod tidy && CGO_ENABLED=0 go build -ldflags="-s -w" -o /gateway .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /gateway /gateway
EXPOSE 8080
ENTRYPOINT ["/gateway"]
