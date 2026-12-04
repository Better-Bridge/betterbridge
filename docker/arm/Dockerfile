FROM alpine:edge as certs
RUN apk --update add ca-certificates
ARG VERSION
ADD https://github.com/Better-Bridge/betterbridge/releases/download/v${VERSION}/betterbridge-${VERSION}-linux-arm64 /bin/betterbridge
RUN chmod +x /bin/betterbridge

FROM scratch
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=certs /bin/betterbridge /bin/betterbridge
ENTRYPOINT ["/bin/betterbridge"]
