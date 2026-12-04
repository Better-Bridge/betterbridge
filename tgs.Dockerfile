FROM alpine AS builder

COPY . /go/src/betterbridge
RUN apk add \
    go \
    git \
  && cd /go/src/betterbridge \
  && CGO_ENABLED=0 go build -tags goolm -ldflags "-X github.com/Better-Bridge/betterbridge/version.GitHash=$(git log --pretty=format:'%h' -n 1)" -o /bin/betterbridge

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
  && python3 -m venv /opt/lottie \
  && /opt/lottie/bin/pip install --no-cache-dir lottie cairosvg "pillow<12" \
  && apk --no-cache del .compile

# Alpine's Python refuses system-wide pip installs, so lottie lives in a venv.
ENV PATH="/opt/lottie/bin:$PATH"

COPY --from=builder /bin/betterbridge /bin/betterbridge
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh \
  && mkdir /etc/betterbridge
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
