FROM alpine:3.21

RUN apk add --no-cache git python3 nodejs npm go gcc musl-dev patch diffutils findutils grep \
    && adduser -D -H -u 65532 sandbox

USER sandbox
WORKDIR /workspace
