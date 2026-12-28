-- assistant 库 DDL（会话 / 对话轮次 / AG-UI 运行态 / 偏好四表）
-- 主键为字符串业务 ID（conversation_id / turn_id / run_id / preference_id）；时间统一 DATETIME
-- conversation_turn 一行一轮次：question 为用户提问，answer 仅在成功收口后补写，按 created_at 排序
-- deleted 为软删除标记（0 未删除，1 已删除）
-- 表结构为唯一真相源，禁止 GORM AutoMigrate；可重复执行（IF NOT EXISTS）

CREATE TABLE IF NOT EXISTS `conversation`
(
    conversation_id VARCHAR(64) PRIMARY KEY COMMENT '会话 ID',
    user_id         BIGINT          NOT NULL COMMENT '所属用户 ID',
    claimed_by      VARCHAR(64) COMMENT '当前占用会话的实例标识',
    claimed_at      DATETIME COMMENT '占用时间',
    claim_expire_at DATETIME COMMENT '占用租约到期时间',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted         BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    UNIQUE KEY uk_conversation_user (user_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '会话表';

CREATE TABLE IF NOT EXISTS `conversation_turn`
(
    turn_id         VARCHAR(64) PRIMARY KEY COMMENT '轮次 ID',
    conversation_id VARCHAR(64)     NOT NULL COMMENT '所属会话 ID',
    user_id         BIGINT          NOT NULL COMMENT '所属用户 ID',
    question        MEDIUMTEXT COMMENT '用户提问',
    answer          MEDIUMTEXT COMMENT '助手回答，未成功收口时为空',
    program_cards   JSON            NOT NULL DEFAULT ('[]') COMMENT '当轮节目卡快照 JSON',
    card_markers    JSON            NOT NULL DEFAULT ('[]') COMMENT '卡片段插入位置 JSON',
    execution_trace JSON            NOT NULL DEFAULT ('[]') COMMENT '当轮执行轨迹 JSON',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，按轮次排序',
    updated_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted         BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_turn_conversation_created (conversation_id, created_at)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '对话轮次表';

CREATE TABLE IF NOT EXISTS `agent_run`
(
    run_id          VARCHAR(64) PRIMARY KEY COMMENT '运行 ID',
    conversation_id VARCHAR(64)     NOT NULL COMMENT '所属会话 ID',
    user_id         BIGINT          NOT NULL COMMENT '所属用户 ID',
    status          VARCHAR(16)     NOT NULL COMMENT '运行状态',
    final_text      MEDIUMTEXT COMMENT '最终回复文本',
    steps           INT             NOT NULL DEFAULT 0 COMMENT '已执行步数',
    finished_at     DATETIME COMMENT '结束时间',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted         BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_run_conversation (conversation_id),
    KEY idx_run_user (user_id),
    KEY idx_run_status (status)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = 'AG-UI 运行态表';

CREATE TABLE IF NOT EXISTS `user_preference`
(
    preference_id VARCHAR(64) PRIMARY KEY COMMENT '偏好 ID',
    user_id       BIGINT          NOT NULL COMMENT '所属用户 ID',
    `schema`      VARCHAR(32)     NOT NULL COMMENT '记忆槽位族：genre / venue / artist',
    slot          VARCHAR(32)     NOT NULL COMMENT '槽位键',
    `value`       VARCHAR(255)    NOT NULL COMMENT '槽位取值',
    polarity      VARCHAR(16)     NOT NULL COMMENT '极性：prefer / avoid',
    content       TEXT            NULL COMMENT '用户原话，空表示未记录',
    created_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    UNIQUE KEY uk_preference_user_slot_value (user_id, slot, value),
    KEY idx_preference_user_slot (user_id, slot)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '偏好表';
