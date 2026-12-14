-- program 库演示数据（节目 / 场次 / 票档 / 座位全链路），与 bench/data/seed/program.sql 的验收种子相互独立
-- 可重复执行：节目、场次、票档、价格区间全部硬编码，冲突时按 ON DUPLICATE KEY UPDATE 覆盖
-- 仅座位行由生成段产出：按演示节目（1011 至 1031）未删除票档的 total 递归生成，座位 ID = 票档 ID * 1000 + 序号

CREATE TABLE IF NOT EXISTS `program`
(
    id                 BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '节目 ID',
    title              VARCHAR(255)    NOT NULL COMMENT '节目名称',
    description        TEXT            NOT NULL COMMENT '节目简介',
    city               VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '城市',
    venue              VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '场馆',
    genres             JSON            NOT NULL COMMENT '类型',
    artists            JSON            NOT NULL COMMENT '艺人',
    listed             TINYINT         NOT NULL DEFAULT 0 COMMENT '0 下架 1 上架',
    sale_start_time    DATETIME        NOT NULL COMMENT '开售时间',
    limit_per_user     INT             NOT NULL DEFAULT 0 COMMENT '节目级限购，0 不限',
    image_url          VARCHAR(512)    NOT NULL DEFAULT '' COMMENT '节目海报图 URL',
    detail_image_urls  JSON            NOT NULL DEFAULT '[]' COMMENT '详情图片地址数组',
    min_price          DECIMAL(10, 2)  NOT NULL DEFAULT 0.00 COMMENT '最低票价（元），未删除票档聚合',
    max_price          DECIMAL(10, 2)  NOT NULL DEFAULT 0.00 COMMENT '最高票价（元），未删除票档聚合',
    created_at         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted            BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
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

CREATE TABLE IF NOT EXISTS `program_type`
(
    id         BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '类型 ID',
    parent_id  BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '父类型 ID，0 表示根',
    name       VARCHAR(64)     NOT NULL COMMENT '类型名称',
    sort       INT             NOT NULL DEFAULT 0 COMMENT '同层排序，升序',
    listed     TINYINT         NOT NULL DEFAULT 1 COMMENT '0 停用 1 启用',
    created_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    deleted    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 未删除，1 已删除',
    KEY idx_program_type_parent (parent_id, sort)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT = '节目类型表';

-- 演示数据：节目
INSERT INTO `program`
(id, title, description, city, venue, genres, artists, listed, sale_start_time, limit_per_user,
 image_url, detail_image_urls, min_price, max_price, deleted)
VALUES (1011, '于文文「魔方视界」巡回演唱会',
        '本轮巡演以「拾光」为主题，分为五大章节，回溯于文文出道十年的音乐时光：从拾起吉他开始音乐，到岁月中沉淀成长，再到破壁而出的摇滚精神与对未来「我们」的畅想。',
        '上海', '梅赛德斯-奔驰文化中心', '["演唱会", "流行音乐"]', '["于文文"]',
        1, '2027-04-15 10:00:00', 4, '/static/programs/1011.jpg',
        '["/static/programs/1011-detail.png"]', 380.00, 980.00, 0),
       (1012, '李常超「非同寻常 2.0」演唱会 · 北京站',
        '以「非同寻常」为主题，李常超用歌声讲述故事，把巡演途中意料之外的片段逐一珍藏。此次舞台以穹顶矩阵与中央升降平台构筑多维幻境，配合曲面大屏与舞台机械，带来一次别样的现场体验。',
        '北京', '首都体育馆', '["演唱会", "流行音乐"]', '["李常超"]',
        1, '2027-05-20 12:00:00', 4, '/static/programs/1012.jpg',
        '["/static/programs/1012-detail-1.webp", "/static/programs/1012-detail-2.webp", "/static/programs/1012-detail-3.webp", "/static/programs/1012-detail-4.webp", "/static/programs/1012-detail-5.webp"]', 480.00, 1280.00, 0),
       (1013, '林志炫《我忘了我已老去》巡回演唱会 · 广州站',
        '「ONE take」是林志炫对自我要求的最新诠释：从编曲、演唱到现场呈现都坚持一次成型。本轮巡演以「我忘了我已老去」为主题，串联《单身情歌》《离人》《没离开过》等代表作，用歌声回望三十多年的音乐生涯。',
        '广州', '广州体育馆', '["演唱会", "流行音乐"]', '["林志炫"]',
        1, '2027-07-01 10:00:00', 4, '/static/programs/1013.jpg',
        '["/static/programs/1013-detail-1.png"]', 380.00, 1080.00, 0),
       (1014, '汪峰《相信未来》巡回演唱会 · 广州站',
        '以「相信未来」为主题，汪峰带着《飞得更高》《怒放的生命》《春天里》等代表作开启新一轮巡演，用摇滚现场回望三十年的创作历程，也把对未来的期待唱给每一位观众。',
        '广州', '广州体育馆1号馆', '["演唱会", "流行音乐"]', '["汪峰"]',
        1, '2027-06-18 11:00:00', 6, '/static/programs/1014.jpg',
        '["/static/programs/1014-detail-1.webp", "/static/programs/1014-detail-2.webp", "/static/programs/1014-detail-3.webp", "/static/programs/1014-detail-4.webp", "/static/programs/1014-detail-5.webp", "/static/programs/1014-detail-6.webp", "/static/programs/1014-detail-7.webp"]', 480.00, 880.00, 0),
       (1015, '周杰伦「嘉年华」世界巡回演唱会 · 三亚站',
        '「嘉年华」巡演以游乐园式的舞台与乐队编制呈现，串联《晴天》《七里香》《稻香》等经典曲目。三亚站延续海边城市的夏日氛围，连续两晚开唱，带你重温青春里的旋律。',
        '三亚', '三亚市体育中心白鹭体育场', '["演唱会", "流行音乐"]', '["周杰伦"]',
        1, '2027-09-10 10:00:00', 2, '/static/programs/1015.jpg',
        '["/static/programs/1015-detail-1.webp", "/static/programs/1015-detail-2.webp", "/static/programs/1015-detail-3.webp", "/static/programs/1015-detail-4.webp", "/static/programs/1015-detail-5.webp", "/static/programs/1015-detail-6.webp", "/static/programs/1015-detail-7.webp"]', 580.00, 2380.00, 0),
       (1016, '周杰伦「嘉年华」世界巡回演唱会 · 武汉站',
        '「嘉年华」世界巡回演唱会武汉站落地体育场舞台，以国风与流行交织的歌单串联《兰亭序》《青花瓷》《晴天》等代表作，配合嘉年华主题舞美与现场乐队，呈现一场完整的世界巡回演出。',
        '武汉', '武汉体育中心主体育场', '["演唱会", "流行音乐"]', '["周杰伦"]',
        1, '2027-11-05 10:00:00', 2, '/static/programs/1016.jpg',
        '["/static/programs/1016-detail-1.webp", "/static/programs/1016-detail-2.webp", "/static/programs/1016-detail-3.webp"]', 580.00, 2380.00, 0),
       (1017, '《星河旅馆》金承志与上海彩虹室内合唱团音乐会 · 宁波站',
        '上海彩虹室内合唱团艺术总监金承志带来《星河旅馆》专场，用合唱讲述旅途中相遇与告别的故事，既有温暖抒情的段落，也保留了乐团标志性的幽默与现场互动。',
        '宁波', '宁波文化广场大剧院', '["音乐会", "合唱"]', '["金承志", "上海彩虹室内合唱团"]',
        1, '2028-02-10 10:00:00', 4, '/static/programs/1017.jpg',
        '["/static/programs/1017-detail-1.webp", "/static/programs/1017-detail-2.webp", "/static/programs/1017-detail-3.webp", "/static/programs/1017-detail-4.webp", "/static/programs/1017-detail-5.webp", "/static/programs/1017-detail-6.webp", "/static/programs/1017-detail-7.webp", "/static/programs/1017-detail-8.webp"]', 180.00, 1280.00, 0),
       (1018, '“蝶恋”吕思清、景焕与中国交响乐团音乐会 · 北京站',
        '国家大剧院新春祝福系列音乐会，小提琴家吕思清、指挥景焕与中国交响乐团合作，带来以《梁山伯与祝英台》小提琴协奏曲为核心的“蝶恋”主题曲目，在音乐厅呈现一场兼具年味与古典气质的交响之夜。',
        '北京', '国家大剧院-音乐厅', '["音乐会", "古典音乐"]', '["吕思清", "景焕", "中国交响乐团"]',
        1, '2028-06-01 10:00:00', 1, '/static/programs/1018.jpg',
        '["/static/programs/1018-detail-1.webp", "/static/programs/1018-detail-2.webp", "/static/programs/1018-detail-3.webp"]', 100.00, 580.00, 0),
       (1019, '《爱乐之城》经典电影作品交响音乐会 · 广州站',
        '以电影音乐为主题的交响音乐会，现场演奏《爱乐之城》《天堂电影院》等经典影片配乐，用交响乐还原大银幕之外的音乐魅力。',
        '广州', '广州中山纪念堂', '["音乐会", "电影原声"]', '[]',
        1, '2028-08-15 10:00:00', 1, '/static/programs/1019.jpg',
        '["/static/programs/1019-detail-1.webp", "/static/programs/1019-detail-2.webp", "/static/programs/1019-detail-3.webp", "/static/programs/1019-detail-4.webp"]', 100.00, 580.00, 0),
       (1020, '凡人修仙传动画视听音乐会 · 南京站',
        '动画《凡人修仙传》视听音乐会，用交响乐与国风器乐重现动画名场面，配合大屏画面，与观众一起重回熟悉的故事线。',
        '南京', '南京保利大剧院大剧场', '["音乐会", "动漫视听"]', '[]',
        1, '2028-09-01 12:00:00', 4, '/static/programs/1020.jpg',
        '["/static/programs/1020-detail-1.webp"]', 180.00, 680.00, 0),
       (1021, '2027 广州新年音乐会 · 布达佩斯协奏交响乐团',
        '广州新年音乐会，布达佩斯协奏交响乐团带来施特劳斯家族圆舞曲与经典序曲，在歌剧厅里用一场交响音乐会迎接新年。',
        '广州', '广州大剧院-歌剧厅', '["音乐会", "古典音乐"]', '["布达佩斯协奏交响乐团"]',
        1, '2028-10-10 10:00:00', 0, '/static/programs/1021.jpg',
        '["/static/programs/1021-detail-1.webp"]', 280.00, 1580.00, 0),
       (1022, '开心麻花宫廷沉浸式舞台剧《甄嬛传》· 成都专属版',
        '开心麻花宫廷沉浸式舞台剧《甄嬛传》成都专属版，观众在近距离的舞台空间中跟随剧情移动，以喜剧的方式重看后宫故事。',
        '成都', '繁星戏剧村·炉剧场', '["话剧歌剧", "舞台剧"]', '["开心麻花"]',
        1, '2028-11-05 11:00:00', 0, '/static/programs/1022.jpg',
        '["/static/programs/1022-detail-1.webp", "/static/programs/1022-detail-2.webp"]', 180.00, 580.00, 0),
       (1023, 'WTCC 2026 网球超级杯 · 深圳站',
        '网球超级杯深圳站，多场高水平对决在同一片场地轮番上演，看台与内场都能近距离感受球速与对抗，适合第一次到现场看球的观众。',
        '深圳', '深圳市宝安体育中心体育馆', '["体育", "网球"]', '[]',
        1, '2028-12-01 10:00:00', 6, '/static/programs/1023.jpg',
        '["/static/programs/1023-detail-1.webp", "/static/programs/1023-detail-2.webp", "/static/programs/1023-detail-3.webp", "/static/programs/1023-detail-4.webp", "/static/programs/1023-detail-5.webp"]', 180.00, 52800.00, 0),
       (1024, '2026-2027 李宁·中国羽毛球俱乐部超级联赛 · 厦门站',
        '中国羽毛球俱乐部超级联赛厦门站，各俱乐部主力球员同场竞技，团体赛制让每一场对决都关系到最终排名。',
        '厦门', '厦门工人体育馆', '["体育", "羽毛球"]', '[]',
        1, '2029-01-10 10:00:00', 6, '/static/programs/1024.jpg',
        '["/static/programs/1024-detail-1.webp", "/static/programs/1024-detail-2.webp", "/static/programs/1024-detail-3.webp", "/static/programs/1024-detail-4.webp"]', 58.00, 528.00, 0),
       (1025, 'HIFIGHT 格斗精英赛 · 北京站',
        'HIFIGHT 格斗精英赛北京站，多场不同级别的对阵依次登场，拳台距离观众很近，能清楚看到每一次攻防转换。',
        '北京', 'HIFIGHT格斗迷拳场', '["体育", "格斗"]', '[]',
        1, '2029-02-15 10:00:00', 0, '/static/programs/1025.jpg',
        '["/static/programs/1025-detail-1.webp"]', 99.00, 599.00, 0),
       (1026, '2026 明日之后全国巅峰赛年度总决赛 · VIP 包厢',
        '明日之后全国巅峰赛年度总决赛 VIP 包厢，独立观赛空间与专属服务，和同好一起看完年度最强对决。',
        '上海', '长三角国际电竞文化中心', '["体育", "电竞"]', '[]',
        1, '2029-03-20 10:00:00', 12, '/static/programs/1026.jpg',
        '["/static/programs/1026-detail-1.webp", "/static/programs/1026-detail-2.webp", "/static/programs/1026-detail-3.webp", "/static/programs/1026-detail-4.webp", "/static/programs/1026-detail-5.webp", "/static/programs/1026-detail-6.webp", "/static/programs/1026-detail-7.webp", "/static/programs/1026-detail-8.webp", "/static/programs/1026-detail-9.webp"]', 3499.00, 3499.00, 0),
       (1027, '《再回首》《爱如潮水》华语经典老歌跨年演唱会',
        '跨年夜的老歌现场，从《再回首》唱到《爱如潮水》，一首首熟悉的旋律陪观众一起迎接新年。',
        '济宁', '济宁声远舞台', '["演唱会", "流行音乐"]', '[]',
        1, '2029-04-25 10:00:00', 0, '/static/programs/1027.jpg',
        '["/static/programs/1027-detail-1.webp"]', 50.00, 156.00, 0),
       (1028, '曾沛慈《礼物》世界巡回演唱会 · 长沙站',
        '曾沛慈带着《礼物》世界巡回演唱会来到长沙，演唱《够爱》《泪了》等代表作，也分享这些年的新作品。',
        '长沙', '湖南国际会展中心·芒果馆', '["演唱会", "流行音乐"]', '["曾沛慈"]',
        1, '2029-05-30 10:00:00', 4, '/static/programs/1028.jpg',
        '["/static/programs/1028-detail-1.webp", "/static/programs/1028-detail-2.webp"]', 480.00, 1380.00, 0),
       (1029, '谢霆锋 Evolution Nic Live 进化演唱会 · 南宁站',
        '谢霆锋 Evolution Nic Live 进化演唱会南宁站，摇滚与经典曲目重新编排，在现场还原属于一代人的热血记忆。',
        '南宁', '广西体育中心主体育场', '["演唱会", "流行摇滚"]', '["谢霆锋"]',
        1, '2029-06-20 10:00:00', 4, '/static/programs/1029.jpg',
        '["/static/programs/1029-detail-1.webp", "/static/programs/1029-detail-2.webp", "/static/programs/1029-detail-3.webp", "/static/programs/1029-detail-4.webp", "/static/programs/1029-detail-5.webp", "/static/programs/1029-detail-6.webp", "/static/programs/1029-detail-7.webp", "/static/programs/1029-detail-8.webp", "/static/programs/1029-detail-9.webp"]', 380.00, 1680.00, 0),
       (1030, '许秋怡「恒久同行」演唱会 · 广州站',
        '许秋怡「恒久同行」演唱会广州站，带来《现代爱情故事》等粤语金曲，用一晚时间重温熟悉的旋律。',
        '广州', '广州中山纪念堂', '["演唱会", "粤语流行"]', '["许秋怡"]',
        1, '2029-07-15 10:00:00', 0, '/static/programs/1030.jpg',
        '["/static/programs/1030-detail-1.webp", "/static/programs/1030-detail-2.webp"]', 288.00, 688.00, 0),
       (1031, '王源「宇宙超级无敌大大狂欢」巡回演唱会 · 清远站',
        '王源「宇宙超级无敌大大狂欢」巡回演唱会清远站，把舞台变成一场大型派对，唱跳舞曲与抒情作品交替上演。',
        '清远', '清远体育中心体育场', '["演唱会", "流行音乐"]', '["王源"]',
        1, '2029-08-20 10:00:00', 4, '/static/programs/1031.jpg',
        '["/static/programs/1031-detail-1.webp", "/static/programs/1031-detail-2.webp"]', 380.00, 1680.00, 0)
ON DUPLICATE KEY UPDATE title             = VALUES(title),
                        description       = VALUES(description),
                        city              = VALUES(city),
                        venue             = VALUES(venue),
                        genres            = VALUES(genres),
                        artists           = VALUES(artists),
                        listed            = VALUES(listed),
                        sale_start_time   = VALUES(sale_start_time),
                        limit_per_user    = VALUES(limit_per_user),
                        image_url         = VALUES(image_url),
                        detail_image_urls = VALUES(detail_image_urls),
                        min_price         = VALUES(min_price),
                        max_price         = VALUES(max_price),
                        deleted           = VALUES(deleted);

-- 演示数据：场次
INSERT INTO `program_show`
    (id, program_id, show_time, deleted)
VALUES (2014, 1011, '2027-10-02 19:30:00', 0),
       (2015, 1011, '2027-10-03 19:30:00', 0),
       (2016, 1012, '2027-11-20 19:30:00', 0),
       (2017, 1013, '2028-01-08 19:30:00', 0),
       (2018, 1014, '2027-12-25 19:30:00', 0),
       (2019, 1015, '2028-04-14 19:30:00', 0),
       (2020, 1015, '2028-04-15 19:30:00', 0),
       (2021, 1016, '2028-06-10 19:30:00', 0),
       (2022, 1017, '2028-09-16 19:30:00', 0),
       (2023, 1018, '2029-01-20 19:30:00', 0),
       (2024, 1019, '2029-03-10 19:30:00', 0),
       (2025, 1020, '2029-04-14 19:30:00', 0),
       (2026, 1021, '2029-05-20 19:30:00', 0),
       (2027, 1022, '2029-06-16 19:30:00', 0),
       (2028, 1023, '2029-07-14 19:30:00', 0),
       (2029, 1024, '2029-08-18 19:30:00', 0),
       (2030, 1025, '2029-09-15 19:30:00', 0),
       (2031, 1026, '2029-10-20 19:30:00', 0),
       (2032, 1027, '2029-11-17 19:30:00', 0),
       (2033, 1028, '2029-12-15 19:30:00', 0),
       (2034, 1029, '2030-01-12 19:30:00', 0),
       (2035, 1030, '2030-02-16 19:30:00', 0),
       (2036, 1031, '2030-03-16 19:30:00', 0)
ON DUPLICATE KEY UPDATE program_id = VALUES(program_id),
                        show_time  = VALUES(show_time),
                        deleted    = VALUES(deleted);

-- 演示数据：票档
INSERT INTO `ticket_category`
    (id, program_id, show_time_id, name, price, total, deleted)
VALUES (3026, 1011, 2014, '看台', 380.00, 300, 0),
       (3027, 1011, 2014, '内场', 680.00, 120, 0),
       (3028, 1011, 2014, '内场 VIP', 980.00, 60, 0),
       (3029, 1011, 2015, '看台', 380.00, 300, 0),
       (3030, 1011, 2015, '内场', 680.00, 120, 0),
       (3031, 1011, 2015, '内场 VIP', 980.00, 60, 0),
       (3032, 1012, 2016, '看台', 480.00, 350, 0),
       (3033, 1012, 2016, '内场', 880.00, 150, 0),
       (3034, 1012, 2016, '场地站席', 1280.00, 80, 0),
       (3035, 1013, 2017, '看台', 380.00, 300, 0),
       (3036, 1013, 2017, '内场', 780.00, 150, 0),
       (3037, 1013, 2017, '内场 VIP', 1080.00, 80, 0),
       (3038, 1014, 2018, '看台', 480.00, 300, 0),
       (3039, 1014, 2018, '内场', 880.00, 150, 0),
       (3040, 1015, 2019, '看台', 580.00, 300, 0),
       (3041, 1015, 2019, '内场', 1580.00, 150, 0),
       (3042, 1015, 2019, '内场 VIP', 2380.00, 60, 0),
       (3043, 1015, 2020, '看台', 580.00, 300, 0),
       (3044, 1015, 2020, '内场', 1580.00, 150, 0),
       (3045, 1015, 2020, '内场 VIP', 2380.00, 60, 0),
       (3046, 1016, 2021, '看台', 580.00, 350, 0),
       (3047, 1016, 2021, '内场', 1280.00, 200, 0),
       (3048, 1016, 2021, '内场 VIP', 2380.00, 80, 0),
       (3049, 1017, 2022, '楼座', 180.00, 300, 0),
       (3050, 1017, 2022, '池座', 680.00, 200, 0),
       (3051, 1017, 2022, '池座 VIP', 1280.00, 80, 0),
       (3052, 1018, 2023, '楼座', 100.00, 300, 0),
       (3053, 1018, 2023, '池座', 280.00, 250, 0),
       (3054, 1018, 2023, '池座 VIP', 580.00, 100, 0),
       (3055, 1019, 2024, '楼座', 100.00, 300, 0),
       (3056, 1019, 2024, '堂座', 280.00, 250, 0),
       (3057, 1019, 2024, '堂座 VIP', 580.00, 100, 0),
       (3058, 1020, 2025, '二层看台', 180.00, 300, 0),
       (3059, 1020, 2025, '一层看台', 380.00, 250, 0),
       (3060, 1020, 2025, '池座', 680.00, 150, 0),
       (3061, 1021, 2026, '楼座', 280.00, 300, 0),
       (3062, 1021, 2026, '池座', 880.00, 200, 0),
       (3063, 1021, 2026, '贵宾席', 1580.00, 80, 0),
       (3064, 1022, 2027, '普通席', 180.00, 100, 0),
       (3065, 1022, 2027, '沉浸席', 380.00, 80, 0),
       (3066, 1022, 2027, '互动席', 580.00, 60, 0),
       (3067, 1023, 2028, '看台', 180.00, 300, 0),
       (3068, 1023, 2028, '内场', 380.00, 200, 0),
       (3069, 1023, 2028, '贵宾包厢', 52800.00, 20, 0),
       (3070, 1024, 2029, '看台', 58.00, 300, 0),
       (3071, 1024, 2029, '内场', 188.00, 200, 0),
       (3072, 1024, 2029, '场边席', 528.00, 150, 0),
       (3073, 1025, 2030, '看台', 99.00, 300, 0),
       (3074, 1025, 2030, '内场', 299.00, 200, 0),
       (3075, 1025, 2030, '前区', 599.00, 150, 0),
       (3076, 1026, 2031, '包厢', 3499.00, 50, 0),
       (3077, 1027, 2032, '看台', 50.00, 300, 0),
       (3078, 1027, 2032, '堂座', 88.00, 200, 0),
       (3079, 1027, 2032, '堂座 VIP', 156.00, 150, 0),
       (3080, 1028, 2033, '看台', 480.00, 300, 0),
       (3081, 1028, 2033, '内场', 880.00, 150, 0),
       (3082, 1028, 2033, '内场 VIP', 1380.00, 80, 0),
       (3083, 1029, 2034, '看台', 380.00, 300, 0),
       (3084, 1029, 2034, '内场', 980.00, 200, 0),
       (3085, 1029, 2034, '内场 VIP', 1680.00, 80, 0),
       (3086, 1030, 2035, '楼座', 288.00, 300, 0),
       (3087, 1030, 2035, '堂座', 488.00, 200, 0),
       (3088, 1030, 2035, '堂座 VIP', 688.00, 100, 0),
       (3089, 1031, 2036, '看台', 380.00, 300, 0),
       (3090, 1031, 2036, '内场', 1080.00, 200, 0),
       (3091, 1031, 2036, '内场 VIP', 1680.00, 80, 0)
ON DUPLICATE KEY UPDATE program_id   = VALUES(program_id),
                        show_time_id = VALUES(show_time_id),
                        name         = VALUES(name),
                        price        = VALUES(price),
                        total        = VALUES(total),
                        deleted      = VALUES(deleted);

-- ===== 座位生成段：本文件唯一的生成数据，其余数据均硬编码 =====
-- 先清理演示节目（1011 至 1031）的旧座位，保证票档 total 调整后可重复执行；单票档 total 必须小于 1000
DELETE
FROM `seat`
WHERE program_id BETWEEN 1011 AND 1031;

-- 每个未删除票档按 total 生成座位，20 列一排
INSERT INTO `seat`
    (id, program_id, ticket_category_id, row_no, col_no, deleted)
WITH RECURSIVE seat_seq (ticket_category_id, program_id, seq, total) AS (SELECT id, program_id, 1, total
                                                                         FROM `ticket_category`
                                                                         WHERE deleted = 0
                                                                           AND total > 0
                                                                           AND program_id BETWEEN 1011 AND 1031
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
