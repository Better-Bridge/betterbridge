FROM alpine AS builder

COPY . /go/src/betterbridge
RUN apk add \
    go \
    git \
  && cd /go/src/betterbridge \
  && CGO_ENABLED=0 go build -tags goolm -mod vendor -ldflags "-X github.com/Better-Bridge/betterbridge/version.GitHash=$(git log --pretty=format:'%h' -n 1)" -o /bin/betterbridge

FROM alpine
RUN apk --no-cache add \
    ca-certificates \
    cairo \
    libjpeg-turbo \
    libwebp-dev \
    mailcap \
    py3-webencodings \
    python3 \
  && apk --no-cache add --virtual .compile \
    gcc \
    libffi-dev \
    libjpeg-turbo-dev \
    musl-dev \
    py3-pip \
    py3-wheel \
    python3-dev \
    zlib-dev \
  && pip3 install --no-cache-dir lottie[PNG] \
  && apk --no-cache del .compile

COPY --from=builder /bin/betterbridge /bin/betterbridge
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh \
  && mkdir /etc/betterbridge
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
