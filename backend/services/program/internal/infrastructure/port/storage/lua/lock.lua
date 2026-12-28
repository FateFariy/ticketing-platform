

-- 锁定座位：校验全部通过后把座位从可售池迁移到锁定池并扣减余量
-- KEYS[1]=no_sold KEYS[2]=lock KEYS[3]=sold KEYS[4]=remain KEYS[5]=price KEYS[6]=order_index
-- KEYS[7]=failed 失败标记
-- ARGV[1]=categoryId ARGV[2]=identifier ARGV[3]=type("1"指定座位,"2"随机分配)
-- ARGV[4]=count ARGV[5]=seatIdsCSV ARGV[6]=price("x.xx")
-- 返回 {code, seatsStr, beforeRemain, afterRemain}
-- seatsStr 形如 "seatId:row:col:price|..."
-- 约定：业务校验失败原子写失败标记，参数校验失败不写；成功清除失败标记并写汇总索引

local categoryId = ARGV[1]
local identifier = ARGV[2]
local lockType = ARGV[3]
local count = tonumber(ARGV[4])
local seatIdsCSV = ARGV[5]
local requestPrice = ARGV[6]
local FAIL_TTL_SEC = 300 -- 失败标记的 5 分钟兜底 TTL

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

-- 保序去重
local function dedupe(list)
  local seen = {}
  local unique = {}
  for _, value in ipairs(list) do
    if not seen[value] then
      seen[value] = true
      unique[#unique + 1] = value
    end
  end
  return unique
end

-- 业务校验失败：原子写入失败标记，库存保持不变；1001 参数错误不经过此处
local function fail(code, before)
  redis.call('SET', KEYS[7], '1', 'EX', FAIL_TTL_SEC)
  return {code, '', before, before}
end

if not count or count <= 0 then
  return {1001, '', 0, 0}
end

local seatIds = {}
if lockType == '1' then
  seatIds = dedupe(split(seatIdsCSV, ','))
  if #seatIds ~= count then
    return {1001, '', 0, 0}
  end
elseif lockType == '2' then
  -- 随机分配每次仅允许一张
  if count ~= 1 then
    return {1001, '', 0, 0}
  end
else
  return {1001, '', 0, 0}
end

-- 票档未初始化
local remainRaw = redis.call('HGET', KEYS[4], categoryId)
if not remainRaw then
  return fail(3007, 0)
end
local before = tonumber(remainRaw)
if not before then
  return fail(3007, 0)
end

-- 余量闸先拦截，不足时不遍历座位
if before < count then
  return fail(3003, before)
end

local selected = {}

if lockType == '1' then
  -- 全量校验通过前不做任何写入
  for _, seatId in ipairs(seatIds) do
    local value = redis.call('HGET', KEYS[1], seatId)
    if value then
      local fields = split(value, ':')
      selected[#selected + 1] = { seatId = seatId, row = fields[1], col = fields[2] }
    else
      if redis.call('HGET', KEYS[2], seatId) then
        return fail(3004, before)
      end
      if redis.call('HGET', KEYS[3], seatId) then
        return fail(3005, before)
      end
      return fail(3002, before)
    end
  end
else
  -- 随机分配：固定单张，直接从可售池随机取一个座位
  local seatId = redis.call('HRANDFIELD', KEYS[1])
  if not seatId then
    return fail(3003, before)
  end
  local value = redis.call('HGET', KEYS[1], seatId)
  if not value then
    return fail(3003, before)
  end
  local fields = split(value, ':')
  selected[#selected + 1] = { seatId = seatId, row = fields[1], col = fields[2] }
end

-- 单价以两位小数字符串比较，规避浮点误差
local storedPrice = redis.call('HGET', KEYS[5], categoryId)
if not storedPrice or storedPrice ~= requestPrice then
  return fail(3006, before)
end

local seatsStr = {}
for _, seat in ipairs(selected) do
  redis.call('HDEL', KEYS[1], seat.seatId)
  redis.call('HSET', KEYS[2], seat.seatId, seat.row .. ':' .. seat.col .. ':' .. identifier)
  -- 订单座位索引 value 为 row:col:price，票档由索引 key 与回查入参携带
  redis.call('HSET', KEYS[6], seat.seatId,
    seat.row .. ':' .. seat.col .. ':' .. requestPrice)
  seatsStr[#seatsStr + 1] = seat.seatId .. ':' .. seat.row .. ':' .. seat.col .. ':' .. requestPrice
end
redis.call('HINCRBY', KEYS[4], categoryId, string.format('%d', -count))

-- 成功优先：覆盖此前可能存在的失败标记
redis.call('DEL', KEYS[7])

return {0, table.concat(seatsStr, '|'), before, before - count}
