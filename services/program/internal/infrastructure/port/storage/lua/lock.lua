-- 锁定座位：校验全部通过后把座位从可售池迁移到锁定池并扣减余量
-- KEYS[1]=no_sold KEYS[2]=lock KEYS[3]=sold KEYS[4]=remain KEYS[5]=price KEYS[6]=order_index
-- ARGV[1]=categoryId ARGV[2]=identifier ARGV[3]=type("1"指定座位,"2"自动连座)
-- ARGV[4]=count ARGV[5]=seatIdsCSV ARGV[6]=price("x.xx")
-- 返回 {code, seatsStr, beforeRemain, afterRemain}

local categoryId = ARGV[1]
local identifier = ARGV[2]
local lockType = ARGV[3]
local count = tonumber(ARGV[4])
local seatIdsCSV = ARGV[5]
local requestPrice = ARGV[6]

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

if not count or count <= 0 then
  return {1001, '', 0, 0}
end

local seatIds = {}
if lockType == '1' then
  seatIds = dedupe(split(seatIdsCSV, ','))
  if #seatIds ~= count then
    return {1001, '', 0, 0}
  end
elseif lockType ~= '2' then
  return {1001, '', 0, 0}
end

-- 票档未初始化
local remainRaw = redis.call('HGET', KEYS[4], categoryId)
if not remainRaw then
  return {3008, '', 0, 0}
end
local before = tonumber(remainRaw)
if not before then
  return {3008, '', 0, 0}
end

-- 余量闸先拦截，不足时不遍历座位
if before < count then
  return {3003, '', before, before}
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
        return {3004, '', before, before}
      end
      if redis.call('HGET', KEYS[3], seatId) then
        return {3005, '', before, before}
      end
      return {3002, '', before, before}
    end
  end
else
  -- 自动连座：按排、列升序扫描同一排内横向连续的座位
  local flat = redis.call('HGETALL', KEYS[1])
  local seats = {}
  for i = 1, #flat, 2 do
    local fields = split(flat[i + 1], ':')
    seats[#seats + 1] = {
      seatId = flat[i],
      row = tonumber(fields[1]),
      col = tonumber(fields[2]),
    }
  end

  table.sort(seats, function(a, b)
    if a.row ~= b.row then
      return a.row < b.row
    end
    if a.col ~= b.col then
      return a.col < b.col
    end
    return a.seatId < b.seatId
  end)

  local runStart = 1
  for i = 2, #seats + 1 do
    local continues = false
    if i <= #seats then
      local prev = seats[i - 1]
      local cur = seats[i]
      continues = cur.row == prev.row and cur.col == prev.col + 1
    end
    if not continues then
      if i - runStart >= count then
        for j = runStart, runStart + count - 1 do
          selected[#selected + 1] = seats[j]
        end
        break
      end
      runStart = i
    end
  end

  if #selected ~= count then
    return {3006, '', before, before}
  end
end

-- 单价以两位小数字符串比较，规避浮点误差
local storedPrice = redis.call('HGET', KEYS[5], categoryId)
if not storedPrice or storedPrice ~= requestPrice then
  return {3007, '', before, before}
end

local seatsStr = {}
for _, seat in ipairs(selected) do
  redis.call('HDEL', KEYS[1], seat.seatId)
  redis.call('HSET', KEYS[2], seat.seatId, seat.row .. ':' .. seat.col .. ':' .. identifier)
  redis.call('HSET', KEYS[6], seat.seatId, seat.row .. ':' .. seat.col) -- 订单座位索引
  seatsStr[#seatsStr + 1] = seat.seatId .. ':' .. seat.row .. ':' .. seat.col
end
redis.call('HINCRBY', KEYS[4], categoryId, string.format('%d', -count))

return {0, table.concat(seatsStr, '|'), before, before - count}
