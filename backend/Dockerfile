FROM golang:1.23-alpine AS builder
WORKDIR /build
ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/gp-server ./cmd/server && \
    go build -trimpath -ldflags="-s -w" -o /out/gp-loadtest ./cmd/loadtest

FROM alpine:3.20
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /out/gp-server /app/gp-server
COPY --from=builder /out/gp-loadtest /app/gp-loadtest
EXPOSE 8080
ENTRYPOINT ["/app/gp-server"]
