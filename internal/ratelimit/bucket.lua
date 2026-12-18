-- One token costs interval milliseconds of accumulated credit.
local capacity = tonumber(ARGV[1])
local interval = tonumber(ARGV[2])
local full = capacity * interval
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local state = redis.call('HMGET', KEYS[1], 'credit', 'updated')
local credit = full
if state[1] or state[2] then
  local updated = tonumber(state[2])
  now = math.max(now, updated)
  credit = math.min(full, tonumber(state[1]) + (now - updated))
end

local wait = 0
if credit >= interval then
  credit = credit - interval
else
  wait = math.ceil((interval - credit) / 1000)
end
redis.call('HSET', KEYS[1], 'credit', credit, 'updated', now)
redis.call('PEXPIRE', KEYS[1], full)
return wait
