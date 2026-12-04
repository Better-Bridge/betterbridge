FROM golang:alpine AS builder

# allow to cache the go mod download
COPY go.mod go.sum ./
RUN go mod download

COPY . /go/src/betterbridge

RUN apk --no-cache add git gcc musl-dev
RUN cd /go/src/betterbridge && \
    CGO_ENABLED=1 go build -tags goolm -ldflags "-X github.com/Better-Bridge/betterbridge/version.GitHash=$(git log --pretty=format:'%h' -n 1)" -o /bin/betterbridge

FROM alpine
RUN apk --no-cache add ca-certificates mailcap
COPY --from=builder /bin/betterbridge /bin/betterbridge
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh \
  && mkdir /etc/betterbridge
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
