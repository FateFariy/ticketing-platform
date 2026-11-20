-- 确认座位：只把锁定池中的座位迁移到已售池，余量不变
-- KEYS[1]=lock KEYS[2]=sold KEYS[3]=remain KEYS[4]=order_index
-- ARGV[1]=categoryId ARGV[2]=seatIdsCSV
-- 返回 {code, beforeRemain, afterRemain}

local categoryId = ARGV[1]
local seatIdsCSV = ARGV[2]
local INDEX_TTL_SEC = 3600 -- 索引清理后的保守 TTL，防止异常路径泄漏

-- 按单字符分隔符切分，忽略空片段
local function split(s, sep)
  local parts = {}
  if not s or s == '' then
    return parts
  end
  for piece in string.gmatch(s, '([^' .. sep .. ']+)') do
    parts[#parts + 1] = piece
  end
  return parts
end

-- 票档未初始化
local remainRaw = redis.call('HGET', KEYS[3], categoryId)
if not remainRaw then
  return {3007, 0, 0}
end
local before = tonumber(remainRaw)

-- 只迁移锁定池中的座位，原值中的 row:col:identifier 原样落已售池
for _, seatId in ipairs(split(seatIdsCSV, ',')) do
  local value = redis.call('HGET', KEYS[1], seatId)
  if value then
    redis.call('HDEL', KEYS[1], seatId)
    redis.call('HSET', KEYS[2], seatId, value)
    -- 座位已从锁定池迁出，清理订单索引中的该座位
    redis.call('HDEL', KEYS[4], seatId)
  end
end

-- 索引清理：设置保守 TTL 兜底异常路径
redis.call('EXPIRE', KEYS[4], INDEX_TTL_SEC)

return {0, before, before}
