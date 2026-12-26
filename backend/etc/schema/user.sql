-- user 库 DDL（单库三表：user / ticket_user / favorite）
-- 注意 `user` 是 MySQL 关键字，DDL 与后续 SQL 中表名均需用反引号包裹
-- 主键为应用侧雪花 ID；时间统一 DATETIME；deleted 为软删除标记（0 未删除，1 已删除）
-- favorite 为复合主键关系表，取消收藏走物理删除，不设 deleted 列
-- 可重复执行（IF NOT EXISTS）

CREATE TABLE IF NOT EXISTS `user`
(
    user_id    BIGINT PRIMARY KEY COMMENT '用户 ID（雪花）',
    name       VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '用户昵称',
    rel_name   VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '真实姓名',
    mobile     VARCHAR(20)     NOT NULL COMMENT '手机号',
    gender     TINYINT         NOT NULL DEFAULT 0 COMMENT '1 男 2 女',
    password   VARCHAR(60)     NOT NULL COMMENT 'bcrypt 散列',
    id_number  VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '身份证号码',
    address    VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '收货地址',
    avatar_url VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '头像地址',
    created_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    UNIQUE KEY uk_mobile (mobile)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '用户表';

CREATE TABLE IF NOT EXISTS ticket_user
(
    id         BIGINT PRIMARY KEY COMMENT '购票人 ID（雪花）',
    user_id    BIGINT          NOT NULL COMMENT '所属用户 ID',
    rel_name   VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '真实姓名',
    id_type    TINYINT         NOT NULL COMMENT '1 身份证 2 港澳台居民居住证 3 港澳居民来往内地通行证 4 台湾居民来往内地通行证 5 护照 6 外国人永久居住证',
    id_number  VARCHAR(64)     NOT NULL COMMENT '证件号码',
    created_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_user_id (user_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '购票人表';

CREATE TABLE IF NOT EXISTS favorite
(
    user_id    BIGINT   NOT NULL COMMENT '用户 ID（雪花）',
    program_id BIGINT   NOT NULL COMMENT '节目 ID（雪花）',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    PRIMARY KEY (user_id, program_id),
    KEY idx_favorite_user_time (user_id, created_at)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '用户收藏关系';

INSERT INTO `user`
    (`user_id`, `name`, `rel_name`, `mobile`, `gender`, `password`)
VALUES (2135976146674651136, '安娜斯塔夏', '', '13800006688', '女',
        '$2a$10$XFX3UqKlH37oyRnn6P5M9e5JVyWwCmoVrydo6d9h84DTXu9s6drO.');
