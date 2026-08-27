FROM golang:1.22

WORKDIR /app

# 预下载依赖
COPY go.mod go.sum* ./
RUN go mod download

# 复制源代码
COPY . .

# 预先编译
RUN go build ./...

# 暴露端口
EXPOSE 8080

# 启动服务
CMD ["go", "run", "./cmd/server"]
