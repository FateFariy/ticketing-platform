# syntax=docker/dockerfile:1.6
# 构建上下文为仓库根：docker build -f frontend/Dockerfile .

FROM node:24-alpine AS builder

ENV TZ=Asia/Shanghai
# 阿里云 Alpine 镜像源（该基础镜像仓库地址不含 /alpine 前缀）
RUN sed -i 's#https://cdn.alpinelinux.org#https://mirrors.aliyun.com/alpine#g' /etc/apk/repositories \
    && apk add --no-cache tzdata
WORKDIR /src
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN corepack enable && corepack prepare pnpm@10.17.1 --activate && pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

FROM nginx:stable-alpine

ENV TZ=Asia/Shanghai
# alpine 默认不含 tzdata，仅设 TZ 会静默回退 UTC
RUN sed -i 's#https://dl-cdn.alpinelinux.org#https://mirrors.aliyun.com#g' /etc/apk/repositories \
    && apk add --no-cache tzdata \
    && cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime \
    && echo "Asia/Shanghai" > /etc/timezone
COPY --from=builder /src/dist /usr/share/nginx/html
COPY deploy/nginx/conf.d/default.conf /etc/nginx/conf.d/default.conf
