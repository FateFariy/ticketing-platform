-- 回查锁座结果：纯读，不产生任何库存变更
-- KEYS[1]=order_index Hash Key（field 为 seatId，value 为 row:col:price）
-- KEYS[2]=failed 失败标记 String Key
-- 返回 {0} 未定 / {1, seatsStr} 已锁定 / {2} 已失败
-- seatsStr 形如 "seatId:row:col:price|..."；locked 与 failed 并存时 locked 优先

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

local flat = redis.call('HGETALL', KEYS[1])
if #flat > 0 then
  local parts = {}
  for i = 1, #flat, 2 do
    local fields = split(flat[i + 1], ':')
    parts[#parts + 1] = flat[i] .. ':' .. fields[1] .. ':' .. fields[2] .. ':' .. fields[3]
  end
  return {1, table.concat(parts, '|')}
end

if redis.call('EXISTS', KEYS[2]) == 1 then
  return {2}
end

return {0}
