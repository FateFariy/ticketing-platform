-- 初始化单个票档库存：座位写入可售池，余量与单价写入对应 Hash
-- KEYS[1]=no_sold KEYS[2]=lock KEYS[3]=sold KEYS[4]=remain KEYS[5]=price
-- ARGV[1]=categoryId ARGV[2]=total ARGV[3]=price("x.xx") ARGV[4]=seats("seatId:row:col|...")
-- 返回 {code}

local categoryId = ARGV[1]
local total = tonumber(ARGV[2])
local price = ARGV[3]
local seats = ARGV[4]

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

-- 余量字段已存在即视为已初始化：幂等跳过，不重置任何状态
if redis.call('HGET', KEYS[4], categoryId) then
  return {0}
end

if not total then
  return {1001}
end

local parsed = {}
for _, item in ipairs(split(seats, '|')) do
  local fields = split(item, ':')
  if #fields < 3 then
    return {1001}
  end
  parsed[#parsed + 1] = { seatId = fields[1], row = fields[2], col = fields[3] }
end

-- 座位数与票档总量不一致时拒绝写入
if #parsed ~= total then
  return {3008}
end

for _, seat in ipairs(parsed) do
  redis.call('HSET', KEYS[1], seat.seatId, seat.row .. ':' .. seat.col)
end
redis.call('HSET', KEYS[4], categoryId, string.format('%d', total))
redis.call('HSET', KEYS[5], categoryId, price)

return {0}
