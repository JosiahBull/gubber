FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder

WORKDIR /app

COPY . .

RUN go mod download

ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /gubber

FROM alpine:3.25 AS runner
# update and install dependencies
RUN apk update && \
    apk add --no-cache git rdiff-backup

COPY --from=builder /gubber /gubber

ENTRYPOINT [ "/gubber" ]
