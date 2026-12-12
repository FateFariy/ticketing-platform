package tokenstore

import "github.com/redis/go-redis/v9"

// saveSessionScript 登录态双令牌原子写入脚本：access 与 refresh 两个 key 在同一脚本内先后写入，
// 避免并发登录时出现「只写了一半」的双 key 不一致状态
const saveSessionScript = `
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
redis.call('SET', KEYS[2], ARGV[3], 'PX', ARGV[4])
return 1
`

// refreshAccessScript 刷新脚本：先核对 refresh 令牌与登录态缓存是否一致，一致时
// 若 access 令牌所在 key 仍有剩余有效期（大于 0，即仍在「令牌自身有效期 + 时钟容差」的存储窗口内，
// 该窗口与令牌校验的接受窗口对齐，缓存值仍可被校验通过）则复用原值
// （并发刷新收敛到同一令牌，且不延长其有效期），key 已过期或缺失才写入新签发的令牌
const refreshAccessScript = `
local cachedRefresh = redis.call('GET', KEYS[2])
if not cachedRefresh or cachedRefresh ~= ARGV[1] then
  return {1, ''}
end
local cachedAccess = redis.call('GET', KEYS[1])
if cachedAccess then
  local pttl = redis.call('PTTL', KEYS[1])
  if pttl > 0 then
    return {0, cachedAccess}
  end
end
redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
return {0, ARGV[2]}
`

var (
	saveSessionLua   = redis.NewScript(saveSessionScript)
	refreshAccessLua = redis.NewScript(refreshAccessScript)
)
