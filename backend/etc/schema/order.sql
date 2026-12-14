-- order 库 DDL（对应 docs/implementation.md §12.3 表结构与 §14.3 生产与消费记录）
-- 单库单表，表名由 GORM SingularTable 按行模型推断
-- 四表均带 deleted 软删除标记（0 未删除，1 已删除），主键为应用侧雪花 ID
-- 禁止 GORM AutoMigrate；表名统一用反引号包裹，避免关键字冲突

CREATE TABLE IF NOT EXISTS `order`
(
    id                         BIGINT          NOT NULL COMMENT '应用侧雪花主键',
    order_no                   BIGINT          NOT NULL COMMENT '雪花订单号',
    user_id                    BIGINT          NOT NULL COMMENT '下单用户 ID',
    program_id                 BIGINT          NOT NULL COMMENT '节目 ID',
    program_ticket_category_id BIGINT          NOT NULL COMMENT '票档 ID',
    ticket_count               INT             NOT NULL COMMENT '订单票数',
    order_price                DECIMAL(10, 2)  NOT NULL COMMENT '订单总价（元）',
    pay_channel                VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '最近一次选择或尝试支付的渠道',
    order_status               TINYINT         NOT NULL COMMENT '0 待支付 1 已支付 2 已取消 3 已退款',
    created_at                 DATETIME        NOT NULL COMMENT '创建时间',
    pay_deadline               DATETIME        NOT NULL COMMENT '支付截止时间，创建时间 + 支付超时',
    updated_at                 DATETIME        NOT NULL COMMENT '更新时间',
    deleted                    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    PRIMARY KEY (id),
    UNIQUE KEY uk_order_no (order_no),
    KEY idx_user_program (user_id, program_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '订单主表';

CREATE TABLE IF NOT EXISTS `order_ticket`
(
    id                 BIGINT          NOT NULL COMMENT '应用侧雪花主键',
    order_no           BIGINT          NOT NULL COMMENT '订单号',
    user_id            BIGINT          NOT NULL COMMENT '下单用户 ID',
    program_id         BIGINT          NOT NULL COMMENT '节目 ID',
    ticket_category_id BIGINT          NOT NULL COMMENT '票档 ID',
    seat_id            BIGINT          NOT NULL COMMENT '座位 ID',
    seat_row           INT             NOT NULL COMMENT '排号',
    seat_col           INT             NOT NULL COMMENT '列号',
    price              DECIMAL(10, 2)  NOT NULL COMMENT '座位单价（元）',
    order_status       TINYINT         NOT NULL COMMENT '订单状态快照',
    created_at         DATETIME        NOT NULL COMMENT '创建时间',
    updated_at         DATETIME        NOT NULL COMMENT '更新时间',
    deleted            BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    PRIMARY KEY (id),
    KEY idx_order_no (order_no)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '订单座位明细表';

CREATE TABLE IF NOT EXISTS `outbox_message`
(
    id            BIGINT          NOT NULL COMMENT '应用侧雪花主键',
    message_id    VARCHAR(64)     NOT NULL COMMENT '消息业务唯一 ID',
    message_type  TINYINT         NOT NULL COMMENT '消息类型枚举',
    payload       JSON            NOT NULL COMMENT 'JSON 原文, 结构由 message_type 决定',
    status        TINYINT         NOT NULL DEFAULT 0 COMMENT '0 待投递 1 已分发 2 已消费 3 失败',
    retry_count   TINYINT         NOT NULL DEFAULT 0 COMMENT '已重试次数',
    next_retry_at DATETIME        NULL COMMENT '下次重试时间',
    created_at    DATETIME        NOT NULL COMMENT '创建时间',
    updated_at    DATETIME        NOT NULL COMMENT '更新时间',
    deleted       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除, 1 已删除',
    PRIMARY KEY (id),
    UNIQUE KEY uk_message_id (message_id),
    KEY idx_status_retry (status, next_retry_at),
    KEY idx_message_type (message_type)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = 'outbox 消息表';

