-- program 库 DDL 与检索验收用种子数据（对应 docs/implementation.md §10.4）
-- 四表均带 deleted 软删除标记（0 未删除，1 已删除），主键为应用侧雪花 ID
-- 种子数据使用稳定小整数便于验收断言；建表与种子均可重复执行
-- 禁止 GORM AutoMigrate；表名统一用反引号包裹，避免关键字冲突

CREATE TABLE IF NOT EXISTS `program`
(
    id              BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '节目 ID',
    title           VARCHAR(255)    NOT NULL COMMENT '节目名称',
    description     TEXT            NOT NULL COMMENT '节目简介',
    city            VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '城市',
    venue           VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '场馆',
    genres          JSON            NOT NULL COMMENT '类型',
    artists         JSON            NOT NULL COMMENT '艺人',
    listed          TINYINT         NOT NULL DEFAULT 0 COMMENT '0 下架 1 上架',
    sale_start_time DATETIME        NOT NULL COMMENT '开售时间',
    limit_per_user  INT             NOT NULL DEFAULT 0 COMMENT '节目级限购，0 不限',
    image_url       VARCHAR(512)    NOT NULL DEFAULT '' COMMENT '节目海报图 URL',
    min_price       DECIMAL(10, 2)  NOT NULL DEFAULT 0.00 COMMENT '最低票价（元），未删除票档聚合',
    max_price       DECIMAL(10, 2)  NOT NULL DEFAULT 0.00 COMMENT '最高票价（元），未删除票档聚合',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted         BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_program_listed_sale (listed, sale_start_time),
    KEY idx_program_city (city),
    KEY idx_program_venue (venue)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '节目表';

CREATE TABLE IF NOT EXISTS `program_show`
(
    id         BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '场次 ID',
    program_id BIGINT UNSIGNED NOT NULL COMMENT '节目 ID',
    show_time  DATETIME        NOT NULL COMMENT '演出时间',
    created_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_program_show_program_time (program_id, show_time),
    KEY idx_program_show_time (show_time)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '场次表';

CREATE TABLE IF NOT EXISTS `ticket_category`
(
    id           BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '票档 ID',
    program_id   BIGINT UNSIGNED NOT NULL COMMENT '节目 ID',
    show_time_id BIGINT UNSIGNED NOT NULL COMMENT '所属场次 ID',
    name         VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '票档名',
    price        DECIMAL(10, 2)  NOT NULL DEFAULT 0.00 COMMENT '单价（元）',
    total        INT             NOT NULL DEFAULT 0 COMMENT '总票数',
    created_at   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted      BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_ticket_category_program_price (program_id, price),
    KEY idx_ticket_category_show_time (show_time_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '票档表';

CREATE TABLE IF NOT EXISTS `seat`
(
    id                 BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '座位 ID',
    program_id         BIGINT UNSIGNED NOT NULL COMMENT '节目 ID',
    ticket_category_id BIGINT UNSIGNED NOT NULL COMMENT '票档 ID',
    row_no             INT             NOT NULL COMMENT '排号',
    col_no             INT             NOT NULL COMMENT '列号',
    created_at         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted            BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_seat_program_category (program_id, ticket_category_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '座位静态属性表';

-- 种子：节目（保留 1001-1004 验收锚点，新增 1005-1010 业务场景）
INSERT INTO `program`
(id, title, description, city, venue, genres, artists, listed, sale_start_time, limit_per_user, image_url, deleted)
VALUES (1001, '春日音乐剧《回声》', '上海大剧院春季档，话剧与音乐剧融合演出，周深、阿云嘎联袂献唱。',
        '上海', '上海大剧院', '[
    "话剧",
    "音乐剧"
  ]', '[
    "周深",
    "阿云嘎"
  ]',
        1, '2026-03-01 10:00:00', 2, 'https://cdn.example.com/programs/1001.jpg', 0),
       (1002, '仲夏交响音乐会', '北京音乐厅夏季交响专场，青年歌唱家周深深担任独唱嘉宾。',
        '北京', '北京音乐厅', '[
         "音乐会"
       ]', '[
         "周深深"
       ]',
        1, '2026-04-15 12:00:00', 0, 'https://cdn.example.com/programs/1002.jpg', 0),
       (1003, '话剧社社庆专场（已下架）', '校园话剧社社庆演出，已下架不对外售卖。',
        '杭州', '杭州大剧院', '[
         "话剧社"
       ]', '[
         "话剧社全体成员"
       ]',
        0, '2026-05-20 09:30:00', 0, 'https://cdn.example.com/programs/1003.jpg', 0),
       (1004, '【软删】冬夜独幕剧', '该行已软删除，仅用于验证 deleted = 0 过滤。',
        '上海', '上海话剧艺术中心', '[
         "话剧"
       ]', '[
         "周深"
       ]',
        1, '2026-06-01 18:00:00', 0, 'https://cdn.example.com/programs/1004.jpg', 1),
       (1005, '亲子儿童剧《森林音乐会》', '周末亲子场，森林小动物用音乐寻找友谊，适合 3-10 岁儿童。',
        '广州', '广州大剧院', '[
         "儿童剧",
         "音乐剧"
       ]', '[
         "广州儿童艺术剧团",
         "林晓"
       ]',
        1, '2026-05-01 10:00:00', 4, 'https://cdn.example.com/programs/1005.jpg', 0),
       (1006, '城市脱口秀《今晚有梗》', '深圳本地脱口秀拼盘专场，程野、小鹿领衔，含互动环节。',
        '深圳', '深圳保利剧院', '[
         "脱口秀"
       ]', '[
         "程野",
         "小鹿"
       ]',
        1, '2026-05-10 20:00:00', 2, 'https://cdn.example.com/programs/1006.jpg', 0),
       (1007, '古典舞剧《丝路花雨》', '西安歌舞剧院经典舞剧，再现丝路商旅与敦煌壁画意象。',
        '西安', '陕西大剧院', '[
         "舞剧",
         "古典舞"
       ]', '[
         "西安歌舞剧院"
       ]',
        1, '2026-06-15 10:00:00', 0, 'https://cdn.example.com/programs/1007.jpg', 0),
       (1008, '秋日爵士夜', '外滩江景爵士现场，JZ Quartet 与李悦带来经典标准曲与新作。',
        '上海', 'Jazz at Lincoln Center Shanghai', '[
         "爵士乐",
         "音乐会"
       ]', '[
         "JZ Quartet",
         "李悦"
       ]',
        1, '2026-08-01 18:00:00', 6, 'https://cdn.example.com/programs/1008.jpg', 0),
       (1009, '相声专场《笑口常开》', '津门相声社传统段子与新编包袱轮番上演，适合全家观看。',
        '天津', '天津大礼堂', '[
         "相声"
       ]', '[
         "津门相声社"
       ]',
        1, '2026-09-01 10:00:00', 2, 'https://cdn.example.com/programs/1009.jpg', 0),
       (1010, '新年芭蕾舞剧《胡桃夹子》', '国家芭蕾舞团新年档，柴可夫斯基经典配乐，适合节日观演。',
        '北京', '国家大剧院', '[
         "芭蕾舞",
         "舞剧"
       ]', '[
         "国家芭蕾舞团"
       ]',
        1, '2026-11-01 10:00:00', 4, 'https://cdn.example.com/programs/1010.jpg', 0)
ON DUPLICATE KEY UPDATE title           = VALUES(title),
                        description     = VALUES(description),
                        city            = VALUES(city),
                        venue           = VALUES(venue),
                        genres          = VALUES(genres),
                        artists         = VALUES(artists),
                        listed          = VALUES(listed),
                        sale_start_time = VALUES(sale_start_time),
                        limit_per_user  = VALUES(limit_per_user),
                        image_url       = VALUES(image_url),
                        deleted         = VALUES(deleted);

-- 种子：场次（1001 两场验证升序组装；1005/1006/1010 多场次）
INSERT INTO `program_show`
    (id, program_id, show_time, deleted)
VALUES (2001, 1001, '2026-07-01 19:30:00', 0),
       (2002, 1001, '2026-07-02 19:30:00', 0),
       (2003, 1002, '2026-08-10 20:00:00', 0),
       (2004, 1003, '2026-09-05 19:00:00', 0),
       (2005, 1005, '2026-06-01 10:30:00', 0),
       (2006, 1005, '2026-06-01 15:00:00', 0),
       (2007, 1006, '2026-06-20 20:00:00', 0),
       (2008, 1006, '2026-06-21 20:00:00', 0),
       (2009, 1007, '2026-07-15 19:30:00', 0),
       (2010, 1008, '2026-09-10 20:00:00', 0),
       (2011, 1009, '2026-10-01 19:30:00', 0),
       (2012, 1010, '2026-12-31 19:30:00', 0),
       (2013, 1010, '2027-01-01 19:30:00', 0)
ON DUPLICATE KEY UPDATE program_id = VALUES(program_id),
                        show_time  = VALUES(show_time),
                        deleted    = VALUES(deleted);

-- 种子：票档（3002/3003 同价验证同价按 ID 升序；3025 软删验证过滤）
INSERT INTO `ticket_category`
    (id, program_id, show_time_id, name, price, total, deleted)
VALUES (3001, 1001, 2001, 'VIP 座', 1280.00, 100, 0),
       (3002, 1001, 2001, '一等座', 380.00, 200, 0),
       (3003, 1001, 2002, '二等座', 380.00, 300, 0),
       (3004, 1002, 2003, '内场票', 880.00, 150, 0),
       (3005, 1002, 2003, '看台票', 280.00, 500, 0),
       (3006, 1003, 2004, '社庆普通票', 80.00, 120, 0),
       (3007, 1005, 2005, '亲子 VIP 座', 580.00, 80, 0),
       (3008, 1005, 2005, '亲子普通座', 280.00, 160, 0),
       (3009, 1005, 2006, '亲子 VIP 座', 580.00, 80, 0),
       (3010, 1005, 2006, '亲子普通座', 280.00, 160, 0),
       (3011, 1006, 2007, '前排互动票', 380.00, 60, 0),
       (3012, 1006, 2007, '普通票', 180.00, 200, 0),
       (3013, 1006, 2008, '前排互动票', 380.00, 60, 0),
       (3014, 1006, 2008, '普通票', 180.00, 200, 0),
       (3015, 1007, 2009, '贵宾席', 680.00, 120, 0),
       (3016, 1007, 2009, '普通席', 320.00, 400, 0),
       (3017, 1008, 2010, '吧台票', 480.00, 80, 0),
       (3018, 1008, 2010, '普通票', 260.00, 180, 0),
       (3019, 1009, 2011, '前区票', 280.00, 100, 0),
       (3020, 1009, 2011, '后区票', 160.00, 220, 0),
       (3021, 1010, 2012, '池座', 880.00, 200, 0),
       (3022, 1010, 2012, '楼座', 480.00, 300, 0),
       (3023, 1010, 2013, '池座', 880.00, 200, 0),
       (3024, 1010, 2013, '楼座', 480.00, 300, 0),
       (3025, 1001, 2001, '已撤销工作票', 999.00, 50, 1)
ON DUPLICATE KEY UPDATE program_id   = VALUES(program_id),
                        show_time_id = VALUES(show_time_id),
                        name         = VALUES(name),
                        price        = VALUES(price),
                        total        = VALUES(total),
                        deleted      = VALUES(deleted);

-- 价格区间由未删除票档聚合回填；无票档节目保持 0.00
UPDATE `program` p
    LEFT JOIN (SELECT program_id, MIN(price) AS min_price, MAX(price) AS max_price
               FROM `ticket_category`
               WHERE deleted = 0
               GROUP BY program_id) c ON c.program_id = p.id
SET p.min_price = COALESCE(c.min_price, 0.00),
    p.max_price = COALESCE(c.max_price, 0.00);

-- 清理历史手写座位与本次种子票档旧座位，保证重复执行时座位数与 total 一致
DELETE
FROM `seat`
WHERE id IN (4001, 4002, 4003, 4004)
   OR ticket_category_id IN (
                             3001, 3002, 3003, 3004, 3005, 3006, 3007, 3008, 3009, 3010,
                             3011, 3012, 3013, 3014, 3015, 3016, 3017, 3018, 3019, 3020,
                             3021, 3022, 3023, 3024, 3025
    );

-- 种子：座位静态属性；每个未删除票档按 total 生成，单票档 total 必须小于 1000
INSERT INTO `seat`
    (id, program_id, ticket_category_id, row_no, col_no, deleted)
WITH RECURSIVE seat_seq (ticket_category_id, program_id, seq, total) AS (SELECT id, program_id, 1, total
                                                                         FROM `ticket_category`
                                                                         WHERE deleted = 0
                                                                           AND total > 0
                                                                         UNION ALL
                                                                         SELECT ticket_category_id, program_id, seq + 1, total
                                                                         FROM seat_seq
                                                                         WHERE seq < total)
SELECT ticket_category_id * 1000 + seq,
       program_id,
       ticket_category_id,
       (seq - 1) DIV 20 + 1,
       MOD(seq - 1, 20) + 1,
       0
FROM seat_seq
ON DUPLICATE KEY UPDATE program_id         = VALUES(program_id),
                        ticket_category_id = VALUES(ticket_category_id),
                        row_no             = VALUES(row_no),
                        col_no             = VALUES(col_no),
                        deleted            = VALUES(deleted);
