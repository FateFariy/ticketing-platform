# syntax=docker/dockerfile:1.6
# 构建上下文为 backend/：docker build -f Dockerfile --target program backend/
# 生成物 pkg/grpc/gen 已随契约提交，构建期只编译，不执行 go install @latest / buf generate

FROM golang:1.26 AS builder

ENV GOPROXY=https://goproxy.cn,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN mkdir -p bin \
    && CGO_ENABLED=0 GOOS=linux go build -o bin/user      ./services/user/cmd \
    && CGO_ENABLED=0 GOOS=linux go build -o bin/program   ./services/program/cmd \
    && CGO_ENABLED=0 GOOS=linux go build -o bin/order     ./services/order/cmd \
    && CGO_ENABLED=0 GOOS=linux go build -o bin/pay       ./services/pay/cmd \
    && CGO_ENABLED=0 GOOS=linux go build -o bin/assistant ./services/assistant/cmd

# distroless 内置 CA 证书并以非 root 运行；服务配置打进镜像，业务地址与密钥由环境变量覆盖
FROM swr.cn-north-4.myhuaweicloud.com/ddn-k8s/gcr.io/distroless/static:nonroot AS user
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /src/etc ./etc
COPY --from=builder /src/bin/user ./user
ENTRYPOINT ["/app/user", "-f", "etc/user.yaml"]

FROM swr.cn-north-4.myhuaweicloud.com/ddn-k8s/gcr.io/distroless/static:nonroot AS program
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /src/etc ./etc
COPY --from=builder /src/bin/program ./program
ENTRYPOINT ["/app/program", "-f", "etc/program.yaml"]

FROM swr.cn-north-4.myhuaweicloud.com/ddn-k8s/gcr.io/distroless/static:nonroot AS order
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /src/etc ./etc
COPY --from=builder /src/bin/order ./order
ENTRYPOINT ["/app/order", "-f", "etc/order.yaml"]

FROM swr.cn-north-4.myhuaweicloud.com/ddn-k8s/gcr.io/distroless/static:nonroot AS pay
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /src/etc ./etc
COPY --from=builder /src/bin/pay ./pay
ENTRYPOINT ["/app/pay", "-f", "etc/pay.yaml"]

FROM swr.cn-north-4.myhuaweicloud.com/ddn-k8s/gcr.io/distroless/static:nonroot AS assistant
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /src/etc ./etc
COPY --from=builder /src/bin/assistant ./assistant
ENTRYPOINT ["/app/assistant", "-f", "etc/assistant.yaml"]
