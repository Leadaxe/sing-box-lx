-- gen.lua DIR : reads DIR/state (key=value) and DIR/matrix, writes DIR/server.json and DIR/client.json
local dir = arg[1]
local st = {}
for line in io.lines(dir .. "/state") do
  local k, v = line:match("^([%w_]+)=(.*)$")
  if k then st[k] = v end
end
local nodes = tonumber(st.nodes or "3")
local protos = {}
for p in (st.proto or "socks socks socks"):gmatch("%S+") do protos[#protos + 1] = p end
local sticky = {}
for s in (st.sticky or "domain"):gmatch("%S+") do sticky[#sticky + 1] = string.format("%q", s) end
local UUID = "11111111-2222-3333-4444-555555555555"
local HTTP_PORT, REFUSE_PORT = 8080, 9

local rows = {}
for line in io.lines(dir .. "/matrix") do
  line = line:gsub("#.*", "")
  local cells = {}
  for c in line:gmatch("%S+") do cells[#cells + 1] = c end
  if #cells >= 2 then rows[#rows + 1] = cells end
end

local inb, tags = {}, {}
for k = 1, nodes do
  inb[#inb + 1] = string.format('{"type":"socks","tag":"s%d","listen":"127.0.0.1","listen_port":%d}', k, 11000 + k)
  inb[#inb + 1] = string.format('{"type":"vless","tag":"v%d","listen":"127.0.0.1","listen_port":%d,"users":[{"name":"u","uuid":"%s"}]}', k, 12000 + k, UUID)
end
local rules = {}
for _, r in ipairs(rows) do
  for k = 1, nodes do
    local port = (r[1 + k] == "ok") and HTTP_PORT or REFUSE_PORT
    rules[#rules + 1] = string.format(
      '{"inbound":["s%d","v%d"],"domain":["%s"],"action":"route-options","override_address":"127.0.0.1","override_port":%d}',
      k, k, r[1], port)
  end
end
local f = assert(io.open(dir .. "/server.json", "w"))
f:write('{"log":{"level":"info","timestamp":true},\n"inbounds":[', table.concat(inb, ",\n"),
  '],\n"outbounds":[{"type":"direct","tag":"out"}],\n"route":{"rules":[', table.concat(rules, ",\n"), '],"final":"out"}}\n')
f:close()

local outs, names = {}, {}
for k = 1, nodes do
  local p = protos[k] or "socks"
  names[#names + 1] = string.format('"n%d"', k)
  if p == "vless" then
    outs[#outs + 1] = string.format('{"type":"vless","tag":"n%d","server":"127.0.0.1","server_port":%d,"uuid":"%s"}', k, 12000 + k, UUID)
  else
    outs[#outs + 1] = string.format('{"type":"socks","tag":"n%d","server":"127.0.0.1","server_port":%d,"version":"5"}', k, 11000 + k)
  end
end
local pool = tonumber(st.pool or tostring(nodes))
f = assert(io.open(dir .. "/client.json", "w"))
f:write('{"log":{"level":"debug","timestamp":true},\n',
  '"inbounds":[{"type":"mixed","tag":"in","listen":"127.0.0.1","listen_port":7890}],\n',
  '"outbounds":[', table.concat(outs, ",\n"), ',\n',
  '{"type":"urltest","tag":"bal","outbounds":[', table.concat(names, ","), '],"url":"http://probe.test:', HTTP_PORT,
  '/","interval":"', (st.interval or "1h"), '","idle_timeout":"1h","mode":"balancer","balancer":{"pool":', pool,
  (st.sticky == "default") and '' or (',"sticky_hash":[' .. table.concat(sticky, ",") .. ']'), '}}],\n',
  '"services":[{"type":"api","listen":"127.0.0.1","listen_port":9090}],\n',
  '"route":{"final":"bal"}}\n')
f:close()
