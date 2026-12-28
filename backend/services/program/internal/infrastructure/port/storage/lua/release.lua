-- 释放座位：只把锁定池中的座位迁回可售池，并按实际迁移数回补余量
-- 支持按座位 ID 集合释放（seatIdsCSV 非空），或按订单标识释放（seatIdsCSV 空）
-- KEYS[1]=no_sold KEYS[2]=lock KEYS[3]=sold KEYS[4]=remain KEYS[5]=order_index
-- ARGV[1]=categoryId ARGV[2]=identifier ARGV[3]=seatIdsCSV
-- 返回 {code, beforeRemain, afterRemain}

local categoryId = ARGV[1]
local identifier = ARGV[2]
local seatIdsCSV = ARGV[3]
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
local remainRaw = redis.call('HGET', KEYS[4], categoryId)
if not remainRaw then
  return {3007, 0, 0}
end
local before = tonumber(remainRaw)

-- 确定本次要操作的 seatIds
local seatIds
if seatIdsCSV and seatIdsCSV ~= '' then
  seatIds = split(seatIdsCSV, ',')
else
  -- 按订单标识释放：从订单索引取出该订单锁定的全部座位
  local flat = redis.call('HGETALL', KEYS[5])
  seatIds = {}
  for i = 1, #flat, 2 do
    seatIds[#seatIds + 1] = flat[i]
  end
end

local migrated = 0
for _, seatId in ipairs(seatIds) do
  local value = redis.call('HGET', KEYS[2], seatId)
  if value then
    local fields = split(value, ':')
    -- 校验归属：只释放 identifier 匹配的座位，不误伤后来重新锁定的新订单
    if fields[3] == identifier then
      redis.call('HDEL', KEYS[2], seatId)
      redis.call('HSET', KEYS[1], seatId, fields[1] .. ':' .. fields[2])
      migrated = migrated + 1
      -- 清理订单索引中的该座位
      redis.call('HDEL', KEYS[5], seatId)
    end
  end
end

if migrated > 0 then
  redis.call('HINCRBY', KEYS[4], categoryId, string.format('%d', migrated))
end

-- 索引清理：设置保守 TTL 兜底异常路径
redis.call('EXPIRE', KEYS[5], INDEX_TTL_SEC)

return {0, before, before + migrated}
