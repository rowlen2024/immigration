ARG GO_IMAGE=golang:1.27.5-alpine
FROM ${GO_IMAGE} AS builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# 固定使用内置 WebP 编码器，避免 purego 链接运行镜像中不存在的动态加载器。
RUN CGO_ENABLED=0 go build -tags nodynamic -ldflags="-s -w" -o server ./cmd/server

FROM crpi-aejpgd9d8unswtqu.cn-shenzhen.personal.cr.aliyuncs.com/immigration/alpine:3.21
RUN apk add --no-cache ca-certificates tzdata poppler-utils && pdftotext -v
WORKDIR /app
COPY --from=builder /build/server .
COPY database/migrations ./database/migrations
EXPOSE 8080
CMD ["./server"]
