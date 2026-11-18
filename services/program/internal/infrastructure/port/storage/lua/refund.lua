-- 退款回补座位：把已售池中的座位迁回可售池，并按实际迁移数回补余量
-- KEYS[1]=no_sold KEYS[2]=lock KEYS[3]=sold KEYS[4]=remain
-- ARGV[1]=categoryId ARGV[2]=seatIdsCSV
-- 返回 {code, beforeRemain, afterRemain}

local categoryId = ARGV[1]
local seatIdsCSV = ARGV[2]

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
local remainRaw = redis.call('HGET', KEYS[4], categoryId)
if not remainRaw then
  return {3008, 0, 0}
end
local before = tonumber(remainRaw)

-- 对每个 seatId，查 sold 池（KEYS[3]），存在则迁出到 no_sold 池（KEYS[1]）
-- value 原样保留 sold 里的 row:col:identifier
local migrated = 0
for _, seatId in ipairs(split(seatIdsCSV, ',')) do
  local value = redis.call('HGET', KEYS[3], seatId)
  if value then
    redis.call('HDEL', KEYS[3], seatId)
    redis.call('HSET', KEYS[1], seatId, value)
    migrated = migrated + 1
  end
end

if migrated > 0 then
  redis.call('HINCRBY', KEYS[4], categoryId, string.format('%d', migrated))
end

return {0, before, before + migrated}
