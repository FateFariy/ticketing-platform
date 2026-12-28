# 聚票 · 演出票务在线选座购票系统

面向演出票务的在线选座购票系统，覆盖「检索 → 选座 → 锁座 → 下单 → 支付 → 取消/退款」全链路，在单场次、单票档热点并发下以 Redis 为库存唯一真实源，通过 Lua 原子脚本、outbox 与 RocketMQ 事件实现库存一致性与异步收敛；同时内置 **AI 演出发现助手**，只承担售前发现与决策辅助，不介入交易。

**在线演示**：<https://99eeb56145874ac095bab0dae3d96d67.hn.takin.cc/>

## 核心亮点

- **热点库存一致性**：库存收口在 `program` 服务，以 Redis 三态库存（`no_sold` / `lock` / `sold`）与 Lua 原子脚本完成校验、锁座、确认、释放与余量扣减，锁座失败无副作用，重复释放不误释已售座位。
- **最终一致与故障收敛**：订单受理与落库解耦，`outbox_message` 落库后由中继投递 RocketMQ；订单领域事件（`Cancelled` / `Paid` / `Refunded`）驱动 `program` 调整库存、`pay` 关闭/退款支付单，配合延迟取消与有界重试实现自动收敛。
- **AI 售前发现助手**：基于 eino 编排工具调用，支持自然语言找演出、硬约束过滤、多信号排序、约束降级与显性报告、SSE 执行轨迹下发与偏好记忆；下单、支付与查单始终由主站承接。

## 界面预览

| 首页 | 节目详情 |
| --- | --- |
| ![首页](docs/screenshots/home.png) | ![节目详情](docs/screenshots/program-detail.png) |
| 确认订单 | 订单详情 |
| ![确认订单](docs/screenshots/order-confirm.png) | ![订单详情](docs/screenshots/order-detail.png) |

![AI 助手](docs/screenshots/assistant.png)

## 技术栈

| 层次 | 组件与版本 |
| --- | --- |
| 后端 | Go `1.26.5`、go-zero `v1.11.0`（HTTP/gRPC）、GORM `v1.31.2` + MySQL Driver `v1.6.0`、go-redis `v9.24.1`、RocketMQ Go Client `v5.1.4`、gRPC `v1.86.0`、eino `v0.9.24`（`ark` / `openai` 模型组件）、JWT `v5.4.0`、shopspring/decimal `v1.6.0`、snowflake `v0.3.0` |
| 前端 | Vue `3.5.47`、TypeScript `~6.0.0`、Vite `8.4.2`、Element Plus `2.14.9`、Pinia `4.1.0`、vue-router `5.6.1`、Axios `1.22.0`、Sass `1.109.0`；Node `^22.18.0` 或 `>=24.12.0`、pnpm `10.17.1`（容器构建） |
| 基础设施 | MySQL `8.0`、Redis `7-alpine`、RocketMQ `5.1.4`（NameServer + Broker 开启 Proxy）、nginx `stable-alpine` |

## 系统架构

```mermaid
flowchart LR
    Browser["浏览器"] -->|"80 同源入口"| Nginx["nginx / 前端静态资源"]

    Nginx -->|"/api/v1/user/"| User["user :8082"]
    Nginx -->|"/api/v1/program/、/static/"| Program["program :8083"]
    Nginx -->|"/api/v1/order/"| Order["order :8084"]
    Nginx -->|"/api/v1/pay/"| Pay["pay :8085"]
    Nginx -->|"/api/v1/assistant/（含 SSE）"| Assistant["assistant :8086"]

    User -.->|"gRPC 收藏列表补齐节目摘要"| Program
    Program -.->|"gRPC 查询收藏态"| User
    Order -.->|"gRPC 锁座/释放/确认/余量/回查"| Program
    Order -.->|"gRPC 发起支付"| Pay
    Pay -.->|"gRPC 支付回调通知"| Order
    Assistant -.->|"gRPC 必连"| Program
    Assistant -.->|"gRPC 可选降级"| User
    Assistant -.->|"gRPC 只读可选降级"| Order

    User --> MySQL[("MySQL 8.0")]
    Program --> MySQL
    Order --> MySQL
    Assistant --> MySQL
    User --> Redis[("Redis 7")]
    Program --> Redis
    Order --> Redis
    Assistant --> Redis

    Order -->|"发布 order-events / order-delay-cancel"| MQ[("RocketMQ 5.1.4")]
    MQ -->|"order-events → program-seat"| Program
    MQ -->|"order-events → pay-order"| Pay
    MQ -->|"order-delay-cancel"| Order
```

业务 HTTP 接口统一挂载在 `/api/v1/<service>` 下，响应采用统一信封 `{code, msg, data}`；跨服务访问经各服务 `domain/adapter` 声明端口、由 `infrastructure/port/rpc` 实现，服务间不直连他域数据库或 Redis Key。

| 服务 | HTTP | gRPC | 健康检查 | 职责 |
| --- | --- | --- | --- | --- |
| `user` | `8082` | `9881` | `6001/healthz` | 注册/登录/刷新/登出、当前用户信息、实名购票人、收藏、JWT 签发与登录态存储 |
| `program` | `8083` | `9882` | `6002/healthz` | 演出检索与详情、节目类型、票档与余量、库存唯一真实源与 Lua 原子操作、开售前库存定时初始化、海报静态托管 |
| `order` | `8084` | `9883` | `6003/healthz` | 订单状态机、幂等与限购、outbox 消息中继、延迟取消消费与失败补偿 |
| `pay` | `8085` | `9884` | `6004/healthz` | 无状态 Mock 支付：发起支付、关闭支付单、退款 gRPC；渠道回调与订单事件消费 |
| `assistant` | `8086` | — | — | AI 演出发现助手：会话与 SSE 运行、工具链、约束降级、排序推荐与偏好记忆 |

## 下单与支付时序

```mermaid
sequenceDiagram
    autonumber
    participant U as 浏览器
    participant O as order
    participant P as program
    participant M as RocketMQ
    participant Pay as pay
    participant Ch as 支付渠道（mock）

    U->>O: POST /api/v1/order/create
    O->>O: 限购预留 + outbox 写 order-created
    O->>P: gRPC LockSeats
    P->>P: Lua 原子校验 / 选座 / no_sold→lock / 扣余量
    O-->>U: 受理结果 orderNo

    loop outbox 中继回查 GetLockResult
        O->>P: gRPC GetLockResult
    end
    alt 锁座成功
        O->>O: 事务落订单 + 座位明细 + 延迟取消消息
        O->>M: 投递 order-delay-cancel（DelayAt = PayTimeout）
    else 锁座失败或重试耗尽
        O->>P: gRPC ReleaseSeats 补偿并标记死信
    end

    Note over U,Ch: 支付
    U->>O: POST /api/v1/order/{orderNo}/pay
    O->>Pay: gRPC InitiatePay
    Pay-->>O: payUrl
    O-->>U: 返回 payUrl
    U->>Ch: 跳转渠道支付
    Ch->>Pay: POST /api/v1/pay/{channel}/notify
    Pay->>O: gRPC PayNotify
    O->>O: 条件更新 NO_PAY→PAYED + 写 Paid 事件
    O->>M: 发布 order-events（Paid）
    M->>P: 消费 → 座位 lock→sold

    Note over U,Ch: 取消 / 超时
    U->>O: POST /api/v1/order/{orderNo}/cancel（或延迟取消消息到期）
    O->>O: 条件更新 NO_PAY→CANCELLED + 写 Cancelled 事件
    O->>M: 发布 order-events（Cancelled）
    M->>P: 消费 → 释放座位 lock→no_sold、回补余量
    M->>Pay: 消费 → 已持久化渠道时关闭支付单
```

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `backend/` | 单 Go module（`github.com/swiftbit/ticketing-platform`） |
| `backend/services/<service>/` | 5 个微服务实现，按 `api/`、`cmd/`、`internal/`（`trigger` / `domain` / `infrastructure`）分层；库存 Lua 脚本位于 `backend/services/program/internal/infrastructure/port/storage/lua/` |
| `backend/pkg/` | 全仓共享内核：`common`、`config`、`infra`、`auth`、`logx`、`utils`、`grpc/gen` |
| `backend/proto/` | gRPC 契约源文件，生成物落 `backend/pkg/grpc/gen/`，生成配置见 `backend/buf.gen.yaml` |
| `backend/etc/` | 各服务运行时配置 `<service>.yaml` 与 DDL `backend/etc/schema/{user,program,order,assistant}.sql` |
| `backend/Dockerfile` | 后端多阶段构建，`--target` 可选 `user` / `program` / `order` / `pay` / `assistant` |
| `frontend/` | Vue 3 + TypeScript 前端工程：`src/api`、`src/views`、`src/components`、`src/stores`、`src/composables` 等，开发代理见 `frontend/vite.config.ts` |
| `deploy/` | `docker-compose.yml` 编排、`nginx/conf.d/default.conf` 同源反代与 `rocketmq/broker.conf` |
| `.env` | 本地基线环境变量清单 |
| `docs/screenshots/` | 本 README 引用的界面截图 |

## 快速开始

### Docker Compose 一键启动

在仓库根目录执行（MySQL、Redis、RocketMQ NameServer + Broker、5 个后端服务与 nginx/前端静态资源），启动前按需配置 `PROVIDER`、`MODEL`、`BASE_URL`、`API_KEY` 等模型环境变量：

```bash
API_KEY=your-model-api-key docker compose -f deploy/docker-compose.yml up -d --wait
```

首次启动时 MySQL 会自动导入 `backend/etc/schema/` 下 4 份 DDL；访问 `http://localhost`，前端静态资源与 `/api/v1/<service>/`、`/static/` 均由 nginx 80 端口同源反代（`/api/v1/assistant/runs` 为 SSE 长连接，已关闭代理缓冲）。登录弹窗预填演示账号 `13800006688` / `123456`（对应 `backend/etc/schema/user.sql` 中的种子用户）。

### 本地开发

先准备 MySQL 8、Redis 7 与 RocketMQ 5（NameServer `9876`、Broker Proxy `8081`），创建 `ticket` 库并导入 `backend/etc/schema/` 下 4 份 DDL，同时将 `.env` 中的变量注入进程环境；后端在 `backend/` 目录启动：

```bash
cd backend
go run ./services/user/cmd -f etc/user.yaml
go run ./services/program/cmd -f etc/program.yaml
go run ./services/order/cmd -f etc/order.yaml
go run ./services/pay/cmd -f etc/pay.yaml
go run ./services/assistant/cmd -f etc/assistant.yaml
```

前端在 `frontend/` 目录启动，`frontend/.env.development` 将 `/api/v1/<service>/` 与 `/static` 代理到本地 8082–8086：

```bash
cd frontend
pnpm install
pnpm dev
```

## 环境变量

后端 yaml 通过占位符读取进程环境变量，仓库根 `.env` 提供本地基线清单；Docker Compose 通过 `x-app-env` 向 5 个服务统一注入，生产密钥通过环境变量注入。

| 分组 | 变量 |
| --- | --- |
| MySQL | `MYSQL_ADDR`、`MYSQL_USERNAME`、`MYSQL_PASSWORD`、`MYSQL_DB` |
| Redis | `REDIS_ADDR`、`REDIS_PASSWORD` |
| RocketMQ | `ROCKETMQ_ENDPOINT`、`ROCKETMQ_ACCESS_KEY`、`ROCKETMQ_ACCESS_SECRET` |
| 服务间 gRPC | `GRPC_USER_ADDR`、`GRPC_PROGRAM_ADDR`、`GRPC_ORDER_ADDR`、`GRPC_PAY_ADDR` |
| 鉴权 | `AUTH_SECRET`、`REFRESH_SECRET`（`user` 签发，`order` / `assistant` 校验需与 `user` 一致） |
| AI 模型 | `PROVIDER`（`ark` \| `openai`）、`MODEL`、`BASE_URL`、`API_KEY`（`assistant` 本地开发需配置模型接入） |

## 关键设计摘要

### 库存一致性（`program`）

- Redis 是库存唯一真实源：按 `programId` 维护余量 Hash、票档价格 Hash、订单座位索引与失败标记，按票档维护可售池/锁定池/已售池三态计数；数据库不承载热点库存行锁，其他服务只能经库存 gRPC 端口访问。
- 状态迁移即 Hash 迁移：锁定 `no_sold → lock`、支付确认 `lock → sold`、取消释放 `lock → no_sold`、退款把已售座位迁回可售池，全部在 Lua 内原子完成；任一校验（票档存在、余量、座位、价格）失败即返回，不迁移、不扣减。
- 余量 Hash 作为第一道闸，售罄后不遍历座位直接拒绝；释放接口对已在 `no_sold` 的座位为 no-op，保证重复补偿不误释放已售座位。
- 开售前库存定时初始化：`program` 启动时同步执行首轮，此后按 `InventoryInit.Interval` 周期初始化 `AheadDays` 天内的场次库存。

### 下单与异步收敛（`order` + RocketMQ + `pay`）

- 订单状态只有 4 个：`NO_PAY`（待支付）、`PAYED`（已支付）、`CANCELLED`（已取消）、`REFUNDED`（已退款）；状态迁移由订单头 `Order.TransitTo` 收口，并以「订单号 + 前置状态」条件更新由数据库行锁裁定并发支付/取消。
- 创建链路：限购计数先以 Redis SET 预留 → 写入 outbox `order-created` → gRPC `LockSeats` 原子锁座 → 返回受理结果；后台 outbox 中继回查 `GetLockResult`，`locked` 时事务落主订单、座位明细与延迟取消消息，`failed` 静默终结，持续 `pending` 有界重试耗尽后补偿释放并置死信、回滚限购计数。
- 领域事件与状态更新同事务写入 outbox，中继投递 `order-events`：`program`（`program-seat`）按目标态幂等确认/释放/退款库存，`pay`（`pay-order`）消费取消与退款事件关闭支付单或发起退款；消息 key 为订单号，下游按订单号幂等。
- 延迟取消：默认 `PayTimeout` 15 分钟，中继按 `DueAt` 通过 `order-delay-cancel` 定时消息投递，消费端按订单号幂等取消，已支付/已取消直接视为终态成功；支付后任务不销毁 MQ 消息，以订单状态兜底。
- 支付为无状态 Mock：`order` 经 gRPC 发起支付并持久化渠道；渠道回调 `POST /api/v1/pay/{channel}/notify` 由 `pay` 验签解析后 gRPC 通知 `order`；支付与取消以条件更新互斥，已取消订单收到迟到回调时先退款再流转 `REFUNDED`（该订单座位此前已释放，退款迁移无副作用）。

### AI 助手链路（`assistant`）

- 定位为售前「演出发现与决策辅助」：不提供下单、支付、取消与查单能力，不持有交易真相；`MySQL`、`Redis`、对话模型与 `program` 必连，`Memory`、`user`、`order` 可降级，不依赖 `pay`。
- 基于 eino 运行有界工具循环（`Agent.MaxStep` 默认 12），工具集为 `search_programs`、`get_program_detail`、`remember_preference`、`forget_preference`（偏好记忆关闭时不注册记忆工具）；运行事件与消息段经 SSE 下发，前端按执行轨迹与节目卡渲染。
- 约束降级与显性报告：时间等约束无法解析时不阻塞检索，丢弃该约束按全集检索，并在工具结果 `droppedConstraints` 中显性回传、由终答说明；硬约束过滤（对话/记忆避雷标签、场次、售罄、预算）以代码强制判定，模型输出不直接作为可售承诺。
- 排序与推荐：结合相关性、收藏、观看历史、正向偏好等信号排序，并支持热门城市扩大与开售状态降权；偏好记忆只保存类型/场馆/艺人偏好与避雷，城市、时间窗、预算与张数不入库，读取、写入与遗忘均经槽位白名单、标签归一与冲突消解。

## 性能观测

在一台本地容器化压测环境观测下单写路径 `POST /api/v1/order/create`（宿主机 i7-13700K、16 核 24 线程、内存 63.7 GB；Docker VM 24 核 / 31.2 GB；MySQL 8 + Redis 7 + 服务同网络；压测后库存守恒校验通过）：

| 目标 RPS | P95 (ms) | 系统错误率 | 备注 |
| ---: | ---: | ---: | --- |
| 300 | 32.8 | 0.00% | 有效 |
| 1000 | 35.1 | 0.00% | 有效 |
| 2000 | 37.9 | 0.00% | 有效 |
| 3000 | 115.8 | 0.00% | 有效，客户端开始出现少量丢弃迭代 |
| 4000 | 426.8 | 0.03% | 有效 |
| 5000（脉冲） | 511.2 | 0.03% | 无效：客户端 VU 不足，丢弃迭代 21.93%，实际 RPS 3640.5 |

该结果仅用于同环境相对比较，不作为绝对性能基准；延迟与资源配置强相关，复测请在相同宿主机、容器与数据规模下进行。

## 验证与构建

后端在 `backend/` 目录执行：

```bash
go build ./...
go vet ./...
go test ./...
buf generate                                   # proto 变更后重新生成 pkg/grpc/gen
docker build -f Dockerfile --target program .  # 按 --target 构建单个服务镜像
```

前端在 `frontend/` 目录执行：

```bash
pnpm lint
pnpm type-check
pnpm test
pnpm build
```
