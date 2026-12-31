FROM golang:1.26-bookworm AS build

ARG VERSION=dev
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/go-stash-vr .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/go-stash-vr /go-stash-vr
USER 65532:65532
EXPOSE 5000
ENTRYPOINT ["/go-stash-vr"]
