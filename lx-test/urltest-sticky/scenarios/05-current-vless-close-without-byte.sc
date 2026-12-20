# Protocol check on the current core: nodes are vless, a refused destination closes the stream without a byte (implicit refusal).
# Expected by the algorithm: no retry, the first close only goes to memory, the key shifts after the second close.
nodes 3
proto vless vless vless
sticky domain
row www.example.com ok ok ok
row auth.example.com ok ok ok
row api.example.com ok ok ok
start
home auth.example.com
req api.example.com
rowh auth.example.com home=X other=ok
req auth.example.com 1
req api.example.com
req auth.example.com 4
clientlog
